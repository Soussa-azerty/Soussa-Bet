//go:build integration

package promos_test

import (
	"net/http"
	"strconv"
	"testing"

	"uuid"

	"soussabet/backend/internal/authtest"
)

func key() string { return uuid.New().String() }

// offers is the promotions list by key.
func offers(t *testing.T, r authtest.Reply) map[string]map[string]any {
	t.Helper()
	list, _ := r.Body["promotions"].([]any)
	out := map[string]map[string]any{}
	for _, p := range list {
		m := p.(map[string]any)
		out[m["key"].(string)] = m
	}
	return out
}

// TestPromotionsList (plan Task 12.2): the page's offers in page order, for anyone; a signed-in player also sees
// which they joined. A disabled offer isn't shown.
func TestPromotionsList(t *testing.T) {
	w := newWorld(t)
	srv := w.serve()
	doc := authtest.Contract(t, "../../api/openapi.yaml")
	w.exec(`UPDATE promotions SET enabled = false WHERE key = 'friends'`)
	r := authtest.Anonymous(t, srv.URL, "localhost", "196.203.1.14").Do(http.MethodGet, "/api/promotions", nil, "")
	authtest.Check(t, doc, http.MethodGet, "/promotions", r)
	list, _ := r.Body["promotions"].([]any)
	if r.Status != http.StatusOK || len(list) != 6 {
		t.Fatalf("promotions: %d %s; want the 6 enabled offers", r.Status, r.Raw)
	}
	first := list[0].(map[string]any)
	if first["key"] != "welcome" || first["area"] != "sports" || first["kind"] != "welcome" || first["optedIn"] != false {
		t.Errorf("the first offer = %v, want the sports welcome offer, not joined", first)
	}
	if got := offers(t, r)["cashback"]["kind"]; got != "info" {
		t.Errorf("the cashback card's kind = %v, want info (nothing to join)", got)
	}
	acca := int64(offers(t, r)["acca"]["id"].(float64))
	b := w.as(srv, w.player)
	if joined := b.Do(http.MethodPost, "/api/promotions/"+strconv.FormatInt(acca, 10)+"/opt-in", nil, key()); joined.Status != http.StatusOK {
		t.Fatalf("opt in: %d %s", joined.Status, joined.Raw)
	}
	r = b.Do(http.MethodGet, "/api/promotions", nil, "")
	authtest.Check(t, doc, http.MethodGet, "/promotions", r)
	if got := offers(t, r); got["acca"]["optedIn"] != true || got["superOdds"]["optedIn"] != false {
		t.Errorf("the player's list: acca %v, superOdds %v; want joined, not joined", got["acca"], got["superOdds"])
	}
}

// TestOptInOnce (plan Task 12.1): joining an offer is recorded once, however often it's sent; only opt-in offers that
// are enabled can be joined, by players only. Nothing is granted while the terms are placeholders (O12).
func TestOptInOnce(t *testing.T) {
	w := newWorld(t)
	srv := w.serve()
	doc := authtest.Contract(t, "../../api/openapi.yaml")
	id := func(key string) string {
		return strconv.FormatInt(w.num(`SELECT id FROM promotions WHERE key = $1`, key), 10)
	}
	b := w.as(srv, w.player)
	for i := range 2 {
		r := b.Do(http.MethodPost, "/api/promotions/"+id("acca")+"/opt-in", nil, key())
		authtest.Check(t, doc, http.MethodPost, "/promotions/{id}/opt-in", r)
		if r.Status != http.StatusOK || r.Body["key"] != "acca" || r.Body["optedIn"] != true {
			t.Fatalf("opt in #%d: %d %s", i+1, r.Status, r.Raw)
		}
	}
	if n := w.num(`SELECT count(*) FROM promo_opt_ins WHERE player_id = $1`, w.player.ID); n != 1 {
		t.Errorf("opt-ins = %d, want 1", n)
	}
	if c, bonus, _ := w.wallets(); c != 0 || bonus != 0 {
		t.Errorf("an opt-in moved money: cash %d, bonus %d", c, bonus)
	}
	w.exec(`UPDATE promotions SET enabled = false WHERE key = 'superOdds'`)
	for _, k := range []string{"welcome", "cashback", "superOdds"} {
		r := b.Do(http.MethodPost, "/api/promotions/"+id(k)+"/opt-in", nil, key())
		authtest.Check(t, doc, http.MethodPost, "/promotions/{id}/opt-in", r)
		if r.Status != http.StatusNotFound {
			t.Errorf("opt in to %s: %d, want 404", k, r.Status)
		}
	}
	if r := b.Do(http.MethodPost, "/api/promotions/999999/opt-in", nil, key()); r.Status != http.StatusNotFound {
		t.Errorf("opt in to no offer: %d, want 404", r.Status)
	}
	if r := w.as(srv, w.admin).Do(http.MethodPost, "/api/promotions/"+id("acca")+"/opt-in", nil, key()); r.Status != http.StatusForbidden {
		t.Errorf("a counter opting in: %d, want 403", r.Status)
	}
}

// TestOptInBlockedWhenExcluded (plan Task 12.1, spec §5.10): a player on a break or self-excluded can't join an
// offer; nothing is recorded.
func TestOptInBlockedWhenExcluded(t *testing.T) {
	w := newWorld(t)
	srv := w.serve()
	acca := strconv.FormatInt(w.num(`SELECT id FROM promotions WHERE key = 'acca'`), 10)
	b := w.as(srv, w.player)
	for _, c := range []struct{ column, code string }{{"break_until", "ON_BREAK"}, {"excluded_until", "SELF_EXCLUDED"}} {
		w.exec(`INSERT INTO safer_settings (player_id, `+c.column+`) VALUES ($1, now() + interval '7 days')
			ON CONFLICT (player_id) DO UPDATE SET break_until = excluded.break_until, excluded_until = excluded.excluded_until`, w.player.ID)
		if r := b.Do(http.MethodPost, "/api/promotions/"+acca+"/opt-in", nil, key()); r.Status != http.StatusForbidden || r.Code() != c.code {
			t.Errorf("opt in with %s: %d %s, want 403 %s", c.column, r.Status, r.Raw, c.code)
		}
	}
	if n := w.num(`SELECT count(*) FROM promo_opt_ins`); n != 0 {
		t.Errorf("opt-ins while excluded = %d, want 0", n)
	}
}
