package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/order"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/quantity"
)

// orderTokenHeader - токен из ссылки покупателя. В адресе запроса он попал бы в логи.
const orderTokenHeader = "X-Order-Token"

type guestLineResponse struct {
	NameRU   string           `json:"name_ru"`
	NameTG   string           `json:"name_tg"`
	Choices  []choiceResponse `json:"choices"`
	Unit     quantity.Unit    `json:"unit"`
	Quantity decimal.Decimal  `json:"quantity"`
	Price    string           `json:"price"`
	OldPrice *string          `json:"old_price"`
	Total    string           `json:"total"`
}

type orderStoreResponse struct {
	Name            string           `json:"name"`
	Phone           string           `json:"phone"`
	PickupAddressRU string           `json:"pickup_address_ru"`
	PickupAddressTG string           `json:"pickup_address_tg"`
	Branding        brandingResponse `json:"branding"`
}

type guestOrderResponse struct {
	Number        int64               `json:"number"`
	Status        order.Status        `json:"status"`
	CreatedAt     time.Time           `json:"created_at"`
	Lang          string              `json:"lang"`
	Method        order.Method        `json:"method"`
	MaskedPhone   string              `json:"masked_phone"`
	MaskedAddress string              `json:"masked_address"`
	Lines         []guestLineResponse `json:"lines"`
	Subtotal      string              `json:"subtotal"`
	Discount      string              `json:"discount"`
	Shipping      *string             `json:"shipping"`
	Total         string              `json:"total"`
	Currency      money.Currency      `json:"currency"`
	Store         orderStoreResponse  `json:"store"`
}

// handleOrderStatus отдаёт заказ по токену покупателя. Другой защиты у заказа
// нет, поэтому токен не попадает в лог и ответ не кешируется.
func handleOrderStatus(orders Orders, p Photos) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		o, err := orders.GuestView(r.Context(), chi.URLParam(r, "slug"), r.Header.Get(orderTokenHeader))
		switch {
		case errors.Is(err, order.ErrNotFound):
			writeError(w, http.StatusNotFound, codeNotFound)
			return
		case errors.Is(err, order.ErrLinkExpired):
			writeError(w, http.StatusGone, codeLinkExpired)
			return
		case err != nil:
			slog.Error("get order status", "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
			return
		}
		response := guestOrderResponse{
			Number: o.Number, Status: o.Status, CreatedAt: o.CreatedAt, Lang: o.Lang, Method: o.Method,
			MaskedPhone: o.MaskedPhone, MaskedAddress: o.MaskedAddress, Lines: make([]guestLineResponse, len(o.Lines)),
			Subtotal: o.Subtotal.String(), Discount: o.Discount.String(), Shipping: amountText(o.Shipping),
			Total: o.Total.String(), Currency: o.Total.Currency,
			Store: orderStoreResponse{
				Name: o.StoreName, Phone: o.StorePhone, PickupAddressRU: o.PickupAddressRU, PickupAddressTG: o.PickupAddressTG,
				Branding: newBrandingResponse(p, o.StoreID, o.Branding),
			},
		}
		for i, line := range o.Lines {
			response.Lines[i] = guestLineResponse{
				NameRU: line.NameRU, NameTG: line.NameTG, Choices: make([]choiceResponse, len(line.Choices)),
				Unit: line.Unit, Quantity: line.Quantity, Price: line.Price.String(), OldPrice: amountText(line.OldPrice), Total: line.Total.String(),
			}
			for j, choice := range line.Choices {
				response.Lines[i].Choices[j] = choiceResponse(choice)
			}
		}
		writeJSON(w, http.StatusOK, response)
	}
}
