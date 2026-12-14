package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
)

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
	router := NewRouter(Deps{DB: db.App, Stores: db.App, InternalKey: testInternalKey})

	t.Run("published", func(t *testing.T) {
		rec := request(t, router, http.MethodGet, "/public/stores/open-store")
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if got, want := strings.TrimSpace(rec.Body.String()), `{"slug":"open-store","name":"Стройбозор"}`; got != want {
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

type brokenStores struct{}

func (brokenStores) GetPublicStoreBySlug(context.Context, string) (queries.GetPublicStoreBySlugRow, error) {
	return queries.GetPublicStoreBySlugRow{}, errors.New("secret connection details")
}

func TestPublicStoreDatabaseError(t *testing.T) {
	router := NewRouter(Deps{DB: fakeDatabase{}, Stores: brokenStores{}, InternalKey: testInternalKey})
	rec := request(t, router, http.MethodGet, "/public/stores/open-store")
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if got, want := strings.TrimSpace(rec.Body.String()), `{"code":"internal"}`; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}
