package office

import "testing"

// A cell that starts like a formula is exported as text: spreadsheets would otherwise run "=HYPERLINK(…)" typed into a
// transfer note or an account name.
func TestCSVCellNeutralisesFormulas(t *testing.T) {
	for in, want := range map[string]string{
		`=HYPERLINK("http://x","y")`: `"'=HYPERLINK(""http://x"",""y"")"`,
		"+216 20 000 001":            `"'+216 20 000 001"`,
		"-5":                         `"'-5"`,
		"@SUM(A1)":                   `"'@SUM(A1)"`,
		"\t=1":                       "\"'\t=1\"",
		"\r=1":                       "\"'\r=1\"",
		"Weekend float":              `"Weekend float"`,
		"1250.500":                   `"1250.500"`,
		"":                           `""`,
	} {
		if got := csvCell(in); got != want {
			t.Errorf("csvCell(%q) = %s, want %s", in, got, want)
		}
	}
}
