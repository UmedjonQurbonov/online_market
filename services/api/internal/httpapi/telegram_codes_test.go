package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/account"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/otp"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/session"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/telegram"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/testdb"
)

// share - человек делится контактом: номером owner из чата chat.
func (b *fakeBot) share(chat, owner int64, phone string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.updates = append(b.updates, fmt.Sprintf(`{"contact":{"phone_number":"%s","user_id":%d},"chat":{"id":%d,"type":"private"},"from":{"id":%d}}`, phone, owner, chat, chat))
}

// allButtons - кнопки всех отправленных сообщений.
func (b *fakeBot) allButtons() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.Join(b.buttons, "\n")
}

var sentCode = regexp.MustCompile(`\d{6} -`)

// codeIn возвращает код из сообщения в чат chat.
func codeIn(t *testing.T, message string, chat int) string {
	t.Helper()
	text, ok := strings.CutPrefix(message, fmt.Sprint(chat)+" ")
	if !ok || !sentCode.MatchString(text) {
		t.Fatalf("no code for chat %d in %q", chat, message)
	}
	return text[:6]
}

// Весь путь: запрос кода, знакомство с ботом, вход. Номер подключает только его
// владелец, номера и коды не попадают в лог.
func TestTelegramCodes(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	db, bot := testdb.New(t), &fakeBot{}
	server := httptest.NewServer(bot)
	t.Cleanup(server.Close)
	notices := telegram.NewService(db.App, telegram.NewClient(botToken, server.URL), "https://app.market.test")
	codes := otp.NewService(db.App, notices, "test-otp-secret-0123456789abcdef", otp.Limits{PerNetworkHour: 100, PerDay: 100})
	notices.EnableCodes(codes)
	accounts := account.NewService(db.App, codes, session.NewService(db.App, session.User))
	router := NewRouter(Deps{DB: db.App, Stores: db.App, OTP: codes, Telegram: notices, Accounts: accounts, InternalKey: testInternalKey})
	ctx, stop := context.WithCancel(t.Context())
	var background sync.WaitGroup
	background.Go(func() { notices.Run(ctx) })
	t.Cleanup(func() { stop(); background.Wait() })

	request := func() {
		t.Helper()
		if _, err := db.Owner.Exec(t.Context(), "DELETE FROM otp_sends"); err != nil {
			t.Fatal(err)
		}
		expect(t, post(t, router, "/auth/otp", `{"phone":"918123456"}`), 204, "")
	}
	verify := func(code string, status int) {
		t.Helper()
		if rec := post(t, router, "/auth/password", `{"phone":"918123456","code":"`+code+`","password":"3 слона идут"}`); rec.Code != status {
			t.Errorf("verify = %d %s, want %d", rec.Code, rec.Body, status)
		}
	}
	linked := func() (n int) {
		t.Helper()
		if err := db.Owner.QueryRow(t.Context(), "SELECT count(*) FROM telegram_phones").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	expect(t, authorized(t, router, http.MethodGet, "/auth/telegram", "", ""), 200, `{"url":"https://t.me/market_bot?start=login"}`)

	// Номер ещё не подключён: ответ такой же, но писать некуда.
	request()
	if sent := bot.take(); len(sent) != 0 {
		t.Fatalf("sent to unknown chat: %q", sent)
	}
	bot.write(1, "private", "/start login")
	bot.wait(t, 1)
	if got := bot.allButtons(); !strings.Contains(got, `"request_contact":true`) {
		t.Errorf("buttons = %s", got)
	}

	// Чужой контакт и контакт без аккаунта не подключаются.
	bot.share(1, 2, "992918123456")
	bot.share(1, 0, "992918123456")
	// Девять цифр другой страны не должны стать таджикским номером.
	bot.share(3, 3, "918123456")
	bot.wait(t, 3)
	if n := linked(); n != 0 {
		t.Fatalf("%d phones linked", n)
	}

	// Свой номер: подключение и сразу код, который уже запросили.
	bot.share(1, 1, "992918123456")
	sent := bot.wait(t, 2)
	code := codeIn(t, sent[0], 1)
	if got := bot.allButtons(); !strings.Contains(got, `"copy_text":{"text":"`+code+`"}`) {
		t.Errorf("buttons = %s", got)
	}
	verify(code, 200)

	// Без запроса кода нет, бот ведёт на страницу входа.
	bot.share(1, 1, "+992918123456")
	if sent := bot.wait(t, 1); !strings.Contains(sent[0], "https://app.market.test/login/password") {
		t.Errorf("answer = %q", sent)
	}

	request()
	verify(codeIn(t, bot.wait(t, 1)[0], 1), 200)

	// Номер перешёл к другому человеку: коды получает он, а не прежний владелец.
	bot.share(5, 5, "992918123456")
	bot.wait(t, 1)
	request()
	verify(codeIn(t, bot.wait(t, 1)[0], 5), 200)

	// Telegram не отвечает как надо - вход честно сообщает о сбое.
	bot.fail(`{"ok":false,"error_code":500,"description":"Internal"}`)
	if _, err := db.Owner.Exec(t.Context(), "DELETE FROM otp_sends"); err != nil {
		t.Fatal(err)
	}
	expect(t, post(t, router, "/auth/otp", `{"phone":"918123456"}`), 503, `{"code":"sms_unavailable"}`)
	if linked() != 1 {
		t.Error("failure must not unlink the phone")
	}

	// Человек заблокировал бота - подключение удаляется.
	bot.fail(`{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`)
	request()
	if linked() != 0 {
		t.Error("blocked chat is still linked")
	}

	// Смена номера аккаунта освобождает прежний.
	bot.share(5, 5, "992918123456")
	bot.wait(t, 2) // и ожидавший код
	bot.share(5, 5, "992918123457")
	bot.wait(t, 1)
	if linked() != 1 {
		t.Error("old phone is still linked")
	}

	for _, secret := range []string{"918123456", code, botToken} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("log contains %q:\n%s", secret, logs.String())
		}
	}
}

// Повторная отправка не даёт новых попыток и не оживляет исчерпанный код.
func TestResendKeepsAttempts(t *testing.T) {
	db, sms := testdb.New(t), &smsStub{}
	codes := otp.NewService(db.App, otp.SMS(sms), "test-otp-secret-0123456789abcdef", otp.Limits{PerNetworkHour: 100, PerDay: 100})
	const number = "+992918123456"
	if sent, err := codes.Resend(t.Context(), number); err != nil || sent || sms.code != "" {
		t.Fatalf("resend without request: %q, %v", sms.code, err)
	}
	router := NewRouter(Deps{DB: db.App, Stores: db.App, OTP: codes, InternalKey: testInternalKey})
	expect(t, post(t, router, "/auth/otp", `{"phone":"918123456"}`), 204, "")
	for range otp.MaxAttempts {
		if _, err := codes.Resend(t.Context(), number); err != nil {
			t.Fatal(err)
		}
		if err := codes.Reject(t.Context(), number); err != nil {
			t.Fatal(err)
		}
	}
	last := sms.code
	if sent, err := codes.Resend(t.Context(), number); err != nil || sent || sms.code != last {
		t.Errorf("resend after last attempt: %v", err)
	}
	if err := codes.Verify(t.Context(), number, last); err != otp.ErrInvalidCode {
		t.Errorf("verify = %v", err)
	}
}
