package order

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
)

// CustomersPage - покупателей на странице списка.
const CustomersPage = 50

// Customer - все заказы с одного номера телефона в одном магазине.
type Customer struct {
	Phone     string
	Name      string // из последнего заказа
	Orders    int
	Completed int
	Total     money.Amount // сумма выполненных
	LastID    pgtype.UUID  // последний заказ
	Last      int64
	LastAt    time.Time
}

// CustomerFilter - отбор в списке. Пустое поле не действует.
type CustomerFilter struct {
	Phone  string // часть телефона, только цифры
	Name   string // часть имени
	Cursor int64  // номер последнего заказа последнего покупателя предыдущей страницы
}

// Customers возвращает страницу покупателей, сначала с новыми заказами. more
// сообщает, что есть следующая. Право ManageOrders проверяет вызывающий код.
func (s *Service) Customers(ctx context.Context, storeID pgtype.UUID, filter CustomerFilter) (customers []Customer, more bool, err error) {
	err = s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		rows, err := queries.New(tx).ListCustomers(ctx, queries.ListCustomersParams{
			Phone: filter.Phone, Name: filter.Name, MaxRows: CustomersPage + 1,
			Cursor: pgtype.Int8{Int64: filter.Cursor, Valid: filter.Cursor != 0},
		})
		if err != nil {
			return fmt.Errorf("list customers: %w", err)
		}
		if more = len(rows) > CustomersPage; more {
			rows = rows[:CustomersPage]
		}
		customers = make([]Customer, len(rows))
		for i, row := range rows {
			customers[i] = Customer{
				Phone: row.CustomerPhone, Name: row.CustomerName, Orders: int(row.Orders), Completed: int(row.CompletedOrders),
				Total:  money.Amount{Minor: row.CompletedMinor, Currency: money.Currency(row.CurrencyCode)},
				LastID: row.LastOrderID, Last: row.LastNumber, LastAt: row.LastOrderAt.Time,
			}
		}
		return nil
	})
	return customers, more, err
}
