package notify

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Every email exists in EN, FR and AR, subject and body, with the same placeholders.
func TestEmailTemplatesExistInAllLanguages(t *testing.T) {
	slot := regexp.MustCompile(`\{[a-z]+\}`)
	want := slices.Sorted(maps.Keys(emailTexts["en"]))
	for _, key := range []string{"jackpot_won.subject", "jackpot_won.body", "verification_rejected.subject",
		"verification_rejected.body", "notification.subject", "notification.body"} {
		if !slices.Contains(want, key) {
			t.Errorf("en has no %s", key)
		}
	}
	for _, lang := range []string{"fr", "ar"} {
		if got := slices.Sorted(maps.Keys(emailTexts[lang])); !slices.Equal(got, want) {
			t.Errorf("%s keys = %v, want %v", lang, got, want)
		}
		for _, key := range want {
			en, other := slot.FindAllString(emailTexts["en"][key], -1), slot.FindAllString(emailTexts[lang][key], -1)
			slices.Sort(en)
			slices.Sort(other)
			if !slices.Equal(en, other) {
				t.Errorf("%s %s placeholders %v, en has %v", lang, key, other, en)
			}
		}
	}
}

func TestRenderEmail(t *testing.T) {
	subject, body, err := renderEmail("jackpot_won", "en", []byte(`{"tier":"gold","amountMillimes":1250500}`), "https://example.tn")
	if err != nil || !strings.Contains(subject+body, "1,250.500 TND") || !strings.Contains(body, "gold") ||
		!strings.Contains(body, "https://example.tn") || strings.Contains(subject+body, "{") {
		t.Fatalf("renderEmail = %q / %q, %v", subject, body, err)
	}
	// A template with no email of its own gets the generic one, never the raw data.
	subject, body, err = renderEmail("cashback_paid", "fr", []byte(`{"secret":"x"}`), "https://example.tn")
	if err != nil || subject == "" || strings.Contains(body, "secret") || !strings.Contains(body, "https://example.tn") {
		t.Fatalf("generic = %q / %q, %v", subject, body, err)
	}
	// Body text from the database is data, not markup or placeholders.
	_, body, err = renderEmail("verification_rejected", "en", []byte(`{"reason":"blurry {site}"}`), "https://example.tn")
	if err != nil || !strings.Contains(body, "blurry {site}") {
		t.Fatalf("reason substituted twice: %q, %v", body, err)
	}
	if _, _, err := renderEmail("jackpot_won", "en", []byte(`{}`), "https://example.tn"); err == nil {
		t.Error("rendered with placeholders unfilled")
	}
}
