package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/session"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
)

func authorized(t *testing.T, router http.Handler, method, path, token, csrf string) *httptest.ResponseRecorder {
	t.Helper()
	req := newRequest(method, path, "", testInternalKey)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if csrf != "" {
		req.Header.Set(csrfHeader, csrf)
	}
	return do(t, router, req)
}

const unauthenticated, invalidCSRF = `{"code":"unauthenticated"}`, `{"code":"invalid_csrf_token"}`

func TestSessionFlow(t *testing.T) {
	sessions := session.NewService(testdb.New(t).App, session.User)
	router := NewRouter(Deps{DB: fakeDatabase{}, Sessions: sessions, InternalKey: testInternalKey})
	login := func(phone string) string {
		created, err := sessions.Create(t.Context(), phone)
		if err != nil {
			t.Fatal(err)
		}
		return created.Token
	}
	tokenA, tokenB := login("+992918123456"), login("+992918123457")

	rec := authorized(t, router, http.MethodGet, "/auth/session", tokenA, "")
	var current sessionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &current); err != nil || rec.Code != 200 || current.Phone != "+992918123456" {
		t.Fatalf("session = %d %s", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}

	// Без своего CSRF-токена выйти нельзя, и сессия остаётся.
	for _, csrf := range []string{"", "x", tokenA, session.CSRFToken(tokenB)} {
		expect(t, authorized(t, router, http.MethodDelete, "/auth/session", tokenA, csrf), 403, invalidCSRF)
	}
	expect(t, authorized(t, router, http.MethodDelete, "/auth/session", tokenA, current.CSRFToken), 204, "")
	expect(t, authorized(t, router, http.MethodGet, "/auth/session", tokenA, ""), 401, unauthenticated)
	if rec := authorized(t, router, http.MethodGet, "/auth/session", tokenB, ""); rec.Code != 200 {
		t.Errorf("other session = %d, want 200", rec.Code)
	}
}

// stubSessions знает один токен "good".
type stubSessions struct {
	Sessions
	err error
}

func (s stubSessions) Authenticate(_ context.Context, token string) (pgtype.UUID, error) {
	if s.err == nil && token != "good" {
		return pgtype.UUID{}, session.ErrNotFound
	}
	return pgtype.UUID{}, s.err
}

func (s stubSessions) Create(context.Context, string) (session.New, error) {
	return session.New{}, errors.New("secret details")
}

// Маршруты с POST без сессии: вход и запросы покупателя, у которого её не бывает.
var publicWrites = map[string]bool{
	"POST /auth/otp": true, "POST /auth/otp/verify": true, "POST /platform/login": true,
	"POST /public/stores/{slug}/cart":            true, // только расчёт, ничего не записывает
	"POST /public/stores/{slug}/products/search": true, // только чтение
	"POST /public/stores/{slug}/orders":          true, // защищают ключ запроса и лимиты (ADR-009)
}

// Новые маршруты проверяются автоматически: с сессией - на 401 и CSRF, а
// изменяющий маршрут без сессии нужно явно внести в publicWrites.
func TestSessionRoutesAreProtected(t *testing.T) {
	router := NewRouter(Deps{DB: fakeDatabase{}, Stores: brokenStores{}, OTP: brokenOTP{}, Sessions: stubSessions{}, Platform: stubPlatform{}, InternalKey: testInternalKey})
	checked := 0
	for path, item := range loadContract(t).Paths.Map() {
		for method, operation := range item.Operations() {
			name := method + " " + path
			needs := map[string]bool{}
			if operation.Security != nil {
				for _, scheme := range *operation.Security {
					for key := range scheme {
						needs[key] = true
					}
				}
			}
			write := method != http.MethodGet
			if write && !publicWrites[name] && !(needs["session"] && needs["csrfToken"]) {
				t.Errorf("%s: openapi.yaml must require session and csrfToken", name)
			}
			if !needs["session"] {
				continue
			}
			checked++
			url := strings.NewReplacer("{", "", "}", "").Replace(path)
			for _, token := range []string{"", "bad"} {
				expect(t, authorized(t, router, method, url, token, session.CSRFToken(token)), 401, unauthenticated)
			}
			if write {
				expect(t, authorized(t, router, method, url, "good", ""), 403, invalidCSRF)
				expect(t, authorized(t, router, method, url, "good", session.CSRFToken("bad")), 403, invalidCSRF)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no routes checked")
	}
}

func TestAuthorizationHeaderFormat(t *testing.T) {
	router := NewRouter(Deps{DB: fakeDatabase{}, Sessions: stubSessions{}, InternalKey: testInternalKey})
	for _, value := range []string{"good", "Basic good", "Bearer", "Bearer ", "Bearer  good"} {
		req := newRequest(http.MethodGet, "/auth/session", "", testInternalKey)
		req.Header.Set("Authorization", value)
		expect(t, do(t, router, req), 401, unauthenticated)
	}
	// Cookie браузера Go не принимает: её проверяет и передаёт Next.js.
	req := newRequest(http.MethodGet, "/auth/session", "", testInternalKey)
	req.Header.Set("Cookie", "__Host-session=good")
	expect(t, do(t, router, req), 401, unauthenticated)
}

// Сбой базы - это 500, а не выход пользователя из аккаунта.
func TestSessionDatabaseError(t *testing.T) {
	router := NewRouter(Deps{DB: fakeDatabase{}, OTP: limitedOTP{}, Sessions: stubSessions{err: errors.New("secret details")}, InternalKey: testInternalKey})
	expect(t, authorized(t, router, http.MethodGet, "/auth/session", "good", ""), 500, `{"code":"internal"}`)
}
