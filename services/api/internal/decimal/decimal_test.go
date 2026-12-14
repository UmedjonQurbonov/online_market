package decimal

import (
	"math/big"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestDecimal(t *testing.T) {
	for input, want := range map[string]string{
		"0": "0", "-0": "0", "50": "50", "007": "7", "1.5": "1.5", "1.50": "1.5", "0.001": "0.001",
		"-0.05": "-0.05", "-12.345": "-12.345", "999999999999.999": "999999999999.999",
	} {
		d, err := Parse(input)
		if err != nil || d.String() != want {
			t.Errorf("Parse(%q) = %s, %v; want %s", input, d, err, want)
		}
		if back := FromNumeric(ToNumeric(&d)); *back != d {
			t.Errorf("%s changed to %s in the database format", d, back)
		}
	}
	for _, input := range []string{"", "-", ".5", "5.", "1,5", "1.2345", "1e3", "+1", " 1", "1 000", "NaN", "0x1", "1000000000000"} {
		if d, err := Parse(input); err == nil {
			t.Errorf("Parse(%q) = %s, want error", input, d)
		}
	}
	// PostgreSQL отдаёт круглые числа с положительной степенью.
	if d := FromNumeric(pgtype.Numeric{Int: big.NewInt(5), Exp: 4, Valid: true}); d.String() != "50000" {
		t.Errorf("5e4 = %s", d)
	}
}

func TestFits(t *testing.T) {
	for input, digits := range map[string]int{"5": 0, "5.5": 1, "-5.25": 2, "0.125": 3} {
		d, _ := Parse(input)
		for allowed := range 4 {
			if got := d.Fits(allowed); got != (allowed >= digits) {
				t.Errorf("%s fits %d digits = %v", input, allowed, got)
			}
		}
	}
}
