package notify

import (
	"embed"
	"fmt"
	"regexp"
	"strings"
)

//go:embed templates/*.txt
var files embed.FS

// texts[lang][key] is an SMS text with {placeholders}, read from templates/<lang>.txt (key = text per line).
var texts = func() map[string]map[string]string {
	all := map[string]map[string]string{}
	for _, lang := range []string{"en", "fr", "ar"} {
		b, err := files.ReadFile("templates/" + lang + ".txt")
		if err != nil {
			panic(err) // embedded at build time
		}
		all[lang] = map[string]string{}
		for _, line := range strings.Split(string(b), "\n") {
			if key, text, ok := strings.Cut(line, " = "); ok && !strings.HasPrefix(line, "#") {
				all[lang][strings.TrimSpace(key)] = strings.TrimSpace(text)
			}
		}
	}
	return all
}()

var slot = regexp.MustCompile(`\{[a-z]+\}`)

// Render is the text of template in lang with data filled in; a placeholder without a value is an error.
func Render(template, lang string, data map[string]string) (string, error) {
	text, ok := texts[lang][template]
	if !ok {
		return "", fmt.Errorf("notify: no %q text in %q", template, lang)
	}
	var missing []string
	out := slot.ReplaceAllStringFunc(text, func(s string) string {
		v, ok := data[s[1:len(s)-1]]
		if !ok {
			missing = append(missing, s)
		}
		return v
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("notify: %s needs %s", template, strings.Join(missing, ", "))
	}
	return out, nil
}
