package httpapi

import (
	"net/http"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/order"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

// overviewDays - за сколько дней можно посмотреть показатели.
var overviewDays = []int{1, 7, 30}

type popularProductResponse struct {
	ID     pgtype.UUID `json:"id"`
	NameRU string      `json:"name_ru"`
	NameTG string      `json:"name_tg"`
	Orders int         `json:"orders"`
	Total  string      `json:"total"`
}

type overviewResponse struct {
	Statuses map[order.Status]int     `json:"statuses"`
	Total    string                   `json:"total"`
	Average  *string                  `json:"average"`
	Currency money.Currency           `json:"currency"`
	Popular  []popularProductResponse `json:"popular"`
}

func handleGetOverview(orders Orders) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		days, err := strconv.Atoi(r.URL.Query().Get("days"))
		if err != nil || !slices.Contains(overviewDays, days) {
			writeError(w, http.StatusBadRequest, codeInvalidRequest)
			return
		}
		found, err := orders.Overview(r.Context(), current.ID, days)
		if err != nil {
			writeOrderError(w, "get overview", err)
			return
		}
		response := overviewResponse{
			Statuses: found.Statuses, Total: found.Total.String(), Average: amountText(found.Average), Currency: found.Total.Currency,
			Popular: make([]popularProductResponse, len(found.Popular)),
		}
		for i, p := range found.Popular {
			response.Popular[i] = popularProductResponse{ID: p.ID, NameRU: p.NameRU, NameTG: p.NameTG, Orders: p.Orders, Total: p.Total.String()}
		}
		writeJSON(w, http.StatusOK, response)
	}
}
