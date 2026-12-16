package httpapi

import (
	"context"
	"crypto/sha256"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
)

const noContacts = `"phone":"","pickup":null,"delivery":null,"currency":"TJS",` + defaultBranding + `,"preview":false}`

func TestPublicStore(t *testing.T) {
	db := testdb.New(t)
	_, err := db.Owner.Exec(t.Context(), `
		INSERT INTO stores (slug, name, status, published_at) VALUES
			('open-store',   'Стройбозор', 'active',             now()),
			('draft-store',  'x',          'active',             NULL),
			('future-store', 'x',          'active',             now() + interval '1 day'),
			('suspended',    'x',          'suspended',          now()),
			('requested',    'x',          'deletion_requested', now()),
			('scheduled',    'x',          'deletion_scheduled', now()),
			('deleted',      'x',          'deleted',            now())`)
	if err != nil {
		t.Fatal(err)
	}
	router := NewRouter(Deps{DB: db.App, Stores: db.App, StoreAdmin: store.NewService(db.App), InternalKey: testInternalKey})

	t.Run("published", func(t *testing.T) {
		rec := request(t, router, http.MethodGet, "/public/stores/open-store")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if got, want := strings.TrimSpace(rec.Body.String()), `{"slug":"open-store","name":"Стройбозор",`+noContacts; got != want {
			t.Errorf("body = %s, want %s", got, want)
		}
	})

	// Причину отказа по ответу определить нельзя.
	for _, slug := range []string{
		"unknown-store", "draft-store", "future-store", "suspended",
		"requested", "scheduled", "deleted",
		"Open-Store", "ab", "open-store%00", "%27%20OR%201=1", strings.Repeat("a", 500),
	} {
		t.Run("hidden "+slug[:min(len(slug), 20)], func(t *testing.T) {
			rec := request(t, router, http.MethodGet, "/public/stores/"+slug)
			if rec.Code != http.StatusNotFound {
				t.Errorf("status = %d, want 404", rec.Code)
			}
			if got, want := strings.TrimSpace(rec.Body.String()), `{"code":"not_found"}`; got != want {
				t.Errorf("body = %s, want %s", got, want)
			}
		})
	}
}

// Покупатель видит контакты только этого магазина и только включённые способы.
func TestPublicStoreContacts(t *testing.T) {
	s := newShop(t)
	s.exec(t, "UPDATE stores SET published_at = now()")
	s.exec(t, `
		INSERT INTO store_checkout (tenant_id, phone, pickup_enabled, pickup_address_ru, pickup_address_tg,
			delivery_enabled, delivery_price_minor, currency_code, delivery_terms_ru, delivery_terms_tg)
		VALUES ($1, '+992372210000', true, 'Рудаки, 1', 'Рӯдакӣ, 1', true, 1550, 'TJS', 'По городу', 'Дар шаҳр')`, s.a)
	get := func(slug string) string {
		t.Helper()
		rec := request(t, s.router, http.MethodGet, "/public/stores/"+slug)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d: %s", rec.Code, rec.Body)
		}
		return strings.TrimSpace(rec.Body.String())
	}
	const (
		head     = `{"slug":"store-a","name":"store-a","phone":"+992372210000",`
		pickup   = `"pickup":{"address_ru":"Рудаки, 1","address_tg":"Рӯдакӣ, 1"},`
		delivery = `"delivery":{"price":"15.50","terms_ru":"По городу","terms_tg":"Дар шаҳр"},`
		tail     = `"currency":"TJS",` + defaultBranding + `,"preview":false}`
	)
	for _, step := range []struct{ change, want string }{
		{"pickup_enabled = true", head + pickup + delivery + tail},
		{"pickup_enabled = false", head + `"pickup":null,` + delivery + tail},
		{"pickup_enabled = true, delivery_enabled = false", head + pickup + `"delivery":null,` + tail},
	} {
		s.exec(t, "UPDATE store_checkout SET "+step.change)
		if got := get("store-a"); got != step.want {
			t.Errorf("%s:\n got %s\nwant %s", step.change, got, step.want)
		}
	}
	if got, want := get("store-b"), `{"slug":"store-b","name":"store-b",`+noContacts; got != want {
		t.Errorf("store-b:\n got %s\nwant %s", got, want)
	}
}

type foundStore struct{}

func (foundStore) GetPublicStoreBySlug(context.Context, string) (queries.GetPublicStoreBySlugRow, error) {
	return queries.GetPublicStoreBySlugRow{Slug: "open-store"}, nil
}

func (foundStore) FindPreviewStore(context.Context, string, [sha256.Size]byte) (queries.GetPublicStoreBySlugRow, error) {
	return queries.GetPublicStoreBySlugRow{}, errors.New("published store must not need a preview")
}

type brokenStores struct{}

func (brokenStores) FindPreviewStore(context.Context, string, [sha256.Size]byte) (queries.GetPublicStoreBySlugRow, error) {
	return queries.GetPublicStoreBySlugRow{}, errors.New("secret connection details")
}

func (brokenStores) GetPublicStoreBySlug(context.Context, string) (queries.GetPublicStoreBySlugRow, error) {
	return queries.GetPublicStoreBySlugRow{}, errors.New("secret connection details")
}

func TestPublicStoreDatabaseError(t *testing.T) {
	for name, stores := range map[string]StoreFinder{"store": brokenStores{}, "contacts": foundStore{}} {
		router := NewRouter(Deps{DB: fakeDatabase{}, Stores: stores, StoreAdmin: brokenStoreAdmin{}, InternalKey: testInternalKey})
		rec := request(t, router, http.MethodGet, "/public/stores/open-store")
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("%s: status = %d, want 500", name, rec.Code)
		}
		if got, want := strings.TrimSpace(rec.Body.String()), `{"code":"internal"}`; got != want {
			t.Errorf("%s: body = %s, want %s", name, got, want)
		}
	}
}
