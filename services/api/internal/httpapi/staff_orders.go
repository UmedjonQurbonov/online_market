package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/order"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/quantity"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

// maxStatusBody вмещает причину отмены.
const maxStatusBody = 8 << 10

type orderSummary struct {
	ID             pgtype.UUID    `json:"id"`
	Number         int64          `json:"number"`
	Status         order.Status   `json:"status"`
	CreatedAt      time.Time      `json:"created_at"`
	CustomerName   string         `json:"customer_name"`
	CustomerPhone  string         `json:"customer_phone"`
	Method         order.Method   `json:"method"`
	Total          string         `json:"total"`
	Currency       money.Currency `json:"currency"`
	LineCount      int            `json:"line_count"`
	ReserveExpired bool           `json:"reserve_expired"`
}

func newOrderSummary(o order.Summary) orderSummary {
	return orderSummary{
		ID: o.ID, Number: o.Number, Status: o.Status, CreatedAt: o.CreatedAt, CustomerName: o.CustomerName, CustomerPhone: o.CustomerPhone,
		Method: o.Method, Total: o.Total.String(), Currency: o.Total.Currency, LineCount: o.LineCount, ReserveExpired: o.ReserveExpired,
	}
}

type orderListResponse struct {
	Orders     []orderSummary `json:"orders"`
	NextCursor *string        `json:"next_cursor"`
}

type orderLineResponse struct {
	Position  int              `json:"position"`
	ProductID pgtype.UUID      `json:"product_id"`
	NameRU    string           `json:"name_ru"`
	NameTG    string           `json:"name_tg"`
	SKU       string           `json:"sku"`
	Choices   []choiceResponse `json:"choices"`
	Unit      quantity.Unit    `json:"unit"`
	Quantity  decimal.Decimal  `json:"quantity"`
	Price     string           `json:"price"`
	OldPrice  *string          `json:"old_price"`
	Total     string           `json:"total"`
}

type orderEventResponse struct {
	OldStatus *order.Status `json:"old_status"`
	NewStatus order.Status  `json:"new_status"`
	Reason    string        `json:"reason"`
	UserPhone *string       `json:"user_phone"`
	CreatedAt time.Time     `json:"created_at"`
}

type relatedOrderResponse struct {
	ID        pgtype.UUID    `json:"id"`
	Number    int64          `json:"number"`
	Status    order.Status   `json:"status"`
	CreatedAt time.Time      `json:"created_at"`
	Total     string         `json:"total"`
	Currency  money.Currency `json:"currency"`
}

type orderResponse struct {
	orderSummary
	Comment       string                 `json:"comment"`
	Lang          string                 `json:"lang"`
	Address       string                 `json:"address"`
	Landmark      string                 `json:"landmark"`
	Subtotal      string                 `json:"subtotal"`
	Discount      string                 `json:"discount"`
	Shipping      *string                `json:"shipping"`
	ReservedUntil *time.Time             `json:"reserved_until"`
	Lines         []orderLineResponse    `json:"lines"`
	History       []orderEventResponse   `json:"history"`
	Related       []relatedOrderResponse `json:"related"`
}

func newOrderResponse(o order.Order) orderResponse {
	response := orderResponse{
		orderSummary: newOrderSummary(o.Summary), Comment: o.Comment, Lang: o.Lang, Address: o.Address, Landmark: o.Landmark,
		Subtotal: o.Subtotal.String(), Discount: o.Discount.String(), Shipping: amountText(o.Shipping), ReservedUntil: o.ReservedUntil,
		Lines: make([]orderLineResponse, len(o.Lines)), History: make([]orderEventResponse, len(o.History)),
		Related: make([]relatedOrderResponse, len(o.Related)),
	}
	for i, line := range o.Lines {
		response.Lines[i] = orderLineResponse{
			Position: line.Position, ProductID: line.ProductID, NameRU: line.NameRU, NameTG: line.NameTG, SKU: line.SKU,
			Choices: make([]choiceResponse, len(line.Choices)), Unit: line.Unit, Quantity: line.Quantity,
			Price: line.Price.String(), OldPrice: amountText(line.OldPrice), Total: line.Total.String(),
		}
		for j, choice := range line.Choices {
			response.Lines[i].Choices[j] = choiceResponse(choice)
		}
	}
	for i, event := range o.History {
		response.History[i] = orderEventResponse{NewStatus: event.New, Reason: event.Reason, CreatedAt: event.CreatedAt}
		if event.Old != "" {
			response.History[i].OldStatus = &event.Old
		}
		if event.UserPhone != "" {
			response.History[i].UserPhone = &event.UserPhone
		}
	}
	for i, other := range o.Related {
		response.Related[i] = relatedOrderResponse{
			ID: other.ID, Number: other.Number, Status: other.Status, CreatedAt: other.CreatedAt,
			Total: other.Total.String(), Currency: other.Total.Currency,
		}
	}
	return response
}

// handleListOrders отдаёт страницу заказов. Фильтры передаются в адресе.
func handleListOrders(orders Orders) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		query := r.URL.Query()
		filter := order.Filter{Status: order.Status(query.Get("status"))}
		if filter.Status != "" && !filter.Status.Valid() {
			writeError(w, http.StatusBadRequest, codeInvalidStatus)
			return
		}
		var ok bool
		if filter.Search, ok = orderSearch(query.Get("q")); !ok {
			writeError(w, http.StatusBadRequest, codeInvalidRequest)
			return
		}
		if cursor := query.Get("cursor"); cursor != "" {
			var err error
			if filter.Cursor, err = strconv.ParseInt(cursor, 10, 64); err != nil || filter.Cursor < 1 {
				writeError(w, http.StatusBadRequest, codeInvalidRequest)
				return
			}
		}
		list, more, err := orders.List(r.Context(), current.ID, filter)
		if err != nil {
			writeOrderError(w, "list orders", err)
			return
		}
		response := orderListResponse{Orders: make([]orderSummary, len(list))}
		for i, o := range list {
			response.Orders[i] = newOrderSummary(o)
		}
		if more {
			next := strconv.FormatInt(list[len(list)-1].Number, 10)
			response.NextCursor = &next
		}
		writeJSON(w, http.StatusOK, response)
	}
}

// orderSearch оставляет от запроса цифры: номер заказа и телефон записывают
// по-разному. Текст без цифр или с буквами не подходит.
func orderSearch(text string) (string, bool) {
	if text = strings.TrimSpace(text); text == "" {
		return "", true
	}
	var digits strings.Builder
	for _, r := range text {
		switch {
		case r >= '0' && r <= '9':
			digits.WriteRune(r)
		case !strings.ContainsRune("+()-.№#  ", r):
			return "", false
		}
	}
	search := strings.TrimPrefix(digits.String(), "00") // 00992... - то же, что +992...
	return search, search != "" && len(search) <= 20
}

func handleGetOrder(orders Orders) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		id, ok := pathID(w, r, "orderId")
		if !ok {
			return
		}
		found, err := orders.Get(r.Context(), current.ID, id)
		if err != nil {
			writeOrderError(w, "get order", err)
			return
		}
		writeJSON(w, http.StatusOK, newOrderResponse(found))
	}
}

type orderStatusRequest struct {
	From   order.Status `json:"from"`
	To     order.Status `json:"to"`
	Reason string       `json:"reason"`
}

// handleSetOrderStatus меняет статус. Сотрудник передаёт и статус, который
// видел: если его изменили, ответ 409 order_changed.
func handleSetOrderStatus(orders Orders) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		id, ok := pathID(w, r, "orderId")
		if !ok {
			return
		}
		var body orderStatusRequest
		if !readJSON(w, r, maxStatusBody, &body) {
			return
		}
		updated, err := orders.SetStatus(r.Context(), sessionFrom(r.Context()).userID, current.ID, id, body.From, body.To, body.Reason)
		if err != nil {
			writeOrderError(w, "set order status", err)
			return
		}
		writeJSON(w, http.StatusOK, newOrderResponse(updated))
	}
}

type shortageResponse struct {
	Position  int             `json:"position"`
	Available decimal.Decimal `json:"available"`
}

// orderStatusConflict объясняет, почему статус не изменён.
type orderStatusConflict struct {
	Code      string             `json:"code"`
	Shortages []shortageResponse `json:"shortages,omitempty"`
}

func writeOrderError(w http.ResponseWriter, action string, err error) {
	var shortage *order.ShortageError
	switch {
	case errors.Is(err, order.ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound)
	case errors.Is(err, order.ErrInvalidStatus):
		writeError(w, http.StatusBadRequest, codeInvalidStatus)
	case errors.Is(err, order.ErrInvalidReason):
		writeError(w, http.StatusBadRequest, codeInvalidReason)
	case errors.Is(err, order.ErrChanged):
		writeJSON(w, http.StatusConflict, orderStatusConflict{Code: codeOrderChanged})
	case errors.As(err, &shortage):
		response := orderStatusConflict{Code: codeNotEnoughStock}
		for _, line := range shortage.Lines {
			response.Shortages = append(response.Shortages, shortageResponse(line))
		}
		writeJSON(w, http.StatusConflict, response)
	default:
		slog.Error(action, "error", err)
		writeError(w, http.StatusInternalServerError, codeInternal)
	}
}
