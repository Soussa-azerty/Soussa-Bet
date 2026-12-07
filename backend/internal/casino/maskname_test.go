package casino_test

import (
	"testing"

	"soussabet/backend/internal/casino"
)

// TestMaskName (player site refresh, piece B): a jackpot winner shows as their first name and the initial of their
// last, never their full name.
func TestMaskName(t *testing.T) {
	for in, want := range map[string]string{
		"Yassine Mansouri":      "Yassine M.",
		"  Amira   Ben Salah ":  "Amira S.",
		"Amira":                 "Amira",
		"أميرة بن صالح":         "أميرة ص.",
		"":                      "",
		"élodie ÉTIENNE-durand": "élodie É.",
	} {
		if got := casino.MaskName(in); got != want {
			t.Errorf("MaskName(%q) = %q, want %q", in, got, want)
		}
	}
}
