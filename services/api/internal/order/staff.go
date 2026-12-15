package order

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/audit"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/catalog"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/quantity"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/stock"
)

const (
	// OrdersPage - заказов на странице списка.
	OrdersPage = 50
	maxReason  = 500
)

// Status - статус заказа.
type Status string

const (
	New       Status = "new"
	Confirmed Status = "confirmed"
	Ready     Status = "ready"
	Completed Status = "completed"
	Cancelled Status = "cancelled"
)

// transitions - куда можно перевести заказ. Выполненный и отменённый не меняются.
var transitions = map[Status][]Status{
	New:       {Confirmed, Cancelled},
	Confirmed: {Ready, Completed, Cancelled},
	Ready:     {Completed, Cancelled},
	Completed: {},
	Cancelled: {},
}

// Valid сообщает, что такой статус есть.
func (s Status) Valid() bool { _, ok := transitions[s]; return ok }

var (
	// ErrNotFound - такого заказа в магазине нет.
	ErrNotFound = errors.New("order: not found")
	// ErrInvalidStatus - статуса нет или переход в него невозможен.
	ErrInvalidStatus = errors.New("order: invalid status")
	// ErrInvalidReason - причина длиннее 500 символов или указана не при отмене.
	ErrInvalidReason = errors.New("order: invalid reason")
	// ErrChanged - статус изменился после того, как сотрудник его увидел.
	ErrChanged = errors.New("order: status has changed")
)

// Shortage - строка, на которую при подтверждении не хватило товара.
type Shortage struct {
	Position  int
	Available decimal.Decimal
}

// ShortageError - резерв истёк, а товара уже не хватает.
type ShortageError struct{ Lines []Shortage }

func (e *ShortageError) Error() string {
	return fmt.Sprintf("order: not enough stock for %d lines", len(e.Lines))
}

// Summary - заказ в списке.
type Summary struct {
	ID                          pgtype.UUID
	Number                      int64
	Status                      Status
	CreatedAt                   time.Time
	CustomerName, CustomerPhone string
	Method                      Method
	Total                       money.Amount
	LineCount                   int
	// ReserveExpired - новый заказ больше не держит товар.
	ReserveExpired bool
}

// Line - строка заказа, копия на момент покупки.
type Line struct {
	Position             int
	ProductID, VariantID pgtype.UUID
	NameRU, NameTG, SKU  string
	Choices              []catalog.Choice
	Unit                 quantity.Unit
	Quantity             decimal.Decimal
	Price                money.Amount
	OldPrice             *money.Amount
	Total                money.Amount
}

// Event - смена статуса. Old пуст, когда заказ создан, UserPhone - когда это
// сделал покупатель.
type Event struct {
	Old, New  Status
	Reason    string
	UserPhone string
	CreatedAt time.Time
}

// Related - другой заказ с того же номера.
type Related struct {
	ID        pgtype.UUID
	Number    int64
	Status    Status
	CreatedAt time.Time
	Total     money.Amount
}

// Order - карточка заказа для сотрудника.
type Order struct {
	Summary
	Comment, Lang      string
	Address, Landmark  string
	Subtotal, Discount money.Amount
	Shipping           *money.Amount
	// ReservedUntil - до какого времени новый заказ держит товар. nil: резерв
	// истёк, стал бессрочным или уже не нужен.
	ReservedUntil *time.Time
	Lines         []Line
	History       []Event // сначала старые
	// Related - другие заказы с того же номера, созданные не дальше суток от
	// этого: так видно вероятный повтор.
	Related []Related
}

// Filter - отбор в списке. Пустое поле не действует.
type Filter struct {
	Status Status
	// Search - номер заказа целиком или часть телефона, только цифры.
	Search string
	Cursor int64 // номер последнего заказа предыдущей страницы
}

// List возвращает страницу заказов, сначала новые. more сообщает, что есть
// следующая. Право ManageOrders проверяет вызывающий код.
func (s *Service) List(ctx context.Context, storeID pgtype.UUID, filter Filter) (orders []Summary, more bool, err error) {
	err = s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		rows, err := queries.New(tx).ListOrders(ctx, queries.ListOrdersParams{
			Status: string(filter.Status), Search: filter.Search, MaxRows: OrdersPage + 1,
			Cursor: pgtype.Int8{Int64: filter.Cursor, Valid: filter.Cursor != 0},
		})
		if err != nil {
			return fmt.Errorf("list orders: %w", err)
		}
		if more = len(rows) > OrdersPage; more {
			rows = rows[:OrdersPage]
		}
		orders = make([]Summary, len(rows))
		for i, row := range rows {
			orders[i] = Summary{
				ID: row.ID, Number: row.Number, Status: Status(row.Status), CreatedAt: row.CreatedAt.Time,
				CustomerName: row.CustomerName, CustomerPhone: row.CustomerPhone, Method: Method(row.Method),
				Total:     money.Amount{Minor: row.TotalMinor, Currency: money.Currency(row.CurrencyCode)},
				LineCount: int(row.LineCount), ReserveExpired: row.ReserveExpired,
			}
		}
		return nil
	})
	return orders, more, err
}

// Get возвращает карточку заказа.
func (s *Service) Get(ctx context.Context, storeID, id pgtype.UUID) (Order, error) {
	var found Order
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		var err error
		found, err = loadOrder(ctx, queries.New(tx), id)
		return err
	})
	if err != nil {
		return Order{}, err
	}
	return found, nil
}

// SetStatus переводит заказ из статуса from, который видел сотрудник, в статус
// to и возвращает заказ. Вместе со статусом меняется резерв: подтверждение
// делает его бессрочным, выполнение списывает товар, отмена освобождает. Если
// при подтверждении истёкший резерв не восстановить, возвращает *ShortageError.
func (s *Service) SetStatus(ctx context.Context, userID, storeID, id pgtype.UUID, from, to Status, reason string) (Order, error) {
	if !slices.Contains(transitions[from], to) {
		return Order{}, ErrInvalidStatus
	}
	reason, ok := cleanText(reason, maxReason)
	if !ok || (reason != "" && to != Cancelled) {
		return Order{}, ErrInvalidReason
	}
	var updated Order
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		// По очереди с другими сменами статуса и созданием заказов: и там, и
		// здесь освобождаются просроченные резервы.
		if err := q.LockOrders(ctx); err != nil {
			return fmt.Errorf("lock orders: %w", err)
		}
		current, err := q.GetOrderStatus(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("get order status: %w", err)
		}
		if Status(current) != from {
			return ErrChanged
		}
		switch to {
		case Confirmed:
			err = confirm(ctx, q, id)
		case Completed:
			err = stock.Complete(ctx, q, reservationKey(id))
		case Cancelled:
			err = stock.Release(ctx, q, reservationKey(id))
		}
		if err != nil {
			return err
		}
		if err := q.SetOrderStatus(ctx, queries.SetOrderStatusParams{ID: id, Status: string(to)}); err != nil {
			return fmt.Errorf("set order status: %w", err)
		}
		if len(transitions[to]) == 0 {
			if err := q.ExpireOrderLink(ctx, id); err != nil {
				return fmt.Errorf("expire order link: %w", err)
			}
		}
		if err := q.RecordOrderStatus(ctx, queries.RecordOrderStatusParams{
			OrderID: id, OldStatus: pgtype.Text{String: string(from), Valid: true}, NewStatus: string(to), UserID: userID, Reason: reason,
		}); err != nil {
			return fmt.Errorf("record order status: %w", err)
		}
		// Причина в аудит-лог не пишется: в ней могут быть данные покупателя.
		if err := audit.Record(ctx, q, audit.Entry{
			UserID: userID, Action: audit.OrderStatus, ObjectID: id,
			Changes: map[string]audit.Change{"status": {Old: from, New: to}},
		}); err != nil {
			return err
		}
		updated, err = loadOrder(ctx, q, id)
		return err
	})
	if err != nil {
		return Order{}, err
	}
	return updated, nil
}

// confirm делает резерв заказа бессрочным, а истёкший восстанавливает.
func confirm(ctx context.Context, q *queries.Queries, id pgtype.UUID) error {
	now, err := q.TransactionTime(ctx)
	if err != nil {
		return fmt.Errorf("transaction time: %w", err)
	}
	if _, err := stock.ReleaseExpired(ctx, q, now.Time); err != nil {
		return err
	}
	rows, err := q.ListOrderLines(ctx, id)
	if err != nil {
		return fmt.Errorf("list order lines: %w", err)
	}
	lines := make([]stock.KeepLine, len(rows))
	for i, row := range rows {
		lines[i] = stock.KeepLine{
			Line: stock.Line{VariantID: row.VariantID, Quantity: *decimal.FromNumeric(row.Quantity)}, Unit: quantity.Unit(row.Unit),
		}
	}
	missing, err := stock.Keep(ctx, q, reservationKey(id), lines)
	if err != nil {
		return err
	}
	var shortages []Shortage
	for _, row := range rows { // в порядке строк заказа
		if available, short := missing[row.VariantID]; short {
			shortages = append(shortages, Shortage{Position: int(row.Position), Available: available})
		}
	}
	if len(shortages) > 0 {
		return &ShortageError{Lines: shortages}
	}
	return nil
}

func loadOrder(ctx context.Context, q *queries.Queries, id pgtype.UUID) (Order, error) {
	found, err := loadContent(ctx, q, id)
	if err != nil {
		return Order{}, err
	}
	history, err := q.ListOrderHistory(ctx, id)
	if err != nil {
		return Order{}, fmt.Errorf("list order history: %w", err)
	}
	for _, event := range history {
		found.History = append(found.History, Event{
			Old: Status(event.OldStatus.String), New: Status(event.NewStatus), Reason: event.Reason,
			UserPhone: event.UserPhone.String, CreatedAt: event.CreatedAt.Time,
		})
	}

	related, err := q.ListRelatedOrders(ctx, id)
	if err != nil {
		return Order{}, fmt.Errorf("list related orders: %w", err)
	}
	for _, other := range related {
		found.Related = append(found.Related, Related{
			ID: other.ID, Number: other.Number, Status: Status(other.Status), CreatedAt: other.CreatedAt.Time,
			Total: money.Amount{Minor: other.TotalMinor, Currency: money.Currency(other.CurrencyCode)},
		})
	}
	return found, nil
}

// loadContent читает сам заказ и его строки, без истории и похожих заказов.
func loadContent(ctx context.Context, q *queries.Queries, id pgtype.UUID) (Order, error) {
	row, err := q.GetOrder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	if err != nil {
		return Order{}, fmt.Errorf("get order: %w", err)
	}
	currency := money.Currency(row.CurrencyCode)
	found := Order{
		Summary: Summary{
			ID: row.ID, Number: row.Number, Status: Status(row.Status), CreatedAt: row.CreatedAt.Time,
			CustomerName: row.CustomerName, CustomerPhone: row.CustomerPhone, Method: Method(row.Method),
			Total: money.Amount{Minor: row.TotalMinor, Currency: currency},
		},
		Comment: row.Comment, Lang: row.Lang, Address: row.Address, Landmark: row.Landmark,
		Subtotal: money.Amount{Minor: row.SubtotalMinor, Currency: currency},
		Discount: money.Amount{Minor: row.DiscountMinor, Currency: currency},
		Shipping: amount(row.ShippingMinor, currency),
	}
	if found.Status == New {
		if found.ReserveExpired = !row.ReservedUntil.Valid; !found.ReserveExpired {
			found.ReservedUntil = &row.ReservedUntil.Time
		}
	}

	lines, err := q.ListOrderLines(ctx, id)
	if err != nil {
		return Order{}, fmt.Errorf("list order lines: %w", err)
	}
	found.LineCount = len(lines)
	for _, line := range lines {
		var saved []savedChoice
		if err := json.Unmarshal(line.Choices, &saved); err != nil {
			return Order{}, fmt.Errorf("decode choices: %w", err)
		}
		choices := make([]catalog.Choice, len(saved))
		for i, choice := range saved {
			choices[i] = catalog.Choice(choice)
		}
		currency := money.Currency(line.CurrencyCode)
		found.Lines = append(found.Lines, Line{
			Position: int(line.Position), ProductID: line.ProductID, VariantID: line.VariantID,
			NameRU: line.NameRu, NameTG: line.NameTg, SKU: line.Sku, Choices: choices,
			Unit: quantity.Unit(line.Unit), Quantity: *decimal.FromNumeric(line.Quantity),
			Price: money.Amount{Minor: line.PriceMinor, Currency: currency}, OldPrice: amount(line.OldPriceMinor, currency),
			Total: money.Amount{Minor: line.TotalMinor, Currency: currency},
		})
	}
	return found, nil
}

func amount(minor pgtype.Int8, currency money.Currency) *money.Amount {
	if !minor.Valid {
		return nil
	}
	return &money.Amount{Minor: minor.Int64, Currency: currency}
}

// cleanText приводит необязательный многострочный текст к одному виду и
// сообщает, подходит ли он.
func cleanText(text string, maxLength int) (string, bool) {
	text = strings.TrimSpace(strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", " ").Replace(text))
	return text, optionalLine(strings.ReplaceAll(text, "\n", " "), maxLength)
}
