// Package errtrack отправляет записи лога уровня Error в Sentry (ADR-011).
//
// Готовый клиент Sentry сам добавляет к отчёту сведения о запросе и сервере.
// Здесь уходит только то, что перечислено в event, после Redact.
package errtrack

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	sendTimeout = 5 * time.Second
	queueSize   = 100 // при лавине ошибок лишние отчёты теряются, лог полон
	// repeatAfter - одинаковые ошибки отправляются не чаще: сбой базы за минуту
	// исчерпал бы месячный лимит отчётов.
	repeatAfter = time.Minute
)

// Client отправляет отчёты в фоне.
type Client struct {
	endpoint string
	key      string
	release  string
	http     *http.Client
	done     chan struct{}

	mu     sync.Mutex // не даёт писать в закрытый канал
	closed bool
	sent   map[string]time.Time // группа ошибок - время последнего отчёта
	queue  chan event
}

// New разбирает адрес проекта вида https://key@host/id. Ошибка его не содержит.
func New(dsn, release string) (*Client, error) {
	u, err := url.Parse(dsn)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.User.Username() == "" || len(u.Path) < 2 {
		return nil, errors.New("SENTRY_DSN must look like https://key@host/project")
	}
	slash := strings.LastIndex(u.Path, "/")
	c := &Client{
		endpoint: fmt.Sprintf("%s://%s%s/api/%s/envelope/", u.Scheme, u.Host, u.Path[:slash], u.Path[slash+1:]),
		key:      u.User.Username(),
		release:  release,
		http:     &http.Client{Timeout: sendTimeout},
		queue:    make(chan event, queueSize),
		sent:     map[string]time.Time{},
		done:     make(chan struct{}),
	}
	go c.run()
	return c, nil
}

// Close отправляет оставшиеся отчёты, но ждёт не дольше ctx.
func (c *Client) Close(ctx context.Context) {
	c.mu.Lock()
	if !c.closed {
		c.closed = true
		close(c.queue)
	}
	c.mu.Unlock()
	select {
	case <-c.done:
	case <-ctx.Done():
	}
}

type event struct {
	ID          string            `json:"event_id"`
	Timestamp   string            `json:"timestamp"`
	Platform    string            `json:"platform"`
	Level       string            `json:"level"`
	Environment string            `json:"environment"`
	Release     string            `json:"release,omitempty"`
	ServerName  string            `json:"server_name"`
	LogEntry    map[string]string `json:"logentry"`
	Extra       map[string]string `json:"extra,omitempty"`
	Fingerprint []string          `json:"fingerprint"`
}

func (c *Client) run() {
	defer close(c.done)
	for e := range c.queue {
		c.send(e)
	}
}

// send не пишет свои сбои уровнем Error: они вернулись бы сюда же.
func (c *Client) send(e event) {
	payload, err := json.Marshal(e)
	if err != nil {
		return
	}
	body := fmt.Sprintf("{\"event_id\":%q}\n{\"type\":\"event\",\"length\":%d}\n%s\n", e.ID, len(payload), payload)
	request, err := http.NewRequest(http.MethodPost, c.endpoint, bytes.NewBufferString(body))
	if err != nil {
		return
	}
	request.Header.Set("Content-Type", "application/x-sentry-envelope")
	request.Header.Set("X-Sentry-Auth", "Sentry sentry_version=7, sentry_client=online-market/1, sentry_key="+c.key)
	response, err := c.http.Do(request)
	if err != nil {
		slog.Warn("error report is not sent: no response")
		return
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
	if response.StatusCode/100 != 2 {
		slog.Warn("error report is not sent", "status", response.StatusCode)
	}
}

// secrets - то, чего не должно быть в отчёте: параметры адреса, длинные
// случайные строки (токены и ключи), числа от 6 цифр (телефоны и коды).
var secrets = []struct {
	pattern *regexp.Regexp
	with    string
}{
	{regexp.MustCompile(`(://)[^/\s@]+@`), "$1***@"},
	{regexp.MustCompile(`\?[^\s"']+`), "?***"},
	{regexp.MustCompile(`[A-Za-z0-9_\-]{32,}`), "***"},
	{regexp.MustCompile(`\d[\d ()\-]{4,}\d`), "***"},
}

// Redact убирает из текста возможные личные данные и секреты. Это вторая
// защита: в тексты ошибок их не должен добавлять и сам код.
func Redact(text string) string {
	for _, s := range secrets {
		text = s.pattern.ReplaceAllString(text, s.with)
	}
	return text
}

// Handler пишет все записи в next, а записи уровня Error ещё и в Sentry.
type Handler struct {
	next   slog.Handler
	client *Client
	attrs  []slog.Attr
}

// NewHandler создаёт обработчик лога.
func NewHandler(next slog.Handler, client *Client) *Handler {
	return &Handler{next: next, client: client}
}

// Enabled - решает next.
func (h *Handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

// Handle пишет запись и ставит отчёт в очередь, не задерживая запрос.
func (h *Handler) Handle(ctx context.Context, r slog.Record) error {
	if r.Level >= slog.LevelError {
		extra := map[string]string{}
		add := func(a slog.Attr) bool {
			extra[a.Key] = Redact(a.Value.String())
			return true
		}
		for _, a := range h.attrs {
			add(a)
		}
		r.Attrs(add)
		message := Redact(r.Message)
		group := message
		if reason := extra["error"]; reason != "" {
			message += ": " + reason
		}
		id := make([]byte, 16)
		rand.Read(id) // не возвращает ошибку: при сбое программа завершается
		h.client.enqueue(event{
			ID: hex.EncodeToString(id), Timestamp: r.Time.UTC().Format(time.RFC3339), Platform: "go", Level: "error",
			Environment: "production", Release: h.client.release, ServerName: "api",
			LogEntry: map[string]string{"formatted": message}, Extra: extra, Fingerprint: []string{"api", group},
		})
	}
	return h.next.Handle(ctx, r)
}

// enqueue не блокируется. После Close отчёт остаётся только в логе.
func (c *Client) enqueue(e event) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if c.closed || now.Sub(c.sent[e.Fingerprint[1]]) < repeatAfter {
		return
	}
	// Групп столько, сколько разных сообщений в коде, карта не растёт.
	c.sent[e.Fingerprint[1]] = now
	select {
	case c.queue <- e:
	default:
	}
}

// WithAttrs сохраняет постоянные поля.
func (h *Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &Handler{next: h.next.WithAttrs(attrs), client: h.client, attrs: append(h.attrs[:len(h.attrs):len(h.attrs)], attrs...)}
}

// WithGroup - группы в проекте не используются, в отчёте поля остаются плоскими.
func (h *Handler) WithGroup(name string) slog.Handler {
	return &Handler{next: h.next.WithGroup(name), client: h.client, attrs: h.attrs}
}
