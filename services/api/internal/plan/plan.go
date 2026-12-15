// Package plan проверяет лимиты тарифа. Это общее место для всех лимитов:
// enforcePlanLimit из ADDENDUM 9.1.
package plan

import (
	"context"
	"errors"
	"fmt"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
)

// ErrActiveProducts - тариф не разрешает ещё один активный товар.
var ErrActiveProducts = errors.New("plan: active product limit reached")

// LimitError - отказ по лимиту тарифа: какому (Err) и чему он равен.
type LimitError struct {
	Limit int
	Err   error
}

func (e *LimitError) Error() string { return fmt.Sprintf("%v: %d", e.Err, e.Limit) }

func (e *LimitError) Unwrap() error { return e.Err }

// EnforceActiveProducts возвращает LimitError, если магазин не может добавить
// активный товар. Вызывается в транзакции, которая его добавляет, после
// блокировки: иначе параллельные запросы превысили бы лимит.
func EnforceActiveProducts(ctx context.Context, q *queries.Queries) error {
	usage, err := q.ActiveProductUsage(ctx)
	if err != nil {
		return fmt.Errorf("active product usage: %w", err)
	}
	if limit := usage.MaxActiveProducts; limit.Valid && usage.Used >= int64(limit.Int32) {
		return &LimitError{Limit: int(limit.Int32), Err: ErrActiveProducts}
	}
	return nil
}
