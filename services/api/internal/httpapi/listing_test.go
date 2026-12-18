package httpapi

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/catalog"
)

const (
	listingPath    = "/public/stores/store-a/products/search"
	invalidFilter  = `{"code":"invalid_filter"}`
	categoriesOfA  = "/public/stores/store-a/categories"
	unknownOption  = "00000000-0000-7000-8000-000000000000"
	emptyCatalog   = `{"products":[],"total":0,"pages":0,"similar":false,"price":null,"filters":[]}`
	internalFailed = `{"code":"internal"}`
)

func listingBody(changes fields) string {
	body := fields{"sort": "new", "page": 1}
	for name, value := range changes {
		body[name] = value
	}
	encoded, _ := json.Marshal(body)
	return string(encoded)
}

type listing struct {
	Products []struct {
		Number        int
		NameRU        string `json:"name_ru"`
		Price         string
		OldPrice      string `json:"old_price"`
		SeveralPrices bool   `json:"several_prices"`
		InStock       bool   `json:"in_stock"`
		VariantID     string `json:"variant_id"`
	}
	Total, Pages int
	Price        struct{ Min, Max string }
	Filters      []struct {
		NameRU  string `json:"name_ru"`
		Options []struct {
			NameRU string `json:"name_ru"`
		}
		Flags    []bool
		Min, Max string
	}
}

func getListing(t *testing.T, s *shop, changes fields) listing {
	t.Helper()
	rec := post(t, s.router, listingPath, listingBody(changes))
	var l listing
	if err := json.Unmarshal(rec.Body.Bytes(), &l); err != nil || rec.Code != 200 {
		t.Fatalf("listing %s = %d %s", listingBody(changes), rec.Code, rec.Body)
	}
	return l
}

// expectListing сверяет названия товаров по порядку.
func expectListing(t *testing.T, s *shop, changes fields, want ...string) {
	t.Helper()
	names := []string{}
	l := getListing(t, s, changes)
	for _, p := range l.Products {
		names = append(names, p.NameRU)
	}
	if got := strings.Join(names, ","); got != strings.Join(want, ",") || l.Total != len(want) {
		t.Errorf("%s = %q (total %d), want %q", listingBody(changes), got, l.Total, strings.Join(want, ","))
	}
}

// filters - условия на атрибуты из пар "ID атрибута" и полей.
func filters(list ...fields) fields { return fields{"category": 1, "attributes": list} }

func optionFilter(attributeID string, ids ...string) fields {
	return fields{"attribute_id": attributeID, "option_ids": ids}
}

// Номер назначается по порядку в своём магазине, не меняется и не повторяется.
func TestCatalogNumbers(t *testing.T) {
	s := newShop(t)
	owner, ownerB := s.member(t, s.a, "owner"), s.member(t, s.b, "owner")
	first := addCategory(t, s, owner, s.a, "Цемент", "")
	second := addCategory(t, s, owner, s.a, "Краски", "")
	foreign := addCategory(t, s, ownerB, s.b, "Обувь", "")
	one := addProduct(t, s, owner, s.a, first, nil)
	two := addProduct(t, s, owner, s.a, first, nil)
	shoes := addProduct(t, s, ownerB, s.b, foreign, nil)
	expectStatus(t, s.call(t, owner, "DELETE", productsPath(s.a)+"/"+two.ID, ""), 204)
	expectStatus(t, s.call(t, owner, "DELETE", categoriesPath(s.a)+"/"+second, ""), 204)
	third := addCategory(t, s, owner, s.a, "Плитка", "")
	three := addProduct(t, s, owner, s.a, third, nil)
	expectStatus(t, s.call(t, owner, "PUT", productsPath(s.a)+"/"+one.ID, strings.Replace(productBody(third, fields{"name_ru": "Новое"}), "{", `{"version":1,`, 1)), 200)
	expectStatus(t, s.call(t, owner, "PUT", categoriesPath(s.a)+"/"+first, categoryBody("Новое", "", third)), 200)

	for id, want := range map[string]int{first: 1, third: 3, foreign: 1, one.ID: 1, three.ID: 3, shoes.ID: 1} {
		var got int
		err := s.db.Owner.QueryRow(t.Context(), "SELECT number FROM (SELECT id, number FROM products UNION ALL SELECT id, number FROM categories) x WHERE id = $1", id).Scan(&got)
		if err != nil || got != want {
			t.Errorf("number = %d, want %d (%v)", got, want, err)
		}
	}
}

func TestPublicCategories(t *testing.T) {
	s, token, cement := openShop(t)
	mixes := addCategory(t, s, token, s.a, "Смеси", cement)
	addCategory(t, s, token, s.a, "Краски", "")
	addProduct(t, s, token, s.a, mixes, nil) // черновик
	list := func(has bool) string {
		return fmt.Sprintf(`{"categories":[{"number":3,"parent_number":null,"name_ru":"Краски","name_tg":"","has_products":false,"image":null},`+
			`{"number":2,"parent_number":1,"name_ru":"Смеси","name_tg":"","has_products":%[1]t,"image":null},`+
			`{"number":1,"parent_number":null,"name_ru":"Цемент","name_tg":"","has_products":%[1]t,"image":null}]}`, has)
	}
	expect(t, request(t, s.router, "GET", categoriesOfA), 200, list(false))
	addProduct(t, s, token, s.a, mixes, fields{"status": "active"})
	expect(t, request(t, s.router, "GET", categoriesOfA), 200, list(true))
	expect(t, request(t, s.router, "GET", "/public/stores/store-b/categories"), 200, `{"categories":[]}`)
	s.exec(t, "UPDATE stores SET published_at = NULL")
	expect(t, request(t, s.router, "GET", categoriesOfA), 404, notFound)
	expect(t, post(t, s.router, listingPath, listingBody(nil)), 404, notFound)
}

// В sitemap только товары в продаже своего магазина. Предпросмотр не действует.
func TestSitemap(t *testing.T) {
	s, token, category := openShop(t)
	const path = "/public/stores/store-a/sitemap"
	expect(t, request(t, s.router, "GET", path), 200, `{"products":[]}`)
	addProduct(t, s, token, s.a, category, nil) // черновик
	addProduct(t, s, token, s.a, category, fields{"status": "active", "name_ru": "Плитка", "name_tg": "Кошин"})
	const want = `{"products":[{"number":2,"name_ru":"Плитка","name_tg":"Кошин"}]}`
	expect(t, request(t, s.router, "GET", path), 200, want)
	expect(t, request(t, s.router, "GET", "/public/stores/store-b/sitemap"), 200, `{"products":[]}`)
	preview := openPreview(t, s, token, s.a)
	s.exec(t, "UPDATE stores SET published_at = NULL")
	expect(t, visit(t, s, "GET", path, "", preview), 404, notFound)
}

func TestListing(t *testing.T) {
	s, token, category := openShop(t)
	expect(t, post(t, s.router, listingPath, listingBody(fields{"category": 1})), 200, emptyCatalog)
	tile := sell(t, s, token, category, "10", fields{
		"name_ru": "Плитка", "name_tg": "Кошин", "unit": "m2", "min_quantity": "1.44", "quantity_step": "1.44",
		"variants": []fields{{"price": "33.33", "old_price": "40"}},
	})
	want := `{"products":[{"number":1,"name_ru":"Плитка","name_tg":"Кошин","unit":"m2","image":null,"price":"33.33","old_price":"40.00",` +
		`"several_prices":false,"currency":"TJS","in_stock":true,"variant_id":"` + tile.Variants[0].ID + `","min_quantity":"1.44"}],"total":1,"pages":1,"similar":false,"price":{"min":"33.33","max":"33.33"},"filters":[]}`
	expect(t, post(t, s.router, listingPath, listingBody(nil)), 200, want)
	expect(t, post(t, s.router, listingPath, listingBody(fields{"category": 1, "attributes": []fields{}})), 200, want)
}

// Покупатель видит только активные товары своего магазина, в категории - вместе
// с подкатегориями.
func TestListingScope(t *testing.T) {
	s, token, building := openShop(t)
	mixes := addCategory(t, s, token, s.a, "Смеси", building)
	paints := addCategory(t, s, token, s.a, "Краски", "")
	add := func(category, name, status, price string) {
		addProduct(t, s, token, s.a, category, fields{"name_ru": name, "status": status, "variants": []fields{{"price": price}}})
	}
	add(building, "Песок", "active", "30")
	add(mixes, "Клей", "active", "20")
	add(paints, "Эмаль", "active", "30")
	add(paints, "Черновик", "draft", "1")
	add(paints, "Архив", "archived", "99")
	ownerB := s.member(t, s.b, "owner")
	for range 4 {
		addCategory(t, s, ownerB, s.b, "Обувь "+strconv.Itoa(s.count(t, "categories")), "")
	}
	addProduct(t, s, ownerB, s.b, addCategory(t, s, ownerB, s.b, "Сапоги", ""), fields{"status": "active", "name_ru": "Чужой"})

	expectListing(t, s, nil, "Эмаль", "Клей", "Песок")
	expectListing(t, s, fields{"category": 1}, "Клей", "Песок")
	expectListing(t, s, fields{"category": 2}, "Клей")
	expectListing(t, s, fields{"sort": "price_asc"}, "Клей", "Эмаль", "Песок") // при равной цене сначала новый
	expectListing(t, s, fields{"sort": "price_desc"}, "Эмаль", "Песок", "Клей")
	expectListing(t, s, fields{"price_from": "20", "price_to": "29.99"}, "Клей")
	expectListing(t, s, fields{"price_from": "20.01"}, "Эмаль", "Песок")
	expectListing(t, s, fields{"price_to": "20.00"}, "Клей")
	expectListing(t, s, fields{"price_from": "30", "price_to": "20"})
	// Границы цены - по всей категории, без черновиков, архива и фильтров.
	if l := getListing(t, s, fields{"price_from": "25"}); l.Price.Min != "20.00" || l.Price.Max != "30.00" {
		t.Errorf("price = %+v", l.Price)
	}
	if l := getListing(t, s, fields{"category": 2}); l.Price.Max != "20.00" {
		t.Errorf("price = %+v", l.Price)
	}
	// Категории 4 и 5 есть только у магазина B.
	for _, number := range []int{0, -1, 4, 5, 1 << 40} {
		expect(t, post(t, s.router, listingPath, listingBody(fields{"category": number})), 404, notFound)
	}
}

// Критерий ADR-010: «размер M, белый, в наличии, до 100» должны совпасть у
// одного варианта, а цена и наличие считаются по подошедшим вариантам.
func TestListingMatchesOneVariant(t *testing.T) {
	s, token, clothes := openShop(t)
	size := addAttribute(t, s, token, s.a, clothes, strings.Replace(choiceBody("Размер", "S", "M", "L"), "{", `{"filterable":true,`, 1))
	color := addAttribute(t, s, token, s.a, clothes, strings.Replace(choiceBody("Цвет", "Белый", "Чёрный"), "{", `{"filterable":true,`, 1))
	S, M, L := size.Options[0].ID, size.Options[1].ID, size.Options[2].ID
	white, black := color.Options[0].ID, color.Options[1].ID
	v := func(price, size1, color1 string) fields {
		return fields{"price": price, "values": pick(size.ID, size1, color.ID, color1)}
	}
	shirt := sell(t, s, token, clothes, "5", fields{"name_ru": "Футболка", "variants": []fields{
		v("90", M, black), v("120", L, white), v("150", M, white),
	}})
	addProduct(t, s, token, s.a, clothes, fields{"name_ru": "Поло", "status": "active", "variants": []fields{v("80", L, white), v("70", S, black)}})
	m, w := optionFilter(size.ID, M), optionFilter(color.ID, white)

	expectListing(t, s, filters(m), "Футболка")
	expectListing(t, s, filters(w), "Поло", "Футболка")
	expectListing(t, s, filters(m, w), "Футболка")
	expectListing(t, s, filters(optionFilter(size.ID, S), w))                // у Поло S только чёрный
	expectListing(t, s, filters(optionFilter(size.ID, S, M), w), "Футболка") // значения одного атрибута - «или»
	with := func(f fields, name string, value any) fields { f[name] = value; return f }
	expectListing(t, s, with(filters(m, w), "price_to", "100")) // белый M стоит 150
	expectListing(t, s, with(filters(m, w), "in_stock", true))  // в наличии только чёрный M
	expectListing(t, s, with(filters(m), "in_stock", true), "Футболка")
	expectListing(t, s, fields{"in_stock": true}, "Футболка")

	for _, c := range []struct {
		query fields
		want  string // цена, несколько цен, в наличии
	}{
		{filters(m), "90.00 true true"}, {filters(m, w), "150.00 false false"},
		{filters(optionFilter(color.ID, black), m), "90.00 false true"}, {with(filters(m), "price_from", "100"), "150.00 false false"},
	} {
		p := getListing(t, s, c.query).Products[0]
		if got := fmt.Sprintf("%s %t %t", p.Price, p.SeveralPrices, p.InStock); got != c.want {
			t.Errorf("%s = %s, want %s", listingBody(c.query), got, c.want)
		}
		// Под фильтр подошёл один вариант, но выбрать всё равно должен покупатель.
		if p.VariantID != "" {
			t.Errorf("%s: variant %s chosen for the customer", listingBody(c.query), p.VariantID)
		}
	}

	// Резерв уменьшает доступное, а просроченный уже нет.
	id := shirt.Variants[0].ID
	s.exec(t, "UPDATE stock SET reserved = 5 WHERE variant_id = $1", id)
	s.exec(t, `INSERT INTO stock_reservations (tenant_id, product_id, variant_id, request_key, quantity, expires_at)
		VALUES ($1, $2, $3, 'x', 5, now() + interval '1 hour')`, s.a, shirt.ID, id)
	expectListing(t, s, fields{"in_stock": true})
	s.exec(t, "UPDATE stock_reservations SET expires_at = now() - interval '1 second'")
	expectListing(t, s, fields{"in_stock": true}, "Футболка")
	// Остатка меньше минимального заказа не хватает.
	s.exec(t, "UPDATE products SET min_quantity = 6 WHERE id = $1", shirt.ID)
	expectListing(t, s, fields{"in_stock": true})
	s.exec(t, "UPDATE stock SET reserved = 0 WHERE variant_id = $1", id)
	expectListing(t, s, fields{"in_stock": true})
}

// Старая цена относится к тому варианту, чья цена показана.
func TestListingOldPrice(t *testing.T) {
	s, token, clothes := openShop(t)
	size := addAttribute(t, s, token, s.a, clothes, choiceBody("Размер", "S", "M"))
	addProduct(t, s, token, s.a, clothes, fields{"status": "active", "variants": []fields{
		{"price": "20", "old_price": "25", "values": pick(size.ID, size.Options[0].ID)},
		{"price": "10", "values": pick(size.ID, size.Options[1].ID)},
	}})
	if p := getListing(t, s, nil).Products[0]; p.Price != "10.00" || p.OldPrice != "" {
		t.Errorf("price = %s, old = %q", p.Price, p.OldPrice)
	}
	if p := getListing(t, s, fields{"price_from": "15"}).Products[0]; p.Price != "20.00" || p.OldPrice != "25.00" {
		t.Errorf("price = %s, old = %q", p.Price, p.OldPrice)
	}
}

func TestListingAttributes(t *testing.T) {
	s, token, category := openShop(t)
	sub := addCategory(t, s, token, s.a, "Сухие смеси", category)
	attr := func(categoryID, body string) attribute { return addAttribute(t, s, token, s.a, categoryID, body) }
	brand := attr(category, `{"type":"select","name_ru":"Марка","filterable":true,"options":[{"name_ru":"М400"},{"name_ru":"М500"},{"name_ru":"М600"}]}`)
	use := attr(category, `{"type":"multiselect","name_ru":"Применение","filterable":true,"options":[{"name_ru":"Стяжка"},{"name_ru":"Кладка"}]}`)
	weight := attr(category, `{"type":"number","name_ru":"Вес","filterable":true,"unit_ru":"кг","decimals":1}`)
	frost := attr(category, `{"type":"boolean","name_ru":"Морозостойкий","filterable":true}`)
	hidden := attr(category, `{"type":"select","name_ru":"Склад","options":[{"name_ru":"А"}]}`)
	inner := attr(sub, `{"type":"boolean","name_ru":"Только смеси","filterable":true}`)
	attr(category, `{"type":"boolean","name_ru":"Не заполнен","filterable":true}`)
	add := func(categoryID, name, status string, values ...fields) {
		addProduct(t, s, token, s.a, categoryID, fields{"name_ru": name, "status": status, "values": values})
	}
	num := func(n string) fields { return fields{"attribute_id": weight.ID, "number": n} }
	flag := func(id string, value bool) fields { return fields{"attribute_id": id, "flag": value} }
	opt := optionFilter
	add(category, "А", "active", opt(brand.ID, brand.Options[0].ID), opt(use.ID, use.Options[0].ID, use.Options[1].ID), num("25"), flag(frost.ID, true), opt(hidden.ID, hidden.Options[0].ID))
	add(sub, "Б", "active", opt(brand.ID, brand.Options[1].ID), opt(use.ID, use.Options[1].ID), num("50.5"), flag(frost.ID, false), flag(inner.ID, true))
	add(category, "В", "draft", opt(brand.ID, brand.Options[2].ID), num("99"))

	for _, c := range []struct {
		filters []fields
		want    string
	}{
		{[]fields{opt(brand.ID, brand.Options[0].ID)}, "А"},
		{[]fields{opt(brand.ID, brand.Options[0].ID, brand.Options[1].ID)}, "Б,А"},
		{[]fields{opt(brand.ID, brand.Options[2].ID)}, ""},
		{[]fields{opt(use.ID, use.Options[1].ID)}, "Б,А"},
		{[]fields{opt(use.ID, use.Options[0].ID), opt(brand.ID, brand.Options[1].ID)}, ""}, // атрибуты - «и»
		{[]fields{flag(frost.ID, true)}, "А"},
		{[]fields{flag(frost.ID, false)}, "Б"},
		{[]fields{{"attribute_id": weight.ID, "from": "25"}}, "Б,А"},
		{[]fields{{"attribute_id": weight.ID, "from": "25.1"}}, "Б"},
		{[]fields{{"attribute_id": weight.ID, "to": "50.5"}}, "Б,А"},
		{[]fields{{"attribute_id": weight.ID, "from": "-1", "to": "50"}, flag(frost.ID, true)}, "А"},
	} {
		want := []string{}
		if c.want != "" {
			want = strings.Split(c.want, ",")
		}
		expectListing(t, s, filters(c.filters...), want...)
	}

	// В фильтре только то, что есть у товаров в продаже, в порядке владельца.
	values := func(changes fields) string {
		var parts []string
		for _, f := range getListing(t, s, changes).Filters {
			part := f.NameRU + ":"
			for _, o := range f.Options {
				part += " " + o.NameRU
			}
			for _, flag := range f.Flags {
				part += " " + strconv.FormatBool(flag)
			}
			parts = append(parts, part+" "+f.Min+"-"+f.Max)
		}
		return strings.Join(parts, "; ")
	}
	all := "Марка: М400 М500 -; Применение: Стяжка Кладка -; Вес: 25-50.5; Морозостойкий: true false -"
	if got := values(filters(flag(frost.ID, true))); got != all { // выбор на список не влияет
		t.Errorf("filters = %s, want %s", got, all)
	}
	if got, want := values(fields{"category": 2}), "Марка: М500 -; Применение: Кладка -; Вес: 50.5-50.5; Морозостойкий: false -; Только смеси: true -"; got != want {
		t.Errorf("filters = %s, want %s", got, want)
	}
	if got := values(nil); got != "" {
		t.Errorf("whole catalog has filters: %s", got)
	}

	ownerB := s.member(t, s.b, "owner")
	foreign := addAttribute(t, s, ownerB, s.b, addCategory(t, s, ownerB, s.b, "x", ""), `{"type":"boolean","name_ru":"x","filterable":true}`)
	tooMany := make([]string, 51)
	for i := range tooMany {
		tooMany[i] = brand.Options[0].ID
	}
	for name, list := range map[string][]fields{
		"чужой":     {flag(foreign.ID, true)},
		"не фильтр": {opt(hidden.ID, hidden.Options[0].ID)},
		"атрибут подкатегории":      {flag(inner.ID, true)},
		"неверный ID":               {flag("x", true)},
		"неизвестное значение":      {opt(brand.ID, unknownOption)},
		"значение другого":          {opt(brand.ID, brand.Options[0].ID, use.Options[0].ID)},
		"неверный ID значения":      {opt(brand.ID, "'; DROP TABLE products")},
		"пустой список":             {opt(brand.ID)},
		"нет условия":               {{"attribute_id": weight.ID}},
		"не число":                  {{"attribute_id": weight.ID, "from": "1 OR 1=1"}},
		"не тот тип: число":         {flag(weight.ID, true)},
		"не тот тип: да/нет":        {{"attribute_id": frost.ID, "from": "1"}},
		"не тот тип: выбор":         {flag(brand.ID, true)},
		"лишнее условие у выбора":   {{"attribute_id": brand.ID, "option_ids": []string{brand.Options[0].ID}, "flag": true}},
		"лишнее условие у да/нет":   {{"attribute_id": frost.ID, "option_ids": []string{brand.Options[0].ID}, "flag": true}},
		"лишнее условие у числа":    {{"attribute_id": weight.ID, "from": "1", "flag": true}},
		"повтор":                    {flag(frost.ID, true), flag(frost.ID, false)},
		"больше 50 значений":        {opt(brand.ID, tooMany...)},
		"больше 50 вместе с числом": {opt(brand.ID, tooMany[:50]...), {"attribute_id": weight.ID, "from": "1"}},
	} {
		if rec := post(t, s.router, listingPath, listingBody(filters(list...))); rec.Code != 400 || strings.TrimSpace(rec.Body.String()) != invalidFilter {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	expectListing(t, s, filters(opt(brand.ID, tooMany[:50]...)), "А")
	// Без категории фильтров по атрибутам нет.
	expect(t, post(t, s.router, listingPath, listingBody(fields{"attributes": []fields{flag(frost.ID, true)}})), 400, invalidFilter)
}

func TestListingFilterLimit(t *testing.T) {
	s, token, category := openShop(t)
	list := []fields{}
	for i := range 11 {
		a := addAttribute(t, s, token, s.a, category, fmt.Sprintf(`{"type":"boolean","name_ru":"f%d","filterable":true}`, i))
		list = append(list, fields{"attribute_id": a.ID, "flag": true})
	}
	expectListing(t, s, filters(list[:10]...))
	expect(t, post(t, s.router, listingPath, listingBody(filters(list...))), 400, invalidFilter)
}

func TestListingPages(t *testing.T) {
	s, token, category := openShop(t)
	// Цены одинаковы: порядок на страницах не должен зависеть от случая.
	for i := range 2*catalog.ListingPage + 1 {
		addProduct(t, s, token, s.a, category, fields{"name_ru": "n" + strconv.Itoa(i), "status": "active"})
	}
	for _, sort := range []string{"new", "price_asc", "price_desc"} {
		next := 2*catalog.ListingPage + 1
		for page, want := range map[int]int{1: 24, 2: 24, 3: 1, 4: 0, 100: 0} {
			l := getListing(t, s, fields{"sort": sort, "page": page})
			if len(l.Products) != want || l.Total != next || l.Pages != 3 {
				t.Errorf("%s page %d: %d products, total %d, pages %d", sort, page, len(l.Products), l.Total, l.Pages)
			}
			for i, p := range l.Products {
				if number := next - (page-1)*catalog.ListingPage - i; p.Number != number {
					t.Errorf("%s page %d: product %d at %d, want %d", sort, page, p.Number, i, number)
				}
			}
		}
	}
	for _, changes := range []fields{
		{"page": 0}, {"page": -1}, {"page": 101}, {"sort": ""}, {"sort": "id; DROP TABLE products"},
		{"price_from": "x"}, {"price_to": "-1"}, {"price_to": "1.001"}, {"price_from": ""},
	} {
		expect(t, post(t, s.router, listingPath, listingBody(changes)), 400, invalidFilter)
	}
	for _, changes := range []fields{{"page": "1"}, {"unknown": 1}, {"category": 1.5}, {"price_from": strings.Repeat("1", 9000)}} {
		expect(t, post(t, s.router, listingPath, listingBody(changes)), 400, `{"code":"invalid_request"}`)
	}
}

func TestListingDatabaseError(t *testing.T) {
	router := NewRouter(Deps{Stores: foundStore{}, Catalog: brokenCatalog{}, InternalKey: testInternalKey})
	expect(t, post(t, router, listingPath, listingBody(nil)), 500, internalFailed)
	expect(t, request(t, router, "GET", categoriesOfA), 500, internalFailed)
	expect(t, request(t, router, "GET", publicProducts+"1"), 500, internalFailed)
}
