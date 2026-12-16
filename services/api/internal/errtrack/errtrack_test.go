package errtrack

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRedact(t *testing.T) {
	for in, want := range map[string]string{
		"get order: timeout":                     "get order: timeout",
		"sms to +992900000001 failed":            "sms to +*** failed",
		"phone 900 00-00-01":                     "phone ***",
		"code 123456 is wrong":                   "code *** is wrong",
		"GET https://x.tj/a?login=me&msg=1: EOF": "GET https://x.tj/a?*** EOF",
		"token " + strings.Repeat("aB3_", 11):    "token ***",
		"postgres://market_app:pass@db/market":   "postgres://***@db/market",
		"HTTP 503, code 119":                     "HTTP 503, code 119",
	} {
		if got := Redact(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestHandler(t *testing.T) {
	type received struct {
		path, auth string
		event      event
	}
	reports := make(chan received, 10)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		lines := bytes.Split(body, []byte("\n"))
		got := received{path: r.URL.Path, auth: r.Header.Get("X-Sentry-Auth")}
		if len(lines) != 4 || json.Unmarshal(lines[2], &got.event) != nil {
			t.Errorf("envelope: %s", body)
		}
		reports <- got
	}))
	defer server.Close()
	client, err := New(strings.Replace(server.URL, "://", "://public@", 1)+"/42", "v1")
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	logger := slog.New(NewHandler(slog.NewJSONHandler(&log, nil), client))
	logger.Info("started")
	logger.Warn("slow")
	logger.Error("send otp", "error", errors.New("no answer for +992900000001, code 123456"))
	logger.Error("send otp", "error", errors.New("again")) // повтор за минуту - только в лог
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client.Close(ctx)
	logger.Error("after close") // не должно завершить программу

	if len(reports) != 1 {
		t.Fatalf("%d reports, want only the error", len(reports))
	}
	got := <-reports
	if got.path != "/api/42/envelope/" || !strings.Contains(got.auth, "sentry_key=public") {
		t.Errorf("request: %s, %s", got.path, got.auth)
	}
	if text := got.event.LogEntry["formatted"]; text != "send otp: no answer for +***, code ***" || got.event.Release != "v1" {
		t.Errorf("event: %+v", got.event)
	}
	if n := strings.Count(log.String(), "\n"); n != 5 {
		t.Errorf("%d log lines: %s", n, &log)
	}
}

// Недоступный Sentry не задерживает работу, очередь не растёт.
func TestQueueIsBounded(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer server.Close()
	defer close(release)
	client, err := New(strings.Replace(server.URL, "://", "://public@", 1)+"/1", "")
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(slog.NewTextHandler(io.Discard, nil), client)
	start := time.Now()
	for i := range queueSize * 3 {
		if err := handler.Handle(context.Background(), slog.NewRecord(time.Now(), slog.LevelError, fmt.Sprint("error ", i), 0)); err != nil {
			t.Fatal(err)
		}
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("logging took %v", took)
	}
}

func TestNewRejects(t *testing.T) {
	for _, dsn := range []string{"", "secret", "https://host/1", "https://k3y@host", "https://k3y@host/", "ftp://k3y@host/1"} {
		if _, err := New(dsn, ""); err == nil || dsn != "" && strings.Contains(err.Error(), dsn) {
			t.Errorf("%q: %v", dsn, err)
		}
	}
}
