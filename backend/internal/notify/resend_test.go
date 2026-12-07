package notify

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResendSendsEmail(t *testing.T) {
	var got map[string]any
	var auth, idem string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/emails" {
			t.Errorf("request %s %s, want POST /emails", r.Method, r.URL.Path)
		}
		auth, idem = r.Header.Get("Authorization"), r.Header.Get("Idempotency-Key")
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = w.Write([]byte(`{"id":"re_123"}`))
	}))
	defer srv.Close()
	s := &ResendSender{APIKey: "re_key", From: "SoussaBet <no-reply@example.tn>", BaseURL: srv.URL}
	id, err := s.SendEmail(context.Background(), "a@example.com", "Hi", "Body", "notification-7")
	if err != nil || id != "re_123" {
		t.Fatalf("SendEmail = %q, %v", id, err)
	}
	if auth != "Bearer re_key" || idem != "notification-7" {
		t.Errorf("Authorization %q, Idempotency-Key %q", auth, idem)
	}
	to, _ := got["to"].([]any)
	if got["from"] != "SoussaBet <no-reply@example.tn>" || len(to) != 1 || to[0] != "a@example.com" || got["subject"] != "Hi" || got["text"] != "Body" {
		t.Errorf("body = %v", got)
	}
}

func TestResendErrors(t *testing.T) {
	for _, c := range []struct {
		status    int
		permanent bool
	}{{422, true}, {403, true}, {400, true}, {429, false}, {500, false}} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(c.status)
			_, _ = w.Write([]byte(`{"name":"x","message":"nope"}`))
		}))
		_, err := (&ResendSender{APIKey: "k", From: "f@example.tn", BaseURL: srv.URL}).SendEmail(context.Background(), "a@example.com", "s", "t", "k")
		srv.Close()
		if err == nil {
			t.Fatalf("%d: no error", c.status)
		}
		if errors.Is(err, ErrPermanent) != c.permanent {
			t.Errorf("%d: permanent = %v, want %v (%v)", c.status, errors.Is(err, ErrPermanent), c.permanent, err)
		}
	}
}
