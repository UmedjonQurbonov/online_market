// Package outbox хранит и обрабатывает события, которые нельзя потерять
// (ADR-012): событие записывается в транзакции самого действия, а обработчик
// выполняет его позже и повторяет после сбоя.
package outbox

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
)

// Kind - вид события. Значения хранятся в базе, переименовывать их нельзя:
// события прежней версии останутся без обработчика.
type Kind string

// OrderCreated - покупатель оформил заказ. Содержимое - OrderPayload.
const OrderCreated Kind = "order.created"

// OrderPayload - содержимое OrderCreated.
type OrderPayload struct {
	OrderID pgtype.UUID `json:"order_id"`
}

// Add записывает событие магазина из контекста транзакции. В payload - только
// ID: данные покупателя и секреты в очередь не попадают.
func Add(ctx context.Context, q *queries.Queries, kind Kind, payload any) error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode %s: %w", kind, err)
	}
	if err := q.AddEvent(ctx, queries.AddEventParams{Kind: string(kind), Payload: encoded}); err != nil {
		return fmt.Errorf("add event %s: %w", kind, err)
	}
	return nil
}
