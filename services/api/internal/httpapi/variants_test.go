package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func expectStatus(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Errorf("response = %d %s, want %d", rec.Code, rec.Body, status)
	}
}

// choiceBody - атрибут select, который различает варианты.
func choiceBody(name string, options ...string) string {
	body := map[string]any{"type": "select", "name_ru": name, "distinguishes_variants": true}
	var list []map[string]any
	for _, o := range options {
		list = append(list, map[string]any{"name_ru": o})
	}
	body["options"] = list
	encoded, _ := json.Marshal(body)
	return string(encoded)
}

// settingsBody - настройки атрибута для PUT: те же варианты выбора с их ID.
func settingsBody(a attribute, changes fields) string {
	options := []fields{}
	for _, o := range a.Options {
		options = append(options, fields{"id": o.ID, "name_ru": o.NameRU})
	}
	body := fields{"name_ru": a.NameRU, "options": options, "distinguishes_variants": true}
	for name, value := range changes {
		body[name] = value
	}
	encoded, _ := json.Marshal(body)
	return string(encoded)
}

// pick - значения отличий варианта: пары ID атрибута и ID варианта выбора.
func pick(pairs ...string) []fields {
	values := []fields{}
	for i := 0; i < len(pairs); i += 2 {
		values = append(values, fields{"attribute_id": pairs[i], "option_id": pairs[i+1]})
	}
	return values
}

func TestVariantAttributes(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	clothes := addCategory(t, s, token, s.a, "Одежда", "")
	shirts := addCategory(t, s, token, s.a, "Футболки", clothes)
	other := addCategory(t, s, token, s.a, "Сумки", "")

	for _, body := range []string{
		`{"type":"text","name_ru":"Надпись","distinguishes_variants":true}`,
		`{"type":"multiselect","name_ru":"Ткань","distinguishes_variants":true,"options":[{"name_ru":"Хлопок"}]}`,
		`{"type":"number","name_ru":"Длина","distinguishes_variants":true}`,
	} {
		expect(t, s.call(t, token, "POST", attributesPath(s.a, clothes), body), 400, `{"code":"invalid_variant_attribute"}`)
	}
	addAttribute(t, s, token, s.a, clothes, choiceBody("Размер", "S", "M"))
	addAttribute(t, s, token, s.a, shirts, choiceBody("Цвет", "Белый"))
	// Третье отличие на одном пути от корня - ни выше, ни ниже.
	limit := `{"code":"variant_attribute_limit_reached"}`
	expect(t, s.call(t, token, "POST", attributesPath(s.a, clothes), choiceBody("Рост", "170")), 409, limit)
	expect(t, s.call(t, token, "POST", attributesPath(s.a, shirts), choiceBody("Рост", "170")), 409, limit)
	sleeve := addAttribute(t, s, token, s.a, shirts, `{"type":"select","name_ru":"Рукав","options":[{"name_ru":"Короткий"}]}`)
	expect(t, s.call(t, token, "PUT", attributePath(s.a, sleeve.ID), settingsBody(sleeve, nil)), 409, limit)
	expectStatus(t, s.call(t, token, "POST", attributesPath(s.a, other), choiceBody("Рост", "170")), 201)

	// Категория с двумя отличиями не попадает туда, где отличие уже есть.
	addAttribute(t, s, token, s.a, other, choiceBody("Цвет ремня", "Чёрный"))
	expect(t, s.call(t, token, "PUT", categoriesPath(s.a)+"/"+shirts, categoryBody("Футболки", "", other)), 409, limit)
	// Пока атрибут не заполнен у товаров, признак можно включить.
	hats := addCategory(t, s, token, s.a, "Шапки", "")
	hat := addAttribute(t, s, token, s.a, hats, `{"type":"select","name_ru":"Размер","options":[{"name_ru":"56"}]}`)
	expectStatus(t, s.call(t, token, "PUT", attributePath(s.a, hat.ID), settingsBody(hat, nil)), 200)
	if got := s.call(t, token, "GET", attributesPath(s.a, hats), "").Body.String(); !strings.Contains(got, `"distinguishes_variants":true`) {
		t.Errorf("flag not saved: %s", got)
	}
	if n := s.count(t, "attributes WHERE distinguishes_variants"); n != 5 {
		t.Errorf("%d variant attributes, want 5", n)
	}
}

// Критерий этапа 5.4: размер и цвет задаются у каждого варианта, а сочетания у
// вариантов одного товара не повторяются.
func TestProductVariants(t *testing.T) {
	s := newShop(t)
	token, path := s.member(t, s.a, "owner"), productsPath(s.a)
	clothes := addCategory(t, s, token, s.a, "Одежда", "")
	shirts := addCategory(t, s, token, s.a, "Футболки", clothes)
	plain := addCategory(t, s, token, s.a, "Разное", "")
	size := addAttribute(t, s, token, s.a, clothes, choiceBody("Размер", "S", "M", "L"))
	color := addAttribute(t, s, token, s.a, shirts, choiceBody("Цвет", "Белый", "Чёрный"))
	fabric := addAttribute(t, s, token, s.a, shirts, `{"type":"select","name_ru":"Ткань","options":[{"name_ru":"Хлопок"}]}`)
	S, M, L := size.Options[0].ID, size.Options[1].ID, size.Options[2].ID
	white, black := color.Options[0].ID, color.Options[1].ID

	v := func(sku string, values ...string) fields {
		return fields{"sku": sku, "price": "100", "values": pick(values...)}
	}
	post := func(changes fields) string {
		return strings.TrimSpace(s.call(t, token, "POST", path, productBody(shirts, changes)).Body.String())
	}
	for _, tc := range []struct {
		changes fields
		want    string
	}{
		{fields{"variants": []fields{v("A", size.ID, S, color.ID, white), v("B", color.ID, white, size.ID, S)}}, `{"code":"variants_not_distinct"}`},
		{fields{"variants": []fields{v("A", size.ID, M), v("B", size.ID, M)}}, `{"code":"variants_not_distinct"}`},
		{fields{"variants": []fields{v("A"), v("B")}}, `{"code":"variants_not_distinct"}`},
		{fields{"variants": []fields{v("A", size.ID, S, size.ID, M)}}, `{"code":"invalid_value","attribute_id":"` + size.ID + `"}`},
		{fields{"variants": []fields{v("A", size.ID, white)}}, `{"code":"invalid_value","attribute_id":"` + size.ID + `"}`},
		{fields{"variants": []fields{v("A", size.ID, "x")}}, `{"code":"invalid_value","attribute_id":"` + size.ID + `"}`},
		{fields{"variants": []fields{v("A", fabric.ID, fabric.Options[0].ID)}}, `{"code":"invalid_value","attribute_id":"` + fabric.ID + `"}`},
		// Отличие задаётся у варианта, а не у товара.
		{fields{"values": []fields{{"attribute_id": size.ID, "option_ids": []string{S}}}}, `{"code":"invalid_value","attribute_id":"` + size.ID + `"}`},
		{fields{"variants": []fields{v("A", "x", S)}}, `{"code":"schema_changed"}`},
		{fields{"variants": []fields{v("A"), v("a", size.ID, S)}}, `{"code":"sku_taken"}`},
	} {
		if got := post(tc.changes); got != tc.want {
			t.Errorf("%v: %s, want %s", tc.changes, got, tc.want)
		}
	}
	if n := s.count(t, "products"); n != 0 {
		t.Fatalf("%d products saved", n)
	}

	// Пустое значение тоже отличает вариант.
	created := addProduct(t, s, token, s.a, shirts, fields{"variants": []fields{
		v("TS-S-W", color.ID, white, size.ID, S), v("TS-M-W", size.ID, M, color.ID, white), v("TS-M", size.ID, M), v(""),
	}})
	saved := s.call(t, token, "GET", path+"/"+created.ID, "").Body.String()
	for _, part := range []string{
		`"sku":"TS-M-W","price":"100.00","old_price":null,"currency":"TJS","values":[`,
		`"sku":"TS-M","price":"100.00","old_price":null,"currency":"TJS","values":[{"attribute_id":"` + size.ID + `","option_id":"` + M + `"}],"on_hand":"0"`,
		`"sku":"1001","price":"100.00","old_price":null,"currency":"TJS","values":[],"on_hand":"0"`,
	} {
		if !strings.Contains(saved, part) {
			t.Errorf("no %s in %s", part, saved)
		}
	}
	if list, _ := listNames(t, s, token, s.a, ""); list != "Цемент М400" {
		t.Errorf("list = %s", list)
	}
	if n := s.count(t, "product_attribute_values WHERE variant_id IS NOT NULL"); n != 5 {
		t.Errorf("%d variant values, want 5", n)
	}

	// SKU можно поменять местами, вариант - удалить и добавить.
	ids := []string{created.Variants[0].ID, created.Variants[1].ID}
	put := func(version int, category string, variants ...fields) string {
		rec := s.call(t, token, "PUT", path+"/"+created.ID, productBody(category, fields{"version": version, "variants": variants}))
		return strings.TrimSpace(rec.Body.String())
	}
	first := v("TS-M-W", size.ID, S, color.ID, white)
	first["id"] = ids[0]
	second := v("TS-S-W", size.ID, M, color.ID, white)
	second["id"] = ids[1]
	if got := put(1, shirts, first, second, v("TS-L-B", size.ID, L, color.ID, black)); !strings.Contains(got, `"version":2`) {
		t.Fatalf("swap: %s", got)
	}
	got := getProduct(t, s, token, s.a, created.ID)
	if len(got.Variants) != 3 || got.Variants[0].SKU != "TS-M-W" || got.Variants[1].SKU != "TS-S-W" || got.Variants[2].SKU != "TS-L-B" {
		t.Errorf("variants = %+v", got.Variants)
	}
	if n := s.count(t, "product_attribute_values WHERE variant_id IS NOT NULL"); n != 6 {
		t.Errorf("%d variant values, want 6", n)
	}
	// В категории без отличий два варианта стали бы одинаковыми.
	if got := put(2, plain, v("X1"), v("X2")); got != `{"code":"variants_not_distinct"}` {
		t.Errorf("move: %s", got)
	}
	if got := put(2, plain, first, second); got != `{"code":"schema_changed"}` {
		t.Errorf("move with values: %s", got)
	}

	// Признак нельзя снять, пока атрибут заполнен у товаров.
	expect(t, s.call(t, token, "PUT", attributePath(s.a, color.ID), settingsBody(color, fields{"distinguishes_variants": false})), 409, `{"code":"attribute_in_use"}`)
	expectStatus(t, s.call(t, token, "PUT", attributePath(s.a, fabric.ID), settingsBody(fabric, fields{"distinguishes_variants": false})), 200)

	// Без цвета варианты остались бы разными: S, M и L.
	expect(t, s.call(t, token, "DELETE", attributePath(s.a, color.ID), ""), 204, "")
	if n := s.count(t, "product_attribute_values WHERE variant_id IS NOT NULL"); n != 3 {
		t.Errorf("%d variant values, want 3", n)
	}
	// Без размера - нет. Перенос в категорию без размера - тоже.
	merge := `{"code":"variants_would_merge"}`
	expect(t, s.call(t, token, "DELETE", attributePath(s.a, size.ID), ""), 409, merge)
	expect(t, s.call(t, token, "PUT", categoriesPath(s.a)+"/"+shirts, categoryBody("Футболки", "", plain)), 409, merge)

	// Товару с одним вариантом отличия не нужны.
	one := getProduct(t, s, token, s.a, created.ID).Variants[0]
	only := v(one.SKU, size.ID, S)
	only["id"] = one.ID
	if got := put(2, shirts, only); !strings.Contains(got, `"version":3`) {
		t.Fatalf("one variant: %s", got)
	}
	expectStatus(t, s.call(t, token, "PUT", categoriesPath(s.a)+"/"+shirts, categoryBody("Футболки", "", plain)), 200)
	// Размера в новой схеме нет: значение хранится, но не показывается.
	if got := getProduct(t, s, token, s.a, created.ID); !strings.Contains(s.call(t, token, "GET", path+"/"+created.ID, "").Body.String(), `"values":[],"on_hand":"0","reserved":"0"}],`) {
		t.Errorf("variant values after move: %+v", got.Variants)
	}
	expect(t, s.call(t, token, "DELETE", attributePath(s.a, size.ID), ""), 204, "")
	if n := s.count(t, "product_attribute_values"); n != 0 {
		t.Errorf("%d values left", n)
	}
}

func TestVariantRequired(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	shoes := addCategory(t, s, token, s.a, "Обувь", "")
	size := addAttribute(t, s, token, s.a, shoes, choiceBody("Размер", "40", "41"))
	expectStatus(t, s.call(t, token, "PUT", attributePath(s.a, size.ID), settingsBody(size, fields{"required": true})), 200)
	body := productBody(shoes, fields{"variants": []fields{
		{"price": "1", "values": pick(size.ID, size.Options[0].ID)}, {"price": "1"},
	}})
	expect(t, s.call(t, token, "POST", productsPath(s.a), body), 400, `{"code":"value_required","attribute_id":"`+size.ID+`"}`)
	// 100 вариантов - предел, но различать их нечем: проверка количества раньше.
	many := make([]fields, 101)
	for i := range many {
		many[i] = fields{"price": "1", "values": pick(size.ID, size.Options[0].ID)}
	}
	expect(t, s.call(t, token, "POST", productsPath(s.a), productBody(shoes, fields{"variants": many})), 400, `{"code":"invalid_variants"}`)
}
