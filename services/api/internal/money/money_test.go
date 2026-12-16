package money

import (
	"errors"
	"math"
	"math/big"
	"math/rand/v2"
	"testing"

	"github.com/UmedjonQurbonov/online_market/services/api/internal/decimal"
	"github.com/UmedjonQurbonov/online_market/services/api/internal/quantity"
)

func price(t *testing.T, s string) Amount {
	t.Helper()
	a, err := ParsePrice(s, TJS)
	if err != nil {
		t.Fatalf("ParsePrice(%q): %v", s, err)
	}
	return a
}

func TestParsePrice(t *testing.T) {
	for input, want := range map[string]string{
		"75": "75.00", "75.5": "75.50", "75.50": "75.50", "0.01": "0.01", "007": "7.00", "10000000": "10000000.00", "33.33": "33.33",
	} {
		if got := price(t, input); got.String() != want || got.Currency != TJS {
			t.Errorf("ParsePrice(%q) = %s %s, want %s", input, got, got.Currency, want)
		}
	}
	for _, input := range []string{
		"", "0", "0.00", "-1", "+1", "1,5", "1.005", "75.500", ".5", "5.", "1e3", "1 000", "NaN", "10000000.01", "99999999999999999999",
	} {
		if got, err := ParsePrice(input, TJS); !errors.Is(err, ErrInvalidPrice) {
			t.Errorf("ParsePrice(%q) = %s, %v", input, got, err)
		}
	}
	for _, currency := range []Currency{"", "USD", "tjs"} {
		if _, err := ParsePrice("75", currency); !errors.Is(err, ErrInvalidCurrency) {
			t.Errorf("currency %q: %v", currency, err)
		}
	}
}

// Доставка может быть бесплатной, остальные правила те же, что у цены.
func TestParseFee(t *testing.T) {
	for input, want := range map[string]string{"0": "0.00", "0.00": "0.00", "15": "15.00", "10000000": "10000000.00"} {
		if got, err := ParseFee(input, TJS); err != nil || got.String() != want || got.Currency != TJS {
			t.Errorf("ParseFee(%q) = %s, %v", input, got, err)
		}
	}
	for _, input := range []string{"", "-1", "1,5", "0.001", "10000000.01"} {
		if got, err := ParseFee(input, TJS); !errors.Is(err, ErrInvalidPrice) {
			t.Errorf("ParseFee(%q) = %s, %v", input, got, err)
		}
	}
	if _, err := ParseFee("0", "USD"); !errors.Is(err, ErrInvalidCurrency) {
		t.Errorf("USD: %v", err)
	}
}

func TestString(t *testing.T) {
	for minor, want := range map[int64]string{
		0: "0.00", 1: "0.01", 10: "0.10", 100: "1.00", 12345: "123.45", -5: "-0.05", -12345: "-123.45",
		math.MaxInt64: "92233720368547758.07", math.MinInt64: "-92233720368547758.08",
	} {
		if got := (Amount{minor, TJS}).String(); got != want {
			t.Errorf("%d = %s, want %s", minor, got, want)
		}
	}
}

func TestCheckOldPrice(t *testing.T) {
	current := price(t, "75")
	if err := CheckOldPrice(current, price(t, "75.01")); err != nil {
		t.Error(err)
	}
	for _, old := range []Amount{price(t, "75"), price(t, "74.99"), {}, {maxPrice + 1, TJS}, {8000, "USD"}} {
		if err := CheckOldPrice(current, old); !errors.Is(err, ErrInvalidOldPrice) {
			t.Errorf("old price %v: error = %v", old, err)
		}
	}
}

// Примеры из ADR-007 и ADDENDUM 6.2.
func TestLineTotal(t *testing.T) {
	for _, tc := range []struct{ quantity, price, want string }{
		{"1.5", "75.00", "112.50"},
		{"2.75", "33.33", "91.66"},
		{"0.5", "33.33", "16.67"}, // половина дирама - вверх, банковское правило дало бы 16.66
		{"0.5", "33.35", "16.68"}, // здесь оба правила согласны
		{"0.001", "75.00", "0.08"},
		{"0.001", "5.00", "0.01"}, // ровно половина дирама
		{"1.44", "89.90", "129.46"},
		{"3", "0.01", "0.03"},
		{"1000000", "10000000", "10000000000000.00"},
	} {
		q, err := decimal.Parse(tc.quantity)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := LineTotal(price(t, tc.price), q); err != nil || got.String() != tc.want || got.Currency != TJS {
			t.Errorf("%s × %s = %s, %v; want %s", tc.quantity, tc.price, got, err, tc.want)
		}
	}
	for _, tc := range []struct {
		price    Amount
		quantity decimal.Decimal
		want     error
	}{
		{Amount{100, TJS}, 1, ErrZeroTotal},
		{Amount{499, TJS}, 1, ErrZeroTotal},
		{Amount{100, TJS}, 0, ErrInvalidQuantity},
		{Amount{100, TJS}, -1000, ErrInvalidQuantity},
		{Amount{100, TJS}, quantity.Max + 1, ErrInvalidQuantity},
		{Amount{0, TJS}, 1000, ErrInvalidPrice},
		{Amount{maxPrice + 1, TJS}, 1000, ErrInvalidPrice},
	} {
		if got, err := LineTotal(tc.price, tc.quantity); !errors.Is(err, tc.want) {
			t.Errorf("%v × %s = %v, %v; want %v", tc.price, tc.quantity, got, err, tc.want)
		}
	}
}

// Сверка с точными дробями: результат отличается от них не больше чем на
// половину дирама, а ровно половина идёт вверх.
func TestLineTotalIsExact(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	half := big.NewRat(1, 2)
	for range 100_000 {
		// Степень выбирается отдельно, чтобы встречались и малые, и большие числа.
		p := Amount{1 + random.Int64N(int64(math.Pow10(1+random.IntN(9)))), TJS}
		q := decimal.Decimal(1 + random.Int64N(int64(math.Pow10(1+random.IntN(9)))))
		exact := new(big.Rat).Mul(big.NewRat(p.Minor, 1), big.NewRat(int64(q), decimal.Scale))
		got, err := LineTotal(p, q)
		if errors.Is(err, ErrZeroTotal) {
			if exact.Cmp(half) >= 0 {
				t.Fatalf("%s × %s rejected as zero", q, p)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		// Точное значение лежит от результат-1/2 включительно до результат+1/2.
		difference := new(big.Rat).Sub(exact, big.NewRat(got.Minor, 1))
		if difference.Cmp(new(big.Rat).Neg(half)) < 0 || difference.Cmp(half) >= 0 {
			t.Fatalf("%s × %s = %s, exact %s", q, p, got, exact.FloatString(4))
		}
	}
}

func TestSum(t *testing.T) {
	// Итог заказа - сумма уже округлённых строк: 16.67 + 16.67, а не 33.33.
	line, err := LineTotal(price(t, "33.33"), 500)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Sum(TJS, line, line); err != nil || got.String() != "33.34" {
		t.Errorf("sum = %s, %v", got, err)
	}
	if got, err := Sum(TJS); err != nil || got != (Amount{0, TJS}) {
		t.Errorf("empty sum = %v, %v", got, err)
	}
	for _, tc := range []struct {
		currency Currency
		amounts  []Amount
		want     error
	}{
		{TJS, []Amount{{1, TJS}, {1, "USD"}}, ErrCurrencyMismatch},
		{TJS, []Amount{{}}, ErrCurrencyMismatch},
		{"USD", nil, ErrInvalidCurrency},
		{TJS, []Amount{{math.MaxInt64, TJS}, {1, TJS}}, ErrOverflow},
		{TJS, []Amount{{math.MinInt64, TJS}, {-1, TJS}}, ErrOverflow},
	} {
		if got, err := Sum(tc.currency, tc.amounts...); !errors.Is(err, tc.want) {
			t.Errorf("Sum(%v) = %v, %v; want %v", tc.amounts, got, err, tc.want)
		}
	}
}

func TestAverage(t *testing.T) {
	for _, c := range []struct {
		sum      int64
		count    int
		expected int64
	}{{0, 3, 0}, {10, 2, 5}, {1, 2, 1}, {1, 3, 0}, {2, 3, 1}, {3, 5, 1}, {2, 5, 0}, {7, 1, 7}} {
		if got := Average(Amount{Minor: c.sum, Currency: TJS}, c.count); got != (Amount{Minor: c.expected, Currency: TJS}) {
			t.Errorf("%d / %d = %v, expected %d", c.sum, c.count, got, c.expected)
		}
	}
}
