package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/order"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

// maxNameSearch - длина имени в заказе.
const maxNameSearch = 100

type customerResponse struct {
	Phone           string         `json:"phone"`
	Name            string         `json:"name"`
	Orders          int            `json:"orders"`
	CompletedOrders int            `json:"completed_orders"`
	Total           string         `json:"total"`
	Currency        money.Currency `json:"currency"`
	LastOrderID     pgtype.UUID    `json:"last_order_id"`
	LastOrderNumber int64          `json:"last_order_number"`
	LastOrderAt     time.Time      `json:"last_order_at"`
}

type customerListResponse struct {
	Customers  []customerResponse `json:"customers"`
	NextCursor *string            `json:"next_cursor"`
}

// handleListCustomers отдаёт страницу покупателей. Поиск передаётся в адресе:
// цифры ищутся в телефоне, остальное - в имени.
func handleListCustomers(orders Orders) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		query := r.URL.Query()
		var filter order.CustomerFilter
		var ok bool
		if filter.Phone, ok = orderSearch(query.Get("q")); !ok {
			name := strings.TrimSpace(query.Get("q"))
			if !utf8.ValidString(name) || strings.ContainsRune(name, 0) || utf8.RuneCountInString(name) > maxNameSearch {
				writeError(w, http.StatusBadRequest, codeInvalidRequest)
				return
			}
			filter.Phone, filter.Name = "", name
		}
		if cursor := query.Get("cursor"); cursor != "" {
			var err error
			if filter.Cursor, err = strconv.ParseInt(cursor, 10, 64); err != nil || filter.Cursor < 1 {
				writeError(w, http.StatusBadRequest, codeInvalidRequest)
				return
			}
		}
		list, more, err := orders.Customers(r.Context(), current.ID, filter)
		if err != nil {
			writeOrderError(w, "list customers", err)
			return
		}
		response := customerListResponse{Customers: make([]customerResponse, len(list))}
		for i, c := range list {
			response.Customers[i] = customerResponse{
				Phone: c.Phone, Name: c.Name, Orders: c.Orders, CompletedOrders: c.Completed, Total: c.Total.String(), Currency: c.Total.Currency,
				LastOrderID: c.LastID, LastOrderNumber: c.Last, LastOrderAt: c.LastAt,
			}
		}
		if more {
			next := strconv.FormatInt(list[len(list)-1].Last, 10)
			response.NextCursor = &next
		}
		writeJSON(w, http.StatusOK, response)
	}
}
