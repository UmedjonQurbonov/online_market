package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

type publicationResponse struct {
	Published bool                `json:"published"`
	Missing   []store.Requirement `json:"missing"`
}

func handleGetPublication(stores StoreAdmin) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		missing, err := stores.Missing(r.Context(), current.ID)
		if err != nil {
			writePublicationError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, publicationResponse{Published: current.Published, Missing: missing})
	}
}

// handleSetPublished открывает магазин покупателям или закрывает его.
func handleSetPublished(stores StoreAdmin, published bool) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		if err := stores.SetPublished(r.Context(), sessionFrom(r.Context()).userID, current.ID, published); err != nil {
			writePublicationError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

type previewResponse struct {
	Token string `json:"token"`
}

func handleCreatePreview(stores StoreAdmin) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		token, err := stores.CreatePreview(r.Context(), current.ID)
		if err != nil {
			writePublicationError(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusCreated, previewResponse{Token: token})
	}
}

func writePublicationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound)
	case errors.Is(err, store.ErrNotReady):
		writeError(w, http.StatusConflict, codeStoreNotReady)
	default:
		slog.Error("store publication", "error", err)
		writeError(w, http.StatusInternalServerError, codeInternal)
	}
}
