package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/catalog"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

const maxCategoryBody = 4 << 10

// Catalog управляет каталогом магазина.
type Catalog interface {
	Categories(ctx context.Context, storeID pgtype.UUID) ([]catalog.Category, error)
	CreateCategory(ctx context.Context, userID, storeID pgtype.UUID, input catalog.CategoryInput) (catalog.Category, error)
	UpdateCategory(ctx context.Context, userID, storeID, id pgtype.UUID, input catalog.CategoryInput) (catalog.Category, error)
	DeleteCategory(ctx context.Context, userID, storeID, id pgtype.UUID) error
}

// pgtype.UUID записывает пустое значение в JSON как null.
type categoryResponse struct {
	ID       pgtype.UUID `json:"id"`
	ParentID pgtype.UUID `json:"parent_id"`
	NameRU   string      `json:"name_ru"`
	NameTG   string      `json:"name_tg"`
}

func newCategoryResponse(c catalog.Category) categoryResponse {
	return categoryResponse{ID: c.ID, ParentID: c.ParentID, NameRU: c.NameRU, NameTG: c.NameTG}
}

type categoryListResponse struct {
	Categories []categoryResponse `json:"categories"`
}

// handleListCategories отдаёт все категории плоским списком.
func handleListCategories(catalogs Catalog) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		list, err := catalogs.Categories(r.Context(), current.ID)
		if err != nil {
			writeCategoryError(w, err)
			return
		}
		response := categoryListResponse{Categories: []categoryResponse{}} // [] вместо null
		for _, c := range list {
			response.Categories = append(response.Categories, newCategoryResponse(c))
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func handleCreateCategory(catalogs Catalog) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		input, ok := readCategory(w, r)
		if !ok {
			return
		}
		created, err := catalogs.CreateCategory(r.Context(), sessionFrom(r.Context()).userID, current.ID, input)
		if err != nil {
			writeCategoryError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, newCategoryResponse(created))
	}
}

func handleUpdateCategory(catalogs Catalog) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		id, ok := categoryID(w, r)
		if !ok {
			return
		}
		input, ok := readCategory(w, r)
		if !ok {
			return
		}
		updated, err := catalogs.UpdateCategory(r.Context(), sessionFrom(r.Context()).userID, current.ID, id, input)
		if err != nil {
			writeCategoryError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, newCategoryResponse(updated))
	}
}

func handleDeleteCategory(catalogs Catalog) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		id, ok := categoryID(w, r)
		if !ok {
			return
		}
		if err := catalogs.DeleteCategory(r.Context(), sessionFrom(r.Context()).userID, current.ID, id); err != nil {
			writeCategoryError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func categoryID(w http.ResponseWriter, r *http.Request) (id pgtype.UUID, ok bool) {
	if err := id.Scan(chi.URLParam(r, "categoryId")); err != nil {
		writeError(w, http.StatusNotFound, codeNotFound)
		return id, false
	}
	return id, true
}

type categoryRequest struct {
	ParentID *string `json:"parent_id"`
	NameRU   string  `json:"name_ru"`
	NameTG   string  `json:"name_tg"`
}

func readCategory(w http.ResponseWriter, r *http.Request) (catalog.CategoryInput, bool) {
	var body categoryRequest
	if !readJSON(w, r, maxCategoryBody, &body) {
		return catalog.CategoryInput{}, false
	}
	input := catalog.CategoryInput{NameRU: body.NameRU, NameTG: body.NameTG}
	if body.ParentID != nil {
		if err := input.ParentID.Scan(*body.ParentID); err != nil {
			writeError(w, http.StatusBadRequest, codeInvalidParent)
			return catalog.CategoryInput{}, false
		}
	}
	return input, true
}

func writeCategoryError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound)
	case errors.Is(err, catalog.ErrInvalidNameRU):
		writeError(w, http.StatusBadRequest, codeInvalidName)
	case errors.Is(err, catalog.ErrInvalidNameTG):
		writeError(w, http.StatusBadRequest, codeInvalidNameTG)
	case errors.Is(err, catalog.ErrInvalidParent):
		writeError(w, http.StatusBadRequest, codeInvalidParent)
	case errors.Is(err, catalog.ErrTooDeep):
		writeError(w, http.StatusBadRequest, codeCategoryTooDeep)
	case errors.Is(err, catalog.ErrExists):
		writeError(w, http.StatusConflict, codeCategoryExists)
	case errors.Is(err, catalog.ErrNotEmpty):
		writeError(w, http.StatusConflict, codeCategoryNotEmpty)
	case errors.Is(err, catalog.ErrLimitReached):
		writeError(w, http.StatusForbidden, codeCategoryLimitReached)
	default:
		slog.Error("categories", "error", err)
		writeError(w, http.StatusInternalServerError, codeInternal)
	}
}
