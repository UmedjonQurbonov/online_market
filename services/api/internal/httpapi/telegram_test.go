package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/order"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/outbox"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/telegram"
)

const botToken = "123456:secret-bot-token-0123456789"

// fakeBot - Bot API вместо Telegram.
type fakeBot struct {
	mu      sync.Mutex
	updates []string // сообщения боту, номер - место в списке
	sent    []string // "чат текст"
	buttons []string // reply_markup тех же сообщений, в порядке отправки
	// failures - ответы вместо отправки, по одному на вызов sendMessage.
	failures []string
}

func (b *fakeBot) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	method, ok := strings.CutPrefix(r.URL.Path, "/bot"+botToken+"/")
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"ok":false,"error_code":401,"description":"Unauthorized"}`)
		return
	}
	var body struct {
		Offset int             `json:"offset"`
		ChatID int64           `json:"chat_id"`
		Text   string          `json:"text"`
		Markup json.RawMessage `json:"reply_markup"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	b.mu.Lock()
	defer b.mu.Unlock()
	switch method {
	case "getMe":
		fmt.Fprint(w, `{"ok":true,"result":{"username":"market_bot"}}`)
	case "getUpdates":
		var list []string
		for i := max(body.Offset, 1); i <= len(b.updates); i++ {
			list = append(list, fmt.Sprintf(`{"update_id":%d,"message":%s}`, i, b.updates[i-1]))
		}
		if len(list) == 0 {
			time.Sleep(20 * time.Millisecond)
		}
		fmt.Fprintf(w, `{"ok":true,"result":[%s]}`, strings.Join(list, ","))
	case "sendMessage":
		if len(b.failures) > 0 {
			fmt.Fprint(w, b.failures[0])
			b.failures = b.failures[1:]
			return
		}
		b.sent = append(b.sent, fmt.Sprint(body.ChatID)+" "+body.Text)
		b.buttons = append(b.buttons, string(body.Markup))
		fmt.Fprintf(w, `{"ok":true,"result":{"chat":{"first_name":"Фирдавс","username":"user%d"}}}`, body.ChatID)
	}
}

// write - сотрудник пишет боту.
func (b *fakeBot) write(chat int64, kind, text string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	encoded, _ := json.Marshal(text)
	b.updates = append(b.updates, fmt.Sprintf(`{"text":%s,"chat":{"id":%d,"type":"%s"},"from":{"first_name":"Фирдавс","username":"user%d"}}`, encoded, chat, kind, chat))
}

func (b *fakeBot) fail(answers ...string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failures = answers
}

// take возвращает отправленное и забывает его.
func (b *fakeBot) take() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	sent := b.sent
	b.sent = nil
	slices.Sort(sent)
	return sent
}

// wait ждёт n сообщений.
func (b *fakeBot) wait(t *testing.T, n int) []string {
	t.Helper()
	var sent []string
	for range 400 {
		if sent = append(sent, b.take()...); len(sent) >= n {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if len(sent) != n {
		t.Fatalf("%d messages, want %d: %q", len(sent), n, sent)
	}
	slices.Sort(sent)
	return sent
}

func telegramPath(storeID string) string { return "/admin/stores/" + storeID + "/telegram" }

// openBot подключает к магазину бота и запускает фоновую работу, как в main.
func openBot(t *testing.T, s *shop) *fakeBot {
	t.Helper()
	bot := &fakeBot{}
	server := httptest.NewServer(bot)
	t.Cleanup(server.Close)
	notices := telegram.NewService(s.db.App, telegram.NewClient(botToken, server.URL), "https://app.market.test")
	s.router = NewRouter(Deps{
		DB: s.db.App, Stores: s.db.App, Orders: order.NewService(s.db.App, 1000), Sessions: s.sessions,
		StoreAdmin: store.NewService(s.db.App), Telegram: notices, InternalKey: testInternalKey,
	})
	worker := outbox.NewWorker(s.db.App, map[outbox.Kind]outbox.Handler{
		outbox.OrderCreated: notices.HandleOrderCreated, telegram.OrderMessage: notices.HandleOrderMessage,
	})
	ctx, stop := context.WithCancel(t.Context())
	var background sync.WaitGroup
	background.Go(func() { worker.Run(ctx) })
	background.Go(func() { notices.Run(ctx) })
	t.Cleanup(func() { stop(); background.Wait() })
	return bot
}

// connectURL создаёт ссылку и возвращает сообщение, которое она отправит боту.
func (s *shop) startCommand(t *testing.T, token, storeID, lang string) string {
	t.Helper()
	rec := s.call(t, token, "POST", telegramPath(storeID), `{"lang":"`+lang+`"}`)
	var created telegramLinkResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || rec.Code != 201 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("connect = %d %s", rec.Code, rec.Body)
	}
	start, ok := strings.CutPrefix(created.URL, "https://t.me/market_bot?start=")
	if !ok || len(start) != 43 {
		t.Fatalf("url = %s", created.URL)
	}
	return "/start " + start
}

const (
	disconnected = `{"available":true,"connected":false,"name":"","connected_at":null}`
	botHelp      = "Этот бот сообщает"
)

func (s *shop) connectedAs(t *testing.T, token string) string {
	t.Helper()
	var state telegramResponse
	rec := s.call(t, token, "GET", telegramPath(s.a), "")
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil || rec.Code != 200 || state.Connected != (state.ConnectedAt != nil) {
		t.Fatalf("state = %d %s", rec.Code, rec.Body)
	}
	return state.Name
}

// Критерий этапа 9: владелец подключает Telegram и получает заказ не позже чем
// через 10 секунд. Получают только те, кому видны заказы этого магазина.
func TestTelegramOrder(t *testing.T) {
	s, owner, category := openShop(t)
	variant := sell(t, s, owner, category, "10", nil).Variants[0].ID
	manager, ownerB := s.member(t, s.a, "manager"), s.member(t, s.b, "owner")
	bot := openBot(t, s)
	expect(t, s.call(t, owner, "GET", telegramPath(s.a), ""), 200, disconnected)

	for i, start := range []string{
		s.startCommand(t, owner, s.a, "ru"), s.startCommand(t, manager, s.a, "tg"), s.startCommand(t, ownerB, s.b, "ru"),
	} {
		bot.write(int64(i+1), "private", start)
	}
	greetings := bot.wait(t, 3)
	for i, want := range []string{"1 Готово. Сюда будут приходить новые заказы магазина «store-a».", "2 Тайёр.", "3 Готово. Сюда будут приходить новые заказы магазина «store-b»."} {
		if !strings.HasPrefix(greetings[i], want) {
			t.Errorf("greeting = %q, want %q", greetings[i], want)
		}
	}
	if got := s.connectedAs(t, owner); got != "Фирдавс (@user1)" {
		t.Errorf("name = %q", got)
	}

	started := time.Now()
	id := s.placeOrder(t, 1, variant, "2", "165.50", fields{"method": "delivery", "address": "Айни, 5", "comment": "секрет"})
	got := bot.wait(t, 2)
	if spent := time.Since(started); spent > 10*time.Second {
		t.Errorf("message took %s", spent)
	}
	url := "https://app.market.test/stores/" + s.a + "/orders/" + id
	want := []string{
		"1 Новый заказ №1001\nМагазин: store-a\nСумма: 165,50 сом.\nТоваров: 1\nДоставка\n\n" + url,
		"2 Фармоиши нав №1001\nМағоза: store-a\nМаблағ: 165,50 сом.\nМолҳо: 1\nРасонидан\n\n" + url,
	}
	if !slices.Equal(got, want) { // имени, телефона, адреса и комментария нет
		t.Errorf("messages = %q, want %q", got, want)
	}

	// Роль изменилась, сотрудник уволен: уведомлений больше нет.
	s.exec(t, "UPDATE store_members SET role = 'analyst' WHERE role = 'manager'")
	s.placeOrder(t, 2, variant, "1", "75.00", nil)
	if got := bot.wait(t, 1); !strings.HasPrefix(got[0], "1 Новый заказ №1002") {
		t.Errorf("message = %q", got)
	}
	s.exec(t, "DELETE FROM store_members WHERE role = 'analyst'")
	if n := s.count(t, "telegram_links"); n != 2 {
		t.Errorf("%d links", n)
	}

	for range 2 {
		expect(t, s.call(t, owner, "DELETE", telegramPath(s.a), ""), 204, "")
	}
	expect(t, s.call(t, owner, "GET", telegramPath(s.a), ""), 200, disconnected)
	s.placeOrder(t, 3, variant, "1", "75.00", nil)
	s.waitEvents(t)
	if got := bot.take(); len(got) != 0 {
		t.Errorf("messages after disconnect: %q", got)
	}
	var log []string
	for _, entry := range auditLog(t, s.db) {
		if strings.Contains(entry, "telegram") {
			log = append(log, strings.SplitN(entry, " ", 2)[1])
		}
	}
	if len(log) != 4 || !strings.HasPrefix(log[3], "telegram.disconnect") || strings.Contains(strings.Join(log, ""), "Фирдавс") {
		t.Errorf("audit log: %q", log)
	}
}

// waitEvents ждёт, пока в очереди ничего не останется.
func (s *shop) waitEvents(t *testing.T) {
	t.Helper()
	for range 400 {
		if s.count(t, "outbox WHERE status = 'pending'") == 0 {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("events: %s", s.row(t, "SELECT kind, status, attempts FROM outbox"))
}

// Ссылка действует один раз и 15 минут. Токен нигде не хранится.
func TestTelegramLink(t *testing.T) {
	s := newShop(t)
	owner := s.member(t, s.a, "owner")
	bot := openBot(t, s)
	start := s.startCommand(t, owner, s.a, "ru")
	if got := s.row(t, "SELECT expires_at - now() BETWEEN interval '14 min' AND interval '15 min' AS ok, token_hash = sha256($1::bytea) AS hash FROM telegram_tokens", []byte(strings.TrimPrefix(start, "/start "))); got != `[{"ok":true,"hash":true}]` {
		t.Errorf("token: %s", got)
	}
	bot.write(7, "group", start) // в группе бот молчит и не подключает
	for _, text := range []string{"/start", "/start x", "/start " + strings.Repeat("a", 43), "привет", ""} {
		bot.write(8, "private", text)
	}
	for _, answer := range bot.wait(t, 5) {
		if !strings.HasPrefix(answer, "8 "+botHelp) {
			t.Errorf("answer = %q", answer)
		}
	}
	bot.write(1, "private", start)
	bot.write(9, "private", start) // чужой человек с той же ссылкой
	if got := bot.wait(t, 2); !strings.HasPrefix(got[0], "1 Готово") || !strings.HasPrefix(got[1], "9 "+botHelp) {
		t.Errorf("answers = %q", got)
	}

	// Новое подключение заменяет прежнее, истёкшая ссылка - нет.
	expired := s.startCommand(t, owner, s.a, "ru")
	s.exec(t, "UPDATE telegram_tokens SET expires_at = now()")
	bot.write(2, "private", expired)
	bot.wait(t, 1)
	if got := s.connectedAs(t, owner); got != "Фирдавс (@user1)" {
		t.Errorf("name = %q", got)
	}
	bot.write(3, "private", s.startCommand(t, owner, s.a, "tg"))
	bot.wait(t, 1)
	if got := s.row(t, "SELECT chat_id, lang FROM telegram_links"); got != `[{"chat_id":3,"lang":"tg"}]` {
		t.Errorf("links: %s", got)
	}
	expect(t, s.call(t, owner, "POST", telegramPath(s.a), `{"lang":"en"}`), 400, `{"code":"invalid_request"}`)
}

// Номер уже подтверждён в боте: подключение сразу, без ссылки. Заблокированный
// бот - снова ссылка, сбой Telegram - отказ без подключения.
func TestTelegramKnownChat(t *testing.T) {
	s, owner, category := openShop(t)
	variant := sell(t, s, owner, category, "10", nil).Variants[0].ID
	bot := openBot(t, s)
	s.exec(t, `INSERT INTO telegram_phones (phone, chat_id)
		SELECT i.external_id, 77 FROM auth_identities i JOIN store_members m ON m.user_id = i.user_id
		WHERE i.type = 'phone' AND m.tenant_id = $1 AND m.role = 'owner'`, s.a)

	bot.fail(`{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`)
	s.startCommand(t, owner, s.a, "ru")
	bot.fail(`{"ok":false,"error_code":500,"description":"Internal"}`)
	expect(t, s.call(t, owner, "POST", telegramPath(s.a), `{"lang":"ru"}`), 503, `{"code":"telegram_unavailable"}`)
	expect(t, s.call(t, owner, "GET", telegramPath(s.a), ""), 200, disconnected)

	expect(t, s.call(t, owner, "POST", telegramPath(s.a), `{"lang":"ru"}`), 201, `{"url":""}`)
	if got := bot.wait(t, 1); !strings.HasPrefix(got[0], "77 Готово. Сюда будут приходить новые заказы магазина «store-a».") {
		t.Errorf("greeting = %q", got)
	}
	if got := s.connectedAs(t, owner); got != "Фирдавс (@user77)" {
		t.Errorf("name = %q", got)
	}
	s.placeOrder(t, 1, variant, "1", "75.00", nil)
	if got := bot.wait(t, 1); !strings.HasPrefix(got[0], "77 Новый заказ №1001") {
		t.Errorf("message = %q", got)
	}
}

// Telegram недоступен: заказ создан, сообщение приходит со второй попытки. Если
// бот заблокирован, подключение исчезает.
func TestTelegramFailures(t *testing.T) {
	s, owner, category := openShop(t)
	variant := sell(t, s, owner, category, "10", nil).Variants[0].ID
	bot := openBot(t, s)
	var log bytes.Buffer
	var mu sync.Mutex
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(writerFunc(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return log.Write(p)
	}), nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	bot.write(1, "private", s.startCommand(t, owner, s.a, "ru"))
	bot.wait(t, 1)

	waitFor := func(sql, want string) {
		t.Helper()
		var got string
		for range 400 {
			if got = s.row(t, sql); got == want {
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatalf("%s = %s, want %s", sql, got, want)
	}
	const pending = `SELECT attempts, next_attempt_at > now() + interval '250 seconds' AS later FROM outbox WHERE status = 'pending' AND next_attempt_at > now() + interval '5 seconds' AND next_attempt_at < now() + interval '59 seconds' OR next_attempt_at > now() + interval '61 seconds'`

	bot.fail(`<html>502</html>`, `{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":300}}`)
	s.placeOrder(t, 1, variant, "1", "75.00", nil)
	waitFor(pending, `[{"attempts":1,"later":false}]`)
	s.exec(t, "UPDATE outbox SET next_attempt_at = now() WHERE status = 'pending'")
	waitFor(pending, `[{"attempts":2,"later":true}]`)
	s.exec(t, "UPDATE outbox SET next_attempt_at = now() WHERE status = 'pending'")
	if got := bot.wait(t, 1); !strings.HasPrefix(got[0], "1 Новый заказ №1001") {
		t.Errorf("message = %q", got)
	}

	// Пока Telegram не работал, заказ уже подтвердили: сообщать о нём незачем.
	bot.fail(`{"ok":false,"error_code":500,"description":"Internal Server Error"}`)
	id := s.placeOrder(t, 2, variant, "1", "75.00", nil)
	waitFor(pending, `[{"attempts":1,"later":false}]`)
	expectStatus(t, s.setStatus(t, owner, id, "new", "confirmed"), 200)
	s.exec(t, "UPDATE outbox SET next_attempt_at = now() WHERE status = 'pending'")
	s.waitEvents(t)

	bot.fail(`{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`)
	s.placeOrder(t, 3, variant, "1", "75.00", nil)
	waitFor("SELECT count(*) AS n FROM telegram_links", `[{"n":0}]`)
	s.waitEvents(t)
	expect(t, s.call(t, owner, "GET", telegramPath(s.a), ""), 200, disconnected)
	if got := bot.take(); len(got) != 0 {
		t.Errorf("messages = %q", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Contains(log.String(), "secret-bot-token") || strings.Contains(log.String(), "90000000") || !strings.Contains(log.String(), "Too Many Requests") {
		t.Errorf("log: %s", log.String())
	}
}

type writerFunc func(p []byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestTelegramAccess(t *testing.T) {
	s := newShop(t)
	openBot(t, s)
	foreign := s.member(t, s.b, "owner")
	for _, method := range []string{"GET", "POST", "DELETE"} {
		body := map[string]string{"POST": `{"lang":"ru"}`}[method]
		expect(t, s.call(t, foreign, method, telegramPath(s.a), body), 404, notFound)
	}
	for _, role := range []string{"catalog_manager", "analyst"} {
		token := s.member(t, s.a, role)
		expect(t, s.call(t, token, "GET", telegramPath(s.a), ""), 403, forbidden)
		expect(t, s.call(t, token, "POST", telegramPath(s.a), `{"lang":"ru"}`), 403, forbidden)
	}
}

// Бот не настроен или Telegram не отвечает: ссылки нет, заказы работают.
func TestTelegramUnavailable(t *testing.T) {
	s := newShop(t)
	owner := s.member(t, s.a, "owner")
	for name, client := range map[string]*telegram.Client{"off": nil, "down": telegram.NewClient(botToken, "http://127.0.0.1:1")} {
		s.router = NewRouter(Deps{DB: s.db.App, Sessions: s.sessions, StoreAdmin: store.NewService(s.db.App),
			Telegram: telegram.NewService(s.db.App, client, ""), InternalKey: testInternalKey})
		expect(t, s.call(t, owner, "GET", telegramPath(s.a), ""), 200, strings.Replace(disconnected, "true", fmt.Sprint(name == "down"), 1))
		expect(t, s.call(t, owner, "POST", telegramPath(s.a), `{"lang":"ru"}`), 503, `{"code":"telegram_unavailable"}`)
		expect(t, authorized(t, s.router, "GET", "/auth/telegram", "", ""), 503, `{"code":"telegram_unavailable"}`)
	}
	finish, err := telegram.NewService(s.db.App, nil, "").HandleOrderCreated(t.Context(), outbox.Event{Payload: []byte(`{}`)})
	if finish != nil || err != nil {
		t.Errorf("event without a bot: %v", err)
	}
}
