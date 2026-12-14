package catalog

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
	decimalDigits = 3
	decimalScale  = 1000
)

// Decimal - точное число в тысячных долях: 1.5 хранится как 1500. float не
// подходит: 0.1 в нём неточно.
type Decimal int64

// ErrInvalidDecimal - не число вида -12.345.
var ErrInvalidDecimal = errors.New("catalog: invalid decimal")

var decimalPattern = regexp.MustCompile(`^-?[0-9]{1,12}(\.[0-9]{1,3})?$`)

// ParseDecimal читает число с точкой, не больше 12 знаков до неё и 3 после.
func ParseDecimal(s string) (Decimal, error) {
	if !decimalPattern.MatchString(s) {
		return 0, ErrInvalidDecimal
	}
	whole, fraction, _ := strings.Cut(s, ".")
	n, err := strconv.ParseInt(whole+fraction+strings.Repeat("0", decimalDigits-len(fraction)), 10, 64)
	if err != nil {
		return 0, ErrInvalidDecimal
	}
	return Decimal(n), nil
}

// String записывает число без лишних нулей.
func (d Decimal) String() string {
	sign, n := "", int64(d)
	if n < 0 {
		sign, n = "-", -n
	}
	s := fmt.Sprintf("%s%d.%03d", sign, n/decimalScale, n%decimalScale)
	return strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
}

// MarshalText записывает число в JSON строкой: JavaScript не потеряет точность.
func (d Decimal) MarshalText() ([]byte, error) { return []byte(d.String()), nil }

// fits сообщает, что у числа не больше digits знаков после запятой.
func (d Decimal) fits(digits int) bool {
	step := int64(decimalScale)
	for range digits {
		step /= 10
	}
	return int64(d)%step == 0
}

func toNumeric(d *Decimal) pgtype.Numeric {
	if d == nil {
		return pgtype.Numeric{}
	}
	return pgtype.Numeric{Int: big.NewInt(int64(*d)), Exp: -decimalDigits, Valid: true}
}

// fromNumeric читает колонку numeric(15, 3), поэтому потери знаков нет.
func fromNumeric(n pgtype.Numeric) *Decimal {
	if !n.Valid {
		return nil
	}
	value := new(big.Int).Set(n.Int)
	for exp := n.Exp; exp > -decimalDigits; exp-- {
		value.Mul(value, big.NewInt(10))
	}
	d := Decimal(value.Int64())
	return &d
}
