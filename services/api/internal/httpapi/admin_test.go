package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/catalog"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/files"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/images"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/order"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/photos"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/session"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/stock"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
)

const (
	notFound  = `{"code":"not_found"}`
	forbidden = `{"code":"forbidden"}`
	rename    = `{"name":"Новое имя"}`
)

// shop - магазины A и B и вход под разными пользователями через настоящую базу.
type shop struct {
	db       testdb.DB
	router   http.Handler
	sessions *session.Service
	a, b     string // ID магазинов, оба не опубликованы
	phones   int
	files    string // каталог локального хранилища
}

func newShop(t *testing.T) *shop {
	t.Helper()
	db := testdb.New(t)
	s := &shop{db: db, sessions: session.NewService(db.App, session.User), files: t.TempDir()}
	storage, err := files.NewLocal(s.files, "/files/")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { storage.Close() })
	photoService := photos.NewService(db.App, storage, images.NewProcessor(2))
	s.router = NewRouter(Deps{
		DB: db.App, Stores: db.App, Orders: order.NewService(db.App, 1000), Sessions: s.sessions, StoreAdmin: store.NewService(db.App),
		Catalog: catalog.NewService(db.App, catalog.WithImageFiles(photoService)), Stock: stock.NewService(db.App),
		Photos: photoService, Files: storage, InternalKey: testInternalKey,
	})
	for slug, id := range map[string]*string{"store-a": &s.a, "store-b": &s.b} {
		err := db.Owner.QueryRow(t.Context(), "INSERT INTO stores (slug, name) VALUES ($1, $1) RETURNING id::text", slug).Scan(id)
		if err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func (s *shop) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := s.db.Owner.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// member создаёт пользователя с ролью в магазине и возвращает токен сессии.
func (s *shop) member(t *testing.T, storeID, role string) string {
	t.Helper()
	s.phones++
	created, err := s.sessions.Create(t.Context(), "+99291800000"+string(rune('0'+s.phones)))
	if err != nil {
		t.Fatal(err)
	}
	if storeID != "" {
		s.exec(t, `
			INSERT INTO store_members (tenant_id, user_id, role)
			SELECT $1, user_id, $2 FROM sessions ORDER BY created_at DESC LIMIT 1`, storeID, role)
	}
	return created.Token
}

func (s *shop) call(t *testing.T, token, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := newRequest(method, path, body, testInternalKey)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set(csrfHeader, session.CSRFToken(token))
	return do(t, s.router, req)
}

func (s *shop) names(t *testing.T) string {
	t.Helper()
	var names string
	if err := s.db.Owner.QueryRow(t.Context(), "SELECT string_agg(name, ',' ORDER BY slug) FROM stores").Scan(&names); err != nil {
		t.Fatal(err)
	}
	return names
}

// Критерий этапа 3: analyst получает 403 на изменение настроек, owner - успех.
func TestRolesOnStoreSettings(t *testing.T) {
	s := newShop(t)
	for role, canEdit := range map[string]bool{
		"owner": true, "admin": true, "manager": false, "catalog_manager": false, "analyst": false,
	} {
		t.Run(role, func(t *testing.T) {
			s.exec(t, "UPDATE stores SET name = slug")
			token := s.member(t, s.a, role)
			permissions := `["stats.view","store.view"]`
			if canEdit {
				permissions = `["catalog.edit","orders.manage","settings.edit","stats.view","store.view"]`
			} else if role == "manager" {
				permissions = `["orders.manage","stats.view","store.view"]`
			} else if role == "catalog_manager" {
				permissions = `["catalog.edit","store.view"]`
			}
			want := func(name string) string {
				return `{"id":"` + s.a + `","slug":"store-a","name":"` + name + `","status":"active","published":false,"role":"` + role + `","permissions":` + permissions + `}`
			}
			expect(t, s.call(t, token, "GET", "/admin/stores/"+s.a, ""), 200, want("store-a"))
			if canEdit {
				expect(t, s.call(t, token, "PATCH", "/admin/stores/"+s.a, rename), 200, want("Новое имя"))
				if got := s.names(t); got != "Новое имя,store-b" {
					t.Errorf("names = %q", got)
				}
			} else {
				expect(t, s.call(t, token, "PATCH", "/admin/stores/"+s.a, rename), 403, forbidden)
				if got := s.names(t); got != "store-a,store-b" {
					t.Errorf("names = %q", got)
				}
			}
		})
	}
}

// Чужой, несуществующий и неверный ID неразличимы. Новые маршруты магазина
// проверяются автоматически.
func TestForeignStoreIsNotFound(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.b, "owner")
	checked := 0
	for path, item := range loadContract(t).Paths.Map() {
		if !strings.HasPrefix(path, "/admin/stores/{storeId}") {
			continue
		}
		for method := range item.Operations() {
			checked++
			for _, id := range []string{
				s.a, "00000000-0000-7000-8000-000000000000", "x", "%27%20OR%201=1", s.b + "0",
			} {
				url := strings.NewReplacer("{storeId}", id, "{", "", "}", "").Replace(path)
				expect(t, s.call(t, token, method, url, rename), 404, notFound)
			}
		}
	}
	if checked < 2 {
		t.Fatalf("checked %d routes", checked)
	}
	if got := s.names(t); got != "store-a,store-b" {
		t.Errorf("names = %q", got)
	}
}

func TestListStores(t *testing.T) {
	s := newShop(t)
	list := func(token string) []storeResponse {
		t.Helper()
		rec := s.call(t, token, "GET", "/admin/stores", "")
		var body storeListResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != 200 {
			t.Fatalf("list = %d %s", rec.Code, rec.Body)
		}
		return body.Stores
	}
	expect(t, s.call(t, s.member(t, "", ""), "GET", "/admin/stores", ""), 200, `{"stores":[]}`)

	// Опубликованный магазин B виден покупателям, но в список A не попадает.
	s.exec(t, "UPDATE stores SET published_at = now() WHERE slug = 'store-b'")
	token := s.member(t, s.a, "manager")
	if got := list(token); len(got) != 1 || got[0].ID != s.a || got[0].Role != store.Manager || got[0].Published {
		t.Errorf("stores = %+v", got)
	}
	// В разных магазинах у человека разные роли.
	s.exec(t, "INSERT INTO store_members SELECT $1, user_id, 'owner' FROM store_members WHERE role = 'manager'", s.b)
	if got := list(token); len(got) != 2 {
		t.Errorf("stores = %+v", got)
	}
	expect(t, s.call(t, token, "PATCH", "/admin/stores/"+s.a, rename), 403, forbidden)
	if rec := s.call(t, token, "PATCH", "/admin/stores/"+s.b, rename); rec.Code != 200 {
		t.Errorf("own store = %d %s", rec.Code, rec.Body)
	}
}

// Отзыв доступа действует со следующего запроса, без повторного входа.
func TestRemovedMemberLosesAccess(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	s.exec(t, "UPDATE store_members SET role = 'analyst'")
	expect(t, s.call(t, token, "PATCH", "/admin/stores/"+s.a, rename), 403, forbidden)
	s.exec(t, "DELETE FROM store_members")
	expect(t, s.call(t, token, "GET", "/admin/stores/"+s.a, ""), 404, notFound)
	expect(t, s.call(t, token, "GET", "/admin/stores", ""), 200, `{"stores":[]}`)
}

func TestInactiveStore(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	for _, status := range []string{"suspended", "deletion_requested", "deletion_scheduled"} {
		s.exec(t, "UPDATE stores SET status = $1", status)
		if rec := s.call(t, token, "GET", "/admin/stores/"+s.a, ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), status) {
			t.Errorf("%s: view = %d %s", status, rec.Code, rec.Body)
		}
		expect(t, s.call(t, token, "PATCH", "/admin/stores/"+s.a, rename), 403, `{"code":"store_inactive"}`)
	}
	s.exec(t, "UPDATE stores SET status = 'deleted'")
	expect(t, s.call(t, token, "GET", "/admin/stores/"+s.a, ""), 404, notFound)
	expect(t, s.call(t, token, "GET", "/admin/stores", ""), 200, `{"stores":[]}`)
}

func TestStoreNameValidation(t *testing.T) {
	s := newShop(t)
	token := s.member(t, s.a, "owner")
	path := "/admin/stores/" + s.a
	for body, code := range map[string]string{
		`{"name":""}`:             "invalid_name",
		`{"name":"  \t "}`:        "invalid_name",
		"{\"name\":\"\xcd\xee\"}": "invalid_name", // не UTF-8
		`{}`:                      "invalid_name",
		`{"name":"a\u0000b"}`:     "invalid_name",
		`{"name":"a\nb"}`:         "invalid_name",
		`{"name":"` + strings.Repeat("я", 101) + `"}`:  "invalid_name",
		`{"name":"x","status":"active"}`:               "invalid_request",
		`{"name":"x","tenant_id":"` + s.b + `"}`:       "invalid_request",
		`{"name":"` + strings.Repeat("a", 5000) + `"}`: "invalid_request",
	} {
		expect(t, s.call(t, token, "PATCH", path, body), 400, `{"code":"`+code+`"}`)
	}
	longest := strings.Repeat("ҷ", 100)
	if rec := s.call(t, token, "PATCH", path, `{"name":"  `+longest+` "}`); rec.Code != 200 {
		t.Errorf("100 letters = %d %s", rec.Code, rec.Body)
	}
	if got := s.names(t); got != longest+",store-b" {
		t.Errorf("names = %q", got)
	}
}

// brokenStoreAdmin отказывает, как недоступная база.
type brokenStoreAdmin struct{ getWorks bool }

func (brokenStoreAdmin) SetSale(context.Context, pgtype.UUID, pgtype.UUID, *time.Time) (store.Branding, error) {
	return store.Branding{}, errors.New("secret details")
}

func (brokenStoreAdmin) List(context.Context, pgtype.UUID) ([]store.Store, error) {
	return nil, errors.New("secret details")
}

func (b brokenStoreAdmin) Get(context.Context, pgtype.UUID, pgtype.UUID) (store.Store, error) {
	if b.getWorks {
		return store.Store{Role: store.Owner, Status: store.StatusActive}, nil
	}
	return store.Store{}, errors.New("secret details")
}

func (brokenStoreAdmin) Create(context.Context, pgtype.UUID, string, string) (store.Store, error) {
	return store.Store{}, errors.New("secret details")
}

func (brokenStoreAdmin) Rename(context.Context, pgtype.UUID, pgtype.UUID, string) (string, error) {
	return "", errors.New("secret details")
}

func (brokenStoreAdmin) Checkout(context.Context, pgtype.UUID) (store.CheckoutSettings, error) {
	return store.CheckoutSettings{}, errors.New("secret details")
}

func (brokenStoreAdmin) Storefront(context.Context, pgtype.UUID) (store.Storefront, error) {
	return store.Storefront{}, errors.New("secret details")
}

func (brokenStoreAdmin) SaveColors(context.Context, pgtype.UUID, pgtype.UUID, string, string) (store.Branding, error) {
	return store.Branding{}, errors.New("secret details")
}

func (brokenStoreAdmin) Missing(context.Context, pgtype.UUID) ([]store.Requirement, error) {
	return nil, errors.New("secret details")
}

func (brokenStoreAdmin) SetPublished(context.Context, pgtype.UUID, pgtype.UUID, bool) error {
	return errors.New("secret details")
}

func (brokenStoreAdmin) CreatePreview(context.Context, pgtype.UUID) (string, error) {
	return "", errors.New("secret details")
}

func (brokenStoreAdmin) SaveCheckout(context.Context, pgtype.UUID, pgtype.UUID, store.CheckoutSettings) (store.CheckoutSettings, error) {
	return store.CheckoutSettings{}, errors.New("secret details")
}

func TestStoreAdminDatabaseError(t *testing.T) {
	const internal, id = `{"code":"internal"}`, "/admin/stores/00000000-0000-7000-8000-000000000000"
	for _, admin := range []brokenStoreAdmin{{}, {getWorks: true}} {
		s := &shop{router: NewRouter(Deps{Sessions: stubSessions{}, StoreAdmin: admin, InternalKey: testInternalKey})}
		expect(t, s.call(t, "good", "GET", "/admin/stores", ""), 500, internal)
		expect(t, s.call(t, "good", "POST", "/admin/stores", `{"name":"x","slug":"abc"}`), 500, internal)
		expect(t, s.call(t, "good", "PATCH", id, rename), 500, internal)
		expect(t, s.call(t, "good", "GET", id+"/checkout-settings", ""), 500, internal)
		expect(t, s.call(t, "good", "PUT", id+"/checkout-settings", `{}`), 500, internal)
		expect(t, s.call(t, "good", "GET", id+"/branding", ""), 500, internal)
		expect(t, s.call(t, "good", "PUT", id+"/branding", `{}`), 500, internal)
		expect(t, s.call(t, "good", "GET", id+"/publication", ""), 500, internal)
		expect(t, s.call(t, "good", "PUT", id+"/publication", ""), 500, internal)
		expect(t, s.call(t, "good", "POST", id+"/previews", ""), 500, internal)
	}
}
