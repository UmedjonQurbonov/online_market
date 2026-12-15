package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/order"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/phone"
)

const (
	guestSessionHeader   = "X-Guest-Session"
	idempotencyKeyHeader = "Idempotency-Key"
	// maxOrderBody вмещает корзину и тексты покупателя.
	maxOrderBody = maxCartBody + 16<<10
)

type createOrderRequest struct {
	Lines          []cartLineRequest `json:"lines"`
	Method         order.Method      `json:"method"`
	Total          string            `json:"total"`
	Name           string            `json:"name"`
	Phone          string            `json:"phone"`
	Comment        string            `json:"comment"`
	Address        string            `json:"address"`
	Landmark       string            `json:"landmark"`
	Lang           string            `json:"lang"`
	ConsentVersion string            `json:"consent_version"`
}

type createdOrderResponse struct {
	Number   int64          `json:"number"`
	Total    string         `json:"total"`
	Currency money.Currency `json:"currency"`
	Token    string         `json:"token"`
}

// orderConflictResponse объясняет, почему заказ не создан.
type orderConflictResponse struct {
	Code string        `json:"code"`
	Cart *cartResponse `json:"cart,omitempty"`
}

var orderErrors = []struct {
	err  error
	code string
}{
	{order.ErrInvalidCart, codeInvalidCart},
	{order.ErrInvalidMethod, codeInvalidRequest},
	{order.ErrInvalidLang, codeInvalidRequest},
	{order.ErrInvalidName, codeInvalidName},
	{order.ErrInvalidComment, codeInvalidComment},
	{order.ErrInvalidAddress, codeInvalidAddress},
	{order.ErrNoConsent, codeConsentRequired},
	{phone.ErrInvalid, codeInvalidPhone},
	{phone.ErrUnsupportedCountry, codeUnsupportedCountry},
}

// handleCreateOrder создаёт заказ. Телефон, гостевая сессия и токен ссылки не
// попадают в лог.
func handleCreateOrder(orders Orders, photos Photos) publicHandler {
	return func(w http.ResponseWriter, r *http.Request, current queries.GetPublicStoreBySlugRow) {
		var request order.Request
		var err error
		request.Guest, err = order.ParseGuest(r.Header.Get(guestSessionHeader))
		if err != nil || request.Key.Scan(r.Header.Get(idempotencyKeyHeader)) != nil {
			writeError(w, http.StatusBadRequest, codeInvalidRequest)
			return
		}
		var body createOrderRequest
		if !readJSON(w, r, maxOrderBody, &body) {
			return
		}
		lines, ok := readCartLines(w, body.Lines)
		if !ok {
			return
		}
		var created order.Created
		if request.Network, err = clientNetwork(r); err == nil {
			created, err = orders.Create(r.Context(), current.ID, request, order.Input{
				Lines: lines, Method: body.Method, Total: body.Total,
				Name: body.Name, Phone: body.Phone, Comment: body.Comment, Address: body.Address, Landmark: body.Landmark,
				Lang: body.Lang, ConsentVersion: body.ConsentVersion,
			})
		}
		if err == nil {
			status := http.StatusCreated
			if created.Repeated {
				status = http.StatusOK
			}
			w.Header().Set("Cache-Control", "no-store")
			writeJSON(w, status, createdOrderResponse{
				Number: created.Number, Total: created.Total.String(), Currency: created.Total.Currency, Token: created.Token,
			})
			return
		}
		for _, known := range orderErrors {
			if errors.Is(err, known.err) {
				writeError(w, http.StatusBadRequest, known.code)
				return
			}
		}
		var changed *order.ChangedError
		var limit *order.LimitError
		switch {
		case errors.As(err, &changed):
			cart := newCartResponse(changed.Quote, photos, current.ID)
			writeJSON(w, http.StatusConflict, orderConflictResponse{Code: string(changed.Change), Cart: &cart})
		case errors.Is(err, order.ErrKeyReused):
			writeJSON(w, http.StatusConflict, orderConflictResponse{Code: codeIdempotencyConflict})
		case errors.As(err, &limit):
			w.Header().Set("Retry-After", strconv.FormatInt(int64(limit.RetryAfter/time.Second), 10))
			writeError(w, http.StatusTooManyRequests, codeTooManyRequests)
		default:
			slog.Error("create order", "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
		}
	}
}
