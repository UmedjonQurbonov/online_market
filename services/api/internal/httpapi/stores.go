package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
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

const maxSlugLength = 40

// Тот же формат, что в ограничении stores_slug_format.
var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func validSlug(slug string) bool {
	return len(slug) >= 3 && len(slug) <= maxSlugLength && slugPattern.MatchString(slug)
}

// handlePublicStore отдаёт витрине данные магазина. Ответ 404 одинаков для
// несуществующего, неопубликованного и заблокированного магазина (ADR-002).
func handlePublicStore(stores StoreFinder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		slug := chi.URLParam(r, "slug")
		if !validSlug(slug) {
			writeError(w, http.StatusNotFound, codeNotFound)
			return
		}
		store, err := stores.GetPublicStoreBySlug(r.Context(), slug)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, codeNotFound)
			return
		}
		if err != nil {
			slog.Error("get public store", "slug", slug, "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
			return
		}
		writeJSON(w, http.StatusOK, publicStoreResponse{Slug: store.Slug, Name: store.Name})
	}
}
