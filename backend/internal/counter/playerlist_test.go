//go:build integration

package counter_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/ledger"
)

// TestPlayersFilters (plan Task 6.6): the counter's players, newest first in cursor pages, with the chip counts;
// today = staked today (Tunis): a top-up or a win alone isn't play; on a break = a break or a
// self-exclusion still running (Task 7.5); there's no ID-check filter (no ID checks, spec §5.8).
func TestPlayersFilters(t *testing.T) {
	w := newWorld(t)
	w.setMobile(w.yassine, "+216 20 123 456")
	w.fund(w.admin, 300_000)
	w.topUp(w.admin, w.yassine, 125_000)
	w.post(ledger.KindStake, ledger.PrefixGR, 0, w.wallet(w.yassine.ID, "cash"), w.house(), 5_000) // Yassine played today
	w.post(ledger.KindWin, ledger.PrefixBT, 0, w.house(), w.wallet(w.nour.ID, "cash"), 10_000)     // Nour's money moved, no stake
	w.as(w.yassine)                                                                                // Yassine has signed in; Nour never has
	b := w.as(w.admin)
	get := func(query string) (ids []string, body map[string]any) {
		t.Helper()
		r := b.Do(http.MethodGet, "/api/office/players"+query, nil, "")
		if r.Status != http.StatusOK {
			t.Fatalf("players%s: %d %s", query, r.Status, r.Raw)
		}
		for _, p := range list(r, "players") {
			ids = append(ids, p["id"].(string))
		}
		return ids, r.Body
	}
	all, body := get("")
	if len(all) != 2 || all[0] != w.nour.PublicID { // newest first: Nour was created after Yassine
		t.Fatalf("all = %v, want Nour then Yassine (not 0143's Ines)", all)
	}
	counts, _ := body["counts"].(map[string]any)
	if num(counts["all"]) != 2 || num(counts["today"]) != 1 || num(counts["onBreak"]) != 0 {
		t.Fatalf("counts = %v, want all 2, today 1, onBreak 0", counts)
	}
	rows := map[string]map[string]any{}
	for _, p := range body["players"].([]any) {
		m := p.(map[string]any)
		rows[m["id"].(string)] = m
	}
	y, n := rows[w.yassine.PublicID], rows[w.nour.PublicID]
	if y["status"] != "active" || y["lastTopUpAt"] == nil || num(y["cashMillimes"]) != 120_000 || y["maskedMobile"] != "+216 •• ••• 456" || y["device"] == nil {
		t.Fatalf("Yassine = %v", y)
	}
	if n["status"] != "new" || n["lastTopUpAt"] != nil || n["device"] != nil {
		t.Fatalf("Nour = %v, want new (never signed in), no top-up, no device", n)
	}
	if today, _ := get("?filter=today"); len(today) != 1 || today[0] != w.yassine.PublicID {
		t.Fatalf("today = %v, want Yassine", today)
	}
	if onBreak, _ := get("?filter=onBreak"); len(onBreak) != 0 {
		t.Fatalf("on a break = %v, want none", onBreak)
	}
	// Task 7.5: Nour takes a break; a break or an exclusion that has ended doesn't count.
	w.tx(func(tx pgx.Tx) error {
		_, err := tx.Exec(context.Background(), `INSERT INTO safer_settings (player_id, break_until) VALUES ($1, now() + interval '1 day'), ($2, now() - interval '1 day')`, w.nour.ID, w.yassine.ID)
		return err
	})
	if onBreak, body := get("?filter=onBreak"); len(onBreak) != 1 || onBreak[0] != w.nour.PublicID || num(body["counts"].(map[string]any)["onBreak"]) != 1 {
		t.Fatalf("on a break = %v %v, want Nour", onBreak, body["counts"])
	}
	if _, body := get(""); body["players"].([]any)[0].(map[string]any)["status"] != "onBreak" {
		t.Fatalf("Nour's status = %v, want onBreak", body["players"].([]any)[0])
	}
	if found, _ := get("?q=20123456"); len(found) != 1 || found[0] != w.yassine.PublicID {
		t.Fatalf("q = mobile → %v", found)
	}
	first, page := get("?limit=1")
	next, _ := page["nextCursor"].(string)
	second, _ := get("?limit=1&cursor=" + next)
	if len(first) != 1 || next == "" || len(second) != 1 || second[0] == first[0] {
		t.Fatalf("pages: %v then %v (cursor %q)", first, second, next)
	}
	for _, bad := range []string{"?filter=idCheck", "?limit=0", "?cursor=nope"} {
		if r := b.Do(http.MethodGet, "/api/office/players"+bad, nil, ""); r.Status != http.StatusBadRequest || r.Code() != "VALIDATION" {
			t.Fatalf("players%s: %d %s, want 400 VALIDATION", bad, r.Status, r.Raw)
		}
	}
	if r := w.as(w.sa).Do(http.MethodGet, "/api/office/players", nil, ""); r.Status != http.StatusForbidden {
		t.Fatalf("super admin on a counter's list: %d, want 403", r.Status)
	}
}
