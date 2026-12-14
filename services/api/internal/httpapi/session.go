package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/session"
)

const csrfHeader = "X-CSRF-Token"

// ActiveSessions проверяет и завершает сессии одного вида.
type ActiveSessions interface {
	// Authenticate возвращает session.ErrNotFound, если сессия не действует.
	Authenticate(ctx context.Context, token string) (pgtype.UUID, error)
	Phone(ctx context.Context, userID pgtype.UUID) (string, error)
	Delete(ctx context.Context, token string) error
}

// Sessions - сессии владельцев и сотрудников.
type Sessions interface {
	ActiveSessions
	Create(ctx context.Context, phone string) (session.New, error)
}

// currentSession - сессия запроса, который прошёл requireSession.
type currentSession struct {
	token  string
	userID pgtype.UUID
}

type sessionKey struct{}

func sessionFrom(ctx context.Context) currentSession {
	current, ok := ctx.Value(sessionKey{}).(currentSession)
	if !ok {
		panic("httpapi: route is not protected by requireSession")
	}
	return current
}

// requireSession пропускает запросы с действующей сессией. Изменяющие запросы
// требуют ещё и CSRF-токен этой сессии (ADR-003).
func requireSession(sessions ActiveSessions) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || token == "" {
				writeError(w, http.StatusUnauthorized, codeUnauthenticated)
				return
			}
			userID, err := sessions.Authenticate(r.Context(), token)
			if errors.Is(err, session.ErrNotFound) {
				writeError(w, http.StatusUnauthorized, codeUnauthenticated)
				return
			}
			if err != nil {
				slog.Error("authenticate", "error", err)
				writeError(w, http.StatusInternalServerError, codeInternal)
				return
			}
			if !safeMethod(r.Method) && !session.ValidCSRFToken(token, r.Header.Get(csrfHeader)) {
				writeError(w, http.StatusForbidden, codeInvalidCSRFToken)
				return
			}
			ctx := context.WithValue(r.Context(), sessionKey{}, currentSession{token: token, userID: userID})
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// safeMethod сообщает, что запрос ничего не изменяет.
func safeMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

type sessionResponse struct {
	Phone     string `json:"phone"`
	CSRFToken string `json:"csrf_token"`
}

// handleGetSession отдаёт данные текущего пользователя и CSRF-токен для форм.
func handleGetSession(sessions ActiveSessions) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		current := sessionFrom(r.Context())
		phone, err := sessions.Phone(r.Context(), current.userID)
		if err != nil {
			slog.Error("get session", "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
			return
		}
		writeJSON(w, http.StatusOK, sessionResponse{Phone: phone, CSRFToken: session.CSRFToken(current.token)})
	}
}

// handleDeleteSession - выход на этом устройстве.
func handleDeleteSession(sessions ActiveSessions) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := sessions.Delete(r.Context(), sessionFrom(r.Context()).token); err != nil {
			slog.Error("delete session", "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
