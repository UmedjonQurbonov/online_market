package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/account"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/otp"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/session"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
)

type smsStub struct {
	phone, code, text string
	err               error
}

func (s *smsStub) Send(_ context.Context, phone, text string) error {
	s.text = text
	s.phone, s.code = phone, regexp.MustCompile(`\d{6}`).FindString(text)
	return s.err
}

func expect(t *testing.T, rec *httptest.ResponseRecorder, status int, body string) {
	t.Helper()
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != status || got != body {
		t.Errorf("response = %d %s, want %d %s", rec.Code, got, status, body)
	}
}

// Полный путь через настоящую базу. Номер и код не попадают в лог.
func TestOTPFlow(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	db, sms := testdb.New(t), &smsStub{}
	codes := otp.NewService(db.App, otp.SMS(sms), "test-otp-secret-0123456789abcdef", otp.Limits{PerNetworkHour: 2, PerDay: 100})
	sessions := session.NewService(db.App, session.User)
	router := NewRouter(Deps{DB: db.App, Stores: db.App, OTP: codes, Accounts: account.NewService(db.App, codes, sessions), Sessions: sessions, InternalKey: testInternalKey})

	expect(t, post(t, router, "/auth/otp", `{"phone":"918 12-34-56"}`), 204, "")
	if sms.phone != "+992918123456" {
		t.Fatalf("sms sent to %q", sms.phone)
	}
	wrong := "000000"
	if sms.code == wrong {
		wrong = "000001"
	}
	expect(t, post(t, router, "/auth/password", `{"phone":"918123456","code":"`+wrong+`","password":"3 слона идут"}`), 400, `{"code":"invalid_code"}`)
	// Номер можно записать иначе, чем при запросе кода.
	right := `{"phone":"+992918123456","code":"` + sms.code + `","password":"3 слона идут"}`
	rec := post(t, router, "/auth/password", right)
	var created newSessionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || rec.Code != 200 {
		t.Fatalf("verify = %d %s", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if rec := authorized(t, router, http.MethodGet, "/auth/session", created.Token, ""); rec.Code != 200 {
		t.Errorf("new session = %d, want 200", rec.Code)
	}
	expect(t, post(t, router, "/auth/password", right), 400, `{"code":"invalid_code"}`)

	firstCode := sms.code
	rec = post(t, router, "/auth/otp", `{"phone":"918123456"}`)
	expect(t, rec, 429, `{"code":"too_many_requests"}`)
	if seconds, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || seconds < 1 || seconds > 60 {
		t.Errorf("Retry-After = %q, want 1-60", rec.Header().Get("Retry-After"))
	}
	// Лимит IP считается по сети из X-Client-IP.
	expect(t, post(t, router, "/auth/otp", `{"phone":"918123457"}`), 204, "")
	expect(t, post(t, router, "/auth/otp", `{"phone":"918123458"}`), 429, `{"code":"too_many_requests"}`)
	var network string
	if err := db.Owner.QueryRow(t.Context(), "SELECT DISTINCT ip_network::text FROM otp_sends").Scan(&network); err != nil || network != "2001:db8::/64" {
		t.Errorf("network = %q, %v", network, err)
	}

	if _, err := db.Owner.Exec(t.Context(), "DELETE FROM otp_sends"); err != nil {
		t.Fatal(err)
	}
	sms.err = errors.New("provider rejected " + sms.phone)
	expect(t, post(t, router, "/auth/otp", `{"phone":"918123456"}`), 503, `{"code":"sms_unavailable"}`)

	if !strings.Contains(logs.String(), "provider rejected") {
		t.Errorf("provider failure is not logged: %s", logs.String())
	}
	for _, secret := range []string{firstCode, sms.code, "918123456", created.Token} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("log contains %s: %s", secret, logs.String())
		}
	}
}

func TestOTPLanguage(t *testing.T) {
	db, sms := testdb.New(t), &smsStub{}
	codes := otp.NewService(db.App, otp.SMS(sms), "test-otp-secret-0123456789abcdef", otp.Limits{PerNetworkHour: 10, PerDay: 10})
	router := NewRouter(Deps{DB: db.App, OTP: codes, InternalKey: testInternalKey})
	for body, want := range map[string]string{
		`{"phone":"918000001"}`:             "Код для входа",
		`{"phone":"918000002","lang":"ru"}`: "Код для входа",
		`{"phone":"918000003","lang":"tg"}`: "Рамзи вуруд",
	} {
		expect(t, post(t, router, "/auth/otp", body), 204, "")
		if !strings.Contains(sms.text, want) || len([]rune(sms.text)) > 70 {
			t.Errorf("%s: text = %q (%d characters), want %q in one SMS", body, sms.text, len([]rune(sms.text)), want)
		}
	}
	for _, lang := range []string{"en", "RU", "tj"} {
		expect(t, post(t, router, "/auth/otp", `{"phone":"918000004","lang":"`+lang+`"}`), 400, `{"code":"invalid_request"}`)
	}
}

type brokenOTP struct{}

func (brokenOTP) Send(context.Context, string, netip.Prefix, otp.Lang) error {
	return errors.New("secret details")
}

type brokenAccounts struct{}

func (brokenAccounts) Login(context.Context, string, string, netip.Prefix) (session.New, error) {
	return session.New{}, errors.New("secret details")
}

func (brokenAccounts) SetPassword(context.Context, string, string, string) (session.New, error) {
	return session.New{}, errors.New("secret details")
}

func TestOTPInternalError(t *testing.T) {
	router := NewRouter(Deps{DB: fakeDatabase{}, OTP: brokenOTP{}, Accounts: brokenAccounts{}, InternalKey: testInternalKey})
	expect(t, post(t, router, "/auth/otp", `{"phone":"918123456"}`), 500, `{"code":"internal"}`)
	expect(t, post(t, router, "/auth/password", `{"phone":"918123456","code":"123456","password":"3 слона идут"}`), 500, `{"code":"internal"}`)
	expect(t, post(t, router, "/auth/login", `{"phone":"918123456","password":"3 слона идут"}`), 500, `{"code":"internal"}`)
}

type limitedOTP struct {
	brokenOTP
	err error
}

func (l limitedOTP) Send(context.Context, string, netip.Prefix, otp.Lang) error { return l.err }

// Пользователь не виноват в лимите платформы, поэтому это не 429.
func TestOTPPlatformLimit(t *testing.T) {
	router := NewRouter(Deps{DB: fakeDatabase{}, OTP: limitedOTP{err: otp.ErrPlatformLimit}, InternalKey: testInternalKey})
	expect(t, post(t, router, "/auth/otp", `{"phone":"918123456"}`), 503, `{"code":"sms_unavailable"}`)
}

// Без IP лимит не посчитать, и код не отправляется.
func TestOTPRequiresClientIP(t *testing.T) {
	router := NewRouter(Deps{DB: fakeDatabase{}, OTP: limitedOTP{}, InternalKey: testInternalKey})
	for _, ip := range []string{"", "unknown", "192.0.2.1, 198.51.100.1"} {
		req := httptest.NewRequest(http.MethodPost, "/auth/otp", strings.NewReader(`{"phone":"918123456"}`))
		req.Header.Set(internalKeyHeader, testInternalKey)
		req.Header.Set(clientIPHeader, ip)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		expect(t, rec, 500, `{"code":"internal"}`)
	}
}

func TestOTPRejectsBadInput(t *testing.T) {
	// До сервиса такие запросы не доходят: он ответил бы 500.
	router := NewRouter(Deps{DB: fakeDatabase{}, OTP: brokenOTP{}, Accounts: brokenAccounts{}, InternalKey: testInternalKey})
	for _, path := range []string{"/auth/otp", "/auth/password", "/auth/login"} {
		for _, tc := range []struct{ body, code string }{
			{`{"phone":"123"}`, "invalid_phone"},
			{`{}`, "invalid_phone"},
			{`{"phone":"+79161234567"}`, "unsupported_country"},
			{``, "invalid_request"},
			{`{"phone":`, "invalid_request"},
			{`[]`, "invalid_request"},
			{`{"phone":918123456}`, "invalid_request"},
			{`{"phone":"918123456"}{}`, "invalid_request"},
			{`{"phone":"918123456"} x`, "invalid_request"},
			{`{"phone":"918123456","admin":true}`, "invalid_request"},
			{`{"phone":"` + strings.Repeat("1", maxAuthBody) + `"}`, "invalid_request"},
		} {
			expect(t, post(t, router, path, tc.body), http.StatusBadRequest, `{"code":"`+tc.code+`"}`)
		}
	}
}
