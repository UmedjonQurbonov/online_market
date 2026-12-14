package httpapi

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

func newStoreBody(slug string) string { return `{"name":"Стройбозор","slug":"` + slug + `"}` }

func TestCreateStore(t *testing.T) {
	s := newShop(t)
	token := s.member(t, "", "")

	// Пробелы и заглавные буквы в адресе исправляются.
	rec := s.call(t, token, "POST", "/admin/stores", newStoreBody(" Stroy-Market "))
	var created storeResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || rec.Code != 201 {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	if created.Slug != "stroy-market" || created.Role != store.Owner || created.Published || created.Status != "active" {
		t.Errorf("store = %+v", created)
	}
	// Ответ на создание совпадает с тем, что хранится в базе.
	expect(t, s.call(t, token, "GET", "/admin/stores/"+created.ID, ""), 200, strings.TrimSpace(rec.Body.String()))
	if rec := s.call(t, token, "PATCH", "/admin/stores/"+created.ID, rename); rec.Code != 200 {
		t.Errorf("owner cannot edit: %d %s", rec.Code, rec.Body)
	}

	// Другим магазин не виден ни в админке, ни покупателям.
	stranger := s.member(t, "", "")
	expect(t, s.call(t, stranger, "GET", "/admin/stores/"+created.ID, ""), 404, notFound)
	if _, err := s.db.App.GetPublicStoreBySlug(t.Context(), "stroy-market"); err == nil {
		t.Error("new store is visible to customers")
	}
}

func TestCreateStoreRejects(t *testing.T) {
	s := newShop(t)
	s.exec(t, "UPDATE stores SET status = 'deleted' WHERE slug = 'store-b'")
	token := s.member(t, "", "")
	for _, tc := range []struct {
		body   string
		status int
		code   string
	}{
		{newStoreBody("store-a"), 409, "slug_taken"},
		{newStoreBody("STORE-A"), 409, "slug_taken"},
		{newStoreBody("store-b"), 409, "slug_taken"}, // адрес удалённого не выдаётся
		{newStoreBody("admin"), 409, "slug_taken"},   // зарезервирован
		{newStoreBody("www"), 409, "slug_taken"},
		{newStoreBody("ab"), 400, "invalid_slug"},
		{newStoreBody(strings.Repeat("a", 41)), 400, "invalid_slug"},
		{newStoreBody("xn--abc"), 400, "invalid_slug"},
		{newStoreBody("-abc"), 400, "invalid_slug"},
		{newStoreBody("a.bc"), 400, "invalid_slug"},
		{newStoreBody("магазин"), 400, "invalid_slug"},
		{`{"name":"x"}`, 400, "invalid_slug"},
		{`{"name":" ","slug":"abc"}`, 400, "invalid_name"},
		{`{"name":"x","slug":"abc","published":true}`, 400, "invalid_request"},
	} {
		expect(t, s.call(t, token, "POST", "/admin/stores", tc.body), tc.status, `{"code":"`+tc.code+`"}`)
	}
	expect(t, s.call(t, token, "GET", "/admin/stores", ""), 200, `{"stores":[]}`)
}

func TestStoreLimit(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "admin") // чужой магазин в лимит не входит

	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() { s.call(t, token, "POST", "/admin/stores", newStoreBody(fmt.Sprintf("shop-%d", i))) })
	}
	wg.Wait()
	var owned int
	if err := s.db.Owner.QueryRow(t.Context(), "SELECT count(*) FROM store_members WHERE role = 'owner'").Scan(&owned); err != nil {
		t.Fatal(err)
	}
	if owned != store.MaxOwned {
		t.Errorf("%d stores created, want %d", owned, store.MaxOwned)
	}
	expect(t, s.call(t, token, "POST", "/admin/stores", newStoreBody("one-more")), 403, `{"code":"store_limit_reached"}`)
	// Лимит личный.
	if rec := s.call(t, s.member(t, "", ""), "POST", "/admin/stores", newStoreBody("one-more")); rec.Code != 201 {
		t.Errorf("another user = %d %s", rec.Code, rec.Body)
	}
}

// Из одновременных запросов с одним адресом проходит один, остальные не
// оставляют магазинов без владельца.
func TestParallelSameSlug(t *testing.T) {
	s := newShop(t)
	var tokens []string
	for range 6 {
		tokens = append(tokens, s.member(t, "", ""))
	}
	codes := make([]int, len(tokens))
	var wg sync.WaitGroup
	for i, token := range tokens {
		wg.Go(func() { codes[i] = s.call(t, token, "POST", "/admin/stores", newStoreBody("same")).Code })
	}
	wg.Wait()
	created := 0
	for _, code := range codes {
		switch code {
		case 201:
			created++
		case 409:
		default:
			t.Errorf("status = %d, want 201 or 409", code)
		}
	}
	if created != 1 {
		t.Errorf("created %d times, want 1", created)
	}
}
