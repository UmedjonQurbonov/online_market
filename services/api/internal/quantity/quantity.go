// Package quantity проверяет количество товара: единицы, минимум и шаг (ADR-007).
package quantity

import (
	"errors"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
)

// Max - наибольшее количество. Больше нельзя: вместе с наибольшей ценой оно
// перестало бы помещаться в int64.
const Max = decimal.Decimal(1_000_000 * decimal.Scale)

var (
	// ErrInvalidUnit - такой единицы нет.
	ErrInvalidUnit = errors.New("quantity: invalid unit")
	// ErrInvalidStep - шаг не больше нуля, слишком большой или дробный у штучного товара.
	ErrInvalidStep = errors.New("quantity: invalid step")
	// ErrInvalidMin - минимум не больше нуля, слишком большой или не кратен шагу.
	ErrInvalidMin = errors.New("quantity: invalid minimum")
	// ErrInvalid - количество меньше минимума, больше Max или не кратно шагу.
	ErrInvalid = errors.New("quantity: invalid quantity")
)

// Unit - единица измерения товара. Подписи к ней есть в словарях админки и витрины.
type Unit string

const (
	Piece       Unit = "piece"
	Pack        Unit = "pack"
	Set         Unit = "set"
	Pair        Unit = "pair"
	Kilogram    Unit = "kg"
	Gram        Unit = "g"
	Meter       Unit = "m"
	SquareMeter Unit = "m2"
	CubicMeter  Unit = "m3"
	Liter       Unit = "l"
)

// digits - сколько знаков после запятой разрешает единица. false - её нет.
func (u Unit) digits() (int, bool) {
	switch u {
	case Piece, Pack, Set, Pair:
		return 0, true
	case Kilogram, Gram, Meter, SquareMeter, CubicMeter, Liter:
		return decimal.Digits, true
	}
	return 0, false
}

// Stores сообщает, что такое количество может лежать на складе: от нуля до Max
// и не точнее, чем разрешает единица. Шаг и минимум продажи здесь не важны:
// остаток плитки - не обязательно целые упаковки.
func (u Unit) Stores(q decimal.Decimal) bool {
	digits, ok := u.digits()
	return ok && q >= 0 && q <= Max && q.Fits(digits)
}

// Rule - в каких количествах продаётся товар. Плитка по 1,44 м² в упаковке:
// SquareMeter, минимум 1.44, шаг 1.44.
type Rule struct {
	Unit Unit
	Min  decimal.Decimal
	Step decimal.Decimal
}

// Validate проверяет само правило, когда сотрудник сохраняет товар.
func (r Rule) Validate() error {
	digits, ok := r.Unit.digits()
	if !ok {
		return ErrInvalidUnit
	}
	if r.Step <= 0 || r.Step > Max || !r.Step.Fits(digits) {
		return ErrInvalidStep
	}
	if r.Min <= 0 || r.Min > Max || r.Min%r.Step != 0 {
		return ErrInvalidMin
	}
	return nil
}

// Check проверяет количество, которое хочет купить покупатель. Количество не
// округляется: иначе он получил бы не то, что указал.
func (r Rule) Check(q decimal.Decimal) error {
	if err := r.Validate(); err != nil {
		return err
	}
	if q < r.Min || q > Max || q%r.Step != 0 {
		return ErrInvalid
	}
	return nil
}
