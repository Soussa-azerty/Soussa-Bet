//go:build integration

package payments_test

import (
	"net/http"
	"testing"
	"time"

	"soussabet/backend/internal/payments"
)

// TestDelayedWebhookCreditsOnce is the payments drill (plan Task 13.4 Step 5, docs/runbooks/provider-outage.md):
// the provider holds its webhooks back for two days. The deposit stays pending all along (nothing is credited, and
// nothing gives up on it); when the success finally comes, with its retries, it's credited once.
func TestDelayedWebhookCreditsOnce(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine)
	paidAt := w.clock.Now().UTC().Truncate(time.Second)
	ref := w.deposit(y, 50_000)

	w.clock.add(48 * time.Hour)
	if got := y.Do(http.MethodGet, "/api/deposits/"+ref, nil, ""); got.Status != http.StatusOK || got.Body["status"] != "pending" {
		t.Errorf("two days on, no webhook: %d %s, want 200 pending", got.Status, got.Raw)
	}
	if c := w.balance(w.yassine.ID, "cash"); c != 0 {
		t.Errorf("cash %d before any webhook, want 0", c)
	}

	late := event("evt-late", ref, payments.DepositSucceeded, 50_000)
	late.At = paidAt // the payment happened two days ago; only the delivery is new (and freshly signed)
	again := late
	again.ID = "evt-late-2" // the provider's second event for the same success
	for i, ev := range []payments.Event{late, late, again} {
		if h := w.hook(ev); h.Status != http.StatusOK {
			t.Fatalf("late delivery %d = %d %s", i, h.Status, h.Raw)
		}
		w.clock.add(time.Minute)
	}
	if n, c, s := w.count(credits), w.balance(w.yassine.ID, "cash"), w.status(ref); n != 1 || c != 50_000 || s != "succeeded" {
		t.Errorf("%d credits, cash %d, status %s; want 1, 50 000 and succeeded", n, c, s)
	}
	if got := y.Do(http.MethodGet, "/api/deposits/"+ref, nil, ""); got.Body["status"] != "succeeded" {
		t.Errorf("the return page now: %s, want succeeded", got.Raw)
	}
}
