package totp

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

// Контрольные значения RFC 6238, приложение B: последние 6 цифр из 8.
func TestRFCVectors(t *testing.T) {
	key := Key("12345678901234567890")
	for unix, want := range map[int64]string{
		59:          "287082",
		1111111109:  "081804",
		1111111111:  "050471",
		1234567890:  "005924",
		2000000000:  "279037",
		20000000000: "353130",
	} {
		now := time.Unix(unix, 0)
		if got := key.Code(Step(now)); got != want {
			t.Errorf("code at %d = %s, want %s", unix, got, want)
		}
	}
}

func TestCheckWindow(t *testing.T) {
	key := Key("12345678901234567890")
	now := time.Unix(1111111111, 0)
	for shift := int64(-3); shift <= 3; shift++ {
		step, ok := key.Check(key.Code(Step(now)+shift), now)
		if want := shift >= -1 && shift <= 1; ok != want || ok && step != Step(now)+shift {
			t.Errorf("shift %d: step %d, ok %v, want %v", shift, step, ok, want)
		}
	}
	for _, code := range []string{"", "0", "05047", "0504711", "050471 ", "abcdef"} {
		if _, ok := key.Check(code, now); ok {
			t.Errorf("code %q is accepted", code)
		}
	}
	if _, ok := NewKey().Check(key.Code(Step(now)), now); ok {
		t.Error("code of another key is accepted")
	}
}

func TestKey(t *testing.T) {
	key := NewKey()
	parsed, err := ParseKey(key.Encode())
	if err != nil || string(parsed) != string(key) {
		t.Errorf("ParseKey = %v, want the same key", err)
	}
	if string(NewKey()) == string(key) {
		t.Error("keys are not random")
	}
	for _, format := range []string{"%v", "%+v", "%s"} {
		if got := fmt.Sprintf(format, map[string]Key{"a": key}); got != "map[a:***]" {
			t.Errorf("%s prints the key", format)
		}
	}
	for _, s := range []string{"", "GEZDGNBVGY3TQOJQ", "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJ1"} {
		if _, err := ParseKey(s); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("ParseKey(%q) = %v, want %v", s, err, ErrInvalidKey)
		}
	}
}
