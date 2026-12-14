// Package decimal - точные дробные числа: количество товара, вес, длина.
package decimal

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
)

const (
	// Digits - сколько знаков после запятой хранится.
	Digits = 3
	// Scale - сколько долей в единице.
	Scale = 1000
)

// Decimal - точное число в тысячных долях: 1.5 хранится как 1500. float не
// подходит: 0.1 в нём неточно.
type Decimal int64

// ErrInvalid - не число вида -12.345.
var ErrInvalid = errors.New("decimal: invalid number")

var pattern = regexp.MustCompile(`^-?[0-9]{1,12}(\.[0-9]{1,3})?$`)

// Parse читает число с точкой, не больше 12 знаков до неё и 3 после.
func Parse(s string) (Decimal, error) {
	if !pattern.MatchString(s) {
		return 0, ErrInvalid
	}
	whole, fraction, _ := strings.Cut(s, ".")
	n, err := strconv.ParseInt(whole+fraction+strings.Repeat("0", Digits-len(fraction)), 10, 64)
	if err != nil {
		return 0, ErrInvalid
	}
	return Decimal(n), nil
}

// String записывает число без лишних нулей.
func (d Decimal) String() string {
	sign, n := "", int64(d)
	if n < 0 {
		sign, n = "-", -n
	}
	s := fmt.Sprintf("%s%d.%03d", sign, n/Scale, n%Scale)
	return strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
}

// MarshalText записывает число в JSON строкой: JavaScript не потеряет точность.
func (d Decimal) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

// Fits сообщает, что у числа не больше digits знаков после запятой.
func (d Decimal) Fits(digits int) bool {
	step := int64(Scale)
	for range digits {
		step /= 10
	}
	return int64(d)%step == 0
}

// ToNumeric готовит число для колонки numeric, nil - это NULL.
func ToNumeric(d *Decimal) pgtype.Numeric {
	if d == nil {
		return pgtype.Numeric{}
	}
	return pgtype.Numeric{Int: big.NewInt(int64(*d)), Exp: -Digits, Valid: true}
}

// FromNumeric читает колонку numeric с тремя знаками, поэтому потери знаков нет.
func FromNumeric(n pgtype.Numeric) *Decimal {
	if !n.Valid {
		return nil
	}
	value := new(big.Int).Set(n.Int)
	for exp := n.Exp; exp > -Digits; exp-- {
		value.Mul(value, big.NewInt(10))
	}
	d := Decimal(value.Int64())
	return &d
}
