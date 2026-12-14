package httpapi

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/otp"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
)

type smsStub struct {
	phone, code string
	err         error
}

func (s *smsStub) Send(_ context.Context, phone, text string) error {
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
	codes := otp.NewService(db.App, sms, "test-otp-secret-0123456789abcdef")
	router := NewRouter(db.App, db.App, codes, testInternalKey)

	expect(t, post(t, router, "/auth/otp", `{"phone":"918 12-34-56"}`), 204, "")
	if sms.phone != "+992918123456" {
		t.Fatalf("sms sent to %q", sms.phone)
	}
	wrong := "000000"
	if sms.code == wrong {
		wrong = "000001"
	}
	expect(t, post(t, router, "/auth/otp/verify", `{"phone":"918123456","code":"`+wrong+`"}`), 400, `{"code":"invalid_code"}`)
	// Номер можно записать иначе, чем при запросе кода.
	right := `{"phone":"+992918123456","code":"` + sms.code + `"}`
	expect(t, post(t, router, "/auth/otp/verify", right), 204, "")
	expect(t, post(t, router, "/auth/otp/verify", right), 400, `{"code":"invalid_code"}`)

	firstCode := sms.code
	sms.err = errors.New("provider rejected " + sms.phone)
	expect(t, post(t, router, "/auth/otp", `{"phone":"918123456"}`), 503, `{"code":"sms_unavailable"}`)

	if !strings.Contains(logs.String(), "provider rejected") {
		t.Errorf("provider failure is not logged: %s", logs.String())
	}
	for _, secret := range []string{firstCode, sms.code, "918123456"} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("log contains %s: %s", secret, logs.String())
		}
	}
}

type brokenOTP struct{}

func (brokenOTP) Send(context.Context, string) error           { return errors.New("secret details") }
func (brokenOTP) Verify(context.Context, string, string) error { return errors.New("secret details") }

func TestOTPInternalError(t *testing.T) {
	router := NewRouter(fakeDatabase{}, nil, brokenOTP{}, testInternalKey)
	expect(t, post(t, router, "/auth/otp", `{"phone":"918123456"}`), 500, `{"code":"internal"}`)
	expect(t, post(t, router, "/auth/otp/verify", `{"phone":"918123456","code":"123456"}`), 500, `{"code":"internal"}`)
}

func TestOTPRejectsBadInput(t *testing.T) {
	// До сервиса такие запросы не доходят: он ответил бы 500.
	router := NewRouter(fakeDatabase{}, nil, brokenOTP{}, testInternalKey)
	for _, path := range []string{"/auth/otp", "/auth/otp/verify"} {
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
