//go:build integration

package player_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// TestSessionsShowsThisDeviceAndRecentSignIns (plan Task 7.7): the Security page's device and recent activity
// (sign-ins from the SI- rows, sign-outs from ended sessions), IPs masked like the designs (41.226.•••.77), the
// player's own only.
func TestSessionsShowsThisDeviceAndRecentSignIns(t *testing.T) {
	w := newWorld(t)
	login := func(ip, password string) (int, string) {
		b := w.browser(ip)
		r := b.Do(http.MethodPost, "/api/auth/login", map[string]any{"mobile": "50 482 917", "password": password, "turnstileToken": "ok"}, "")
		return r.Status, r.Raw
	}
	if status, raw := login("102.157.3.9", "wrong-password"); status != http.StatusUnauthorized {
		t.Fatalf("wrong password: %d %s", status, raw)
	}
	b := w.browser("41.226.12.77")
	if r := b.Do(http.MethodPost, "/api/auth/login", map[string]any{"mobile": "50 482 917", "password": "password-123", "turnstileToken": "ok"}, ""); r.Status != http.StatusOK {
		t.Fatalf("sign-in: %d %s", r.Status, r.Raw)
	}
	w.signedUp() // Amira's sign-in isn't Yassine's
	r := b.Do(http.MethodGet, "/api/me/sessions", nil, "")
	if r.Status != http.StatusOK {
		t.Fatalf("sessions: %d %s", r.Status, r.Raw)
	}
	this, _ := r.Body["thisDevice"].(map[string]any)
	if this["ip"] != "41.226.•••.77" || this["label"] == nil || this["kind"] == nil || this["since"] == nil {
		t.Errorf("this device = %v", this)
	}
	recent, _ := r.Body["recent"].([]any)
	var got []string
	for _, x := range recent {
		m := x.(map[string]any)
		got = append(got, m["result"].(string)+" "+m["ip"].(string))
	}
	if strings.Join(got, ", ") != "signedIn 41.226.•••.77, refused 102.157.•••.9" {
		t.Errorf("recent = %v, want the sign-in then the refusal, newest first", got)
	}
	if strings.Contains(r.Raw, "196.203.1.60") || strings.Contains(r.Raw, "196.203.•••.60") {
		t.Errorf("Amira's sign-in shows: %s", r.Raw)
	}
	// Signing out ends the session: the next session lists it.
	b.Do(http.MethodPost, "/api/auth/logout", nil, "")
	again := w.browser("41.226.12.77")
	again.Do(http.MethodPost, "/api/auth/login", map[string]any{"mobile": "50 482 917", "password": "password-123", "turnstileToken": "ok"}, "")
	if r := again.Do(http.MethodGet, "/api/me/sessions", nil, ""); !strings.Contains(r.Raw, `"result":"loggedOut"`) {
		t.Errorf("after a sign-out: %s, want a loggedOut row", r.Raw)
	}
}

// TestNotificationsPaged: the player's own notifications, newest first, in cursor pages.
func TestNotificationsPaged(t *testing.T) {
	w := newWorld(t)
	amira := w.signedUp()
	w.tx(func(tx pgx.Tx) error {
		for _, n := range []struct {
			player int64
			topic  string
		}{{w.yassine.ID, "cashback"}, {w.yassine.ID, "money"}, {w.yassine.ID, "security"}} {
			if _, err := tx.Exec(context.Background(), `INSERT INTO notifications (player_id, topic, template, data) VALUES ($1, $2, 'test', '{"n": 1}')`, n.player, n.topic); err != nil {
				return err
			}
		}
		return nil
	})
	y := w.as(w.yassine, "196.203.1.90")
	r := y.Do(http.MethodGet, "/api/me/notifications?limit=2", nil, "")
	items, _ := r.Body["items"].([]any)
	next, _ := r.Body["nextCursor"].(string)
	if r.Status != http.StatusOK || len(items) != 2 || items[0].(map[string]any)["topic"] != "security" || next == "" {
		t.Fatalf("page 1: %d %s", r.Status, r.Raw)
	}
	if it := items[0].(map[string]any); it["template"] != "test" || it["data"].(map[string]any)["n"] != 1.0 || it["read"] != false || it["createdAt"] == nil {
		t.Errorf("item = %v", it)
	}
	r = y.Do(http.MethodGet, "/api/me/notifications?limit=2&cursor="+next, nil, "")
	if items, _ := r.Body["items"].([]any); len(items) != 1 || items[0].(map[string]any)["topic"] != "cashback" || r.Body["nextCursor"] != nil {
		t.Errorf("page 2: %s", r.Raw)
	}
	if r := amira.Do(http.MethodGet, "/api/me/notifications", nil, ""); len(r.Body["items"].([]any)) != 0 {
		t.Errorf("Amira sees %s", r.Raw)
	}
	if r := y.Do(http.MethodGet, "/api/me/notifications?cursor=x", nil, ""); r.Status != http.StatusBadRequest {
		t.Errorf("a bad cursor: %d, want 400", r.Status)
	}
}

// TestPreferencesSaved: each topic's channels, the defaults until changed; security always goes by SMS.
func TestPreferencesSaved(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine, "196.203.1.91")
	prefs := func(r map[string]any) map[string]any { p, _ := r["preferences"].(map[string]any); return p }
	r := y.Do(http.MethodGet, "/api/me/notifications", nil, "")
	if p := prefs(r.Body); p["bets"].(map[string]any)["sms"] != false || p["cashback"].(map[string]any)["sms"] != true || p["security"].(map[string]any)["sms"] != true {
		t.Fatalf("defaults = %v", p)
	}
	r = y.Do(http.MethodPut, "/api/me/notification-preferences", map[string]any{"bets": map[string]any{"sms": true}, "cashback": map[string]any{"sms": false, "push": false}}, "")
	if p := prefs(r.Body); r.Status != http.StatusOK || p["bets"].(map[string]any)["sms"] != true || p["bets"].(map[string]any)["push"] != true ||
		p["cashback"].(map[string]any)["sms"] != false || p["cashback"].(map[string]any)["push"] != false {
		t.Fatalf("PUT: %d %s", r.Status, r.Raw)
	}
	if p := prefs(y.Do(http.MethodGet, "/api/me/notifications", nil, "").Body); p["bets"].(map[string]any)["sms"] != true || p["cashback"].(map[string]any)["sms"] != false {
		t.Errorf("not saved: %v", p)
	}
	for _, bad := range []map[string]any{{"security": map[string]any{"sms": false}}, {"bets": map[string]any{"fax": true}}, {"weather": map[string]any{"sms": true}}} {
		if r := y.Do(http.MethodPut, "/api/me/notification-preferences", bad, ""); r.Status != http.StatusBadRequest {
			t.Errorf("PUT %v: %d, want 400", bad, r.Status)
		}
	}
}

// TestFavouriteIdempotent: starring a game twice keeps one star; removing it twice is fine too.
func TestFavouriteIdempotent(t *testing.T) {
	w := newWorld(t)
	y := w.as(w.yassine, "196.203.1.92")
	for range 2 {
		if r := y.Do(http.MethodPut, "/api/me/favourites/bulldog-bonanza", nil, ""); r.Status != http.StatusNoContent {
			t.Fatalf("PUT: %d %s", r.Status, r.Raw)
		}
	}
	if n := w.count(`SELECT count(*) FROM favourites WHERE player_id = $1`, w.yassine.ID); n != 1 {
		t.Errorf("rows = %d, want 1", n)
	}
	if r := y.Do(http.MethodGet, "/api/me/favourites", nil, ""); r.Raw == "" || !strings.Contains(r.Raw, `"slugs":["bulldog-bonanza"]`) {
		t.Errorf("list: %s", r.Raw)
	}
	for range 2 {
		if r := y.Do(http.MethodDelete, "/api/me/favourites/bulldog-bonanza", nil, ""); r.Status != http.StatusNoContent {
			t.Errorf("DELETE: %d %s", r.Status, r.Raw)
		}
	}
	if n := w.count(`SELECT count(*) FROM favourites`); n != 0 {
		t.Errorf("rows = %d, want 0", n)
	}
	if r := y.Do(http.MethodPut, "/api/me/favourites/Not%20a%20slug", nil, ""); r.Status != http.StatusBadRequest {
		t.Errorf("a bad slug: %d, want 400", r.Status)
	}
}
