package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/catalog"
)

const missingID = "00000000-0000-7000-8000-000000000000"

func attributesPath(storeID, categoryID string) string {
	return categoriesPath(storeID) + "/" + categoryID + "/attributes"
}

func attributePath(storeID, id string) string {
	return "/admin/stores/" + storeID + "/attributes/" + id
}

// attribute - ответ API, только нужные тестам поля.
type attribute struct {
	ID      string
	NameRU  string `json:"name_ru"`
	Options []struct {
		ID     string
		NameRU string `json:"name_ru"`
	}
}

func decodeAttribute(t *testing.T, rec *httptest.ResponseRecorder, status int) attribute {
	t.Helper()
	var a attribute
	if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil || rec.Code != status {
		t.Fatalf("status = %d, want %d: %s", rec.Code, status, rec.Body)
	}
	return a
}

func addAttribute(t *testing.T, s *shop, token, storeID, categoryID, body string) attribute {
	t.Helper()
	return decodeAttribute(t, s.call(t, token, "POST", attributesPath(storeID, categoryID), body), 201)
}

// schemaNames возвращает названия атрибутов категории в порядке ответа.
func schemaNames(t *testing.T, s *shop, token, storeID, categoryID string) string {
	t.Helper()
	rec := s.call(t, token, "GET", attributesPath(storeID, categoryID), "")
	var list struct{ Attributes []attribute }
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != 200 {
		t.Fatalf("list = %d %s", rec.Code, rec.Body)
	}
	names := []string{}
	for _, a := range list.Attributes {
		names = append(names, a.NameRU)
	}
	return strings.Join(names, ",")
}

func text(name string) string { return `{"type":"text","name_ru":"` + name + `"}` }

func TestAttributeFlow(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	cement := addCategory(t, s, token, s.a, "Цемент", "")
	path := attributesPath(s.a, cement)
	expect(t, s.call(t, token, "GET", path, ""), 200, `{"attributes":[]}`)

	rec := s.call(t, token, "POST", path, `{"type":"number","name_ru":" Вес ","name_tg":" Вазн ","unit_ru":"кг","unit_tg":"кг",
		"decimals":1,"min":"0.50","max":"1000","required":true,"filterable":true,"on_card":true,"position":2}`)
	weight := decodeAttribute(t, rec, 201).ID
	want := `{"id":"` + weight + `","category_id":"` + cement + `","type":"number","name_ru":"Вес","name_tg":"Вазн",` +
		`"unit_ru":"кг","unit_tg":"кг","decimals":1,"min":"0.5","max":"1000","required":true,"filterable":true,"on_card":true,"position":2,"options":[],"product_count":0,"distinguishes_variants":false}`
	expect(t, rec, 201, want)
	expect(t, s.call(t, token, "GET", path, ""), 200, `{"attributes":[`+want+`]}`)

	changed := strings.NewReplacer(`"min":"0.5","max":"1000"`, `"min":null,"max":"50.5"`, `"required":true`, `"required":false`).Replace(want)
	for range 2 { // повтор ничего не меняет и не попадает в лог
		expect(t, s.call(t, token, "PUT", attributePath(s.a, weight), `{"name_ru":"Вес","name_tg":"Вазн","unit_ru":"кг","unit_tg":"кг",
			"decimals":1,"max":"50.5","filterable":true,"on_card":true,"position":2}`), 200, changed)
	}
	expect(t, s.call(t, token, "GET", path, ""), 200, `{"attributes":[`+changed+`]}`)

	expect(t, s.call(t, token, "DELETE", categoriesPath(s.a)+"/"+cement, ""), 409, `{"code":"category_has_attributes"}`)
	expect(t, s.call(t, token, "DELETE", attributePath(s.a, weight), ""), 204, "")
	expect(t, s.call(t, token, "DELETE", attributePath(s.a, weight), ""), 404, notFound)
	expect(t, s.call(t, token, "PUT", attributePath(s.a, weight), `{"name_ru":"x"}`), 404, notFound)
	expect(t, s.call(t, token, "DELETE", categoriesPath(s.a)+"/"+cement, ""), 204, "")

	log := auditLog(t, s.db)[2:] // раньше - магазин и категория
	if len(log) != 4 || !strings.Contains(log[0], "attribute.create store-a "+weight) || !strings.Contains(log[0], `"min": {"new": "0.5"}`) ||
		log[1] != "+992918000001 attribute.update store-a "+weight+` {"max": {"new": "50.5", "old": "1000"}, "min": {"new": null, "old": "0.5"}, "required": {"new": false, "old": true}}` ||
		!strings.Contains(log[2], "attribute.delete store-a "+weight) || !strings.Contains(log[2], `"name_ru": {"new": null, "old": "Вес"}`) {
		t.Errorf("audit log:\n%s", strings.Join(log, "\n"))
	}
}

func TestAttributeRoles(t *testing.T) {
	s := newShop(t)
	owner := s.member(t, s.a, "owner")
	category := addCategory(t, s, owner, s.a, "Цемент", "")
	id := addAttribute(t, s, owner, s.a, category, text("Марка")).ID
	for role, canEdit := range map[string]bool{"admin": true, "catalog_manager": true, "manager": false, "analyst": false} {
		token := s.member(t, s.a, role)
		if names := schemaNames(t, s, token, s.a, category); !strings.Contains(names, "Марка") {
			t.Errorf("%s sees %s", role, names)
		}
		for _, rec := range []*httptest.ResponseRecorder{
			s.call(t, token, "POST", attributesPath(s.a, category), text(role)),
			s.call(t, token, "PUT", attributePath(s.a, id), `{"name_ru":"Марка"}`),
			s.call(t, token, "DELETE", attributePath(s.a, missingID), ""),
		} {
			if (rec.Code != 403) != canEdit {
				t.Errorf("%s = %d %s", role, rec.Code, rec.Body)
			}
		}
	}
	s.exec(t, "UPDATE stores SET status = 'suspended'")
	expect(t, s.call(t, owner, "POST", attributesPath(s.a, category), text("x")), 403, `{"code":"store_inactive"}`)
}

// Атрибут, категорию и вариант магазина B нельзя увидеть или использовать в A,
// даже если пользователь состоит в обоих магазинах.
func TestForeignAttribute(t *testing.T) {
	s := newShop(t)
	ownerA, ownerB := s.member(t, s.a, "owner"), s.member(t, s.b, "owner")
	category := addCategory(t, s, ownerB, s.b, "Чужая", "")
	const body = `{"type":"select","name_ru":"Марка","options":[{"name_ru":"М400"}]}`
	foreign := addAttribute(t, s, ownerB, s.b, category, body)
	s.exec(t, "INSERT INTO store_members SELECT $1, user_id, 'owner' FROM store_members WHERE tenant_id = $2", s.b, s.a)
	before := strings.TrimSpace(s.call(t, ownerB, "GET", attributesPath(s.b, category), "").Body.String())

	for _, id := range []string{category, "x", missingID} {
		expect(t, s.call(t, ownerA, "GET", attributesPath(s.a, id), ""), 404, notFound)
		expect(t, s.call(t, ownerA, "POST", attributesPath(s.a, id), text("x")), 404, notFound)
	}
	for _, id := range []string{foreign.ID, "x", missingID} {
		expect(t, s.call(t, ownerA, "PUT", attributePath(s.a, id), `{"name_ru":"Взлом"}`), 404, notFound)
		expect(t, s.call(t, ownerA, "DELETE", attributePath(s.a, id), ""), 404, notFound)
	}

	own := addCategory(t, s, ownerA, s.a, "Моя", "")
	mine := addAttribute(t, s, ownerA, s.a, own, body)
	sibling := addAttribute(t, s, ownerA, s.a, own, strings.Replace(body, "Марка", "Сорт", 1))
	for _, id := range []string{foreign.Options[0].ID, sibling.Options[0].ID, missingID, "x", ""} {
		options := `"options":[{"id":"` + id + `","name_ru":"Взлом"}]}`
		expect(t, s.call(t, ownerA, "PUT", attributePath(s.a, mine.ID), `{"name_ru":"Марка",`+options), 400, `{"code":"invalid_options"}`)
		expect(t, s.call(t, ownerA, "POST", attributesPath(s.a, own), `{"type":"select","name_ru":"Новый",`+options), 400, `{"code":"invalid_options"}`)
	}
	expect(t, s.call(t, ownerB, "GET", attributesPath(s.b, category), ""), 200, before)
	if names := schemaNames(t, s, ownerA, s.a, own); names != "Марка,Сорт" {
		t.Errorf("own attributes = %s", names)
	}
}

func TestAttributeInheritance(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	root := addCategory(t, s, token, s.a, "Стройматериалы", "")
	middle := addCategory(t, s, token, s.a, "Сухие смеси", root)
	leaf := addCategory(t, s, token, s.a, "Цемент", middle)
	other := addCategory(t, s, token, s.a, "Краска", root)

	addAttribute(t, s, token, s.a, leaf, text("Марка"))
	addAttribute(t, s, token, s.a, middle, `{"type":"text","name_ru":"Вес","position":5}`)
	addAttribute(t, s, token, s.a, root, `{"type":"text","name_ru":"Страна","position":9}`)
	brand := addAttribute(t, s, token, s.a, root, `{"type":"text","name_ru":"Бренд","position":1}`)
	addAttribute(t, s, token, s.a, other, text("Цвет"))
	for id, want := range map[string]string{
		root: "Бренд,Страна", middle: "Бренд,Страна,Вес", leaf: "Бренд,Страна,Вес,Марка", other: "Бренд,Страна,Цвет",
	} {
		if names := schemaNames(t, s, token, s.a, id); names != want {
			t.Errorf("attributes = %s, want %s", names, want)
		}
	}

	// Название занято на всём пути от корня: и выше, и ниже.
	const exists = `{"code":"attribute_exists"}`
	for _, tc := range []struct{ category, name string }{
		{leaf, "МАРКА"}, {leaf, "вес"}, {leaf, "бренд"}, {root, "марка"}, {middle, "Марка"}, {root, "цвет"},
	} {
		expect(t, s.call(t, token, "POST", attributesPath(s.a, tc.category), text(tc.name)), 409, exists)
	}
	expect(t, s.call(t, token, "PUT", attributePath(s.a, brand.ID), `{"name_ru":"Цвет"}`), 409, exists)
	decodeAttribute(t, s.call(t, token, "PUT", attributePath(s.a, brand.ID), `{"name_ru":"БРЕНД"}`), 200)
	// В соседней ветке то же название допустимо, но тогда ветки нельзя соединить.
	addAttribute(t, s, token, s.a, other, text("Марка"))
	move := func(parent string) *httptest.ResponseRecorder {
		return s.call(t, token, "PUT", categoriesPath(s.a)+"/"+leaf, categoryBody("Цемент", "", parent))
	}
	expect(t, move(other), 409, exists)
	expect(t, move(root), 200, categoryJSON(leaf, "Цемент", "", root))
	if names := schemaNames(t, s, token, s.a, leaf); names != "Страна,БРЕНД,Марка" && names != "БРЕНД,Страна,Марка" {
		t.Errorf("after move: %s", names)
	}
}

func TestAttributeValidation(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	category := addCategory(t, s, token, s.a, "Цемент", "")
	ids := map[string]string{}
	for _, kind := range []string{"text", "number", "boolean", "select", "multiselect"} {
		options := ""
		if strings.HasSuffix(kind, "select") {
			options = `,"options":[{"name_ru":"x"}]`
		}
		ids[kind] = addAttribute(t, s, token, s.a, category, `{"type":"`+kind+`","name_ru":"`+kind+`"`+options+`}`).ID
	}
	tooMany := strings.TrimSuffix(strings.Repeat(`{"name_ru":"%d"},`, catalog.MaxOptions+1), ",")
	numbers := make([]any, catalog.MaxOptions+1)
	for i := range numbers {
		numbers[i] = i
	}
	tooMany = fmt.Sprintf(tooMany, numbers...)

	for _, tc := range []struct{ kind, settings, code string }{
		{"text", `"name_ru":" "`, "invalid_name"},
		{"text", `"name_ru":"a","name_tg":"a\nb"`, "invalid_name_tg"},
		{"text", `"name_ru":"a","filterable":true`, "invalid_filter"},
		{"text", `"name_ru":"a","position":-1`, "invalid_position"},
		{"text", `"name_ru":"a","position":1000`, "invalid_position"},
		{"text", `"name_ru":"a","options":[{"name_ru":"x"}]`, "invalid_options"},
		{"text", `"name_ru":"a","unit_ru":"кг"`, "invalid_unit"},
		{"boolean", `"name_ru":"a","decimals":1`, "invalid_decimals"},
		{"select", `"name_ru":"a","min":"1","options":[{"name_ru":"x"}]`, "invalid_range"},
		{"boolean", `"name_ru":"a","max":"1"`, "invalid_range"},
		{"number", `"name_ru":"a","unit_tg":"кг"`, "invalid_unit"},
		{"number", `"name_ru":"a","unit_ru":"` + strings.Repeat("к", 21) + `"`, "invalid_unit"},
		{"number", `"name_ru":"a","unit_ru":"кг","unit_tg":"` + strings.Repeat("к", 21) + `"`, "invalid_unit"},
		{"number", `"name_ru":"a","decimals":4`, "invalid_decimals"},
		{"number", `"name_ru":"a","decimals":-1`, "invalid_decimals"},
		{"number", `"name_ru":"a","min":"2","max":"1"`, "invalid_range"},
		{"number", `"name_ru":"a","min":"0.5"`, "invalid_range"},
		{"number", `"name_ru":"a","decimals":1,"max":"0.55"`, "invalid_range"},
		{"number", `"name_ru":"a","max":"1,5"`, "invalid_range"},
		{"number", `"name_ru":"a","min":""`, "invalid_range"},
		{"select", `"name_ru":"a"`, "invalid_options"},
		{"multiselect", `"name_ru":"a","options":[]`, "invalid_options"},
		{"select", `"name_ru":"a","options":[{"name_ru":"М400"},{"name_ru":" м400 "}]`, "invalid_options"},
		{"select", `"name_ru":"a","options":[{"name_ru":"","name_tg":"x"}]`, "invalid_options"},
		{"select", `"name_ru":"a","options":[` + tooMany + `]`, "invalid_options"},
		{"number", `"name_ru":"a","min":1`, "invalid_request"}, // число строкой, чтобы не терять точность
		{"text", `"name_ru":"a","tenant_id":"` + s.b + `"`, "invalid_request"},
		{"text", `"name_ru":"a","category_id":"` + category + `"`, "invalid_request"},
	} {
		want := `{"code":"` + tc.code + `"}`
		expect(t, s.call(t, token, "POST", attributesPath(s.a, category), `{"type":"`+tc.kind+`",`+tc.settings+`}`), 400, want)
		expect(t, s.call(t, token, "PUT", attributePath(s.a, ids[tc.kind]), `{`+tc.settings+`}`), 400, want)
	}
	expect(t, s.call(t, token, "POST", attributesPath(s.a, category), `{"type":"date","name_ru":"a"}`), 400, `{"code":"invalid_type"}`)
	// Тип созданного атрибута не меняется.
	expect(t, s.call(t, token, "PUT", attributePath(s.a, ids["text"]), text("a")), 400, `{"code":"invalid_request"}`)
	if names := schemaNames(t, s, token, s.a, category); names != "text,number,boolean,select,multiselect" {
		t.Errorf("attributes = %s", names)
	}
}

func TestAttributeOptions(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	category := addCategory(t, s, token, s.a, "Цемент", "")
	created := addAttribute(t, s, token, s.a, category,
		`{"type":"select","name_ru":"Марка","options":[{"name_ru":"М500"},{"name_ru":"М400"},{"name_ru":"М300"}]}`)
	neighbour := addAttribute(t, s, token, s.a, category, `{"type":"multiselect","name_ru":"Сезон","options":[{"name_ru":"Зима"}]}`)
	a, b := created.Options[0], created.Options[1]
	if a.NameRU != "М500" || b.NameRU != "М400" || len(created.Options) != 3 {
		t.Fatalf("options = %v", created.Options)
	}

	// Два варианта меняются названиями и местами, третий удаляется, первым встаёт новый.
	body := `{"name_ru":"Марка","options":[{"id":null,"name_ru":"М600","name_tg":"М600"},{"id":"` + b.ID + `","name_ru":"М500"},{"id":"` + a.ID + `","name_ru":"М400"}]}`
	updated := decodeAttribute(t, s.call(t, token, "PUT", attributePath(s.a, created.ID), body), 200)
	got := updated.Options
	if len(got) != 3 || got[0].NameRU != "М600" || got[0].ID == "" || got[1].ID != b.ID || got[1].NameRU != "М500" || got[2].ID != a.ID || got[2].NameRU != "М400" {
		t.Fatalf("options = %v", got)
	}
	// Другой атрибут не задет, порядок сохранён в базе.
	var list struct{ Attributes []attribute }
	rec := s.call(t, token, "GET", attributesPath(s.a, category), "")
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || len(list.Attributes) != 2 ||
		!slices.Equal(list.Attributes[0].Options, got) || !slices.Equal(list.Attributes[1].Options, neighbour.Options) {
		t.Errorf("list = %s", rec.Body)
	}
	// Один ID дважды - ошибка.
	expect(t, s.call(t, token, "PUT", attributePath(s.a, created.ID),
		`{"name_ru":"Марка","options":[{"id":"`+a.ID+`","name_ru":"1"},{"id":"`+a.ID+`","name_ru":"2"}]}`), 400, `{"code":"invalid_options"}`)

	expect(t, s.call(t, token, "DELETE", attributePath(s.a, created.ID), ""), 204, "")
	var count int
	if err := s.db.Owner.QueryRow(t.Context(), "SELECT count(*) FROM attribute_options").Scan(&count); err != nil || count != 1 {
		t.Errorf("%d options left, want 1 (%v)", count, err)
	}

	// Самый большой допустимый атрибут помещается в запрос.
	options := make([]string, catalog.MaxOptions)
	for i := range options {
		name := strings.Repeat("ҷ", 96) + fmt.Sprintf("%04d", i)
		options[i] = `{"id":"` + missingID + `","name_ru":"` + name + `","name_tg":"` + name + `"}`
	}
	big := `{"type":"select","name_ru":"Большой","options":[` + strings.Join(options, ",") + `]}`
	if created := addAttribute(t, s, token, s.a, category, strings.ReplaceAll(big, `"id":"`+missingID+`",`, "")); len(created.Options) != catalog.MaxOptions {
		t.Errorf("%d options", len(created.Options))
	}
	expect(t, s.call(t, token, "POST", attributesPath(s.a, category), big), 400, `{"code":"invalid_options"}`)
}

func TestAttributeLimits(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	root := addCategory(t, s, token, s.a, "Корень", "")
	leaf := addCategory(t, s, token, s.a, "Лист", root)
	outside := addCategory(t, s, token, s.a, "Вне", "")
	fill := func(category, prefix string, count int) {
		s.exec(t, `INSERT INTO attributes (tenant_id, category_id, type, name_ru, name_tg, unit_ru, unit_tg, decimals, required, filterable, on_card, position)
			SELECT $1, $2, 'text', $3 || i, '', '', '', 0, false, false, false, 0 FROM generate_series(1, $4::int) i`, s.a, category, prefix, count)
	}
	const limit = `{"code":"attribute_limit_reached"}`
	fill(root, "r", 20)
	fill(leaf, "l", catalog.MaxSchema-21)

	// Параллельные добавления в корень и лист не превышают лимит одного товара.
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			s.call(t, token, "POST", attributesPath(s.a, []string{root, leaf}[i%2]), text(fmt.Sprintf("p%d", i)))
		})
	}
	wg.Wait()
	if names := schemaNames(t, s, token, s.a, leaf); strings.Count(names, ",")+1 != catalog.MaxSchema {
		t.Errorf("%d attributes, want %d", strings.Count(names, ",")+1, catalog.MaxSchema)
	}
	expect(t, s.call(t, token, "POST", attributesPath(s.a, root), text("last")), 403, limit)
	expect(t, s.call(t, token, "POST", attributesPath(s.a, leaf), text("last")), 403, limit)
	addAttribute(t, s, token, s.a, outside, text("Свой"))
	// Перенос тоже не может превысить лимит.
	expect(t, s.call(t, token, "PUT", categoriesPath(s.a)+"/"+outside, categoryBody("Вне", "", leaf)), 403, limit)

	// Лимит магазина: оставшееся место занимают другие категории.
	s.exec(t, `INSERT INTO categories (tenant_id, number, name_ru) SELECT $1, 1000 + i, 'c' || i FROM generate_series(1, 100) i`, s.a)
	s.exec(t, `INSERT INTO attributes (tenant_id, category_id, type, name_ru, name_tg, unit_ru, unit_tg, decimals, required, filterable, on_card, position)
		SELECT $1, c.id, 'text', 'n' || i, '', '', '', 0, false, false, false, 0
		FROM generate_series(1, 10) i, categories c WHERE c.name_ru LIKE 'c%' LIMIT $2`, s.a, catalog.MaxAttributes-catalog.MaxSchema-2)
	addAttribute(t, s, token, s.a, outside, text("Последний"))
	expect(t, s.call(t, token, "POST", attributesPath(s.a, outside), text("Лишний")), 403, limit)
}

// Одинаковое название одновременно в корне и листе: победит только один.
func TestParallelAttributeNames(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	root := addCategory(t, s, token, s.a, "Корень", "")
	leaf := addCategory(t, s, token, s.a, "Лист", root)
	for i := range 10 {
		var wg sync.WaitGroup
		for _, category := range []string{root, leaf} {
			wg.Go(func() { s.call(t, token, "POST", attributesPath(s.a, category), text(fmt.Sprintf("n%d", i))) })
		}
		wg.Wait()
	}
	if names := schemaNames(t, s, token, s.a, leaf); strings.Count(names, ",") != 9 {
		t.Errorf("attributes = %s, want 10 different", names)
	}
}
