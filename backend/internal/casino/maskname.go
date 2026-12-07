package casino

import (
	"strings"
	"unicode/utf8"
)

// MaskName is how the public jackpot banner names a winner (piece B; spec 2026-12-05 § B): the first word of their
// display name and the first letter of the last, "Yassine M.". One word stays as it is.
func MaskName(display string) string {
	words := strings.Fields(display)
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	last := words[len(words)-1]
	r, _ := utf8.DecodeRuneInString(last)
	return words[0] + " " + string(r) + "."
}
