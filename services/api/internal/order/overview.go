package order

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
)

// popularProducts - сколько популярных товаров показывает «Обзор».
const popularProducts = 5

// Overview - показатели магазина за период, без данных покупателей.
type Overview struct {
	Statuses map[Status]int // есть все статусы, сумма - число заказов
	// Total - сумма заказов с доставкой, Average - средний чек. В них нет
	// отменённых заказов. Average - nil, если других заказов не было.
	Total   money.Amount
	Average *money.Amount
	Popular []PopularProduct
}

// PopularProduct - товар и в скольких неотменённых заказах он был.
type PopularProduct struct {
	ID             pgtype.UUID
	NameRU, NameTG string
	Orders         int
	Total          money.Amount
}

// Overview считает показатели за days дней вместе с сегодняшним. Право ViewStats
// проверяет вызывающий код.
func (s *Service) Overview(ctx context.Context, storeID pgtype.UUID, days int) (Overview, error) {
	found := Overview{Statuses: make(map[Status]int, len(transitions))}
	for status := range transitions {
		found.Statuses[status] = 0
	}
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		since, err := q.PeriodStart(ctx, int32(days))
		if err != nil {
			return fmt.Errorf("period start: %w", err)
		}
		rows, err := q.CountOrdersByStatus(ctx, since)
		if err != nil {
			return fmt.Errorf("count orders: %w", err)
		}
		var sums []money.Amount
		sold := 0
		for _, row := range rows {
			status := Status(row.Status)
			found.Statuses[status] += int(row.Orders)
			if status != Cancelled {
				sold += int(row.Orders)
				sums = append(sums, money.Amount{Minor: row.TotalMinor, Currency: money.Currency(row.CurrencyCode)})
			}
		}
		if found.Total, err = money.Sum(money.TJS, sums...); err != nil {
			return fmt.Errorf("sum orders: %w", err)
		}
		if sold > 0 {
			average := money.Average(found.Total, sold)
			found.Average = &average
		}
		products, err := q.ListPopularProducts(ctx, queries.ListPopularProductsParams{Since: since, MaxRows: popularProducts})
		if err != nil {
			return fmt.Errorf("list popular products: %w", err)
		}
		found.Popular = make([]PopularProduct, len(products))
		for i, p := range products {
			found.Popular[i] = PopularProduct{
				ID: p.ID, NameRU: p.NameRu, NameTG: p.NameTg, Orders: int(p.Orders),
				Total: money.Amount{Minor: p.TotalMinor, Currency: money.Currency(p.CurrencyCode)},
			}
		}
		return nil
	})
	return found, err
}
