package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

// StoreFinder ищет магазины, доступные покупателям.
type StoreFinder interface {
	// GetPublicStoreBySlug возвращает pgx.ErrNoRows, если магазина нет
	// или он не опубликован либо заблокирован.
	GetPublicStoreBySlug(ctx context.Context, slug string) (queries.GetPublicStoreBySlugRow, error)
}

// Storefronts отдаёт контакты и оформление магазина.
type Storefronts interface {
	Storefront(ctx context.Context, storeID pgtype.UUID) (store.Storefront, error)
}

// publicStoreResponse содержит только то, что магазин показывает всем.
type publicStoreResponse struct {
	Slug     string           `json:"slug"`
	Name     string           `json:"name"`
	Phone    string           `json:"phone"`
	Pickup   *pickupOffer     `json:"pickup"`
	Delivery *deliveryOffer   `json:"delivery"`
	Currency money.Currency   `json:"currency"`
	Branding brandingResponse `json:"branding"`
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

// handlePublicStore отдаёт витрине название, контакты и оформление магазина. Адрес и
// условия выключенного способа не отдаются: владелец их больше не показывает.
func handlePublicStore(stores Storefronts, p Photos) publicHandler {
	return func(w http.ResponseWriter, r *http.Request, current queries.GetPublicStoreBySlugRow) {
		front, err := stores.Storefront(r.Context(), current.ID)
		if err != nil {
			slog.Error("get storefront", "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
			return
		}
		settings := front.Checkout
		response := publicStoreResponse{
			Slug: current.Slug, Name: current.Name, Phone: settings.Phone, Currency: money.TJS,
			Branding: newBrandingResponse(p, current.ID, front.Branding),
		}
		if settings.PickupEnabled {
			response.Pickup = newPickupOffer(settings)
		}
		if settings.DeliveryEnabled {
			response.Delivery = newDeliveryOffer(settings)
		}
		writeJSON(w, http.StatusOK, response)
	}
}
