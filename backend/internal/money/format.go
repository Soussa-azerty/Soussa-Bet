package money

import (
	"strconv"
	"strings"
)

// Format writes an amount for an SMS in the reader's language: en "1,250.500 TND", fr "1 250,500 TND",
// ar "1.250,500 د.ت". French groups with a plain space so the SMS stays in the cheaper GSM-7 encoding.
func Format(m Millimes, lang string) string {
	group, dec, unit := ",", ".", "TND"
	switch lang {
	case "fr":
		group, dec = " ", ","
	case "ar":
		group, dec, unit = ".", ",", "د.ت"
	}
	// Work on the decimal string, so even the minimum int64 needs no sign flip.
	digits := strconv.FormatInt(int64(m), 10)
	sign := ""
	if digits[0] == '-' {
		sign, digits = "-", digits[1:]
	}
	if len(digits) < 4 {
		digits = strings.Repeat("0", 4-len(digits)) + digits
	}
	whole, frac := digits[:len(digits)-3], digits[len(digits)-3:]
	var b strings.Builder
	b.WriteString(sign)
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteString(group)
		}
		b.WriteRune(c)
	}
	b.WriteString(dec + frac + " " + unit)
	return b.String()
}
