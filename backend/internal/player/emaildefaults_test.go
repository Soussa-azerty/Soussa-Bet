package player

import (
	"maps"
	"slices"
	"testing"

	"soussabet/backend/internal/notify"
)

// The email copy (notify.Emails.Plan) applies the same defaults as the Notifications page: the topics on by email
// until the player chooses are notify.EmailByDefault.
func TestEmailDefaultsMatchNotify(t *testing.T) {
	var on []string
	for _, topic := range slices.Sorted(maps.Keys(defaults)) {
		if defaults[topic]["email"] {
			on = append(on, topic)
		}
	}
	if want := slices.Sorted(slices.Values(notify.EmailByDefault)); !slices.Equal(on, want) {
		t.Fatalf("email on by default: player %v, notify.EmailByDefault %v", on, want)
	}
}
