// Package phone приводит номера телефонов к формату E.164.
package phone

import (
	"errors"
	"strings"
	"unicode"
)

const (
	countryCode    = "992"
	nationalLength = 9
	// maxInput с запасом вмещает номер с любым оформлением.
	maxInput = 64
)

var (
	// ErrInvalid - строка не является полным номером телефона.
	ErrInvalid = errors.New("phone: invalid number")
	// ErrUnsupportedCountry - номер записан с кодом другой страны.
	ErrUnsupportedCountry = errors.New("phone: unsupported country")
)

// Normalize приводит номер Таджикистана к виду +992XXXXXXXXX. Один и тот же
// номер в любой записи даёт одну строку, по ней ищут пользователя и считают
// лимиты.
//
// Код страны можно не указывать или записать как +992, 00992 или 992.
// Префикс оператора не проверяется: операторы получают новые префиксы, и
// устаревший список отклонял бы настоящие номера. Ошибки не содержат номер,
// поэтому их можно писать в лог.
func Normalize(input string) (string, error) {
	if len(input) > maxInput {
		return "", ErrInvalid
	}
	digits, international, err := clean(input)
	if err != nil {
		return "", err
	}

	national := digits
	switch {
	case international:
		rest, ok := strings.CutPrefix(digits, countryCode)
		if !ok {
			if digits == "" || strings.HasPrefix(countryCode, digits) {
				return "", ErrInvalid // код страны набран не полностью
			}
			return "", ErrUnsupportedCountry
		}
		national = rest
	case len(digits) == len(countryCode)+nationalLength:
		// Без + номер из 9 цифр считается национальным, даже если начинается с 992.
		national = strings.TrimPrefix(digits, countryCode)
	}
	if len(national) != nationalLength {
		return "", ErrInvalid
	}
	return "+" + countryCode + national, nil
}

// clean оставляет только цифры и сообщает, указан ли международный префикс
// (+ или 00).
func clean(input string) (digits string, international bool, err error) {
	var b strings.Builder
	for _, r := range input {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && b.Len() == 0 && !international:
			international = true
		case r == '(' || r == ')' || r == '.',
			unicode.IsSpace(r),
			unicode.Is(unicode.Pd, r), // дефисы и тире
			unicode.Is(unicode.Cf, r): // невидимые символы из списка контактов
		default:
			return "", false, ErrInvalid
		}
	}
	digits = b.String()
	// 00 в начале короткого номера может быть префиксом оператора.
	if !international && len(digits) > nationalLength {
		digits, international = strings.CutPrefix(digits, "00")
	}
	return digits, international, nil
}
