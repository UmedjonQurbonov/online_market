package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/phone"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

// maxCheckoutBody вмещает 4 текста по 300 символов, даже записанных как \uXXXX.
const maxCheckoutBody = 16 << 10

type pickupSettings struct {
	Enabled   bool   `json:"enabled"`
	AddressRU string `json:"address_ru"`
	AddressTG string `json:"address_tg"`
}

type deliverySettings struct {
	Enabled bool    `json:"enabled"`
	Price   *string `json:"price"` // null - не указана, "0" - бесплатно
	TermsRU string  `json:"terms_ru"`
	TermsTG string  `json:"terms_tg"`
}

type checkoutSettingsRequest struct {
	Phone    string           `json:"phone"`
	Pickup   pickupSettings   `json:"pickup"`
	Delivery deliverySettings `json:"delivery"`
}

type checkoutSettingsResponse struct {
	checkoutSettingsRequest
	Currency money.Currency `json:"currency"`
	// Ready - указан телефон и включён хотя бы один способ получения.
	Ready bool `json:"ready"`
}

func newCheckoutSettingsResponse(c store.CheckoutSettings) checkoutSettingsResponse {
	response := checkoutSettingsResponse{Currency: money.TJS, Ready: c.Ready()}
	response.Phone = c.Phone
	response.Pickup = pickupSettings{Enabled: c.PickupEnabled, AddressRU: c.PickupAddressRU, AddressTG: c.PickupAddressTG}
	response.Delivery = deliverySettings{Enabled: c.DeliveryEnabled, TermsRU: c.DeliveryTermsRU, TermsTG: c.DeliveryTermsTG}
	if c.DeliveryPrice != nil {
		price := c.DeliveryPrice.String()
		response.Delivery.Price = &price
	}
	return response
}

func handleGetCheckoutSettings(stores StoreAdmin) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		settings, err := stores.Checkout(r.Context(), current.ID)
		if err != nil {
			writeCheckoutError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, newCheckoutSettingsResponse(settings))
	}
}

func handleSaveCheckoutSettings(stores StoreAdmin) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		var body checkoutSettingsRequest
		if !readJSON(w, r, maxCheckoutBody, &body) {
			return
		}
		settings := store.CheckoutSettings{
			Phone: body.Phone, PickupEnabled: body.Pickup.Enabled, PickupAddressRU: body.Pickup.AddressRU, PickupAddressTG: body.Pickup.AddressTG,
			DeliveryEnabled: body.Delivery.Enabled, DeliveryTermsRU: body.Delivery.TermsRU, DeliveryTermsTG: body.Delivery.TermsTG,
		}
		if body.Delivery.Price != nil {
			price, err := money.ParseFee(*body.Delivery.Price, money.TJS)
			if err != nil {
				writeCheckoutError(w, store.ErrInvalidDeliveryPrice)
				return
			}
			settings.DeliveryPrice = &price
		}
		saved, err := stores.SaveCheckout(r.Context(), sessionFrom(r.Context()).userID, current.ID, settings)
		if err != nil {
			writeCheckoutError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, newCheckoutSettingsResponse(saved))
	}
}

func writeCheckoutError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound)
	case errors.Is(err, phone.ErrInvalid):
		writeError(w, http.StatusBadRequest, codeInvalidPhone)
	case errors.Is(err, phone.ErrUnsupportedCountry):
		writeError(w, http.StatusBadRequest, codeUnsupportedCountry)
	case errors.Is(err, store.ErrInvalidPickupAddress):
		writeError(w, http.StatusBadRequest, codeInvalidPickupAddress)
	case errors.Is(err, store.ErrInvalidDeliveryPrice):
		writeError(w, http.StatusBadRequest, codeInvalidDeliveryPrice)
	case errors.Is(err, store.ErrInvalidDeliveryTerms):
		writeError(w, http.StatusBadRequest, codeInvalidDeliveryTerms)
	default:
		slog.Error("checkout settings", "error", err)
		writeError(w, http.StatusInternalServerError, codeInternal)
	}
}
