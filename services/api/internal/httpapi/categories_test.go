package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/catalog"
)

func categoriesPath(storeID string) string { return "/admin/stores/" + storeID + "/categories" }

// categoryBody - тело запроса, parent - ID или пустая строка.
func categoryBody(nameRU, nameTG, parent string) string {
	body := map[string]any{"name_ru": nameRU, "name_tg": nameTG, "parent_id": nil}
	if parent != "" {
		body["parent_id"] = parent
	}
	encoded, _ := json.Marshal(body)
	return string(encoded)
}

func categoryJSON(id, nameRU, nameTG, parent string) string {
	if parent == "" {
		parent = "null"
	} else {
		parent = `"` + parent + `"`
	}
	return `{"id":"` + id + `","parent_id":` + parent + `,"name_ru":"` + nameRU + `","name_tg":"` + nameTG + `","image":null}`
}

func addCategory(t *testing.T, s *shop, token, storeID, name, parent string) string {
	t.Helper()
	rec := s.call(t, token, "POST", categoriesPath(storeID), categoryBody(name, "", parent))
	var created struct{ ID string }
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || rec.Code != 201 {
		t.Fatalf("create %s = %d %s", name, rec.Code, rec.Body)
	}
	return created.ID
}

func expectCategories(t *testing.T, s *shop, token, storeID string, want ...string) {
	t.Helper()
	expect(t, s.call(t, token, "GET", categoriesPath(storeID), ""), 200, `{"categories":[`+strings.Join(want, ",")+`]}`)
}

func TestCategoryFlow(t *testing.T) {
	s := newShop(t)
	token, path := s.member(t, s.a, "owner"), categoriesPath(s.a)
	expectCategories(t, s, token, s.a)

	rec := s.call(t, token, "POST", path, categoryBody("  Цемент ", " Семент ", ""))
	var cement struct{ ID string }
	if err := json.Unmarshal(rec.Body.Bytes(), &cement); err != nil {
		t.Fatal(err)
	}
	expect(t, rec, 201, categoryJSON(cement.ID, "Цемент", "Семент", ""))
	white := addCategory(t, s, token, s.a, "Белый", cement.ID)
	expectCategories(t, s, token, s.a, categoryJSON(white, "Белый", "", cement.ID), categoryJSON(cement.ID, "Цемент", "Семент", ""))

	// Категория с подкатегориями не удаляется, а после их переезда - удаляется.
	expect(t, s.call(t, token, "DELETE", path+"/"+cement.ID, ""), 409, `{"code":"category_not_empty"}`)
	want := categoryJSON(white, "Белый цемент", "Сементи сафед", "")
	for range 2 { // повтор ничего не меняет и не попадает в лог
		expect(t, s.call(t, token, "PUT", path+"/"+white, categoryBody("Белый цемент", "Сементи сафед", "")), 200, want)
	}
	expect(t, s.call(t, token, "DELETE", path+"/"+cement.ID, ""), 204, "")
	expect(t, s.call(t, token, "DELETE", path+"/"+cement.ID, ""), 404, notFound)
	expect(t, s.call(t, token, "PUT", path+"/"+cement.ID, categoryBody("x", "", "")), 404, notFound)
	expectCategories(t, s, token, s.a, want)

	log := auditLog(t, s.db)[1:]
	const user = "+992918000001 "
	for i, entry := range []string{
		user + "category.create store-a " + cement.ID + ` {"name_ru": {"new": "Цемент"}, "name_tg": {"new": "Семент"}, "parent_id": {"new": null}}`,
		user + "category.create store-a " + white + ` {"name_ru": {"new": "Белый"}, "name_tg": {"new": ""}, "parent_id": {"new": "` + cement.ID + `"}}`,
		user + "category.update store-a " + white + ` {"name_ru": {"new": "Белый цемент", "old": "Белый"}, "name_tg": {"new": "Сементи сафед", "old": ""}, "parent_id": {"new": null, "old": "` + cement.ID + `"}}`,
		user + "category.delete store-a " + cement.ID + ` {"name_ru": {"new": null, "old": "Цемент"}, "name_tg": {"new": null, "old": "Семент"}, "parent_id": {"new": null, "old": null}}`,
	} {
		if len(log) != 4 || log[i] != entry {
			t.Fatalf("audit log:\n%s\nwant entry %d:\n%s", strings.Join(log, "\n"), i, entry)
		}
	}
}

func TestCategoryRoles(t *testing.T) {
	s := newShop(t)
	owner := s.member(t, s.a, "owner")
	id := addCategory(t, s, owner, s.a, "Цемент", "")
	for role, canEdit := range map[string]bool{"admin": true, "catalog_manager": true, "manager": false, "analyst": false} {
		token := s.member(t, s.a, role)
		expectCategories(t, s, token, s.a, categoryJSON(id, "Цемент", "", ""))
		for _, rec := range []*httptest.ResponseRecorder{
			s.call(t, token, "POST", categoriesPath(s.a), categoryBody(role, "", "")),
			s.call(t, token, "PUT", categoriesPath(s.a)+"/"+id, categoryBody("Цемент", "", "")),
			s.call(t, token, "DELETE", categoriesPath(s.a)+"/00000000-0000-7000-8000-000000000000", ""),
		} {
			if (rec.Code != 403) != canEdit {
				t.Errorf("%s = %d %s", role, rec.Code, rec.Body)
			}
		}
		s.exec(t, "DELETE FROM categories WHERE id <> $1", id)
	}
	s.exec(t, "UPDATE stores SET status = 'suspended'")
	expect(t, s.call(t, owner, "POST", categoriesPath(s.a), categoryBody("x", "", "")), 403, `{"code":"store_inactive"}`)
}

// Критерий этапа 4: категорию магазина B нельзя увидеть, изменить, удалить или
// указать родителем, даже если пользователь состоит в обоих магазинах.
func TestForeignCategory(t *testing.T) {
	s := newShop(t)
	ownerA, ownerB := s.member(t, s.a, "owner"), s.member(t, s.b, "owner")
	foreign := addCategory(t, s, ownerB, s.b, "Чужая", "")
	s.exec(t, "INSERT INTO store_members SELECT $1, user_id, 'owner' FROM store_members WHERE tenant_id = $2", s.b, s.a)

	path := categoriesPath(s.a)
	expectCategories(t, s, ownerA, s.a)
	for _, id := range []string{foreign, "x", "00000000-0000-7000-8000-000000000000"} {
		expect(t, s.call(t, ownerA, "PUT", path+"/"+id, categoryBody("Взлом", "", "")), 404, notFound)
		expect(t, s.call(t, ownerA, "DELETE", path+"/"+id, ""), 404, notFound)
		expect(t, s.call(t, ownerA, "POST", path, categoryBody("Моя", "", id)), 400, `{"code":"invalid_parent"}`)
	}
	expectCategories(t, s, ownerB, s.b, categoryJSON(foreign, "Чужая", "", ""))
	expectCategories(t, s, ownerA, s.a)
}

func TestCategoryTree(t *testing.T) {
	s := newShop(t)
	token, path := s.member(t, s.a, "owner"), categoriesPath(s.a)
	one := addCategory(t, s, token, s.a, "1", "")
	two := addCategory(t, s, token, s.a, "2", one)
	three := addCategory(t, s, token, s.a, "3", two)
	other := addCategory(t, s, token, s.a, "Другая", "")
	for _, tc := range []struct{ method, path, name, parent, code string }{
		{"POST", path, "4", three, "category_too_deep"},
		{"PUT", path + "/" + one, "1", other, "category_too_deep"}, // вместе с ней переехали бы ещё два уровня
		{"PUT", path + "/" + one, "1", one, "invalid_parent"},
		{"PUT", path + "/" + one, "1", two, "invalid_parent"},
		{"PUT", path + "/" + one, "1", three, "invalid_parent"},
	} {
		expect(t, s.call(t, token, tc.method, tc.path, categoryBody(tc.name, "", tc.parent)), 400, `{"code":"`+tc.code+`"}`)
	}
	// Два уровня под другую категорию помещаются.
	expect(t, s.call(t, token, "PUT", path+"/"+two, categoryBody("2", "", other)), 200, categoryJSON(two, "2", "", other))
}

func TestCategoryValidation(t *testing.T) {
	s := newShop(t)
	token, path := s.member(t, s.a, "owner"), categoriesPath(s.a)
	first := addCategory(t, s, token, s.a, "Цемент", "")
	second := addCategory(t, s, token, s.a, "Краска", "")
	long := strings.Repeat("ҷ", 101)
	for _, tc := range []struct {
		body   string
		status int
		code   string
	}{
		{categoryBody(" ", "Семент", ""), 400, "invalid_name"},
		{categoryBody(long, "", ""), 400, "invalid_name"},
		{categoryBody("Гипс", long, ""), 400, "invalid_name_tg"},
		{categoryBody("Гипс", "a\nb", ""), 400, "invalid_name_tg"},
		{categoryBody("Гипс", "", "x"), 400, "invalid_parent"},
		{`{"name_ru":"Гипс","parent_id":""}`, 400, "invalid_parent"},
		{categoryBody("ЦЕМЕНТ", "", ""), 409, "category_exists"},
		{`{"name_ru":"Гипс","tenant_id":"` + s.b + `"}`, 400, "invalid_request"},
	} {
		expect(t, s.call(t, token, "POST", path, tc.body), tc.status, `{"code":"`+tc.code+`"}`)
		expect(t, s.call(t, token, "PUT", path+"/"+second, tc.body), tc.status, `{"code":"`+tc.code+`"}`)
	}
	// В другом разделе то же название допустимо, регистр своего названия менять можно.
	addCategory(t, s, token, s.a, "Цемент", second)
	expect(t, s.call(t, token, "PUT", path+"/"+first, categoryBody("ЦЕМЕНТ", "", "")), 200, categoryJSON(first, "ЦЕМЕНТ", "", ""))
}

// Встречные перестановки не создают цикл, а параллельные добавления не
// превышают лимит.
func TestParallelCategoryChanges(t *testing.T) {
	s := newShop(t)
	token, path := s.member(t, s.a, "owner"), categoriesPath(s.a)
	for i := range 10 {
		a := addCategory(t, s, token, s.a, fmt.Sprintf("a%d", i), "")
		b := addCategory(t, s, token, s.a, fmt.Sprintf("b%d", i), "")
		var wg sync.WaitGroup
		wg.Go(func() { s.call(t, token, "PUT", path+"/"+a, categoryBody(fmt.Sprintf("a%d", i), "", b)) })
		wg.Go(func() { s.call(t, token, "PUT", path+"/"+b, categoryBody(fmt.Sprintf("b%d", i), "", a)) })
		wg.Wait()
	}
	var roots int
	if err := s.db.Owner.QueryRow(t.Context(), "SELECT count(*) FROM categories WHERE parent_id IS NULL").Scan(&roots); err != nil || roots != 10 {
		t.Errorf("%d root categories, want 10 (%v)", roots, err)
	}

	s.exec(t, "INSERT INTO categories (tenant_id, number, name_ru) SELECT $1, 1000 + i, 'n' || i FROM generate_series(1, $2::int) i", s.a, catalog.MaxCategories-20-2)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() { s.call(t, token, "POST", path, categoryBody(fmt.Sprintf("p%d", i), "", "")) })
	}
	wg.Wait()
	expect(t, s.call(t, token, "POST", path, categoryBody("last", "", "")), 403, `{"code":"category_limit_reached"}`)
	var count int
	if err := s.db.Owner.QueryRow(t.Context(), "SELECT count(*) FROM categories").Scan(&count); err != nil || count != catalog.MaxCategories {
		t.Errorf("%d categories, want %d (%v)", count, catalog.MaxCategories, err)
	}
}

type brokenCatalog struct{}

func (brokenCatalog) Categories(context.Context, pgtype.UUID) ([]catalog.Category, error) {
	return nil, errors.New("secret details")
}

func (brokenCatalog) CreateCategory(context.Context, pgtype.UUID, pgtype.UUID, catalog.CategoryInput) (catalog.Category, error) {
	return catalog.Category{}, errors.New("secret details")
}

func (brokenCatalog) UpdateCategory(context.Context, pgtype.UUID, pgtype.UUID, pgtype.UUID, catalog.CategoryInput) (catalog.Category, error) {
	return catalog.Category{}, errors.New("secret details")
}

func (brokenCatalog) DeleteCategory(context.Context, pgtype.UUID, pgtype.UUID, pgtype.UUID) error {
	return errors.New("secret details")
}

func (brokenCatalog) ApplyTemplate(context.Context, pgtype.UUID, pgtype.UUID, string) error {
	return errors.New("secret details")
}

func (brokenCatalog) Schema(context.Context, pgtype.UUID, pgtype.UUID) ([]catalog.Attribute, error) {
	return nil, errors.New("secret details")
}

func (brokenCatalog) CreateAttribute(context.Context, pgtype.UUID, pgtype.UUID, pgtype.UUID, catalog.AttributeType, catalog.AttributeInput) (catalog.Attribute, error) {
	return catalog.Attribute{}, errors.New("secret details")
}

func (brokenCatalog) UpdateAttribute(context.Context, pgtype.UUID, pgtype.UUID, pgtype.UUID, catalog.AttributeInput) (catalog.Attribute, error) {
	return catalog.Attribute{}, errors.New("secret details")
}

func (brokenCatalog) DeleteAttribute(context.Context, pgtype.UUID, pgtype.UUID, pgtype.UUID) error {
	return errors.New("secret details")
}

func (brokenCatalog) PublicProduct(context.Context, pgtype.UUID, int32) (catalog.PublicProduct, error) {
	return catalog.PublicProduct{}, errors.New("connection refused")
}

func (brokenCatalog) SaleProducts(context.Context, pgtype.UUID) ([]catalog.ProductName, error) {
	return nil, errors.New("secret details")
}

func (brokenCatalog) PublicCategories(context.Context, pgtype.UUID) ([]catalog.PublicCategory, error) {
	return nil, errors.New("secret details")
}

func (brokenCatalog) Listing(context.Context, pgtype.UUID, catalog.ListingQuery) (catalog.Listing, error) {
	return catalog.Listing{}, errors.New("secret details")
}

func (brokenCatalog) Products(context.Context, pgtype.UUID, catalog.ProductFilter) ([]catalog.Product, bool, error) {
	return nil, false, errors.New("secret details")
}

func (brokenCatalog) Product(context.Context, pgtype.UUID, pgtype.UUID) (catalog.Product, error) {
	return catalog.Product{}, errors.New("secret details")
}

func (brokenCatalog) CreateProduct(context.Context, pgtype.UUID, pgtype.UUID, catalog.ProductInput) (catalog.Product, error) {
	return catalog.Product{}, errors.New("secret details")
}

func (brokenCatalog) UpdateProduct(context.Context, pgtype.UUID, pgtype.UUID, pgtype.UUID, int, catalog.ProductInput) (catalog.Product, error) {
	return catalog.Product{}, errors.New("secret details")
}

func (brokenCatalog) DeleteProduct(context.Context, pgtype.UUID, pgtype.UUID, pgtype.UUID) error {
	return errors.New("secret details")
}

func TestCatalogDatabaseError(t *testing.T) {
	const id, internal = "00000000-0000-7000-8000-000000000000", `{"code":"internal"}`
	s := &shop{router: NewRouter(Deps{
		Sessions: stubSessions{}, StoreAdmin: brokenStoreAdmin{getWorks: true}, Catalog: brokenCatalog{}, InternalKey: testInternalKey,
	})}
	expect(t, s.call(t, "good", "GET", categoriesPath(id), ""), 500, internal)
	expect(t, s.call(t, "good", "POST", categoriesPath(id), categoryBody("x", "", "")), 500, internal)
	expect(t, s.call(t, "good", "PUT", categoriesPath(id)+"/"+id, categoryBody("x", "", "")), 500, internal)
	expect(t, s.call(t, "good", "DELETE", categoriesPath(id)+"/"+id, ""), 500, internal)
	expect(t, s.call(t, "good", "POST", templatePath(id), `{"template":"building"}`), 500, internal)
	expect(t, s.call(t, "good", "GET", attributesPath(id, id), ""), 500, internal)
	expect(t, s.call(t, "good", "POST", attributesPath(id, id), `{"type":"text","name_ru":"x"}`), 500, internal)
	expect(t, s.call(t, "good", "PUT", attributePath(id, id), `{"name_ru":"x"}`), 500, internal)
	expect(t, s.call(t, "good", "DELETE", attributePath(id, id), ""), 500, internal)
	expect(t, s.call(t, "good", "GET", productsPath(id), ""), 500, internal)
	expect(t, s.call(t, "good", "POST", productsPath(id), productBody(id, nil)), 500, internal)
	expect(t, s.call(t, "good", "GET", productsPath(id)+"/"+id, ""), 500, internal)
	expect(t, s.call(t, "good", "PUT", productsPath(id)+"/"+id, productBody(id, fields{"version": 1})), 500, internal)
	expect(t, s.call(t, "good", "DELETE", productsPath(id)+"/"+id, ""), 500, internal)
}
