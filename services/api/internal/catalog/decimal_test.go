package catalog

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
		d, err := ParseDecimal(input)
		if err != nil || d.String() != want {
			t.Errorf("ParseDecimal(%q) = %s, %v; want %s", input, d, err, want)
		}
		if back := fromNumeric(toNumeric(&d)); *back != d {
			t.Errorf("%s changed to %s in the database format", d, back)
		}
	}
	for _, input := range []string{"", "-", ".5", "5.", "1,5", "1.2345", "1e3", "+1", " 1", "1 000", "NaN", "0x1", "1000000000000"} {
		if d, err := ParseDecimal(input); err == nil {
			t.Errorf("ParseDecimal(%q) = %s, want error", input, d)
		}
	}
	// PostgreSQL отдаёт круглые числа с положительной степенью.
	if d := fromNumeric(pgtype.Numeric{Int: big.NewInt(5), Exp: 4, Valid: true}); d.String() != "50000" {
		t.Errorf("5e4 = %s", d)
	}
}

func TestDecimalFits(t *testing.T) {
	for input, digits := range map[string]int{"5": 0, "5.5": 1, "-5.25": 2, "0.125": 3} {
		d, _ := ParseDecimal(input)
		for allowed := range 4 {
			if got := d.fits(allowed); got != (allowed >= digits) {
				t.Errorf("%s fits %d digits = %v", input, allowed, got)
			}
		}
	}
}
