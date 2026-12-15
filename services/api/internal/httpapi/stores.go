package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

// StoreFinder ищет магазины, доступные покупателям.
type StoreFinder interface {
	// GetPublicStoreBySlug возвращает pgx.ErrNoRows, если магазина нет
	// или он не опубликован либо заблокирован.
	GetPublicStoreBySlug(ctx context.Context, slug string) (queries.GetPublicStoreBySlugRow, error)
}

type publicStoreResponse struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// publicHandler обрабатывает запрос покупателя к открытому магазину.
type publicHandler func(w http.ResponseWriter, r *http.Request, current queries.GetPublicStoreBySlugRow)

// inPublicStore находит магазин по slug. Все маршруты /public/stores/{slug}
// создаются через эту функцию. Ответ 404 одинаков для несуществующего,
// неопубликованного и заблокированного магазина (ADR-002).
func inPublicStore(stores StoreFinder, next publicHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		slug := chi.URLParam(r, "slug")
		if !store.ValidSlug(slug) {
			writeError(w, http.StatusNotFound, codeNotFound)
			return
		}
		found, err := stores.GetPublicStoreBySlug(r.Context(), slug)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, codeNotFound)
			return
		}
		if err != nil {
			slog.Error("get public store", "slug", slug, "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
			return
		}
		next(w, r, found)
	}
}

// handlePublicStore отдаёт витрине данные магазина.
func handlePublicStore(w http.ResponseWriter, _ *http.Request, current queries.GetPublicStoreBySlugRow) {
	writeJSON(w, http.StatusOK, publicStoreResponse{Slug: current.Slug, Name: current.Name})
}
