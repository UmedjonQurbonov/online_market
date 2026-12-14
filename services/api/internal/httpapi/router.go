// Package httpapi содержит HTTP-маршруты и обработчики Go API.
package httpapi

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

const healthTimeout = 2 * time.Second

// Database - то, что нужно маршрутам от базы данных.
type Database interface {
	Ping(ctx context.Context) error
}

// NewRouter собирает маршруты API. Все, кроме /health, доступны только с ключом
// internalKey.
func NewRouter(db Database, stores StoreFinder, codes OTP, sessions Sessions, internalKey string) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Get("/health", handleHealth(db))
	r.Group(func(r chi.Router) {
		r.Use(requireInternalKey(internalKey))
		r.Get("/public/stores/{slug}", handlePublicStore(stores))
		r.Post("/auth/otp", handleSendOTP(codes))
		r.Post("/auth/otp/verify", handleVerifyOTP(codes, sessions))

		r.Group(func(r chi.Router) {
			r.Use(requireSession(sessions))
			r.Get("/auth/session", handleGetSession(sessions))
			r.Delete("/auth/session", handleDeleteSession(sessions))
		})
	})
	return r
}

type healthResponse struct {
	Status string `json:"status"`
}

// handleHealth сообщает, готов ли API работать: отвечает ли PostgreSQL.
// Причина сбоя попадает только в лог, а не в ответ.
func handleHealth(db Database) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
		defer cancel()

		w.Header().Set("Cache-Control", "no-store")
		if err := db.Ping(ctx); err != nil {
			slog.Error("health check: database unavailable", "error", err)
			writeJSON(w, http.StatusServiceUnavailable, healthResponse{Status: "unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
	}
}

// Коды ошибок API. Текст для пользователя выбирает frontend на нужном языке.
const (
	codeNotFound           = "not_found"
	codeInternal           = "internal"
	codeInvalidInternalKey = "invalid_internal_key"
	codeInvalidRequest     = "invalid_request"
	codeInvalidPhone       = "invalid_phone"
	codeUnsupportedCountry = "unsupported_country"
	codeInvalidCode        = "invalid_code"
	codeSMSUnavailable     = "sms_unavailable"
	codeTooManyRequests    = "too_many_requests"
	codeUnauthenticated    = "unauthenticated"
	codeInvalidCSRFToken   = "invalid_csrf_token"
)

type errorResponse struct {
	Code string `json:"code"`
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, errorResponse{Code: code})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("write response", "error", err)
	}
}
