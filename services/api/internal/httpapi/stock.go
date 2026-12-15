package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/stock"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

// Stock - остатки вариантов. Резерв появится в маршрутах заказов на этапе 6.
type Stock interface {
	SetOnHand(ctx context.Context, userID, storeID, variantID pgtype.UUID, seen, onHand decimal.Decimal) (stock.Level, error)
}

type stockRequest struct {
	SeenOnHand string `json:"seen_on_hand"`
	OnHand     string `json:"on_hand"`
}

type stockResponse struct {
	VariantID pgtype.UUID     `json:"variant_id"`
	OnHand    decimal.Decimal `json:"on_hand"`
	Reserved  decimal.Decimal `json:"reserved"`
	Available decimal.Decimal `json:"available"`
}

var stockErrors = []struct {
	err    error
	status int
	code   string
}{
	{stock.ErrNotFound, http.StatusNotFound, codeNotFound},
	{stock.ErrInvalidAmount, http.StatusBadRequest, codeInvalidStock},
	{stock.ErrChanged, http.StatusConflict, codeStockChanged},
	{stock.ErrBelowReserved, http.StatusConflict, codeStockBelowReserved},
}

// handleSetStock записывает физический остаток варианта. Сотрудник передаёт и
// остаток, который видел: если его изменили, ответ 409 stock_changed.
func handleSetStock(stocks Stock) storeHandler {
	return func(w http.ResponseWriter, r *http.Request, current store.Store) {
		variantID, ok := pathID(w, r, "variantId")
		if !ok {
			return
		}
		var body stockRequest
		if !readJSON(w, r, 1<<10, &body) {
			return
		}
		seen, errSeen := decimal.Parse(body.SeenOnHand)
		onHand, errOnHand := decimal.Parse(body.OnHand)
		if errSeen != nil || errOnHand != nil {
			writeError(w, http.StatusBadRequest, codeInvalidStock)
			return
		}
		level, err := stocks.SetOnHand(r.Context(), sessionFrom(r.Context()).userID, current.ID, variantID, seen, onHand)
		for _, known := range stockErrors {
			if errors.Is(err, known.err) {
				writeError(w, known.status, known.code)
				return
			}
		}
		if err != nil {
			slog.Error("set stock", "error", err)
			writeError(w, http.StatusInternalServerError, codeInternal)
			return
		}
		writeJSON(w, http.StatusOK, stockResponse{VariantID: variantID, OnHand: level.OnHand, Reserved: level.Reserved, Available: level.Available()})
	}
}
