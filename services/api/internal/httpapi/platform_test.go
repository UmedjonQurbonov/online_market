package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/account"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/otp"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/platform"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/session"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/totp"
)

const adminPhone, plainPhone = "+992900000001", "+992900000002"

const invalidCode = `{"code":"invalid_code"}`

type stubPlatform struct {
	stubSessions
}

func (stubPlatform) Login(context.Context, string, string, string) (session.New, error) {
	return session.New{}, errors.New("secret details")
}

// office - API с одним супер-админом и настоящей базой.
type office struct {
	router http.Handler
	db     testdb.DB
	sms    *smsStub
	key    totp.Key
}

func newOffice(t *testing.T) *office {
	t.Helper()
	o := &office{db: testdb.New(t), sms: &smsStub{}, key: totp.NewKey()}
	o.router = o.routerFor(map[string]totp.Key{adminPhone: o.key})
	return o
}

func (o *office) routerFor(admins map[string]totp.Key) http.Handler {
	app := o.db.App
	codes := otp.NewService(app, otp.SMS(o.sms), "test-otp-secret-0123456789abcdef", otp.Limits{PerNetworkHour: 100, PerDay: 100})
	sessions := session.NewService(app, session.User)
	return NewRouter(Deps{
		DB: app, OTP: codes, Accounts: account.NewService(app, codes, sessions), Sessions: sessions, InternalKey: testInternalKey,
		Platform: platform.NewService(admins, codes, session.NewService(app, session.Platform), app),
	})
}

// askCode запрашивает SMS и возвращает код. Пауза между отправками не мешает.
func (o *office) askCode(t *testing.T, phone string) string {
	t.Helper()
	o.exec(t, "DELETE FROM otp_sends")
	expect(t, post(t, o.router, "/auth/otp", `{"phone":"`+phone+`"}`), 204, "")
	return o.sms.code
}

func (o *office) exec(t *testing.T, sql string) {
	t.Helper()
	if _, err := o.db.Owner.Exec(t.Context(), sql); err != nil {
		t.Fatal(err)
	}
}

// appCode - код приложения, shift - сдвиг в 30-секундных интервалах.
func (o *office) appCode(shift int64) string { return o.key.Code(totp.Step(time.Now()) + shift) }

func (o *office) login(t *testing.T, phone, code, app string) *httptest.ResponseRecorder {
	t.Helper()
	return post(t, o.router, "/platform/login", `{"phone":"`+phone+`","code":"`+code+`","totp":"`+app+`"}`)
}

func tokenOf(t *testing.T, rec *httptest.ResponseRecorder) newSessionResponse {
	t.Helper()
	var created newSessionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || rec.Code != 200 {
		t.Fatalf("login = %d %s", rec.Code, rec.Body)
	}
	return created
}

// other возвращает код, который отличается от верного.
func other(code string) string {
	if code[0] == '0' {
		return "1" + code[1:]
	}
	return "0" + code[1:]
}

func TestPlatformLogin(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	o := newOffice(t)

	code, app := o.askCode(t, adminPhone), o.appCode(0)
	expect(t, o.login(t, adminPhone, code, other(app)), 400, invalidCode)
	expect(t, o.login(t, adminPhone, code, ""), 400, invalidCode)
	expect(t, o.login(t, adminPhone, other(code), app), 400, invalidCode)
	// Опечатки не погасили код из SMS.
	rec := o.login(t, adminPhone, code, app)
	created := tokenOf(t, rec)
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("token may be cached")
	}
	if left := time.Until(created.ExpiresAt); left > 8*time.Hour+time.Minute || left < 8*time.Hour-time.Minute {
		t.Errorf("session expires in %s, want 8 hours", left)
	}

	rec = authorized(t, o.router, http.MethodGet, "/platform/session", created.Token, "")
	var current sessionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &current); err != nil || rec.Code != 200 || current.Phone != adminPhone {
		t.Fatalf("session = %d %s", rec.Code, rec.Body)
	}
	expect(t, authorized(t, o.router, http.MethodDelete, "/platform/session", created.Token, ""), 403, invalidCSRF)
	expect(t, authorized(t, o.router, http.MethodDelete, "/platform/session", created.Token, current.CSRFToken), 204, "")
	expect(t, authorized(t, o.router, http.MethodGet, "/platform/session", created.Token, ""), 401, unauthenticated)

	for _, secret := range []string{code, app, adminPhone[1:], created.Token, o.key.Encode()} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("log contains a secret: %s", logs.String())
		}
	}
}

// Обычный пользователь получает тот же ответ, что и супер-админ при ошибке.
func TestPlatformLoginRequiresAdmin(t *testing.T) {
	o := newOffice(t)
	code := o.askCode(t, plainPhone)
	expect(t, o.login(t, plainPhone, code, o.appCode(0)), 400, invalidCode)
	// Ключ несуществующего супер-админа пуст, и его код легко вычислить.
	expect(t, o.login(t, plainPhone, code, totp.Key(nil).Code(totp.Step(time.Now()))), 400, invalidCode)
	// Код из SMS другого номера не подходит.
	o.askCode(t, adminPhone)
	expect(t, o.login(t, adminPhone, other(o.sms.code), o.appCode(0)), 400, invalidCode)
}

// Код приложения нельзя перебирать, имея одну SMS.
func TestPlatformLoginAttempts(t *testing.T) {
	o := newOffice(t)
	code, app := o.askCode(t, adminPhone), o.appCode(0)
	for range otp.MaxAttempts {
		expect(t, o.login(t, adminPhone, code, other(app)), 400, invalidCode)
	}
	expect(t, o.login(t, adminPhone, code, app), 400, invalidCode)
}

func TestAppCodeWorksOnce(t *testing.T) {
	o := newOffice(t)
	now := o.appCode(0)
	tokenOf(t, o.login(t, adminPhone, o.askCode(t, adminPhone), now))
	expect(t, o.login(t, adminPhone, o.askCode(t, adminPhone), now), 400, invalidCode)
	// Код предыдущего интервала ещё действует, но он старше использованного.
	expect(t, o.login(t, adminPhone, o.askCode(t, adminPhone), o.appCode(-1)), 400, invalidCode)
	tokenOf(t, o.login(t, adminPhone, o.askCode(t, adminPhone), o.appCode(1)))
}

func TestParallelAppCode(t *testing.T) {
	o := newOffice(t)
	code, app := o.askCode(t, adminPhone), o.appCode(0)
	var wg sync.WaitGroup
	var mu sync.Mutex
	succeeded := 0
	for range 4 {
		wg.Go(func() {
			if o.login(t, adminPhone, code, app).Code == 200 {
				mu.Lock()
				succeeded++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if succeeded != 1 {
		t.Errorf("%d logins with one code, want 1", succeeded)
	}
}

// Сессии владельца и супер-админа не подходят к чужим маршрутам, даже если это
// один человек.
func TestSessionKindsAreSeparate(t *testing.T) {
	o := newOffice(t)
	platformToken := tokenOf(t, o.login(t, adminPhone, o.askCode(t, adminPhone), o.appCode(0))).Token
	userToken := tokenOf(t, post(t, o.router, "/auth/password", `{"phone":"`+adminPhone+`","code":"`+o.askCode(t, adminPhone)+`","password":"3 слона идут"}`)).Token

	expect(t, authorized(t, o.router, http.MethodGet, "/platform/session", userToken, ""), 401, unauthenticated)
	expect(t, authorized(t, o.router, http.MethodDelete, "/platform/session", userToken, session.CSRFToken(userToken)), 401, unauthenticated)
	expect(t, authorized(t, o.router, http.MethodGet, "/auth/session", platformToken, ""), 401, unauthenticated)
	expect(t, authorized(t, o.router, http.MethodGet, "/admin/stores", platformToken, ""), 401, unauthenticated)
	for path, token := range map[string]string{"/platform/session": platformToken, "/auth/session": userToken} {
		if rec := authorized(t, o.router, http.MethodGet, path, token, ""); rec.Code != 200 {
			t.Errorf("%s with its own session = %d", path, rec.Code)
		}
	}
}

// Номер удалили из настроек и перезапустили API.
func TestRemovedAdminLosesAccess(t *testing.T) {
	o := newOffice(t)
	token := tokenOf(t, o.login(t, adminPhone, o.askCode(t, adminPhone), o.appCode(0))).Token
	router := o.routerFor(map[string]totp.Key{plainPhone: o.key})
	expect(t, authorized(t, router, http.MethodGet, "/platform/session", token, ""), 401, unauthenticated)
}

func TestPlatformLoginErrors(t *testing.T) {
	router := NewRouter(Deps{DB: fakeDatabase{}, Platform: stubPlatform{}, InternalKey: testInternalKey})
	expect(t, post(t, router, "/platform/login", `{"phone":"918123456","code":"123456","totp":"123456"}`), 500, `{"code":"internal"}`)
	expect(t, post(t, router, "/platform/login", `{"phone":"123","code":"123456","totp":"123456"}`), 400, `{"code":"invalid_phone"}`)
	expect(t, post(t, router, "/platform/login", `{"phone":"918123456","admin":true}`), 400, `{"code":"invalid_request"}`)
}
