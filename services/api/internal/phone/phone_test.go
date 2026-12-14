package phone

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	const want = "+992918123456"
	for _, input := range []string{
		"+992918123456",
		"992918123456",
		"00992918123456",
		"918123456",
		"+992 (918) 12-34-56",
		"  918 12 34 56\n",
		"918.12.34.56",
		"+992 918 12–34‑56",   // неразрывные пробелы, тире, неразрывный дефис
		"‪+992 918 12 34 56‬", // направление текста из списка контактов
		"(+992) 918123456",
	} {
		got, err := Normalize(input)
		if err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
}

// Префикс оператора может совпасть с кодом страны или с международным 00.
func TestNormalizeAmbiguousPrefix(t *testing.T) {
	for input, want := range map[string]string{
		"992123456":      "+992992123456",
		"+992992123456":  "+992992123456",
		"001234567":      "+992001234567",
		"992001234567":   "+992001234567",
		"00992001234567": "+992001234567",
	} {
		got, err := Normalize(input)
		if err != nil || got != want {
			t.Errorf("Normalize(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
}

func TestNormalizeRejects(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  error
	}{
		{"", ErrInvalid},
		{"   ", ErrInvalid},
		{"+", ErrInvalid},
		{"+99", ErrInvalid},
		{"+992", ErrInvalid},
		{"91812345", ErrInvalid},
		{"9181234567", ErrInvalid},
		{"+99291812345", ErrInvalid},
		{"+9929181234567", ErrInvalid},
		{"123918123456", ErrInvalid},
		{"++992918123456", ErrInvalid},
		{"992+918123456", ErrInvalid},
		{"918123456 доб. 1", ErrInvalid},
		{"91812345O", ErrInvalid},
		{"918123456;918123457", ErrInvalid},
		{"٩١٨١٢٣٤٥٦", ErrInvalid}, // арабские цифры
		{"918123456\x00", ErrInvalid},
		{"918123456\xff", ErrInvalid},
		{"918123456" + strings.Repeat(" ", maxInput), ErrInvalid},
		{"+79161234567", ErrUnsupportedCountry},
		{"0079161234567", ErrUnsupportedCountry},
		{"+998901234567", ErrUnsupportedCountry},
	} {
		got, err := Normalize(tc.input)
		if !errors.Is(err, tc.want) || got != "" {
			t.Errorf("Normalize(%q) = %q, %v; want %v", tc.input, got, err, tc.want)
		}
	}
}

// Любой результат имеет формат E.164 и не меняется при повторной нормализации.
func FuzzNormalize(f *testing.F) {
	for _, s := range []string{"+992918123456", "00992918123456", "918 12-34-56", "992123456", "+7916"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		got, err := Normalize(input)
		if err != nil {
			if got != "" {
				t.Fatalf("Normalize(%q) вернула %q вместе с ошибкой", input, got)
			}
			return
		}
		if len(got) != 13 || !strings.HasPrefix(got, "+992") || strings.Trim(got[1:], "0123456789") != "" {
			t.Fatalf("Normalize(%q) = %q, это не E.164", input, got)
		}
		if again, err := Normalize(got); err != nil || again != got {
			t.Fatalf("повторная нормализация %q = %q, %v", got, again, err)
		}
	})
}
