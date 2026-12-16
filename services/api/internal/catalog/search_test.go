package catalog

import (
	"slices"
	"strings"
	"testing"
)

func TestToCyrillic(t *testing.T) {
	for latin, want := range map[string]string{
		"sement": "семент", "cement": "цемент", "tsement": "цемент", "kraska": "краска", "shpatlevka": "шпатлевка",
		"shchetka": "щетка", "kley": "клей", "mylo": "мыло", "plitka": "плитка", "gvozd": "гвозд", "xisht": "хишт",
		"color": "колор", "цемент": "цемент", "tsемент": "цемент", "": "",
	} {
		if got := toCyrillic(latin); got != want {
			t.Errorf("toCyrillic(%q) = %q, want %q", latin, got, want)
		}
	}
}

func TestParseSearch(t *testing.T) {
	for text, want := range map[string]string{
		"":                      "",
		" -- ' | & :* ":         "",
		"Краска, белая!":        "краска=ранг белая",
		"М500 50кг":             "м=m 500 50 кг",
		"M-500":                 "m=м 500",
		"60x60":                 "60 x=х 60",
		"Sement":                "sement=семент=цемент",
		"Кнауф":                 "кнауф=knauf",
		"а' | 'б":               "а=a б",
		"1 2 3 4 5 6 7 8 9 0 1": "1 2 3 4 5 6 7 8 9 0", // лишние слова отбрасываются
		"й":                    "й",                  // «й» из двух символов соберёт база
	} {
		var words []string
		for _, w := range parseSearch(text) {
			words = append(words, strings.Join(w, "="))
		}
		if got := strings.Join(words, " "); got != want {
			t.Errorf("parseSearch(%q) = %q, want %q", text, got, want)
		}
	}
}

// Синоним должен находиться в обе стороны и не стоять в двух группах.
func TestSynonyms(t *testing.T) {
	seen := map[string]bool{}
	for _, group := range synonyms {
		for _, word := range group {
			if seen[word] || word != strings.ToLower(word) || len(parseSearch(word)) != 1 {
				t.Errorf("bad synonym %q", word)
			}
			seen[word] = true
			for _, other := range group {
				if !slices.Contains(spellings(word), other) {
					t.Errorf("%q does not find %q", word, other)
				}
			}
		}
	}
}
