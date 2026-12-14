package httpapi

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

func templatePath(storeID string) string { return "/admin/stores/" + storeID + "/catalog-template" }

func categoryID(t *testing.T, s *shop, token, storeID, name string) string {
	t.Helper()
	var list struct {
		Categories []struct {
			ID     string
			NameRU string `json:"name_ru"`
		}
	}
	if err := json.Unmarshal(s.call(t, token, "GET", categoriesPath(storeID), "").Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	for _, c := range list.Categories {
		if c.NameRU == name {
			return c.ID
		}
	}
	t.Fatalf("no category %s", name)
	return ""
}

func TestApplyTemplate(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	expect(t, s.call(t, token, "POST", templatePath(s.a), `{"template":"building"}`), 204, "")

	// Критерий этапа 4: у цемента есть своя марка и вес всех сухих смесей.
	cement := categoryID(t, s, token, s.a, "Цемент")
	if names := schemaNames(t, s, token, s.a, cement); names != "Вес,Марка" {
		t.Errorf("cement attributes = %s", names)
	}
	if names := schemaNames(t, s, token, s.a, categoryID(t, s, token, s.a, "Трубы")); names != "Длина,Диаметр,Толщина стенки" {
		t.Errorf("pipe attributes = %s", names)
	}
	// Дальше это обычные категории, а повторно шаблон не применяется.
	expect(t, s.call(t, token, "PUT", categoriesPath(s.a)+"/"+cement, categoryBody("Мой цемент", "", "")), 200, categoryJSON(cement, "Мой цемент", "", ""))
	expect(t, s.call(t, token, "POST", templatePath(s.a), `{"template":"clothing"}`), 409, `{"code":"catalog_not_empty"}`)

	counts := map[string]int{}
	for _, entry := range auditLog(t, s.db)[1:] {
		counts[strings.Fields(entry)[1]]++
	}
	var categories, attributes int
	if err := s.db.Owner.QueryRow(t.Context(), "SELECT (SELECT count(*) FROM categories), (SELECT count(*) FROM attributes)").Scan(&categories, &attributes); err != nil {
		t.Fatal(err)
	}
	if counts["template.apply"] != 1 || counts["category.create"] != categories || counts["attribute.create"] != attributes {
		t.Errorf("audit = %v, want %d categories and %d attributes", counts, categories, attributes)
	}
	// Второй магазин не задет.
	expectCategories(t, s, s.member(t, s.b, "owner"), s.b)
}

// Каждый шаблон из контракта существует в Go и записывается в базу.
func TestEveryContractTemplate(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromFile("../../openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	names := doc.Components.Schemas["ApplyTemplateRequest"].Value.Properties["template"].Value.Enum
	if len(names) == 0 {
		t.Fatal("no templates in the contract")
	}
	for _, name := range names {
		s := newShop(t)
		token := s.member(t, s.a, "owner")
		expect(t, s.call(t, token, "POST", templatePath(s.a), `{"template":"`+name.(string)+`"}`), 204, "")
	}
}

func TestTemplateIsRejected(t *testing.T) {
	s := newShop(t)
	owner := s.member(t, s.a, "owner")
	const body = `{"template":"building"}`
	expect(t, s.call(t, owner, "POST", templatePath(s.a), `{"template":"food"}`), 400, `{"code":"invalid_template"}`)
	expect(t, s.call(t, owner, "POST", templatePath(s.a), `{}`), 400, `{"code":"invalid_template"}`)
	expect(t, s.call(t, owner, "POST", templatePath(s.b), body), 404, notFound)
	for _, role := range []string{"manager", "analyst"} {
		expect(t, s.call(t, s.member(t, s.a, role), "POST", templatePath(s.a), body), 403, `{"code":"forbidden"}`)
	}
	expectCategories(t, s, owner, s.a)

	// Сбой посередине не оставляет половину каталога.
	s.exec(t, "REVOKE INSERT ON attribute_options FROM market_app")
	s.exec(t, "REVOKE INSERT (id, tenant_id, attribute_id, name_ru, name_tg, position) ON attribute_options FROM market_app")
	expect(t, s.call(t, owner, "POST", templatePath(s.a), body), 500, `{"code":"internal"}`)
	expectCategories(t, s, owner, s.a)
}

// Двойное нажатие применяет шаблон один раз.
func TestParallelTemplates(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	codes := make([]int, 4)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() { codes[i] = s.call(t, token, "POST", templatePath(s.a), `{"template":"clothing"}`).Code })
	}
	wg.Wait()
	applied := 0
	for _, code := range codes {
		if code == 204 {
			applied++
		} else if code != 409 {
			t.Errorf("status = %d", code)
		}
	}
	if applied != 1 {
		t.Errorf("applied %d times", applied)
	}
}
