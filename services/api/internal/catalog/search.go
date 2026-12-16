package catalog

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
)

const (
	// MaxSearch - длина поискового запроса в символах.
	MaxSearch = 100

	maxSearchWords = 10 // буквы и цифры считаются отдельно: «М500» - два слова
	minPrefix      = 3  // короче - не начало слова: «бо» нашло бы слишком много
	minSimilarWord = 4
	// Порог подобран на опечатках в TestSearchSimilar и в ADR-010.
	minSimilarity = 0.4
	// Показываются только товары, близкие к самому похожему.
	nearBest = 0.8
)

// searchWord - слово запроса и другие его написания, подходит любое.
type searchWord []string

// parseSearch делит запрос на слова так же, как функция search_words в базе, и
// добавляет написания кириллицей и синонимы. В словах только буквы и цифры.
func parseSearch(text string) []searchWord {
	const (
		other = iota
		letter
		digit
	)
	kind := func(r rune) int {
		switch {
		case unicode.IsLetter(r), unicode.Is(unicode.Mn, r): // Mn: «й» из двух символов
			return letter
		case unicode.IsDigit(r):
			return digit
		}
		return other
	}
	var words []searchWord
	previous := other
	for _, r := range strings.ReplaceAll(strings.ToLower(text), "ё", "е") {
		current := kind(r)
		if current != other {
			if current != previous {
				words = append(words, searchWord{""})
			}
			words[len(words)-1][0] += string(r)
		}
		previous = current
	}
	words = words[:min(len(words), maxSearchWords)]
	for i, word := range words {
		words[i] = spellings(word[0])
	}
	return words
}

func isNumber(word string) bool {
	first, _ := utf8.DecodeRuneInString(word)
	return unicode.IsDigit(first)
}

func spellings(word string) searchWord {
	found := searchWord{word}
	add := func(other string) {
		if !slices.Contains(found, other) {
			found = append(found, other)
		}
	}
	add(toCyrillic(word))
	if twin, ok := lookalikes[word]; ok {
		add(twin)
	}
	for _, spelling := range slices.Clone(found) {
		for _, group := range synonyms {
			if slices.Contains(group, spelling) {
				for _, synonym := range group {
					add(synonym)
				}
			}
		}
	}
	return found
}

// synonyms - слова, которые покупатели используют одно вместо другого. Список
// пополняется по запросам первых магазинов.
var synonyms = [][]string{
	{"цемент", "семент"},
	{"кирпич", "хишт"},
	{"краска", "ранг"},
	{"плитка", "кошин", "кафель"},
	{"шпатлевка", "шпаклевка"},
	{"гипсокартон", "гкл"},
	{"knauf", "кнауф"},
	{"ceresit", "церезит"},
	{"bosch", "бош"},
	{"makita", "макита"},
	{"samsung", "самсунг"},
	{"iphone", "айфон"},
}

// lookalikes - одинаковые на вид буквы: в марках и размерах («М500», «60x60»)
// их часто набирают не в той раскладке.
var lookalikes = map[string]string{
	"m": "м", "x": "х", "c": "с", "a": "а", "b": "в", "e": "е", "k": "к", "h": "н", "o": "о", "p": "р", "t": "т",
	"м": "m", "х": "x", "с": "c", "а": "a", "в": "b", "е": "e", "к": "k", "н": "h", "о": "o", "р": "p", "т": "t",
}

// Сначала длинные сочетания.
var cyrillic = []struct{ latin, letter string }{
	{"shch", "щ"}, {"sch", "щ"},
	{"sh", "ш"}, {"ch", "ч"}, {"zh", "ж"}, {"kh", "х"}, {"gh", "ғ"}, {"ts", "ц"}, {"yu", "ю"}, {"ya", "я"}, {"yo", "ё"}, {"ye", "е"},
	{"ce", "це"}, {"ci", "ци"}, {"ck", "к"},
	{"a", "а"}, {"b", "б"}, {"c", "к"}, {"d", "д"}, {"e", "е"}, {"f", "ф"}, {"g", "г"}, {"h", "х"}, {"i", "и"}, {"j", "ҷ"},
	{"k", "к"}, {"l", "л"}, {"m", "м"}, {"n", "н"}, {"o", "о"}, {"p", "п"}, {"q", "қ"}, {"r", "р"}, {"s", "с"}, {"t", "т"},
	{"u", "у"}, {"v", "в"}, {"w", "в"}, {"x", "х"}, {"z", "з"},
}

// toCyrillic записывает слово кириллицей: cement -> цемент. Это приближение, а
// не правила языка. Слово без латиницы не меняется.
func toCyrillic(word string) string {
	var b strings.Builder
	var last rune // последняя записанная буква
	for word != "" {
		i := slices.IndexFunc(cyrillic, func(c struct{ latin, letter string }) bool { return strings.HasPrefix(word, c.latin) })
		taken, letter := "", ""
		switch {
		case i >= 0:
			taken, letter = cyrillic[i].latin, cyrillic[i].letter
		case word[0] == 'y' && strings.ContainsRune("аеиоу", last): // kley -> клей
			taken, letter = "y", "й"
		case word[0] == 'y': // mylo -> мыло
			taken, letter = "y", "ы"
		default:
			_, size := utf8.DecodeRuneInString(word)
			taken, letter = word[:size], word[:size]
		}
		b.WriteString(letter)
		last, _ = utf8.DecodeLastRuneInString(letter)
		word = word[len(taken):]
	}
	return b.String()
}

// search возвращает ID товаров в продаже, сначала самые подходящие. similar -
// точных совпадений нет и это товары с похожими словами.
func search(ctx context.Context, tx pgx.Tx, text string) (ids []pgtype.UUID, similar bool, err error) {
	if utf8.RuneCountInString(text) > MaxSearch {
		return nil, false, ErrInvalidListing
	}
	words := parseSearch(text)
	if len(words) == 0 {
		return nil, false, nil
	}
	sql, args := exactSQL(words, strings.Join(strings.Fields(text), " "))
	if ids, err = searchIDs(ctx, tx, sql, args); err != nil || len(ids) > 0 {
		return ids, false, err
	}
	words = slices.DeleteFunc(words, func(w searchWord) bool { return utf8.RuneCountInString(w[0]) < minSimilarWord || isNumber(w[0]) })
	if len(words) == 0 {
		return nil, false, nil
	}
	similarTo := queries.SearchSimilarParams{Words: int32(len(words)), MinSimilarity: minSimilarity, NearBest: nearBest}
	for i, word := range words {
		for _, spelling := range word {
			similarTo.Spellings = append(similarTo.Spellings, spelling)
			similarTo.WordNumbers = append(similarTo.WordNumbers, int32(i))
		}
	}
	if ids, err = queries.New(tx).SearchSimilar(ctx, similarTo); err != nil {
		return nil, false, fmt.Errorf("search similar products: %w", err)
	}
	return ids, len(ids) > 0, nil
}

func searchIDs(ctx context.Context, tx pgx.Tx, sql string, args []any) ([]pgtype.UUID, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err == nil {
		var ids []pgtype.UUID
		if ids, err = pgx.CollectRows(rows, pgx.RowTo[pgtype.UUID]); err == nil {
			return ids, nil
		}
	}
	return nil, fmt.Errorf("search products: %w", err)
}

// exactSQL ищет товары, где есть все слова запроса, кроме предлогов, или SKU,
// который начинается с запроса. Последнее слово может быть началом слова.
func exactSQL(words []searchWord, sku string) (string, []any) {
	args := []any{sku}
	conditions := make([]string, len(words))
	for i, word := range words {
		variants := make([]string, len(word))
		for j, spelling := range word {
			variants[j] = "'" + spelling + "'"
			if i == len(words)-1 && utf8.RuneCountInString(spelling) >= minPrefix && !isNumber(spelling) {
				variants[j] += ":*"
			}
		}
		args = append(args, "'"+word[0]+"'", strings.Join(variants, " | "))
		// Предлог в конфигурации russian даёт пустой запрос, он ничего не требует.
		conditions[i] = fmt.Sprintf(`CASE WHEN numnode(to_tsquery('russian', search_letters($%[1]d))) = 0 THEN ''::tsquery
			ELSE to_tsquery('russian', search_letters($%[2]d)) || to_tsquery('simple', search_letters($%[2]d)) END`, len(args)-1, len(args))
	}
	return `
WITH query AS MATERIALIZED (SELECT (` + strings.Join(conditions, ") && (") + `) AS words, search_letters($1) AS sku),
by_sku AS MATERIALIZED (
	SELECT DISTINCT v.product_id AS id FROM product_variants v, query
	WHERE v.tenant_id = current_tenant_id() AND (
		search_letters(v.sku) = query.sku OR (char_length(query.sku) >= ` + strconv.Itoa(minPrefix) + ` AND starts_with(search_letters(v.sku), query.sku))
	)
)
SELECT p.id FROM products p CROSS JOIN query LEFT JOIN by_sku ON by_sku.id = p.id
WHERE p.tenant_id = current_tenant_id() AND p.status = 'active' AND (p.search_vector @@ query.words OR by_sku.id IS NOT NULL)
ORDER BY by_sku.id IS NULL, ts_rank(p.search_vector, query.words, 1) DESC, p.id DESC`, args
}
