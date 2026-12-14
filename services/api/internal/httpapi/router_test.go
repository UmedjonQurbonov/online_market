package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeDatabase struct{ err error }

func (db fakeDatabase) Ping(context.Context) error { return db.err }

func TestHealth(t *testing.T) {
	rec := request(t, NewRouter(Deps{DB: fakeDatabase{}, InternalKey: testInternalKey}), http.MethodGet, "/health")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got, want := rec.Header().Get("Content-Type"), "application/json; charset=utf-8"; got != want {
		t.Errorf("Content-Type = %q, want %q", got, want)
	}
	if got, want := rec.Header().Get("Cache-Control"), "no-store"; got != want {
		t.Errorf("Cache-Control = %q, want %q", got, want)
	}
	if got, want := strings.TrimSpace(rec.Body.String()), `{"status":"ok"}`; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestHealthDatabaseUnavailable(t *testing.T) {
	db := fakeDatabase{err: errors.New("secret connection details")}
	rec := request(t, NewRouter(Deps{DB: db, InternalKey: testInternalKey}), http.MethodGet, "/health")

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	if got, want := strings.TrimSpace(rec.Body.String()), `{"status":"unavailable"}`; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestRouterRejectsUnknownRequests(t *testing.T) {
	tests := []struct {
		name, method, path string
		want               int
	}{
		{"unknown path", http.MethodGet, "/unknown", http.StatusNotFound},
		{"wrong method", http.MethodPost, "/health", http.StatusMethodNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			NewRouter(Deps{DB: fakeDatabase{}, InternalKey: testInternalKey}).ServeHTTP(rec, httptest.NewRequest(tt.method, tt.path, nil))
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}
