package crypto

import (
	"errors"
	"strings"
)

var ErrMobile = errors.New("crypto: not a Tunisian mobile number")

// NormalizeMobile reads a mobile the way people type it ("20 123 456", "+216 20123456", "0021620123456") and
// returns +216XXXXXXXX. Only mobile ranges pass: SMS go to mobiles only (spec §5.15).
// shortcut: the mobile ranges are those starting 2, 4, 5 and 9; add a digit here if a carrier opens a new range.
func NormalizeMobile(s string) (string, error) {
	d := strings.Map(func(r rune) rune {
		if r == ' ' || r == '.' || r == '-' {
			return -1
		}
		return r
	}, s)
	switch {
	case strings.HasPrefix(d, "+216"):
		d = d[4:]
	case strings.HasPrefix(d, "00216"):
		d = d[5:]
	case len(d) == 11 && strings.HasPrefix(d, "216"):
		d = d[3:]
	}
	if len(d) != 8 || !strings.ContainsRune("2459", rune(d[0])) {
		return "", ErrMobile
	}
	for _, c := range d {
		if c < '0' || c > '9' {
			return "", ErrMobile
		}
	}
	return "+216" + d, nil
}
