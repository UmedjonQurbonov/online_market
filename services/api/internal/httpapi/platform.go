package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/platform"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/session"
)

// Platform - вход и сессии супер-админов.
type Platform interface {
	ActiveSessions
	// Login возвращает platform.ErrInvalidCode, если вход не разрешён.
	Login(ctx context.Context, phone, smsCode, appCode string) (session.New, error)
}

type platformLoginRequest struct {
	Phone string `json:"phone"`
	Code  string `json:"code"`
	TOTP  string `json:"totp"`
}

// handlePlatformLogin проверяет код из SMS и код приложения. Код из SMS
// запрашивают через /auth/otp, как обычный. Ответ не показывает, является ли
// номер супер-админом.
func handlePlatformLogin(admins Platform) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body platformLoginRequest
		if !readJSON(w, r, maxAuthBody, &body) {
			return
		}
		number, ok := readPhone(w, body.Phone)
		if !ok {
			return
		}
		created, err := admins.Login(r.Context(), number, body.Code, body.TOTP)
		if errors.Is(err, platform.ErrInvalidCode) {
			writeError(w, http.StatusBadRequest, codeInvalidCode)
			return
		}
		if err != nil {
			slog.Error("platform login", "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
			return
		}
		writeNewSession(w, created)
	}
}
