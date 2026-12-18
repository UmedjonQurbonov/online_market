package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

const maxBrandingBody = 1 << 10

type brandingRequest struct {
	PrimaryColor   string `json:"primary_color"`
	SecondaryColor string `json:"secondary_color"`
}

// brandingResponse одинаков для админки и витрины: закрытых данных в нём нет.
type brandingResponse struct {
	brandingRequest
	Logo    *imageResponse  `json:"logo"`
	Banners []imageResponse `json:"banners"`
	// SaleEndsAt - конец акции, null - акции нет или она закончилась.
	SaleEndsAt *time.Time `json:"sale_ends_at"`
}

func newBrandingResponse(p Photos, storeID pgtype.UUID, b store.Branding) brandingResponse {
	response := brandingResponse{
		brandingRequest: brandingRequest{PrimaryColor: b.Primary, SecondaryColor: b.Secondary},
		Banners:         []imageResponse{}, // [] вместо null
	}
	if b.SaleEnds != nil && b.SaleEnds.After(time.Now()) {
		ends := b.SaleEnds.UTC()
		response.SaleEndsAt = &ends
	}
	if p == nil {
		return response
	}
	if b.Logo != nil {
		response.Logo = &imageResponse{
			ID: b.Logo.ID, Width: b.Logo.Width, Height: b.Logo.Height, URLs: newImageURLs(p.LogoURLs(storeID, b.Logo.ID)),
		}
	}
	for _, banner := range b.Banners {
		response.Banners = append(response.Banners, imageResponse{
			ID: banner.ID, Width: banner.Width, Height: banner.Height, URLs: newImageURLs(p.BannerURLs(storeID, banner.ID)),
		})
	}
	return response
}

func handleGetBranding(stores StoreAdmin, p Photos) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		front, err := stores.Storefront(r.Context(), current.ID)
		if err != nil {
			writeBrandingError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, newBrandingResponse(p, current.ID, front.Branding))
	}
}

func handleSaveColors(stores StoreAdmin, p Photos) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		var body brandingRequest
		if !readJSON(w, r, maxBrandingBody, &body) {
			return
		}
		saved, err := stores.SaveColors(r.Context(), sessionFrom(r.Context()).userID, current.ID, body.PrimaryColor, body.SecondaryColor)
		if err != nil {
			writeBrandingError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, newBrandingResponse(p, current.ID, saved))
	}
}

// handleSetLogo принимает файл телом запроса, как handleAddImage.
func handleSetLogo(p Photos) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		data, ok := readImage(w, r)
		if !ok {
			return
		}
		saved, err := p.SetLogo(r.Context(), sessionFrom(r.Context()).userID, current.ID, data)
		if err != nil {
			writeBrandingError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, newBrandingResponse(p, current.ID, saved))
	}
}

func handleDeleteLogo(p Photos) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		if err := p.DeleteLogo(r.Context(), sessionFrom(r.Context()).userID, current.ID); err != nil {
			writeBrandingError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

type saleRequest struct {
	EndsAt *time.Time `json:"ends_at"` // null - убрать акцию
}

func handleSetSale(stores StoreAdmin, p Photos) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		var body saleRequest
		if !readJSON(w, r, maxBrandingBody, &body) {
			return
		}
		saved, err := stores.SetSale(r.Context(), sessionFrom(r.Context()).userID, current.ID, body.EndsAt)
		if err != nil {
			writeBrandingError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, newBrandingResponse(p, current.ID, saved))
	}
}

// handleAddBanner принимает файл телом запроса и возвращает оформление с новым баннером.
func handleAddBanner(p Photos) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		data, ok := readImage(w, r)
		if !ok {
			return
		}
		saved, err := p.AddBanner(r.Context(), sessionFrom(r.Context()).userID, current.ID, data)
		if err != nil {
			writeBrandingError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, newBrandingResponse(p, current.ID, saved))
	}
}

func handleDeleteBanner(p Photos) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		bannerID, ok := pathID(w, r, "bannerId")
		if !ok {
			return
		}
		saved, err := p.DeleteBanner(r.Context(), sessionFrom(r.Context()).userID, current.ID, bannerID)
		if err != nil {
			writeBrandingError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, newBrandingResponse(p, current.ID, saved))
	}
}

func writeBrandingError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound)
	case errors.Is(err, store.ErrInvalidColor):
		writeError(w, http.StatusBadRequest, codeInvalidColor)
	case errors.Is(err, store.ErrInvalidSaleEnd):
		writeError(w, http.StatusBadRequest, codeInvalidSaleEnd)
	default:
		writeImageError(w, "branding", err)
	}
}
