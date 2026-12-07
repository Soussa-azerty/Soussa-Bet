package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"sync"
	"time"
)

// FakeSender stands in for the SMS provider in dev and staging (O5 is open): it keeps what it "sent" in memory
// and serves it at GET /dev/sms (?to=+216…, newest first), so people and tests can read the codes.
type FakeSender struct {
	mu   sync.Mutex
	sent []FakeSMS
}

// FakeSMS is one message the fake sent.
type FakeSMS struct {
	To   string    `json:"to"`
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

func (f *FakeSender) Send(_ context.Context, to, text, idempotencyKey string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, FakeSMS{To: to, Text: text, At: time.Now().UTC()})
	return "fake-" + idempotencyKey, nil
}

// Messages are the sent messages, oldest first.
func (f *FakeSender) Messages() []FakeSMS {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.sent)
}

func (f *FakeSender) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	to := r.URL.Query().Get("to")
	var out []FakeSMS
	for _, m := range slices.Backward(f.Messages()) {
		if to == "" || m.To == to {
			out = append(out, m)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}
