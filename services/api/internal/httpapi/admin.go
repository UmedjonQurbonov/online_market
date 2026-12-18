package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

const maxSettingsBody = 4 << 10

// StoreAdmin управляет магазинами от имени сотрудников.
type StoreAdmin interface {
	List(ctx context.Context, userID pgtype.UUID) ([]store.Store, error)
	// Get возвращает store.ErrNotFound, если пользователь не состоит в магазине.
	Get(ctx context.Context, userID, storeID pgtype.UUID) (store.Store, error)
	Create(ctx context.Context, userID pgtype.UUID, slug, name string) (store.Store, error)
	Rename(ctx context.Context, userID, storeID pgtype.UUID, name string) (string, error)
	Checkout(ctx context.Context, storeID pgtype.UUID) (store.CheckoutSettings, error)
	Storefront(ctx context.Context, storeID pgtype.UUID) (store.Storefront, error)
	SaveColors(ctx context.Context, userID, storeID pgtype.UUID, primary, secondary string) (store.Branding, error)
	SetSale(ctx context.Context, userID, storeID pgtype.UUID, ends *time.Time) (store.Branding, error)
	// Missing возвращает, чего не хватает для публикации.
	Missing(ctx context.Context, storeID pgtype.UUID) ([]store.Requirement, error)
	SetPublished(ctx context.Context, userID, storeID pgtype.UUID, published bool) error
	// CreatePreview возвращает токен для просмотра неопубликованного магазина.
	CreatePreview(ctx context.Context, storeID pgtype.UUID) (string, error)
	SaveCheckout(ctx context.Context, userID, storeID pgtype.UUID, settings store.CheckoutSettings) (store.CheckoutSettings, error)
}

// storeHandler обрабатывает запрос к магазину, доступ к которому уже проверен.
// ID магазина нужно брать из current, а не из запроса.
type storeHandler func(w http.ResponseWriter, r *http.Request, current store.Store)

// inStore проверяет членство и разрешение при каждом запросе (ADR-002). Все
// маршруты /admin/stores/{storeId}/... создаются через эту функцию.
//
// Чужой и несуществующий магазин дают одинаковый 404. Заблокированный магазин
// сотрудник может смотреть, но не может менять.
func inStore(stores StoreAdmin, permission store.Permission, next storeHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var storeID pgtype.UUID
		if err := storeID.Scan(chi.URLParam(r, "storeId")); err != nil {
			writeError(w, http.StatusNotFound, codeNotFound)
			return
		}
		current, err := stores.Get(r.Context(), sessionFrom(r.Context()).userID, storeID)
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, codeNotFound)
			return
		}
		if err != nil {
			slog.Error("check store access", "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
			return
		}
		if !current.Role.Can(permission) {
			writeError(w, http.StatusForbidden, codeForbidden)
			return
		}
		if !safeMethod(r.Method) && current.Status != store.StatusActive {
			writeError(w, http.StatusForbidden, codeStoreInactive)
			return
		}
		next(w, r, current)
	}
}

type storeResponse struct {
	ID        string     `json:"id"`
	Slug      string     `json:"slug"`
	Name      string     `json:"name"`
	Status    string     `json:"status"`
	Published bool       `json:"published"`
	Role      store.Role `json:"role"`
	// Permissions нужны интерфейсу, чтобы не показывать недоступное. Права
	// всё равно проверяются при каждом запросе.
	Permissions []store.Permission `json:"permissions"`
}

func newStoreResponse(s store.Store) storeResponse {
	return storeResponse{
		ID: s.ID.String(), Slug: s.Slug, Name: s.Name, Status: s.Status,
		Published: s.Published, Role: s.Role, Permissions: s.Role.Permissions(),
	}
}

type storeListResponse struct {
	Stores []storeResponse `json:"stores"`
}

// handleListStores отдаёт магазины текущего пользователя.
func handleListStores(stores StoreAdmin) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		list, err := stores.List(r.Context(), sessionFrom(r.Context()).userID)
		if err != nil {
			slog.Error("list stores", "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
			return
		}
		response := storeListResponse{Stores: []storeResponse{}} // [] вместо null
		for _, s := range list {
			response.Stores = append(response.Stores, newStoreResponse(s))
		}
		writeJSON(w, http.StatusOK, response)
	}
}

type createStoreRequest struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// handleCreateStore создаёт магазин текущему пользователю.
func handleCreateStore(stores StoreAdmin) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body createStoreRequest
		if !readJSON(w, r, maxSettingsBody, &body) {
			return
		}
		created, err := stores.Create(r.Context(), sessionFrom(r.Context()).userID, body.Slug, body.Name)
		switch {
		case err == nil:
			writeJSON(w, http.StatusCreated, newStoreResponse(created))
		case errors.Is(err, store.ErrInvalidName):
			writeError(w, http.StatusBadRequest, codeInvalidName)
		case errors.Is(err, store.ErrInvalidSlug):
			writeError(w, http.StatusBadRequest, codeInvalidSlug)
		case errors.Is(err, store.ErrSlugTaken):
			writeError(w, http.StatusConflict, codeSlugTaken)
		case errors.Is(err, store.ErrLimitReached):
			writeError(w, http.StatusForbidden, codeStoreLimitReached)
		default:
			slog.Error("create store", "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
		}
	}
}

func handleGetStore(w http.ResponseWriter, _ *http.Request, current store.Store) {
	writeJSON(w, http.StatusOK, newStoreResponse(current))
}

type updateStoreRequest struct {
	Name string `json:"name"`
}

// handleUpdateStore меняет настройки магазина. Пока это только название.
func handleUpdateStore(stores StoreAdmin) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		var body updateStoreRequest
		if !readJSON(w, r, maxSettingsBody, &body) {
			return
		}
		name, err := stores.Rename(r.Context(), sessionFrom(r.Context()).userID, current.ID, body.Name)
		if errors.Is(err, store.ErrInvalidName) {
			writeError(w, http.StatusBadRequest, codeInvalidName)
			return
		}
		if err != nil {
			slog.Error("update store", "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
			return
		}
		current.Name = name
		writeJSON(w, http.StatusOK, newStoreResponse(current))
	}
}
