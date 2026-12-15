package quantity

import (
	"errors"
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
)

func parse(t *testing.T, s string) decimal.Decimal {
	t.Helper()
	d, err := decimal.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestRuleValidate(t *testing.T) {
	for _, tc := range []struct {
		unit      Unit
		min, step string
		want      error
	}{
		{Piece, "1", "1", nil},
		{Piece, "10", "5", nil}, // не меньше десяти, по пять
		{Pack, "1", "0.5", ErrInvalidStep},
		{Set, "1", "1.001", ErrInvalidStep},
		{Pair, "1.5", "1", ErrInvalidMin},
		{Kilogram, "0.001", "0.001", nil},
		{Gram, "50", "50", nil},
		{Meter, "0.5", "0.1", nil},
		{SquareMeter, "1.44", "1.44", nil},
		{CubicMeter, "1", "0.3", ErrInvalidMin}, // 1 не кратно 0.3
		{Liter, "0.1", "0.2", ErrInvalidMin},    // минимум меньше шага
		{Meter, "0", "0.1", ErrInvalidMin},
		{Meter, "-1", "0.1", ErrInvalidMin},
		{Meter, "1", "0", ErrInvalidStep},
		{Meter, "1", "-0.1", ErrInvalidStep},
		{Piece, "1000000", "1000000", nil},
		{Piece, "1000001", "1", ErrInvalidMin},
		{Piece, "1", "1000001", ErrInvalidStep},
		{"", "1", "1", ErrInvalidUnit},
		{"KG", "1", "1", ErrInvalidUnit},
	} {
		rule := Rule{Unit: tc.unit, Min: parse(t, tc.min), Step: parse(t, tc.step)}
		if err := rule.Validate(); !errors.Is(err, tc.want) {
			t.Errorf("%q min %s step %s: error = %v, want %v", tc.unit, tc.min, tc.step, err, tc.want)
		}
	}
}

func TestRuleCheck(t *testing.T) {
	for _, tc := range []struct {
		unit            Unit
		min, step       string
		allowed, denied []string
	}{
		{Piece, "1", "1", []string{"1", "2", "1000000"}, []string{"0", "-1", "1.5", "0.001", "1000001"}},
		{Piece, "10", "5", []string{"10", "15"}, []string{"5", "12"}},
		{Kilogram, "0.001", "0.001", []string{"0.001", "2.75", "999999.999"}, []string{"0"}},
		{Meter, "1", "0.5", []string{"1", "1.5"}, []string{"0.5", "1.25", "1.501"}},
		{SquareMeter, "1.44", "1.44", []string{"1.44", "2.88", "14.4"}, []string{"1.45", "2", "0.72"}},
	} {
		rule := Rule{Unit: tc.unit, Min: parse(t, tc.min), Step: parse(t, tc.step)}
		for _, q := range tc.allowed {
			if err := rule.Check(parse(t, q)); err != nil {
				t.Errorf("%+v: %s denied: %v", rule, q, err)
			}
		}
		for _, q := range tc.denied {
			if err := rule.Check(parse(t, q)); !errors.Is(err, ErrInvalid) {
				t.Errorf("%+v: %s: error = %v, want %v", rule, q, err, ErrInvalid)
			}
		}
	}
	// Испорченное правило - ошибка, а не деление на ноль.
	if err := (Rule{Unit: Piece}).Check(1000); !errors.Is(err, ErrInvalidStep) {
		t.Errorf("empty rule: error = %v", err)
	}
}

func TestUnitStores(t *testing.T) {
	for _, tc := range []struct {
		unit Unit
		q    string
		want bool
	}{
		{Piece, "0", true},
		{Piece, "15", true},
		{Piece, "1.5", false},
		{Kilogram, "1.5", true},
		{Kilogram, "0.001", true},
		{SquareMeter, "2.5", true}, // не кратно упаковке 1,44 - это допустимо
		{Kilogram, "1000000", true},
		{Kilogram, "1000000.001", false},
		{Kilogram, "-1", false},
		{Unit("box"), "1", false},
	} {
		q, err := decimal.Parse(tc.q)
		if err != nil {
			t.Fatal(err)
		}
		if got := tc.unit.Stores(q); got != tc.want {
			t.Errorf("%s.Stores(%s) = %v, want %v", tc.unit, tc.q, got, tc.want)
		}
	}
}
