package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/account"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/otp"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/session"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
)

const (
	userPhone          = "918123456"
	invalidCredentials = `{"code":"invalid_credentials"}`
)

// door - вход по паролю на настоящей базе.
type door struct {
	db     testdb.DB
	sms    *smsStub
	router http.Handler
}

func newDoor(t *testing.T) *door {
	t.Helper()
	d := &door{db: testdb.New(t), sms: &smsStub{}}
	codes := otp.NewService(d.db.App, otp.SMS(d.sms), "test-otp-secret-0123456789abcdef", otp.Limits{PerNetworkHour: 1000, PerDay: 1000})
	sessions := session.NewService(d.db.App, session.User)
	d.router = NewRouter(Deps{DB: d.db.App, Stores: d.db.App, OTP: codes, Accounts: account.NewService(d.db.App, codes, sessions), Sessions: sessions, InternalKey: testInternalKey})
	return d
}

func (d *door) exec(t *testing.T, sql string) {
	t.Helper()
	if _, err := d.db.Owner.Exec(t.Context(), sql); err != nil {
		t.Fatal(err)
	}
}

func (d *door) code(t *testing.T, phone string) string {
	t.Helper()
	d.exec(t, "DELETE FROM otp_sends")
	expect(t, post(t, d.router, "/auth/otp", `{"phone":"`+phone+`"}`), 204, "")
	return d.sms.code
}

func body(fields map[string]string) string {
	encoded, _ := json.Marshal(fields)
	return string(encoded)
}

func (d *door) setPassword(t *testing.T, phone, code, password string) *httptest.ResponseRecorder {
	t.Helper()
	return post(t, d.router, "/auth/password", body(map[string]string{"phone": phone, "code": code, "password": password}))
}

// login входит с адреса ip.
func (d *door) login(t *testing.T, ip, phone, password string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(body(map[string]string{"phone": phone, "password": password})))
	req.Header.Set(internalKeyHeader, testInternalKey)
	req.Header.Set(clientIPHeader, ip)
	rec := httptest.NewRecorder()
	d.router.ServeHTTP(rec, req)
	return rec
}

func (d *door) session(t *testing.T, token string) int {
	t.Helper()
	return authorized(t, d.router, http.MethodGet, "/auth/session", token, "").Code
}

// Создание пароля, вход, смена. Пароль и номер не попадают в лог и базу.
func TestPassword(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	d := newDoor(t)
	const first, second = "Зимний сад 7", "другой пароль 2"
	expect(t, d.login(t, "192.0.2.1", userPhone, first), 400, invalidCredentials) // номера ещё нет

	code := d.code(t, userPhone)
	// Плохой пароль не тратит код.
	for range otp.MaxAttempts + 1 {
		expect(t, d.setPassword(t, userPhone, code, "коротко"), 400, `{"code":"weak_password"}`)
	}
	created := tokenOf(t, d.setPassword(t, userPhone, code, first))
	expect(t, d.setPassword(t, userPhone, code, second), 400, `{"code":"invalid_code"}`)

	expect(t, d.login(t, "192.0.2.1", userPhone, second), 400, invalidCredentials)
	rec := d.login(t, "192.0.2.1", "+992 918 12-34-56", first)
	entered := tokenOf(t, rec)
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Error("token may be cached")
	}
	if d.session(t, created.Token) != 200 || d.session(t, entered.Token) != 200 {
		t.Error("login must keep other sessions")
	}

	// Смена пароля завершает прежние сессии.
	changed := tokenOf(t, d.setPassword(t, userPhone, d.code(t, userPhone), second))
	if d.session(t, created.Token) != 401 || d.session(t, entered.Token) != 401 || d.session(t, changed.Token) != 200 {
		t.Error("only the new session must work")
	}
	expect(t, d.login(t, "192.0.2.1", userPhone, first), 400, invalidCredentials)
	tokenOf(t, d.login(t, "192.0.2.1", userPhone, second))

	var users, changes int
	var hash string
	if err := d.db.Owner.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM users), (SELECT hash FROM user_passwords),
		(SELECT count(*) FROM audit_log WHERE action = 'user.password_set')`).Scan(&users, &hash, &changes); err != nil {
		t.Fatal(err)
	}
	if users != 1 || changes != 2 || !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("users = %d, changes = %d, hash = %q", users, changes, hash)
	}
	for _, secret := range []string{first, second, userPhone, hash} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("log contains %q: %s", secret, logs.String())
		}
	}
}

func TestWeakPasswords(t *testing.T) {
	d := newDoor(t)
	code := d.code(t, userPhone)
	for _, password := range []string{"", "семь7зн", "только буквы", "0192837465", "!!!!----", "QWERTY123", "Пароль123", "918123456", strings.Repeat("a1", 65)} {
		expect(t, d.setPassword(t, userPhone, code, password), 400, `{"code":"weak_password"}`)
	}
	// Буквы любого алфавита, ровно 8 знаков.
	tokenOf(t, d.setPassword(t, userPhone, code, "ҷавоҳир7"))
	// Номер телефона с буквой подходит: так решил владелец платформы.
	tokenOf(t, d.setPassword(t, userPhone, d.code(t, userPhone), "a918123456"))
	code = d.code(t, userPhone)
	// Самый длинный пароль из кириллицы помещается в запрос.
	longest := strings.Repeat("я7", account.MaxPassword/2)
	tokenOf(t, d.setPassword(t, userPhone, code, longest))
	tokenOf(t, d.login(t, "192.0.2.1", userPhone, longest))
}

func TestLoginLimits(t *testing.T) {
	d := newDoor(t)
	const password = "верный пароль 1"
	tokenOf(t, d.setPassword(t, userPhone, d.code(t, userPhone), password))

	// Верный вход обнуляет счётчик этой сети.
	for range 3 {
		for range 4 {
			expect(t, d.login(t, "192.0.2.1", userPhone, "неверный"), 400, invalidCredentials)
		}
		tokenOf(t, d.login(t, "192.0.2.1", userPhone, password))
	}

	// Параллельные попытки не обходят лимит.
	var wg sync.WaitGroup
	var mu sync.Mutex
	results := map[int]int{}
	for range 12 {
		wg.Go(func() {
			status := d.login(t, "192.0.2.1", userPhone, "неверный").Code
			mu.Lock()
			defer mu.Unlock()
			results[status]++
		})
	}
	wg.Wait()
	if results[400] != 5 || results[429] != 7 {
		t.Errorf("results = %v, want 5 checked", results)
	}
	rec := d.login(t, "192.0.2.1", userPhone, password)
	expect(t, rec, 429, `{"code":"too_many_requests"}`)
	if seconds, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || seconds < 1 || seconds > 900 {
		t.Errorf("Retry-After = %q, want up to 15 minutes", rec.Header().Get("Retry-After"))
	}
	tokenOf(t, d.login(t, "192.0.2.2", userPhone, password)) // владелец из другой сети

	d.exec(t, "UPDATE login_attempts SET created_at = created_at - interval '15 minutes'")
	tokenOf(t, d.login(t, "192.0.2.1", userPhone, password))

	// Подбор из многих сетей закрывает вход по паролю, но не подтверждение номера.
	d.exec(t, "INSERT INTO login_attempts (phone, ip_network) SELECT '+992"+userPhone+"', ('10.0.0.' || n)::cidr FROM generate_series(1, 50) n")
	expect(t, d.login(t, "192.0.2.3", userPhone, password), 429, `{"code":"too_many_requests"}`)
	tokenOf(t, d.setPassword(t, userPhone, d.code(t, userPhone), password))
	tokenOf(t, d.login(t, "192.0.2.3", userPhone, password))

	// Одна сеть перебирает номера.
	for i := range 50 {
		d.exec(t, fmt.Sprintf("INSERT INTO login_attempts (phone, ip_network) VALUES ('+9929000000%02d', '192.0.2.9')", i))
	}
	expect(t, d.login(t, "192.0.2.9", userPhone, password), 429, `{"code":"too_many_requests"}`)
}
