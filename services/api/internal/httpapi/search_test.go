package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
)

// found возвращает найденное через запятую, "~" впереди - это похожие товары.
func found(t *testing.T, s *shop, query string, changes fields) string {
	t.Helper()
	body := fields{"search": query, "sort": "relevance"}
	for name, value := range changes {
		body[name] = value
	}
	rec := post(t, s.router, listingPath, listingBody(body))
	var l struct {
		listing
		Similar bool
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &l); err != nil || rec.Code != 200 {
		t.Fatalf("search %q = %d %s", query, rec.Code, rec.Body)
	}
	var names []string
	for _, p := range l.Products {
		names = append(names, p.NameRU)
	}
	if l.Total != len(names) {
		t.Errorf("search %q: total %d, products %d", query, l.Total, len(names))
	}
	if l.Similar {
		return "~" + strings.Join(names, ",")
	}
	return strings.Join(names, ",")
}

func searchShop(t *testing.T) (s *shop, token, category string) {
	t.Helper()
	s, token, category = openShop(t)
	for _, p := range []struct{ ru, tg, sku string }{
		{"Цемент М-500, 50 кг", "Семент М-500", "CEM-500/50"},
		{"Клей для плитки на основе цемента", "", "GLUE-1"},
		{"Краска фасадная белая", "Ранги сафед", ""},
		{"Кирпич с отверстиями", "", ""},
		{"Гвозди 100 мм", "", ""},
		{"Плитка 60x60 серая", "Кошини хокистарӣ", "ТЛ-60"},
		{"Кольцо уплотнительное", "Ҳалқаи зичкунанда", ""},
		{"Шпатлёвка Knauf", "", ""},
		{"Бот резиновый", "", ""},
	} {
		addProduct(t, s, token, s.a, category, fields{
			"name_ru": p.ru, "name_tg": p.tg, "status": "active", "variants": []fields{{"price": "10", "sku": p.sku}},
		})
	}
	return s, token, category
}

func TestSearchExact(t *testing.T) {
	s, _, _ := searchShop(t)
	const cement, glue, paint = "Цемент М-500, 50 кг", "Клей для плитки на основе цемента", "Краска фасадная белая"
	const tile, ring, putty = "Плитка 60x60 серая", "Кольцо уплотнительное", "Шпатлёвка Knauf"
	for query, want := range map[string]string{
		// Приёмка этапа 7. Короткое название с этим словом - выше.
		"цемент": cement + "," + glue, "sement": cement + "," + glue, "семент": cement + "," + glue,
		"ҳалқа": ring, "халка": ring, "halqa": ring, "ХАЛКА": ring,

		"краски": paint, "белые краски": paint, "kraska": paint, "ранг": paint, "краски сафед": paint,
		"м500": cement, "M500": cement, "М 500": cement, "цемент 50кг": cement, "цемент м400": "~" + cement,
		"60х60": tile, "60*60": tile, "кошин": tile + "," + glue, "плитка": tile + "," + glue, "хокистари": tile,
		"шпатлевка": putty, "шпаклёвка кнауф": putty, "shpatlevka": putty,
		"кирпич без отверстий": "Кирпич с отверстиями", "краска в фасадная": paint, // предлоги не учитываются
		"цеме": cement + "," + glue, "фасадная краск": paint, "gvozd": "Гвозди 100 мм",
		"cem-500": cement, "CEM-500/50": cement, "тл-60": tile, "glue-1": glue,

		"цемент краска": "", "це": "", "500 мм": "", "": "", " ' | :* & ! ": "", "с": "",
	} {
		if got := found(t, s, query, nil); got != want {
			t.Errorf("search %q = %q, want %q", query, got, want)
		}
	}
}

func TestSearchSimilar(t *testing.T) {
	s, _, _ := searchShop(t)
	const cement, glue = "Цемент М-500, 50 кг", "Клей для плитки на основе цемента"
	for query, want := range map[string]string{
		"цемнт": "~" + cement, "цимент": "~" + cement, "цимент м500": "~" + cement, "шпотлевка": "~Шпатлёвка Knauf",
		"керпич": "~Кирпич с отверстиями", "кразка": "~Краска фасадная белая", "kerpich": "~Кирпич с отверстиями",
		// Другие слова. «каска» и «цемнт» одинаково далеки от ближайшего товара,
		// поэтому такие результаты всегда подписаны как похожие.
		"каска": "~Краска фасадная белая",
		"болт":  "", "кран": "", "телефон": "", "рубашка": "", "дверь": "", "молоток": "", "цимент рубашка": "",
	} {
		if got := found(t, s, query, nil); !strings.HasPrefix(got, want) || (want == "" && got != "") {
			t.Errorf("search %q = %q, want %q", query, got, want)
		}
	}
}

func TestSearchScope(t *testing.T) {
	s, token, category := openShop(t)
	add := func(name, status, price string) product {
		return addProduct(t, s, token, s.a, category, fields{"name_ru": name, "status": status, "variants": []fields{{"price": price}}})
	}
	add("Цемент белый", "active", "30")
	paint := add("Краска", "active", "20")
	add("Цемент", "draft", "1")
	add("Цемент старый", "archived", "99")
	ownerB := s.member(t, s.b, "owner")
	addProduct(t, s, ownerB, s.b, addCategory(t, s, ownerB, s.b, "Цемент", ""), fields{"status": "active", "name_ru": "Цемент чужой", "variants": []fields{{"price": "5", "sku": "B-777"}}})

	for _, c := range []struct {
		query   string
		changes fields
		want    string
	}{
		{"цемент", nil, "Цемент белый"},
		{"цемнт", nil, "~Цемент белый"},
		{"b-777", nil, ""},
		{"цемент", fields{"price_from": "20", "price_to": "30"}, "Цемент белый"},
		// Точные совпадения есть, но не подходят под фильтр: похожее не предлагается.
		{"цемент", fields{"price_to": "25"}, ""},
		{"цемент", fields{"in_stock": true}, ""},
		{"цемент", fields{"category": 1, "sort": "price_asc"}, "Цемент белый"},
	} {
		if got := found(t, s, c.query, c.changes); got != c.want {
			t.Errorf("search %q %v = %q, want %q", c.query, c.changes, got, c.want)
		}
	}
	// Границы цены - по найденному, а не по всему каталогу.
	if l := getListing(t, s, fields{"search": "цемент"}); l.Price.Min != "30.00" || l.Price.Max != "30.00" {
		t.Errorf("price = %+v", l.Price)
	}
	expect(t, post(t, s.router, listingPath, listingBody(fields{"search": "нет такого"})), 200, emptyCatalog)

	// Переименованный товар сразу ищется по-новому.
	rename := strings.Replace(productBody(category, fields{"name_ru": "Эмаль", "status": "active"}), "{", `{"version":1,`, 1)
	expectStatus(t, s.call(t, token, "PUT", productsPath(s.a)+"/"+paint.ID, rename), 200)
	if old, renamed := found(t, s, "краска", nil), found(t, s, "емаль", nil); old != "" || renamed != "Эмаль" {
		t.Errorf("after rename: %q, %q", old, renamed)
	}

	expectListing(t, s, fields{"search": strings.Repeat("я", 100)})
	for _, changes := range []fields{{"sort": "relevance"}, {"search": strings.Repeat("я", 101)}} {
		expect(t, post(t, s.router, listingPath, listingBody(changes)), 400, invalidFilter)
	}
}
