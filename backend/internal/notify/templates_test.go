package notify

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestTemplatesExistInAllLanguages: every SMS exists in EN, FR and AR with the same placeholders.
func TestTemplatesExistInAllLanguages(t *testing.T) {
	want := []string{"cashout_code", "device_takeover", "new_password", "otp"}
	slot := regexp.MustCompile(`\{[a-z]+\}`)
	for _, lang := range []string{"en", "fr", "ar"} {
		got := slices.Sorted(maps.Keys(texts[lang]))
		if !slices.Equal(got, want) {
			t.Errorf("%s templates = %v, want %v", lang, got, want)
		}
		for _, key := range want {
			en, other := slot.FindAllString(texts["en"][key], -1), slot.FindAllString(texts[lang][key], -1)
			slices.Sort(en)
			slices.Sort(other)
			if !slices.Equal(en, other) {
				t.Errorf("%s %s placeholders %v, en has %v", lang, key, other, en)
			}
		}
	}
}

func TestRender(t *testing.T) {
	text, err := Render("otp", "fr", map[string]string{"code": "482913", "minutes": "5"})
	if err != nil || !strings.Contains(text, "482913") || strings.Contains(text, "{") {
		t.Fatalf("Render = %q, %v", text, err)
	}
	if _, err := Render("otp", "de", nil); err == nil {
		t.Error("an unknown language rendered")
	}
	if _, err := Render("nope", "en", nil); err == nil {
		t.Error("an unknown template rendered")
	}
	if _, err := Render("otp", "en", map[string]string{"code": "1"}); err == nil {
		t.Error("a template rendered with a placeholder left unfilled")
	}
}
