package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"time"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/otp"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/phone"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/session"
)

const maxAuthBody = 1 << 10

// OTP выдаёт и проверяет коды входа.
type OTP interface {
	Send(ctx context.Context, phone string, network netip.Prefix, lang otp.Lang) error
	Verify(ctx context.Context, phone, code string) error
}

type sendOTPRequest struct {
	Phone string   `json:"phone"`
	Lang  otp.Lang `json:"lang"`
}

type verifyOTPRequest struct {
	Phone string `json:"phone"`
	Code  string `json:"code"`
}

// handleSendOTP отправляет код. Ответ не зависит от того, зарегистрирован ли номер.
func handleSendOTP(codes OTP) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body sendOTPRequest
		if !readJSON(w, r, maxAuthBody, &body) {
			return
		}
		switch body.Lang {
		case otp.Russian, otp.Tajik:
		case "":
			body.Lang = otp.Russian
		default:
			writeError(w, http.StatusBadRequest, codeInvalidRequest)
			return
		}
		number, ok := readPhone(w, body.Phone)
		if !ok {
			return
		}
		network, err := clientNetwork(r)
		if err == nil {
			err = codes.Send(r.Context(), number, network, body.Lang)
		}
		var limit *otp.LimitError
		switch {
		case err == nil:
			w.WriteHeader(http.StatusNoContent)
		case errors.As(err, &limit):
			w.Header().Set("Retry-After", strconv.FormatInt(int64(limit.RetryAfter/time.Second), 10))
			writeError(w, http.StatusTooManyRequests, codeTooManyRequests)
		case errors.Is(err, otp.ErrNotSent), errors.Is(err, otp.ErrPlatformLimit):
			slog.Error("send otp", "error", err)
			writeError(w, http.StatusServiceUnavailable, codeSMSUnavailable)
		default:
			slog.Error("send otp", "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
		}
	}
}

type newSessionResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

// handleVerifyOTP проверяет код и создаёт сессию. Токен получает только сервер
// Next.js, он сохраняет его в cookie браузера.
func handleVerifyOTP(codes OTP, sessions Sessions) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body verifyOTPRequest
		if !readJSON(w, r, maxAuthBody, &body) {
			return
		}
		number, ok := readPhone(w, body.Phone)
		if !ok {
			return
		}
		err := codes.Verify(r.Context(), number, body.Code)
		if errors.Is(err, otp.ErrInvalidCode) {
			writeError(w, http.StatusBadRequest, codeInvalidCode)
			return
		}
		if err != nil {
			slog.Error("verify otp", "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
			return
		}
		created, err := sessions.Create(r.Context(), number)
		if err != nil {
			slog.Error("create session", "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
			return
		}
		writeNewSession(w, created)
	}
}

func writeNewSession(w http.ResponseWriter, created session.New) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, newSessionResponse{Token: created.Token, ExpiresAt: created.ExpiresAt})
}

// readPhone нормализует номер или отвечает ошибкой.
func readPhone(w http.ResponseWriter, input string) (string, bool) {
	number, err := phone.Normalize(input)
	if errors.Is(err, phone.ErrUnsupportedCountry) {
		writeError(w, http.StatusBadRequest, codeUnsupportedCountry)
		return "", false
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidPhone)
		return "", false
	}
	return number, true
}

// readJSON читает из тела ровно один объект JSON не больше limit байт без
// неизвестных полей. Иначе отвечает 400. Тело не попадает в лог.
func readJSON(w http.ResponseWriter, r *http.Request, limit int64, dst any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err == nil {
		if _, err := decoder.Token(); err == io.EOF {
			return true // после объекта ничего нет
		}
	}
	writeError(w, http.StatusBadRequest, codeInvalidRequest)
	return false
}
