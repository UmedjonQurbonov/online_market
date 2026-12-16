// Package money - единственное место, где считают деньги: цены, скидки,
// округление и итоги (ADR-007). Frontend суммы только показывает.
package money

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/quantity"
)

// maxPrice - 10 000 000 сомони в дирамах. Вместе с quantity.Max произведение
// цены и количества не больше 10^18 и помещается в int64.
const maxPrice = 1_000_000_000

var (
	// ErrInvalidCurrency - валюта не поддерживается.
	ErrInvalidCurrency = errors.New("money: invalid currency")
	// ErrInvalidPrice - не число вида 75.00 или вне границ от 0.01 до 10 000 000.
	ErrInvalidPrice = errors.New("money: invalid price")
	// ErrInvalidOldPrice - старая цена не больше текущей или в другой валюте.
	ErrInvalidOldPrice = errors.New("money: invalid old price")
	// ErrInvalidQuantity - количество не больше нуля или больше quantity.Max.
	ErrInvalidQuantity = errors.New("money: invalid quantity")
	// ErrZeroTotal - строка заказа округлилась до нуля.
	ErrZeroTotal = errors.New("money: total is zero")
	// ErrCurrencyMismatch - суммы в разных валютах складывать нельзя.
	ErrCurrencyMismatch = errors.New("money: currency mismatch")
	// ErrOverflow - сумма не помещается в int64.
	ErrOverflow = errors.New("money: amount is too large")
)

// Currency - код валюты ISO 4217.
type Currency string

// TJS - сомони, единственная валюта MVP. В одном сомони 100 дирамов.
const TJS Currency = "TJS"

// digits - сколько знаков после запятой у валюты. Для новой валюты с другим
// числом знаков нужно пересмотреть maxPrice.
var digits = map[Currency]int{TJS: 2}

// Amount - сумма в наименьших единицах валюты: 75.00 TJS - это 7500.
type Amount struct {
	Minor    int64
	Currency Currency
}

var pricePattern = regexp.MustCompile(`^[0-9]{1,8}(\.[0-9]+)?$`)

// ParsePrice читает цену с точкой: "75", "75.5" или "75.50".
func ParsePrice(text string, currency Currency) (Amount, error) {
	price, err := ParseFee(text, currency)
	if err == nil && !price.validPrice() {
		return Amount{}, ErrInvalidPrice
	}
	return price, err
}

// ParseFee читает стоимость услуги, например доставки: как ParsePrice, но ноль
// разрешён.
func ParseFee(text string, currency Currency) (Amount, error) {
	precision, ok := digits[currency]
	if !ok {
		return Amount{}, ErrInvalidCurrency
	}
	whole, fraction, _ := strings.Cut(text, ".")
	// Лишние знаки - ошибка, а не округление: цену задаёт владелец.
	if !pricePattern.MatchString(text) || len(fraction) > precision {
		return Amount{}, ErrInvalidPrice
	}
	minor, err := strconv.ParseInt(whole+fraction+strings.Repeat("0", precision-len(fraction)), 10, 64)
	if err != nil || minor > maxPrice {
		return Amount{}, ErrInvalidPrice
	}
	return Amount{Minor: minor, Currency: currency}, nil
}

func (a Amount) validPrice() bool { return a.Minor >= 1 && a.Minor <= maxPrice }

// String записывает сумму без валюты, всегда со всеми знаками: "75.00".
func (a Amount) String() string {
	precision := digits[a.Currency]
	sign, minor := "", strconv.FormatInt(a.Minor, 10)
	if a.Minor < 0 {
		sign, minor = "-", minor[1:]
	}
	if precision == 0 {
		return sign + minor
	}
	minor = fmt.Sprintf("%0*s", precision+1, minor)
	split := len(minor) - precision
	return sign + minor[:split] + "." + minor[split:]
}

// CheckOldPrice проверяет скидку: старая цена должна быть больше текущей.
func CheckOldPrice(price, old Amount) error {
	if price.Currency != old.Currency || !old.validPrice() || old.Minor <= price.Minor {
		return ErrInvalidOldPrice
	}
	return nil
}

// LineTotal - стоимость строки заказа. Это единственное место, где сумма
// заказа округляется: половина дирама - вверх.
func LineTotal(price Amount, q decimal.Decimal) (Amount, error) {
	if !price.validPrice() {
		return Amount{}, ErrInvalidPrice
	}
	if q <= 0 || q > quantity.Max {
		return Amount{}, ErrInvalidQuantity
	}
	total := (price.Minor*int64(q) + decimal.Scale/2) / decimal.Scale
	if total == 0 {
		return Amount{}, ErrZeroTotal
	}
	return Amount{Minor: total, Currency: price.Currency}, nil
}

// Average - средняя из count сумм, которые вместе дают sum. Половина дирама
// округляется вверх. sum не меньше нуля, count больше нуля.
func Average(sum Amount, count int) Amount {
	n := int64(count)
	average := sum.Minor / n
	if sum.Minor%n >= n-n/2 {
		average++
	}
	return Amount{Minor: average, Currency: sum.Currency}
}

// Sum складывает уже округлённые суммы в валюте currency. Без сумм это ноль.
func Sum(currency Currency, amounts ...Amount) (Amount, error) {
	if _, ok := digits[currency]; !ok {
		return Amount{}, ErrInvalidCurrency
	}
	sum := Amount{Currency: currency}
	for _, a := range amounts {
		if a.Currency != currency {
			return Amount{}, ErrCurrencyMismatch
		}
		if (a.Minor > 0 && sum.Minor > math.MaxInt64-a.Minor) || (a.Minor < 0 && sum.Minor < math.MinInt64-a.Minor) {
			return Amount{}, ErrOverflow
		}
		sum.Minor += a.Minor
	}
	return sum, nil
}
