// Package stock ведёт остаток и резерв вариантов товара на одном складе магазина
// (ADR-007, ADDENDUM 6.3). Права сотрудника проверяет вызывающий код.
package stock

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/audit"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/quantity"
)

const maxKey = 100

var (
	// ErrNotFound - такого варианта в магазине нет.
	ErrNotFound = errors.New("stock: variant not found")
	// ErrInvalidAmount - остаток меньше нуля, больше миллиона или точнее, чем
	// разрешает единица товара.
	ErrInvalidAmount = errors.New("stock: invalid amount")
	// ErrChanged - остаток изменился после того, как сотрудник его увидел.
	ErrChanged = errors.New("stock: on hand has changed")
	// ErrBelowReserved - новый остаток меньше уже зарезервированного.
	ErrBelowReserved = errors.New("stock: on hand is below reserved")
	// ErrNotEnough - доступного остатка не хватает на резерв.
	ErrNotEnough = errors.New("stock: not enough available")
	// ErrInvalidReservation - пустой или слишком длинный ключ, нет строк, вариант
	// повторяется или количество не подходит правилу товара.
	ErrInvalidReservation = errors.New("stock: invalid reservation")
)

// Level - остаток варианта. Доступно OnHand - Reserved.
type Level struct {
	OnHand   decimal.Decimal
	Reserved decimal.Decimal
}

// Available - сколько можно зарезервировать.
func (l Level) Available() decimal.Decimal { return l.OnHand - l.Reserved }

// Line - сколько зарезервировать одного варианта.
type Line struct {
	VariantID pgtype.UUID
	Quantity  decimal.Decimal
}

// NotEnoughError указывает вариант, которого не хватило.
type NotEnoughError struct{ VariantID pgtype.UUID }

func (e *NotEnoughError) Error() string { return fmt.Sprintf("%v: %s", ErrNotEnough, e.VariantID) }
func (e *NotEnoughError) Unwrap() error { return ErrNotEnough }

// Database открывает транзакцию магазина.
type Database interface {
	WithTenantTx(ctx context.Context, tenantID pgtype.UUID, fn func(tx pgx.Tx) error) error
}

// Service работает с остатками.
type Service struct{ db Database }

// NewService создаёт сервис.
func NewService(db Database) *Service { return &Service{db: db} }

// SetOnHand записывает новый физический остаток от имени userID. seen - остаток,
// который сотрудник видел на экране: если его успел изменить заказ или другой
// сотрудник, возвращается ErrChanged, и запись не затирается.
func (s *Service) SetOnHand(ctx context.Context, userID, storeID, variantID pgtype.UUID, seen, onHand decimal.Decimal) (Level, error) {
	var level Level
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		q := queries.New(tx)
		variant, err := getVariant(ctx, q, variantID)
		if err != nil {
			return err
		}
		if !variant.rule.Unit.Stores(onHand) {
			return ErrInvalidAmount
		}
		if err := q.CreateStock(ctx, queries.CreateStockParams{ProductID: variant.productID, VariantID: variantID}); err != nil {
			return fmt.Errorf("create stock: %w", err)
		}
		row, err := q.SetOnHand(ctx, queries.SetOnHandParams{
			VariantID: variantID, OnHand: decimal.ToNumeric(&onHand), Seen: decimal.ToNumeric(&seen),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			current, err := q.GetStock(ctx, variantID)
			if err != nil {
				return fmt.Errorf("get stock: %w", err)
			}
			if *decimal.FromNumeric(current.OnHand) != seen {
				return ErrChanged
			}
			return ErrBelowReserved
		}
		if err != nil {
			return fmt.Errorf("set on hand: %w", err)
		}
		level = Level{OnHand: *decimal.FromNumeric(row.OnHand), Reserved: *decimal.FromNumeric(row.Reserved)}
		if seen == onHand {
			return nil
		}
		return audit.Record(ctx, q, audit.Entry{
			UserID: userID, Action: audit.StockUpdate, ObjectID: variantID,
			Changes: map[string]audit.Change{"on_hand": {Old: seen, New: onHand}},
		})
	})
	return level, err
}

// Reserve резервирует строки под ключом запроса key до expires. Либо все строки,
// либо ни одной: если чего-то не хватает, возвращается *NotEnoughError. Повтор
// с тем же ключом ничего не резервирует второй раз.
func (s *Service) Reserve(ctx context.Context, storeID pgtype.UUID, key string, lines []Line, expires time.Time) error {
	return s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		return Reserve(ctx, queries.New(tx), key, lines, expires)
	})
}

// Reserve - то же в транзакции вызывающего кода: заказ и резерв записываются
// вместе.
func Reserve(ctx context.Context, q *queries.Queries, key string, lines []Line, expires time.Time) error {
	if strings.TrimSpace(key) == "" || len(key) > maxKey || len(lines) == 0 {
		return ErrInvalidReservation
	}
	// Строки в порядке ID варианта: два резерва ждут друг друга, а не
	// блокируют навсегда.
	lines = slices.SortedFunc(slices.Values(lines), func(a, b Line) int {
		return bytes.Compare(a.VariantID.Bytes[:], b.VariantID.Bytes[:])
	})
	for i, line := range lines {
		if i > 0 && lines[i-1].VariantID == line.VariantID {
			return ErrInvalidReservation
		}
		variant, err := getVariant(ctx, q, line.VariantID)
		if err != nil {
			return err
		}
		if variant.rule.Check(line.Quantity) != nil {
			return ErrInvalidReservation
		}
		created, err := q.CreateReservation(ctx, queries.CreateReservationParams{
			ProductID: variant.productID, VariantID: line.VariantID, RequestKey: key,
			Quantity: decimal.ToNumeric(&line.Quantity), ExpiresAt: pgtype.Timestamptz{Time: expires, Valid: true},
		})
		if err != nil {
			return fmt.Errorf("create reservation: %w", err)
		}
		if created == 0 {
			continue // этот запрос уже зарезервировал вариант
		}
		reserved, err := q.ReserveStock(ctx, queries.ReserveStockParams{VariantID: line.VariantID, Quantity: decimal.ToNumeric(&line.Quantity)})
		if err != nil {
			return fmt.Errorf("reserve stock: %w", err)
		}
		if reserved == 0 {
			return &NotEnoughError{VariantID: line.VariantID}
		}
	}
	return nil
}

// Release освобождает активные резервы запроса key, например при отмене заказа.
// Повторный вызов ничего не меняет.
func (s *Service) Release(ctx context.Context, storeID pgtype.UUID, key string) error {
	return s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error { return Release(ctx, queries.New(tx), key) })
}

// Release - то же в транзакции вызывающего кода.
func Release(ctx context.Context, q *queries.Queries, key string) error {
	return finish(ctx, q, key, "released")
}

// Complete списывает активные резервы запроса key с остатка: товар отдан
// покупателю. Повторный вызов ничего не меняет.
func (s *Service) Complete(ctx context.Context, storeID pgtype.UUID, key string) error {
	return s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error { return Complete(ctx, queries.New(tx), key) })
}

// Complete - то же в транзакции вызывающего кода.
func Complete(ctx context.Context, q *queries.Queries, key string) error {
	return finish(ctx, q, key, "completed")
}

func finish(ctx context.Context, q *queries.Queries, key, status string) error {
	rows, err := q.FinishReservations(ctx, queries.FinishReservationsParams{RequestKey: key, Status: status})
	if err != nil {
		return fmt.Errorf("finish reservations: %w", err)
	}
	finished := make([]Line, len(rows))
	for i, row := range rows {
		finished[i] = Line{VariantID: row.VariantID, Quantity: *decimal.FromNumeric(row.Quantity)}
	}
	return giveBack(ctx, q, finished, status == "completed")
}

// KeepLine - строка резерва и единица, в которой её заказали.
type KeepLine struct {
	Line
	Unit quantity.Unit
}

// Keep делает резерв запроса key бессрочным. Строки, резерв которых уже
// освобождён, резервируются заново. missing - строки, на которые не хватило, и
// сколько их доступно: тогда транзакцию нужно откатить. Вызывается после
// ReleaseExpired.
//
// Минимум и шаг товара не проверяются: они могли измениться после заказа. Если
// изменилась единица или вариант удалён, прежнее количество зарезервировать
// нельзя, и доступно ноль.
func Keep(ctx context.Context, q *queries.Queries, key string, lines []KeepLine) (missing map[pgtype.UUID]decimal.Decimal, err error) {
	kept, err := q.KeepReservations(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("keep reservations: %w", err)
	}
	lines = slices.SortedFunc(slices.Values(lines), func(a, b KeepLine) int {
		return bytes.Compare(a.VariantID.Bytes[:], b.VariantID.Bytes[:])
	})
	missing = map[pgtype.UUID]decimal.Decimal{}
	for _, line := range lines {
		if slices.Contains(kept, line.VariantID) {
			continue
		}
		variant, err := getVariant(ctx, q, line.VariantID)
		if errors.Is(err, ErrNotFound) || (err == nil && variant.rule.Unit != line.Unit) {
			missing[line.VariantID] = 0
			continue
		}
		if err != nil {
			return nil, err
		}
		reserved, err := q.ReserveStock(ctx, queries.ReserveStockParams{VariantID: line.VariantID, Quantity: decimal.ToNumeric(&line.Quantity)})
		if err != nil {
			return nil, fmt.Errorf("reserve stock: %w", err)
		}
		if reserved == 0 {
			row, err := q.GetStock(ctx, line.VariantID)
			if err != nil {
				return nil, fmt.Errorf("get stock: %w", err)
			}
			missing[line.VariantID] = *decimal.FromNumeric(row.OnHand) - *decimal.FromNumeric(row.Reserved)
			continue
		}
		restored, err := q.RestoreReservation(ctx, queries.RestoreReservationParams{RequestKey: key, VariantID: line.VariantID})
		if err != nil {
			return nil, fmt.Errorf("restore reservation: %w", err)
		}
		if restored != 1 {
			return nil, fmt.Errorf("stock: no released reservation of %s", line.VariantID)
		}
	}
	return missing, nil
}

// ReleaseExpired освобождает резервы магазина, срок которых истёк к now, и
// возвращает их число.
// TODO(stage-9): вызывать из worker для всех магазинов.
func (s *Service) ReleaseExpired(ctx context.Context, storeID pgtype.UUID, now time.Time) (int, error) {
	var count int
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		var err error
		count, err = ReleaseExpired(ctx, queries.New(tx), now)
		return err
	})
	return count, err
}

// ReleaseExpired - то же в транзакции вызывающего кода: перед созданием заказа.
func ReleaseExpired(ctx context.Context, q *queries.Queries, now time.Time) (int, error) {
	rows, err := q.ExpireReservations(ctx, pgtype.Timestamptz{Time: now, Valid: true})
	if err != nil {
		return 0, fmt.Errorf("expire reservations: %w", err)
	}
	expired := make([]Line, len(rows))
	for i, row := range rows {
		expired[i] = Line{VariantID: row.VariantID, Quantity: *decimal.FromNumeric(row.Quantity)}
	}
	return len(expired), giveBack(ctx, q, expired, false)
}

// giveBack уменьшает резерв, а при списании и остаток. Варианты обрабатываются
// по порядку ID, как при резерве.
func giveBack(ctx context.Context, q *queries.Queries, lines []Line, writeOff bool) error {
	slices.SortFunc(lines, func(a, b Line) int { return bytes.Compare(a.VariantID.Bytes[:], b.VariantID.Bytes[:]) })
	for _, line := range lines {
		var err error
		if writeOff {
			err = q.WriteOffStock(ctx, queries.WriteOffStockParams{VariantID: line.VariantID, Quantity: decimal.ToNumeric(&line.Quantity)})
		} else {
			err = q.ReleaseStock(ctx, queries.ReleaseStockParams{VariantID: line.VariantID, Quantity: decimal.ToNumeric(&line.Quantity)})
		}
		if err != nil {
			return fmt.Errorf("give back stock: %w", err)
		}
	}
	return nil
}

type variant struct {
	productID pgtype.UUID
	rule      quantity.Rule
}

// getVariant находит вариант и держит его товар до конца транзакции.
func getVariant(ctx context.Context, q *queries.Queries, id pgtype.UUID) (variant, error) {
	row, err := q.GetVariantForStock(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return variant{}, ErrNotFound
	}
	if err != nil {
		return variant{}, fmt.Errorf("get variant: %w", err)
	}
	return variant{productID: row.ProductID, rule: quantity.Rule{
		Unit: quantity.Unit(row.Unit), Min: *decimal.FromNumeric(row.MinQuantity), Step: *decimal.FromNumeric(row.QuantityStep),
	}}, nil
}
