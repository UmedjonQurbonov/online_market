package httpapi

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestRecoverer(t *testing.T) {
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&log, nil)))
	defer slog.SetDefault(previous)

	r := chi.NewRouter()
	r.Use(recoverer)
	r.Get("/orders/{token}", func(http.ResponseWriter, *http.Request) { panic("boom") })
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest("GET", "/orders/secret-token?phone=900000001", nil))

	if w.Code != http.StatusInternalServerError || !strings.Contains(w.Body.String(), codeInternal) {
		t.Errorf("response: %d %s", w.Code, w.Body)
	}
	text := log.String()
	if !strings.Contains(text, "boom") || !strings.Contains(text, "GET /orders/{token}") || !strings.Contains(text, "recover_test.go") {
		t.Errorf("log: %s", text)
	}
	if strings.Contains(text, "secret-token") || strings.Contains(text, "900000001") {
		t.Errorf("log contains the address: %s", text)
	}
}
