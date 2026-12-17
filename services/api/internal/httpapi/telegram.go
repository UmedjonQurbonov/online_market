package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/telegram"
)

// Telegram подключает сотрудников к уведомлениям о заказах.
type Telegram interface {
	Connection(ctx context.Context, userID, storeID pgtype.UUID) (telegram.Connection, error)
	Connect(ctx context.Context, userID, storeID pgtype.UUID, lang string) (string, error)
	Disconnect(ctx context.Context, userID, storeID pgtype.UUID) error
	BotURL(ctx context.Context) (string, error)
}

type telegramResponse struct {
	Available   bool       `json:"available"`
	Connected   bool       `json:"connected"`
	Name        string     `json:"name"`
	ConnectedAt *time.Time `json:"connected_at"`
}

// handleGetTelegram отдаёт подключение самого сотрудника, а не всего магазина.
func handleGetTelegram(t Telegram) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		found, err := t.Connection(r.Context(), sessionFrom(r.Context()).userID, current.ID)
		if err != nil {
			writeTelegramError(w, err)
			return
		}
		response := telegramResponse{Available: found.Available, Connected: found.Connected, Name: found.Name}
		if found.Connected {
			response.ConnectedAt = &found.Since
		}
		writeJSON(w, http.StatusOK, response)
	}
}

type telegramLinkRequest struct {
	Lang string `json:"lang"`
}

type telegramLinkResponse struct {
	URL string `json:"url"`
}

// handleLoginBot отдаёт ссылку на бота, который присылает коды входа.
func handleLoginBot(t Telegram) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		url, err := t.BotURL(r.Context())
		if err != nil {
			writeTelegramError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, telegramLinkResponse{URL: url})
	}
}

func handleConnectTelegram(t Telegram) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		var body telegramLinkRequest
		if !readJSON(w, r, maxSettingsBody, &body) {
			return
		}
		url, err := t.Connect(r.Context(), sessionFrom(r.Context()).userID, current.ID, body.Lang)
		if err != nil {
			writeTelegramError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusCreated, telegramLinkResponse{URL: url})
	}
}

func handleDisconnectTelegram(t Telegram) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		if err := t.Disconnect(r.Context(), sessionFrom(r.Context()).userID, current.ID); err != nil {
			writeTelegramError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func writeTelegramError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, telegram.ErrInvalidLang):
		writeError(w, http.StatusBadRequest, codeInvalidRequest)
	case errors.Is(err, telegram.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, codeTelegramUnavailable)
	default:
		slog.Error("telegram connection", "error", err)
		writeError(w, http.StatusInternalServerError, codeInternal)
	}
}
