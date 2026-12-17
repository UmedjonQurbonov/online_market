package httpapi

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/catalog"
)

func productsPath(storeID string) string { return "/admin/stores/" + storeID + "/products" }

// fields - поля запроса, которыми тест заменяет обычные. nil удаляет поле.
type fields map[string]any

func productBody(categoryID string, changes fields) string {
	body := fields{
		"category_id": categoryID, "status": "draft", "name_ru": "Цемент М400", "unit": "piece", "min_quantity": "1", "quantity_step": "1",
		"variants": []fields{{"price": "75.00"}},
	}
	maps.Copy(body, changes)
	maps.DeleteFunc(body, func(_ string, v any) bool { return v == nil })
	encoded, _ := json.Marshal(body)
	return string(encoded)
}

type product struct {
	ID       string
	Version  int
	NameRU   string `json:"name_ru"`
	Variants []struct{ ID, SKU, Price string }
	Values   []struct {
		AttributeID string `json:"attribute_id"`
	}
}

func decodeProduct(t *testing.T, rec *httptest.ResponseRecorder, status int) product {
	t.Helper()
	var p product
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || rec.Code != status {
		t.Fatalf("status = %d, want %d: %s", rec.Code, status, rec.Body)
	}
	return p
}

func addProduct(t *testing.T, s *shop, token, storeID, categoryID string, changes fields) product {
	t.Helper()
	return decodeProduct(t, s.call(t, token, "POST", productsPath(storeID), productBody(categoryID, changes)), 201)
}

func getProduct(t *testing.T, s *shop, token, storeID, id string) product {
	t.Helper()
	return decodeProduct(t, s.call(t, token, "GET", productsPath(storeID)+"/"+id, ""), 200)
}

// listNames возвращает названия товаров и курсор следующей страницы.
func listNames(t *testing.T, s *shop, token, storeID, query string) (string, string) {
	t.Helper()
	rec := s.call(t, token, "GET", productsPath(storeID)+query, "")
	var list struct {
		Products   []product
		NextCursor string `json:"next_cursor"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != 200 {
		t.Fatalf("list = %d %s", rec.Code, rec.Body)
	}
	names := []string{}
	for _, p := range list.Products {
		names = append(names, p.NameRU)
	}
	return strings.Join(names, ","), list.NextCursor
}

func (s *shop) count(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := s.db.Owner.QueryRow(t.Context(), "SELECT count(*) FROM "+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestProductFlow(t *testing.T) {
	s := newShop(t)
	token, path := s.member(t, s.a, "owner"), productsPath(s.a)
	category := addCategory(t, s, token, s.a, "Плитка", "")
	expect(t, s.call(t, token, "GET", path, ""), 200, `{"products":[],"next_cursor":null}`)

	rec := s.call(t, token, "POST", path, productBody(category, fields{
		"name_ru": " Плитка ", "name_tg": " Кошин ", "description_ru": " Первая\r\nвторая\t ", "unit": "m2", "min_quantity": "1.440", "quantity_step": "1.44",
		"variants": []fields{{"sku": " PL-1 ", "price": "89.9", "old_price": "100"}},
	}))
	created := decodeProduct(t, rec, 201)
	want := `{"id":"` + created.ID + `","category_id":"` + category + `","status":"draft","name_ru":"Плитка","name_tg":"Кошин","unit":"m2",` +
		`"variants":[{"id":"` + created.Variants[0].ID + `","sku":"PL-1","price":"89.90","old_price":"100.00","currency":"TJS","values":[],"on_hand":"0","reserved":"0"}],"translated":false,"main_image":null`
	full := want + `,"version":1,"number":1,"description_ru":"Первая\nвторая","description_tg":"","min_quantity":"1.44","quantity_step":"1.44","values":[],"images":[]}`
	expect(t, rec, 201, full)
	expect(t, s.call(t, token, "GET", path+"/"+created.ID, ""), 200, full)
	expect(t, s.call(t, token, "GET", path, ""), 200, `{"products":[`+want+`}],"next_cursor":null}`)

	// Пустой SKU существующего варианта не меняет его, скидка снимается.
	update := productBody(category, fields{
		"version": 1, "name_ru": "Плитка", "name_tg": "Кошин", "description_ru": "Первая\nвторая", "unit": "m2", "min_quantity": "1.44", "quantity_step": "1.44",
		"status": "active", "variants": []fields{{"id": created.Variants[0].ID, "price": "95"}},
	})
	changed := strings.NewReplacer(`"draft"`, `"active"`, `"89.90","old_price":"100.00"`, `"95.00","old_price":null`, `"version":1`, `"version":2`).Replace(full)
	expect(t, s.call(t, token, "PUT", path+"/"+created.ID, update), 200, changed)
	expect(t, s.call(t, token, "PUT", path+"/"+created.ID, update), 409, `{"code":"product_changed"}`)
	// Сохранение без изменений не увеличивает версию и не попадает в лог.
	expect(t, s.call(t, token, "PUT", path+"/"+created.ID, strings.Replace(update, `"version":1`, `"version":2`, 1)), 200, changed)
	expect(t, s.call(t, token, "GET", path+"/"+created.ID, ""), 200, changed)

	expect(t, s.call(t, token, "DELETE", categoriesPath(s.a)+"/"+category, ""), 409, `{"code":"category_has_products"}`)
	expect(t, s.call(t, token, "DELETE", path+"/"+created.ID, ""), 204, "")
	for _, method := range []string{"GET", "DELETE"} {
		expect(t, s.call(t, token, method, path+"/"+created.ID, ""), 404, notFound)
	}
	expect(t, s.call(t, token, "PUT", path+"/"+created.ID, update), 404, notFound)
	if n := s.count(t, "product_variants"); n != 0 {
		t.Errorf("%d variants left", n)
	}

	log := auditLog(t, s.db)[2:] // раньше - магазин и категория
	variant := `{"id": "` + created.Variants[0].ID + `", "sku": "PL-1", "price": "%s", "values": null, "currency": "TJS", "old_price": %s}`
	if len(log) != 3 || !strings.Contains(log[0], "product.create store-a "+created.ID) || !strings.Contains(log[2], "product.delete store-a "+created.ID) ||
		log[1] != "+992918000001 product.update store-a "+created.ID+` {"status": {"new": "active", "old": "draft"}, "variants": {"new": [`+
			fmt.Sprintf(variant, "95.00", "null")+`], "old": [`+fmt.Sprintf(variant, "89.90", `"100.00"`)+`]}}` {
		t.Errorf("audit log:\n%s", strings.Join(log, "\n"))
	}
}

func TestProductRoles(t *testing.T) {
	s := newShop(t)
	owner, path := s.member(t, s.a, "owner"), productsPath(s.a)
	category := addCategory(t, s, owner, s.a, "Цемент", "")
	id := addProduct(t, s, owner, s.a, category, nil).ID
	for role, canEdit := range map[string]bool{"admin": true, "catalog_manager": true, "manager": false, "analyst": false} {
		token := s.member(t, s.a, role)
		getProduct(t, s, token, s.a, id)
		listNames(t, s, token, s.a, "")
		for _, rec := range []*httptest.ResponseRecorder{
			s.call(t, token, "POST", path, productBody(category, nil)),
			s.call(t, token, "PUT", path+"/"+id, productBody(category, fields{"version": 99})),
			s.call(t, token, "DELETE", path+"/"+missingID, ""),
		} {
			if (rec.Code != 403) != canEdit {
				t.Errorf("%s = %d %s", role, rec.Code, rec.Body)
			}
		}
	}
	s.exec(t, "UPDATE stores SET status = 'suspended'")
	expect(t, s.call(t, owner, "POST", path, productBody(category, nil)), 403, `{"code":"store_inactive"}`)
}

// Критерий этапа 5: товар, категорию, вариант и атрибут магазина B нельзя
// увидеть или использовать в A, даже если пользователь состоит в обоих.
func TestForeignProduct(t *testing.T) {
	s := newShop(t)
	ownerA, ownerB := s.member(t, s.a, "owner"), s.member(t, s.b, "owner")
	foreignCategory, category := addCategory(t, s, ownerB, s.b, "Чужая", ""), addCategory(t, s, ownerA, s.a, "Моя", "")
	foreignAttribute := addAttribute(t, s, ownerB, s.b, foreignCategory, text("Марка")).ID
	foreign := addProduct(t, s, ownerB, s.b, foreignCategory, fields{"variants": []fields{{"sku": "X-1", "price": "1"}}})
	s.exec(t, "INSERT INTO store_members SELECT $1, user_id, 'owner' FROM store_members WHERE tenant_id = $2", s.b, s.a)
	path := productsPath(s.a)
	before := s.call(t, ownerB, "GET", productsPath(s.b)+"/"+foreign.ID, "").Body.String()

	for _, id := range []string{foreign.ID, "x", missingID} {
		expect(t, s.call(t, ownerA, "GET", path+"/"+id, ""), 404, notFound)
		expect(t, s.call(t, ownerA, "PUT", path+"/"+id, productBody(category, fields{"version": 1})), 404, notFound)
		expect(t, s.call(t, ownerA, "DELETE", path+"/"+id, ""), 404, notFound)
	}
	for _, id := range []string{foreignCategory, "x", "", missingID} {
		expect(t, s.call(t, ownerA, "POST", path, productBody(id, nil)), 400, `{"code":"invalid_category"}`)
		if id != "" {
			expect(t, s.call(t, ownerA, "GET", path+"?category_id="+id, ""), 400, `{"code":"invalid_category"}`)
		}
	}
	// Тот же SKU в другом магазине свободен.
	mine := addProduct(t, s, ownerA, s.a, category, fields{"variants": []fields{{"sku": "X-1", "price": "1"}}})
	for _, id := range []string{foreign.Variants[0].ID, missingID, "x", ""} {
		expect(t, s.call(t, ownerA, "PUT", path+"/"+mine.ID, productBody(category, fields{
			"version": 1, "variants": []fields{{"id": id, "price": "2"}},
		})), 400, `{"code":"invalid_variants"}`)
	}
	for _, id := range []string{foreignAttribute, missingID, "x"} {
		expect(t, s.call(t, ownerA, "POST", path, productBody(category, fields{
			"values": []fields{{"attribute_id": id, "text_ru": "x"}},
		})), 409, `{"code":"schema_changed"}`)
	}
	if names, _ := listNames(t, s, ownerA, s.a, ""); names != "Цемент М400" {
		t.Errorf("own products = %s", names)
	}
	expect(t, s.call(t, ownerB, "GET", productsPath(s.b)+"/"+foreign.ID, ""), 200, strings.TrimSpace(before))
}

func TestProductValidation(t *testing.T) {
	s := newShop(t)
	token, path := s.member(t, s.a, "owner"), productsPath(s.a)
	category := addCategory(t, s, token, s.a, "Цемент", "")
	existing := addProduct(t, s, token, s.a, category, nil)
	variant := func(changes fields) []fields {
		v := fields{"price": "75.00"}
		maps.Copy(v, changes)
		return []fields{v}
	}
	for _, tc := range []struct {
		changes fields
		code    string
	}{
		{fields{"name_ru": " "}, "invalid_name"},
		{fields{"name_ru": strings.Repeat("ҷ", 201)}, "invalid_name"},
		{fields{"name_ru": "a\nb"}, "invalid_name"},
		{fields{"name_tg": strings.Repeat("ҷ", 201)}, "invalid_name_tg"},
		{fields{"description_ru": strings.Repeat("ҷ", 5001)}, "invalid_description"},
		{fields{"description_ru": "a\u0000b"}, "invalid_description"},
		{fields{"description_tg": "без русского"}, "invalid_description"},
		{fields{"status": "deleted"}, "invalid_status"},
		{fields{"status": nil}, "invalid_status"},
		{fields{"unit": "box"}, "invalid_product_unit"},
		{fields{"min_quantity": "1.5"}, "invalid_min_quantity"},
		{fields{"min_quantity": "0"}, "invalid_min_quantity"},
		{fields{"min_quantity": "x"}, "invalid_min_quantity"},
		{fields{"quantity_step": "0.5"}, "invalid_quantity_step"},
		{fields{"quantity_step": nil}, "invalid_quantity_step"},
		{fields{"variants": nil}, "invalid_variants"},
		{fields{"variants": slices.Repeat([]fields{{"price": "1"}}, catalog.MaxVariants+1)}, "invalid_variants"},
		// У категории нет отличий: два варианта ничем не отличаются.
		{fields{"variants": []fields{{"price": "1"}, {"price": "2"}}}, "variants_not_distinct"},
		{fields{"variants": variant(fields{"sku": strings.Repeat("x", 41)})}, "invalid_sku"},
		{fields{"variants": variant(fields{"sku": "a\nb"})}, "invalid_sku"},
		{fields{"variants": variant(fields{"price": "0"})}, "invalid_price"},
		{fields{"variants": variant(fields{"price": "1.005"})}, "invalid_price"},
		{fields{"variants": variant(fields{"price": "10000000.01"})}, "invalid_price"},
		{fields{"variants": variant(fields{"old_price": "75.00"})}, "invalid_old_price"},
		{fields{"variants": variant(fields{"old_price": "x"})}, "invalid_old_price"},
		{fields{"variants": variant(fields{"price": 75})}, "invalid_request"}, // цена строкой, чтобы не терять точность
		{fields{"variants": variant(fields{"currency": "USD"})}, "invalid_request"},
		{fields{"tenant_id": s.b}, "invalid_request"},
	} {
		want := `{"code":"` + tc.code + `"}`
		expect(t, s.call(t, token, "POST", path, productBody(category, tc.changes)), 400, want)
		tc.changes["version"] = 1
		expect(t, s.call(t, token, "PUT", path+"/"+existing.ID, productBody(category, tc.changes)), 400, want)
	}
	if n := s.count(t, "products"); n != 1 {
		t.Errorf("%d products, want 1", n)
	}
	// Границы допустимого.
	addProduct(t, s, token, s.a, category, fields{
		"name_ru": strings.Repeat("ҷ", 200), "description_ru": strings.Repeat("ҷ", 5000), "description_tg": strings.Repeat("ҷ", 5000),
		"min_quantity": "1000000", "variants": variant(fields{"sku": strings.Repeat("ҷ", 40), "price": "9999999.99", "old_price": "10000000"}),
	})
}

// Критерий этапа 5: атрибут категории становится полем товара, и сервер
// проверяет его значение по текущей схеме.
func TestProductValues(t *testing.T) {
	s := newShop(t)
	token, path := s.member(t, s.a, "owner"), productsPath(s.a)
	root := addCategory(t, s, token, s.a, "Смеси", "")
	category := addCategory(t, s, token, s.a, "Цемент", root)
	other := addCategory(t, s, token, s.a, "Краска", "")
	weight := addAttribute(t, s, token, s.a, root, `{"type":"number","name_ru":"Вес","decimals":1,"min":"0.5","max":"100"}`).ID
	frost := addAttribute(t, s, token, s.a, category, `{"type":"boolean","name_ru":"Морозостойкий"}`).ID
	code := addAttribute(t, s, token, s.a, category, text("Артикул")).ID
	use := addAttribute(t, s, token, s.a, category, `{"type":"multiselect","name_ru":"Применение","options":[{"name_ru":"Стяжка"},{"name_ru":"Кладка"},{"name_ru":"Пол"}]}`)
	brand := addAttribute(t, s, token, s.a, category, `{"type":"select","name_ru":"Марка","required":true,"options":[{"name_ru":"М400"},{"name_ru":"М500"}]}`)
	outside := addAttribute(t, s, token, s.a, other, text("Цвет")).ID

	brandValue := fields{"attribute_id": brand.ID, "option_ids": []string{brand.Options[1].ID}}
	post := func(values ...fields) *httptest.ResponseRecorder {
		return s.call(t, token, "POST", path, productBody(category, fields{"values": append([]fields{}, values...)}))
	}
	for _, tc := range []struct {
		id, code string
		value    fields
	}{
		{weight, "invalid_value", fields{"number": "0.4"}},
		{weight, "invalid_value", fields{"number": "100.1"}},
		{weight, "invalid_value", fields{"number": "1.25"}},
		{weight, "invalid_value", fields{"number": "1,5"}},
		{weight, "invalid_value", fields{"text_ru": "50"}},
		{weight, "invalid_value", fields{"number": "50", "flag": true}},
		{frost, "invalid_value", fields{"text_ru": "да"}},
		{code, "invalid_value", fields{"text_tg": "без русского"}},
		{code, "invalid_value", fields{"text_ru": strings.Repeat("ҷ", 201)}},
		{code, "invalid_value", fields{"number": "5"}},
		{use.ID, "invalid_value", fields{"option_ids": []string{use.Options[0].ID, use.Options[0].ID}}},
		{use.ID, "invalid_value", fields{"option_ids": []string{brand.Options[0].ID}}},
		{use.ID, "invalid_value", fields{"option_ids": []string{"x"}}},
		{brand.ID, "invalid_value", fields{"option_ids": []string{brand.Options[0].ID, brand.Options[1].ID}}},
		{brand.ID, "value_required", fields{"option_ids": []string{}}},
	} {
		tc.value["attribute_id"] = tc.id
		values := []fields{tc.value}
		if tc.id != brand.ID {
			values = append(values, brandValue)
		}
		expect(t, post(values...), 400, `{"code":"`+tc.code+`","attribute_id":"`+tc.id+`"}`)
	}
	expect(t, post(), 400, `{"code":"value_required","attribute_id":"`+brand.ID+`"}`)
	expect(t, post(brandValue, brandValue), 400, `{"code":"invalid_value","attribute_id":"`+brand.ID+`"}`)
	expect(t, post(brandValue, fields{"attribute_id": outside, "text_ru": "x"}), 409, `{"code":"schema_changed"}`)

	// "Нет" - это значение, а пустой текст - нет.
	values := []fields{
		brandValue, {"attribute_id": weight, "number": "50.0"}, {"attribute_id": frost, "flag": false}, {"attribute_id": code, "text_ru": " "},
		{"attribute_id": use.ID, "option_ids": []string{use.Options[2].ID, use.Options[0].ID}},
	}
	created := decodeProduct(t, post(values...), 201)
	saved := s.call(t, token, "GET", path+"/"+created.ID, "").Body.String()
	for _, part := range []string{
		`{"attribute_id":"` + weight + `","option_ids":[],"number":"50","flag":null,"text_ru":"","text_tg":""}`,
		`{"attribute_id":"` + frost + `","option_ids":[],"number":null,"flag":false,"text_ru":"","text_tg":""}`,
		`"option_ids":["` + use.Options[0].ID + `","` + use.Options[2].ID + `"]`,
	} {
		if !strings.Contains(saved, part) {
			t.Errorf("no %s in %s", part, saved)
		}
	}
	if len(created.Values) != 4 {
		t.Errorf("values = %v", created.Values)
	}
	put := func(version int, categoryID string, values []fields) *httptest.ResponseRecorder {
		return s.call(t, token, "PUT", path+"/"+created.ID, productBody(categoryID, fields{
			"version": version, "values": values, "variants": []fields{{"id": created.Variants[0].ID, "price": "75.00"}},
		}))
	}
	// Тот же набор в другом порядке - не изменение.
	if got := decodeProduct(t, put(1, category, []fields{values[4], values[2], values[1], values[0]}), 200); got.Version != 1 {
		t.Errorf("version = %d after saving the same values", got.Version)
	}

	// Перед удалением атрибута видно, у скольких товаров он заполнен.
	decodeProduct(t, post(brandValue), 201)
	var schema struct {
		Attributes []struct {
			NameRU   string `json:"name_ru"`
			Products int    `json:"product_count"`
		}
	}
	if err := json.Unmarshal(s.call(t, token, "GET", attributesPath(s.a, category), "").Body.Bytes(), &schema); err != nil {
		t.Fatal(err)
	}
	for _, a := range schema.Attributes {
		if want := map[string]int{"Вес": 1, "Морозостойкий": 1, "Применение": 1, "Марка": 2}[a.NameRU]; a.Products != want {
			t.Errorf("%s: %d products, want %d", a.NameRU, a.Products, want)
		}
	}

	// Вариант, указанный у товара, не удаляется, но переименовывается.
	editBrand := func(options string) *httptest.ResponseRecorder {
		return s.call(t, token, "PUT", attributePath(s.a, brand.ID), `{"name_ru":"Марка","options":[`+options+`]}`)
	}
	expect(t, editBrand(`{"id":"`+brand.Options[0].ID+`","name_ru":"М400"}`), 409, `{"code":"option_in_use"}`)
	decodeAttribute(t, editBrand(`{"id":"`+brand.Options[1].ID+`","name_ru":"М500 Д0"}`), 200)

	// После переноса категории вес больше не наследуется: он скрыт, но хранится до сохранения товара.
	stored := s.count(t, "product_attribute_values")
	decodeCategory := s.call(t, token, "PUT", categoriesPath(s.a)+"/"+category, categoryBody("Цемент", "", ""))
	expect(t, decodeCategory, 200, categoryJSON(category, "Цемент", "", ""))
	if got := getProduct(t, s, token, s.a, created.ID); len(got.Values) != 3 || s.count(t, "product_attribute_values") != stored {
		t.Errorf("after move: %v, %d rows", got.Values, s.count(t, "product_attribute_values"))
	}
	expect(t, put(1, category, values), 409, `{"code":"schema_changed"}`)
	if got := decodeProduct(t, put(1, category, []fields{values[0]}), 200); got.Version != 2 || s.count(t, "product_attribute_values") != 2 { // и у второго товара
		t.Errorf("after save: %v, %d rows", got, s.count(t, "product_attribute_values"))
	}
	// Удаление атрибута удаляет и его варианты, и значения товаров.
	expect(t, s.call(t, token, "DELETE", attributePath(s.a, brand.ID), ""), 204, "")
	if n := s.count(t, "product_attribute_values"); n != 0 {
		t.Errorf("%d values left", n)
	}
	// Перенос товара в другую категорию меняет схему.
	if got := decodeProduct(t, put(2, other, []fields{{"attribute_id": outside, "text_ru": "Белый", "text_tg": "Сафед"}}), 200); len(got.Values) != 1 {
		t.Errorf("after category change: %v", got)
	}
}

func TestSKU(t *testing.T) {
	s := newShop(t)
	token, path := s.member(t, s.a, "owner"), productsPath(s.a)
	category := addCategory(t, s, token, s.a, "Цемент", "")
	sku := func(value string) fields { return fields{"variants": []fields{{"sku": value, "price": "1"}}} }
	const taken = `{"code":"sku_taken"}`

	addProduct(t, s, token, s.a, category, sku("1002"))
	first := addProduct(t, s, token, s.a, category, sku(""))
	second := addProduct(t, s, token, s.a, category, sku(" "))
	if first.Variants[0].SKU != "1001" || second.Variants[0].SKU != "1003" { // 1002 занят вручную
		t.Errorf("sku = %s, %s", first.Variants[0].SKU, second.Variants[0].SKU)
	}
	addProduct(t, s, token, s.a, category, sku("Цм-1"))
	expect(t, s.call(t, token, "POST", path, productBody(category, sku("ЦМ-1"))), 409, taken)
	rename := func(value string) *httptest.ResponseRecorder {
		return s.call(t, token, "PUT", path+"/"+first.ID, productBody(category, fields{
			"version": 1, "variants": []fields{{"id": first.Variants[0].ID, "sku": value, "price": "1"}},
		}))
	}
	expect(t, rename("1003"), 409, taken)
	// Архивный товар держит свой SKU, номер удалённого заново не выдаётся.
	s.exec(t, "UPDATE products SET status = 'archived' WHERE id = $1", second.ID)
	expect(t, s.call(t, token, "POST", path, productBody(category, sku("1003"))), 409, taken)
	expect(t, s.call(t, token, "DELETE", path+"/"+second.ID, ""), 204, "")
	if got := addProduct(t, s, token, s.a, category, sku("")); got.Variants[0].SKU != "1004" {
		t.Errorf("sku after delete = %s", got.Variants[0].SKU)
	}

	// Критерий этапа 5: SKU уникален и при параллельных запросах.
	codes := make([]int, 8)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() { codes[i] = s.call(t, token, "POST", path, productBody(category, sku("Same"))).Code })
		wg.Go(func() { s.call(t, token, "POST", path, productBody(category, sku(""))) })
	}
	wg.Wait()
	created := 0
	for _, code := range codes {
		if code == 201 {
			created++
		} else if code != 409 {
			t.Errorf("status = %d", code)
		}
	}
	if created != 1 || s.count(t, "product_variants") != 4+1+8 {
		t.Errorf("%d created with the same sku, %d variants", created, s.count(t, "product_variants"))
	}
	// Ограничение держит сама база, а не только код.
	if _, err := s.db.Owner.Exec(t.Context(), "INSERT INTO product_variants (tenant_id, product_id, sku, price_minor, currency_code, position) SELECT tenant_id, product_id, 'SAME', 1, 'TJS', 0 FROM product_variants LIMIT 1"); err == nil {
		t.Error("database accepted a duplicate sku")
	}
}

// Два сотрудника сохраняют один товар: второй не затирает работу первого.
func TestParallelProductUpdates(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	category := addCategory(t, s, token, s.a, "Цемент", "")
	created := addProduct(t, s, token, s.a, category, nil)
	codes := make([]int, 6)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() {
			codes[i] = s.call(t, token, "PUT", productsPath(s.a)+"/"+created.ID, productBody(category, fields{
				"version": 1, "name_ru": fmt.Sprintf("n%d", i), "variants": []fields{{"id": created.Variants[0].ID, "price": "1"}},
			})).Code
		})
	}
	wg.Wait()
	saved := 0
	for _, code := range codes {
		if code == 200 {
			saved++
		} else if code != 409 {
			t.Errorf("status = %d", code)
		}
	}
	if got := getProduct(t, s, token, s.a, created.ID); saved != 1 || got.Version != 2 {
		t.Errorf("%d saved, version %d", saved, got.Version)
	}
}

func TestProductList(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	root := addCategory(t, s, token, s.a, "Смеси", "")
	child := addCategory(t, s, token, s.a, "Цемент", root)
	other := addCategory(t, s, token, s.a, "Краска", "")
	addProduct(t, s, token, s.a, root, fields{"name_ru": "Гипс", "name_tg": "Гаҷ"})
	addProduct(t, s, token, s.a, child, fields{"name_ru": "Цемент 100%", "status": "active", "variants": []fields{{"sku": "CEM_1", "price": "1"}}})
	addProduct(t, s, token, s.a, other, fields{"name_ru": "Краска", "status": "archived"})
	for query, want := range map[string]string{
		"":                             "Краска,Цемент 100%,Гипс",
		"?status=active":               "Цемент 100%",
		"?category_id=" + root:         "Цемент 100%,Гипс",
		"?category_id=" + child:        "Цемент 100%",
		"?q=%D0%B3%D0%B0%D2%B7":        "Гипс", // гаҷ
		"?q=cem_":                      "Цемент 100%",
		"?q=%25":                       "Цемент 100%", // % ищется как обычный символ
		"?q=_":                         "Цемент 100%",
		"?q=zzz":                       "",
		"?status=draft&q=%D0%B3%D0%B8": "Гипс",
		"?untranslated=true":           "Краска,Цемент 100%",
	} {
		if names, next := listNames(t, s, token, s.a, query); names != want || next != "" {
			t.Errorf("%q = %q, next %q; want %q", query, names, next, want)
		}
	}
	expect(t, s.call(t, token, "GET", productsPath(s.a)+"?status=x", ""), 400, `{"code":"invalid_status"}`)
	for _, query := range []string{"?cursor=x", "?q=%00", "?q=%ff"} {
		expect(t, s.call(t, token, "GET", productsPath(s.a)+query, ""), 400, `{"code":"invalid_request"}`)
	}

	// Страницы не теряют и не повторяют товары.
	s.exec(t, `INSERT INTO products (tenant_id, number, category_id, status, name_ru, name_tg, description_ru, description_tg, unit, min_quantity, quantity_step)
		SELECT $1, 1000 + i, $2, 'draft', 'n' || i, '', '', '', 'piece', 1, 1 FROM generate_series(1, $3::int) i`, s.a, other, 2*catalog.ProductsPage-3)
	seen, query := map[string]bool{}, ""
	for page := 1; ; page++ {
		names, next := listNames(t, s, token, s.a, query)
		for _, name := range strings.Split(names, ",") {
			if seen[name] {
				t.Errorf("%s is repeated", name)
			}
			seen[name] = true
		}
		if next == "" {
			if page != 2 || len(seen) != 2*catalog.ProductsPage {
				t.Errorf("%d pages, %d products", page, len(seen))
			}
			break
		}
		query = "?cursor=" + next
	}
}

func TestProductLimit(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	category := addCategory(t, s, token, s.a, "Цемент", "")
	s.exec(t, `INSERT INTO products (tenant_id, number, category_id, status, name_ru, name_tg, description_ru, description_tg, unit, min_quantity, quantity_step)
		SELECT $1, 1000 + i, $2, 'draft', 'n', '', '', '', 'piece', 1, 1 FROM generate_series(1, $3::int) i`, s.a, category, catalog.MaxProducts-1)
	addProduct(t, s, token, s.a, category, nil)
	expect(t, s.call(t, token, "POST", productsPath(s.a), productBody(category, nil)), 403, `{"code":"product_limit_reached"}`)
}

// fillActive добавляет активные товары в обход API.
func (s *shop) fillActive(t *testing.T, storeID, categoryID string, count int) {
	t.Helper()
	s.exec(t, `INSERT INTO products (tenant_id, number, category_id, status, name_ru, name_tg, description_ru, description_tg, unit, min_quantity, quantity_step)
		SELECT $1, (SELECT coalesce(max(number), 1000) FROM products) + i, $2, 'active', 'n', '', '', '', 'piece', 1, 1 FROM generate_series(1, $3::int) i`, storeID, categoryID, count)
}

func TestActiveProductLimit(t *testing.T) {
	const full = `{"code":"active_product_limit_reached","limit":50}`
	s := newShop(t)
	token, path := s.member(t, s.a, "owner"), productsPath(s.a)
	category := addCategory(t, s, token, s.a, "Цемент", "")
	active := fields{"status": "active"}

	// Черновики, архив и товары другого магазина в лимит не входят.
	other := addCategory(t, s, s.member(t, s.b, "owner"), s.b, "Цемент", "")
	s.fillActive(t, s.b, other, 60)
	draft := addProduct(t, s, token, s.a, category, nil)
	addProduct(t, s, token, s.a, category, fields{"status": "archived"})
	s.fillActive(t, s.a, category, 49)
	last := addProduct(t, s, token, s.a, category, active) // 50-й
	expect(t, s.call(t, token, "POST", path, productBody(category, active)), 403, full)

	save := func(p product, status string, changes fields) *httptest.ResponseRecorder {
		body := fields{"version": p.Version, "status": status, "variants": []fields{{"id": p.Variants[0].ID, "price": "75.00"}}}
		maps.Copy(body, changes)
		return s.call(t, token, "PUT", path+"/"+p.ID, productBody(category, body))
	}
	log := len(auditLog(t, s.db))
	expect(t, save(draft, "active", nil), 403, full)
	if got := getProduct(t, s, token, s.a, draft.ID); got.Version != 1 || len(auditLog(t, s.db)) != log {
		t.Errorf("refused product was changed: %+v", got)
	}
	// Неверные данные важнее лимита: их показывают первыми.
	expect(t, s.call(t, token, "POST", path, productBody(category, fields{"status": "active", "unit": "x"})), 400, `{"code":"invalid_product_unit"}`)

	// Активный товар и черновик можно менять и при полном лимите, черновики - добавлять.
	draft = decodeProduct(t, save(draft, "draft", fields{"name_ru": "Новое"}), 200)
	last = decodeProduct(t, save(last, "active", fields{"name_ru": "Новое"}), 200)
	addProduct(t, s, token, s.a, category, nil)

	// Архив освобождает место, и только одно.
	last = decodeProduct(t, save(last, "archived", nil), 200)
	draft = decodeProduct(t, save(draft, "active", nil), 200)
	expect(t, save(last, "active", nil), 403, full)
	// Удаление тоже.
	expect(t, s.call(t, token, "DELETE", path+"/"+draft.ID, ""), 204, "")
	last = decodeProduct(t, save(last, "active", nil), 200)

	// Тарифы выше: лимит из базы действует сразу.
	s.exec(t, "UPDATE stores SET plan_code = 'basic' WHERE id = $1", s.a)
	s.fillActive(t, s.a, category, 949)
	addProduct(t, s, token, s.a, category, active) // 1000-й
	expect(t, s.call(t, token, "POST", path, productBody(category, active)), 403, `{"code":"active_product_limit_reached","limit":1000}`)
	s.exec(t, "UPDATE stores SET plan_code = 'pro' WHERE id = $1", s.a)
	addProduct(t, s, token, s.a, category, active)

	// Возврат на Free ничего не удаляет и не мешает менять активные товары.
	s.exec(t, "UPDATE stores SET plan_code = 'free' WHERE id = $1", s.a)
	expect(t, s.call(t, token, "POST", path, productBody(category, active)), 403, full)
	decodeProduct(t, save(last, "active", fields{"name_ru": "Ещё новее"}), 200)
	if n := s.count(t, "products WHERE status = 'active' AND tenant_id = '"+s.a+"'"); n != 1001 {
		t.Errorf("%d active products, want 1001", n)
	}
}

// 10 одновременных запросов при одном свободном месте: половина создаёт товар,
// половина делает активным черновик. SKU указаны: номер от сервера сам выстроил бы
// запросы в очередь. За один раз гонка может не проявиться, поэтому их пять.
func TestParallelActiveProducts(t *testing.T) {
	s := newShop(t)
	token, path := s.member(t, s.a, "owner"), productsPath(s.a)
	category := addCategory(t, s, token, s.a, "Цемент", "")
	for range 5 {
		s.exec(t, "DELETE FROM products")
		s.fillActive(t, s.a, category, 49)
		drafts := make([]product, 5)
		for i := range drafts {
			drafts[i] = addProduct(t, s, token, s.a, category, nil)
		}
		codes := make([]int, 2*len(drafts))
		var wg sync.WaitGroup
		for i, draft := range drafts {
			wg.Go(func() {
				codes[2*i] = s.call(t, token, "POST", path, productBody(category, fields{
					"status": "active", "variants": []fields{{"sku": fmt.Sprintf("P-%d", i), "price": "75.00"}},
				})).Code
			})
			wg.Go(func() {
				codes[2*i+1] = s.call(t, token, "PUT", path+"/"+draft.ID, productBody(category, fields{
					"version": 1, "status": "active", "variants": []fields{{"id": draft.Variants[0].ID, "price": "75.00"}},
				})).Code
			})
		}
		wg.Wait()
		slices.Sort(codes)
		if codes[0] >= 300 || codes[1] != 403 || codes[len(codes)-1] != 403 {
			t.Errorf("codes = %v, want one success", codes)
		}
		if n := s.count(t, "products WHERE status = 'active'"); n != 50 {
			t.Errorf("%d active products, want 50", n)
		}
	}
}
