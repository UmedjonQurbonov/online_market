// Package order рассчитывает корзину и ведёт заказы магазина (ADR-009).
package order

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/catalog"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/database/queries"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/money"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/quantity"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/store"
)

// MaxLines - сколько разных вариантов может быть в корзине.
const MaxLines = 50

// ErrInvalidCart - строк больше MaxLines или вариант повторяется.
var ErrInvalidCart = errors.New("order: invalid cart")

// Method - способ получения заказа.
type Method string

const (
	Pickup   Method = "pickup"
	Delivery Method = "delivery"
)

// Problem - почему строку нельзя заказать. Пусто - можно.
type Problem string

const (
	// Unavailable - товара нет, он не продаётся или принадлежит другому магазину.
	Unavailable Problem = "unavailable"
	// InvalidQuantity - не число, меньше минимума или не кратно шагу.
	InvalidQuantity Problem = "invalid_quantity"
	// TotalTooSmall - стоимость строки округлилась до нуля.
	TotalTooSmall Problem = "total_too_small"
	// NotEnough - в наличии меньше.
	NotEnough Problem = "not_enough"
)

// CartLine - строка корзины, как её прислал покупатель.
type CartLine struct {
	VariantID pgtype.UUID
	Quantity  string
}

// QuoteLine - рассчитанная строка. У строки с проблемой итогов нет.
type QuoteLine struct {
	CartLine
	Problem Problem
	Variant *catalog.SaleVariant // nil у Unavailable
	// Available - сколько можно заказать с учётом шага, только у NotEnough.
	Available *decimal.Decimal
	Amount    decimal.Decimal // прочитанное количество, если проблемы нет
	Total     *money.Amount
	OldTotal  *money.Amount // итог по цене до скидки, если она есть
}

// Quote - расчёт корзины по данным магазина. Суммы не учитывают строки с
// проблемами.
type Quote struct {
	Lines    []QuoteLine
	Subtotal money.Amount
	Discount money.Amount // сколько экономит покупатель
	// Method - выбранный способ, если магазин его предлагает, иначе пусто.
	Method   Method
	Shipping *money.Amount // стоимость доставки, только у Delivery
	Total    money.Amount
	// Checkout - способы получения. Предлагать их можно, только если магазин
	// готов принимать заказы: Checkout.Ready.
	Checkout store.CheckoutSettings
}

// Offers сообщает, что магазин сейчас отдаёт заказы этим способом.
func (q Quote) Offers(m Method) bool {
	return q.Checkout.Ready() && ((m == Pickup && q.Checkout.PickupEnabled) || (m == Delivery && q.Checkout.DeliveryEnabled))
}

// Valid сообщает, что корзина не пуста и заказать можно каждую строку.
func (q Quote) Valid() bool {
	for _, line := range q.Lines {
		if line.Problem != "" {
			return false
		}
	}
	return len(q.Lines) > 0
}

// Database открывает транзакцию магазина.
type Database interface {
	WithTenantTx(ctx context.Context, tenantID pgtype.UUID, fn func(tx pgx.Tx) error) error
	FindOrderLink(ctx context.Context, tokenHash [sha256.Size]byte) (queries.GetOrderLinkRow, error)
}

// Service работает с заказами.
type Service struct {
	db             Database
	perNetworkHour int32
}

// NewService создаёт сервис. perNetworkHour - сколько заказов за час можно
// создать с одного IP в одном магазине.
func NewService(db Database, perNetworkHour int32) *Service {
	return &Service{db: db, perNetworkHour: perNetworkHour}
}

// Quote рассчитывает корзину. Цены берутся только из базы, остаток не
// резервируется. Опубликован ли магазин, проверяет вызывающий код.
func (s *Service) Quote(ctx context.Context, storeID pgtype.UUID, lines []CartLine, method Method) (Quote, error) {
	if err := checkCart(lines); err != nil {
		return Quote{}, err
	}
	var result Quote
	err := s.db.WithTenantTx(ctx, storeID, func(tx pgx.Tx) error {
		var err error
		result, err = quote(ctx, queries.New(tx), lines, method)
		return err
	})
	return result, err
}

func checkCart(lines []CartLine) error {
	seen := map[pgtype.UUID]bool{}
	for _, line := range lines {
		if seen[line.VariantID] {
			return ErrInvalidCart
		}
		seen[line.VariantID] = true
	}
	if len(lines) > MaxLines {
		return ErrInvalidCart
	}
	return nil
}

// quote - расчёт в транзакции вызывающего кода.
func quote(ctx context.Context, q *queries.Queries, lines []CartLine, method Method) (Quote, error) {
	ids := make([]pgtype.UUID, len(lines))
	for i, line := range lines {
		ids[i] = line.VariantID
	}
	variants, err := catalog.SaleVariants(ctx, q, ids)
	if err != nil {
		return Quote{}, err
	}
	result := Quote{Lines: make([]QuoteLine, len(lines))}
	if result.Checkout, err = store.LoadCheckout(ctx, q); err != nil {
		return Quote{}, err
	}
	var totals, oldTotals []money.Amount
	for i, line := range lines {
		result.Lines[i] = QuoteLine{CartLine: line, Problem: Unavailable}
		variant, ok := variants[line.VariantID]
		if !ok {
			continue
		}
		priced, err := priceLine(line, variant)
		if err != nil {
			return Quote{}, err
		}
		result.Lines[i] = priced
		if priced.Total == nil {
			continue
		}
		totals = append(totals, *priced.Total)
		if priced.OldTotal != nil {
			oldTotals = append(oldTotals, *priced.OldTotal)
		} else {
			oldTotals = append(oldTotals, *priced.Total)
		}
	}
	if result.Subtotal, err = money.Sum(money.TJS, totals...); err != nil {
		return Quote{}, fmt.Errorf("subtotal: %w", err)
	}
	before, err := money.Sum(money.TJS, oldTotals...)
	if err != nil {
		return Quote{}, fmt.Errorf("total before discount: %w", err)
	}
	result.Discount = money.Amount{Minor: before.Minor - result.Subtotal.Minor, Currency: money.TJS}
	result.Total = result.Subtotal
	if result.Offers(method) {
		result.Method = method
		if method == Delivery {
			result.Shipping = result.Checkout.DeliveryPrice
			if result.Total, err = money.Sum(money.TJS, result.Subtotal, *result.Shipping); err != nil {
				return Quote{}, fmt.Errorf("total: %w", err)
			}
		}
	}
	return result, nil
}

// priceLine проверяет количество и считает итог строки.
func priceLine(line CartLine, variant catalog.SaleVariant) (QuoteLine, error) {
	result := QuoteLine{CartLine: line, Variant: &variant}
	amount, err := decimal.Parse(line.Quantity)
	if err != nil || variant.Quantity.Check(amount) != nil {
		result.Problem = InvalidQuantity
		return result, nil
	}
	if amount > variant.Available {
		available := purchasable(variant.Quantity, variant.Available)
		result.Problem, result.Available = NotEnough, &available
		return result, nil
	}
	total, err := money.LineTotal(variant.Price, amount)
	if errors.Is(err, money.ErrZeroTotal) {
		result.Problem = TotalTooSmall
		return result, nil
	}
	if err != nil {
		return QuoteLine{}, fmt.Errorf("line total: %w", err)
	}
	result.Amount, result.Total = amount, &total
	if variant.OldPrice != nil {
		old, err := money.LineTotal(*variant.OldPrice, amount)
		if err != nil {
			return QuoteLine{}, fmt.Errorf("old line total: %w", err)
		}
		result.OldTotal = &old
	}
	return result, nil
}

// purchasable - наибольшее количество, которое можно заказать при таком
// остатке: кратное шагу, а если не хватает даже на минимум - ноль.
func purchasable(rule quantity.Rule, available decimal.Decimal) decimal.Decimal {
	most := available - available%rule.Step
	if most < rule.Min {
		return 0
	}
	return most
}
