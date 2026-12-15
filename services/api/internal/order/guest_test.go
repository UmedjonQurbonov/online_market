package order

import "testing"

func TestMaskPhone(t *testing.T) {
	if got := maskPhone("+992918230757"); got != "+992 •• ••• •7 57" {
		t.Errorf("phone = %s", got)
	}
}

func TestMaskAddress(t *testing.T) {
	for address, want := range map[string]string{
		"":                "",
		"5":               "•••",
		"Дом5":            "До•••",
		"Айни, 5, кв. 12": "Айни,•••",
	} {
		if got := maskAddress(address); got != want {
			t.Errorf("%q = %q, want %q", address, got, want)
		}
	}
}
