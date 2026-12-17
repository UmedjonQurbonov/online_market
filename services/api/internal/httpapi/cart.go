package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/order"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/quantity"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

// maxCartBody с запасом вмещает order.MaxLines строк.
const maxCartBody = 16 << 10

// Orders рассчитывает корзину и создаёт заказы.
type Orders interface {
	// Quote возвращает order.ErrInvalidCart, если строк слишком много или
	// вариант повторяется.
	Quote(ctx context.Context, storeID pgtype.UUID, lines []order.CartLine, method order.Method) (order.Quote, error)
	// Create возвращает ошибки проверки из пакетов order и phone,
	// *order.ChangedError и *order.LimitError.
	Create(ctx context.Context, storeID pgtype.UUID, request order.Request, input order.Input) (order.Created, error)
	// GuestView возвращает order.ErrNotFound и order.ErrLinkExpired.
	GuestView(ctx context.Context, slug, token string) (order.GuestOrder, error)

	// Остальное - для сотрудников. Get и SetStatus возвращают order.ErrNotFound,
	// если заказа в магазине нет.
	List(ctx context.Context, storeID pgtype.UUID, filter order.Filter) (orders []order.Summary, more bool, err error)
	Get(ctx context.Context, storeID, id pgtype.UUID) (order.Order, error)
	SetStatus(ctx context.Context, userID, storeID, id pgtype.UUID, from, to order.Status, reason string) (order.Order, error)
	Customers(ctx context.Context, storeID pgtype.UUID, filter order.CustomerFilter) (customers []order.Customer, more bool, err error)
	Overview(ctx context.Context, storeID pgtype.UUID, days int) (order.Overview, error)
}

type cartLineRequest struct {
	VariantID string `json:"variant_id"`
	Quantity  string `json:"quantity"`
}

type cartRequest struct {
	Lines  []cartLineRequest `json:"lines"`
	Method *order.Method     `json:"method"`
}

type choiceResponse struct {
	NameRU  string `json:"name_ru"`
	NameTG  string `json:"name_tg"`
	ValueRU string `json:"value_ru"`
	ValueTG string `json:"value_tg"`
}

type cartProduct struct {
	ID           pgtype.UUID      `json:"id"`
	Number       int              `json:"number"`
	NameRU       string           `json:"name_ru"`
	NameTG       string           `json:"name_tg"`
	SKU          string           `json:"sku"`
	Choices      []choiceResponse `json:"choices"`
	Image        *imageURLs       `json:"image"`
	Unit         quantity.Unit    `json:"unit"`
	MinQuantity  decimal.Decimal  `json:"min_quantity"`
	QuantityStep decimal.Decimal  `json:"quantity_step"`
	Price        string           `json:"price"`
	OldPrice     *string          `json:"old_price"`
}

type cartLineResponse struct {
	VariantID pgtype.UUID      `json:"variant_id"`
	Quantity  string           `json:"quantity"`
	Problem   *order.Problem   `json:"problem"`
	Available *decimal.Decimal `json:"available"`
	Product   *cartProduct     `json:"product"`
	Total     *string          `json:"total"`
	OldTotal  *string          `json:"old_total"`
}

type pickupOffer struct {
	AddressRU string `json:"address_ru"`
	AddressTG string `json:"address_tg"`
}

type deliveryOffer struct {
	Price   string `json:"price"`
	TermsRU string `json:"terms_ru"`
	TermsTG string `json:"terms_tg"`
}

func newPickupOffer(c store.CheckoutSettings) *pickupOffer {
	return &pickupOffer{AddressRU: c.PickupAddressRU, AddressTG: c.PickupAddressTG}
}

func newDeliveryOffer(c store.CheckoutSettings) *deliveryOffer {
	return &deliveryOffer{Price: c.DeliveryPrice.String(), TermsRU: c.DeliveryTermsRU, TermsTG: c.DeliveryTermsTG}
}

type cartResponse struct {
	Lines    []cartLineResponse `json:"lines"`
	Valid    bool               `json:"valid"`
	Pickup   *pickupOffer       `json:"pickup"`
	Delivery *deliveryOffer     `json:"delivery"`
	Method   *order.Method      `json:"method"`
	Subtotal string             `json:"subtotal"`
	Discount string             `json:"discount"`
	Shipping *string            `json:"shipping"`
	Total    string             `json:"total"`
	Currency money.Currency     `json:"currency"`
}

// handleQuoteCart считает корзину покупателя. Цен и сумм в запросе нет.
func handleQuoteCart(orders Orders, photos Photos) publicHandler {
	return func(w http.ResponseWriter, r *http.Request, current publicStore) {
		var body cartRequest
		if !readJSON(w, r, maxCartBody, &body) {
			return
		}
		var method order.Method
		if body.Method != nil {
			method = *body.Method
			if method != order.Pickup && method != order.Delivery {
				writeError(w, http.StatusBadRequest, codeInvalidRequest)
				return
			}
		}
		lines, ok := readCartLines(w, body.Lines)
		if !ok {
			return
		}
		quote, err := orders.Quote(r.Context(), current.ID, lines, method)
		if errors.Is(err, order.ErrInvalidCart) {
			writeError(w, http.StatusBadRequest, codeInvalidCart)
			return
		}
		if err != nil {
			slog.Error("quote cart", "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
			return
		}
		writeJSON(w, http.StatusOK, newCartResponse(quote, photos, current.ID))
	}
}

// readCartLines читает ID вариантов или отвечает ошибкой.
func readCartLines(w http.ResponseWriter, input []cartLineRequest) ([]order.CartLine, bool) {
	lines := make([]order.CartLine, len(input))
	for i, line := range input {
		lines[i].Quantity = line.Quantity
		if lines[i].VariantID.Scan(line.VariantID) != nil {
			writeError(w, http.StatusBadRequest, codeInvalidCart)
			return nil, false
		}
	}
	return lines, true
}

func newCartResponse(q order.Quote, photos Photos, storeID pgtype.UUID) cartResponse {
	response := cartResponse{
		Lines: make([]cartLineResponse, len(q.Lines)), Valid: q.Valid(), Currency: q.Total.Currency,
		Subtotal: q.Subtotal.String(), Discount: q.Discount.String(), Shipping: amountText(q.Shipping), Total: q.Total.String(),
	}
	if q.Method != "" {
		response.Method = &q.Method
	}
	if q.Offers(order.Pickup) {
		response.Pickup = newPickupOffer(q.Checkout)
	}
	if q.Offers(order.Delivery) {
		response.Delivery = newDeliveryOffer(q.Checkout)
	}
	for i, line := range q.Lines {
		result := cartLineResponse{
			VariantID: line.VariantID, Quantity: line.Quantity, Available: line.Available,
			Total: amountText(line.Total), OldTotal: amountText(line.OldTotal),
		}
		if line.Problem != "" {
			result.Problem = &line.Problem
		}
		if v := line.Variant; v != nil {
			product := cartProduct{
				ID: v.ProductID, Number: v.ProductNumber, NameRU: v.NameRU, NameTG: v.NameTG, SKU: v.SKU, Choices: make([]choiceResponse, len(v.Choices)),
				Unit: v.Quantity.Unit, MinQuantity: v.Quantity.Min, QuantityStep: v.Quantity.Step,
				Price: v.Price.String(), OldPrice: amountText(v.OldPrice),
			}
			for j, choice := range v.Choices {
				product.Choices[j] = choiceResponse(choice)
			}
			if v.ImageID.Valid {
				urls := urlsOf(photos, storeID, v.ProductID, v.ImageID)
				product.Image = &urls
			}
			result.Product = &product
		}
		response.Lines[i] = result
	}
	return response
}

// amountText записывает сумму, nil - это null.
func amountText(a *money.Amount) *string {
	if a == nil {
		return nil
	}
	text := a.String()
	return &text
}
