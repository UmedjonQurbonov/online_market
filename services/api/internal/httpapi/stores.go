package httpapi

import (
	"context"
	"crypto/sha256"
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
	// FindPreviewStore ищет неопубликованный магазин по хешу токена предпросмотра.
	// Возвращает pgx.ErrNoRows, если токен к этому магазину не подходит.
	FindPreviewStore(ctx context.Context, slug string, tokenHash [sha256.Size]byte) (queries.GetPublicStoreBySlugRow, error)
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
	// Preview - магазин не опубликован и открыт по ссылке предпросмотра.
	Preview bool `json:"preview"`
}

// previewTokenHeader - токен из ссылки предпросмотра. Это секрет, в лог он не
// попадает.
const previewTokenHeader = "X-Preview-Token"

// publicStore - магазин, который открыл покупатель или владелец в предпросмотре.
type publicStore struct {
	queries.GetPublicStoreBySlugRow
	preview bool
}

// publicHandler обрабатывает запрос покупателя к открытому магазину.
type publicHandler func(w http.ResponseWriter, r *http.Request, current publicStore)

// inStorefront находит магазин по slug: опубликованный или по токену
// предпросмотра. Через неё создаются маршруты, которые только показывают магазин.
func inStorefront(stores StoreFinder, next publicHandler) http.HandlerFunc {
	return withStore(stores, true, next)
}

// inPublicStore находит только опубликованный магазин. Для маршрутов, которые
// что-то меняют: в предпросмотре заказать нельзя (ADR-010).
func inPublicStore(stores StoreFinder, next publicHandler) http.HandlerFunc {
	return withStore(stores, false, next)
}

// withStore отвечает одинаковым 404 для несуществующего, неопубликованного и
// заблокированного магазина (ADR-002).
func withStore(stores StoreFinder, allowPreview bool, next publicHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		slug := chi.URLParam(r, "slug")
		if !store.ValidSlug(slug) {
			writeError(w, http.StatusNotFound, codeNotFound)
			return
		}
		var found publicStore
		var err error
		found.GetPublicStoreBySlugRow, err = stores.GetPublicStoreBySlug(r.Context(), slug)
		if token := r.Header.Get(previewTokenHeader); allowPreview && token != "" && errors.Is(err, pgx.ErrNoRows) {
			found.preview = true
			found.GetPublicStoreBySlugRow, err = stores.FindPreviewStore(r.Context(), slug, sha256.Sum256([]byte(token)))
		}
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
	return func(w http.ResponseWriter, r *http.Request, current publicStore) {
		front, err := stores.Storefront(r.Context(), current.ID)
		if err != nil {
			slog.Error("get storefront", "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
			return
		}
		settings := front.Checkout
		response := publicStoreResponse{
			Slug: current.Slug, Name: current.Name, Phone: settings.Phone, Currency: money.TJS,
			Branding: newBrandingResponse(p, current.ID, front.Branding), Preview: current.preview,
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
