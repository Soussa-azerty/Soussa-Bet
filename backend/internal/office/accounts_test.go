//go:build integration

package office_test

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"soussabet/backend/internal/authtest"
)

func get(b *authtest.Browser, path string) authtest.Reply { return b.Do(http.MethodGet, path, nil, "") }

// player has the counter 0142 register a player through the API and returns its public ID.
func (w *world) newPlayer(name, mobile string) string {
	w.t.Helper()
	body := playerBody(mobile, adult().Format(time.DateOnly), 0)
	body["fullName"] = name
	r := post(w.as(w.admin), "/api/office/players", body)
	id, _ := r.Body["id"].(string)
	if r.Status != http.StatusCreated {
		w.t.Fatalf("new player %s: %d %s", name, r.Status, r.Raw)
	}
	return id
}

// sa2Admin has SA-02 open a counter of its own and returns its public ID.
func (w *world) sa2Admin() string {
	w.t.Helper()
	body := adminBody("29 900 100", 0)
	body["adminName"] = "Sousse Centre"
	r := post(w.as(w.sa2), "/api/office/admins", body)
	id, _ := r.Body["id"].(string)
	if r.Status != http.StatusCreated {
		w.t.Fatalf("SA-02's counter: %d %s", r.Status, r.Raw)
	}
	return id
}

func ids(r authtest.Reply, key string) []string {
	var out []string
	list, _ := r.Body[key].([]any)
	for _, x := range list {
		m, _ := x.(map[string]any)
		id, _ := m["id"].(string)
		out = append(out, id)
	}
	return out
}

func TestNetworkSubtreeOnly(t *testing.T) {
	w := newWorld(t)
	other := w.sa2Admin()
	r := get(w.as(w.owner), "/api/office/network")
	if got := ids(r, "superAdmins"); r.Status != http.StatusOK || fmt.Sprint(got) != fmt.Sprint([]string{w.sa1.PublicID, w.sa2.PublicID}) {
		t.Fatalf("owner's network: %d %s", r.Status, r.Raw)
	}
	sas, _ := r.Body["superAdmins"].([]any)
	first, _ := sas[0].(map[string]any)
	if first["players"] != float64(1) || first["name"] != "Tunis North" {
		t.Fatalf("SA-01 node %v, want 1 player", first)
	}
	if got := ids(authtest.Reply{Body: first}, "admins"); fmt.Sprint(got) != fmt.Sprint([]string{w.admin.PublicID}) {
		t.Fatalf("SA-01's admins %v", got)
	}
	mine := get(w.as(w.sa1), "/api/office/network")
	if got := ids(mine, "superAdmins"); mine.Status != http.StatusOK || fmt.Sprint(got) != fmt.Sprint([]string{w.sa1.PublicID}) {
		t.Fatalf("SA-01's network: %d %s", mine.Status, mine.Raw)
	}
	if containsID(mine.Raw, other) || containsID(mine.Raw, w.sa2.PublicID) {
		t.Fatalf("SA-01's network shows SA-02's side: %s", mine.Raw)
	}
	if q := get(w.as(w.owner), "/api/office/network?q=sousse"); fmt.Sprint(ids(q, "superAdmins")) != fmt.Sprint([]string{w.sa2.PublicID}) {
		t.Fatalf("search the network: %s", q.Raw)
	}
	if r := get(w.as(w.admin), "/api/office/network"); r.Status != http.StatusForbidden {
		t.Fatalf("counter reads the network: %d, want 403", r.Status)
	}
}

func containsID(raw, id string) bool { return strings.Contains(raw, `"`+id+`"`) }

func TestAccountOutsideSubtree404(t *testing.T) {
	w := newWorld(t)
	other := w.sa2Admin()
	sa := w.as(w.sa1)
	for _, path := range []string{"/api/office/accounts/" + other, "/api/office/accounts/" + w.sa2.PublicID, "/api/office/accounts/" + w.owner.PublicID, "/api/office/accounts/" + w.sa1.PublicID} {
		if r := get(sa, path); r.Status != http.StatusNotFound || r.Code() != "NOT_FOUND" {
			t.Errorf("SA-01 GET %s: %d %s, want 404", path, r.Status, r.Raw)
		}
	}
	for _, action := range []string{"pause", "resume", "sign-out"} {
		if r := sa.Do(http.MethodPost, "/api/office/accounts/"+other+"/"+action, nil, ""); r.Status != http.StatusNotFound {
			t.Errorf("SA-01 %s SA-02's counter: %d, want 404", action, r.Status)
		}
	}
	r := get(sa, "/api/office/accounts/"+w.admin.PublicID)
	if r.Status != http.StatusOK || r.Body["id"] != w.admin.PublicID || r.Body["role"] != "admin" || r.Body["status"] != "active" {
		t.Fatalf("SA-01 reads its counter: %d %s", r.Status, r.Raw)
	}
	if list := get(sa, "/api/office/accounts"); containsID(list.Raw, other) || !containsID(list.Raw, w.player.PublicID) {
		t.Fatalf("SA-01's account list: %s", list.Raw)
	}
}

func TestSearchByNameIdOrPhone(t *testing.T) {
	w := newWorld(t)
	amira := w.newPlayer("Amira Trabelsi", "23 456 789")
	w.newPlayer("Mehdi Jaziri", "24 111 222")
	owner := w.as(w.owner)
	for q, want := range map[string]string{
		"amira":           amira,
		"TRABELSI":        amira,
		amira:             amira,
		"+216 23 456 789": amira,
		"23456789":        amira,
		"100%":            "",
	} {
		r := get(owner, "/api/office/accounts?q="+url.QueryEscape(q))
		got := ids(r, "accounts")
		if r.Status != http.StatusOK || (want == "" && len(got) != 0) || (want != "" && fmt.Sprint(got) != fmt.Sprint([]string{want})) {
			t.Errorf("q=%q: %d %v, want [%s]", q, r.Status, got, want)
		}
	}
	if r := get(owner, "/api/office/accounts?role=player"); len(ids(r, "accounts")) != 3 {
		t.Fatalf("role=player: %s", r.Raw)
	}
	if r := get(owner, "/api/office/accounts?role=boss"); r.Status != http.StatusBadRequest {
		t.Fatalf("role=boss: %d, want 400", r.Status)
	}
}

func TestPauseBlocksSignIn(t *testing.T) {
	w := newWorld(t)
	counter := w.as(w.admin)
	if r := post(w.as(w.sa1), "/api/office/accounts/"+w.player.PublicID+"/pause", nil); r.Status != http.StatusForbidden {
		t.Fatalf("SA pauses a player: %d, want 403 (super admins pause their admins)", r.Status)
	}
	r := w.as(w.sa1).Do(http.MethodPost, "/api/office/accounts/"+w.admin.PublicID+"/pause", nil, "")
	if r.Status != http.StatusOK || r.Body["status"] != "paused" {
		t.Fatalf("pause: %d %s", r.Status, r.Raw)
	}
	if r := counter.Do(http.MethodPost, "/api/office/funds-requests", map[string]any{"amountMillimes": 1000, "note": ""}, ""); r.Status != http.StatusUnauthorized || r.Code() != "UNAUTHENTICATED" {
		t.Fatalf("paused counter's next request: %d %s, want 401 UNAUTHENTICATED", r.Status, r.Raw)
	}
	// Signing in again is refused while paused (auth's TestPausedAccountRefused: status other than active).
	if n := w.count(`SELECT count(*) FROM accounts WHERE id = $1 AND status = 'paused'`, w.admin.ID); n != 1 {
		t.Fatal("not paused")
	}
	if r := w.as(w.sa1).Do(http.MethodPost, "/api/office/accounts/"+w.admin.PublicID+"/resume", nil, ""); r.Status != http.StatusOK || r.Body["status"] != "active" {
		t.Fatalf("resume: %d %s", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM audit_log WHERE action IN ('account.pause', 'account.resume') AND target_id = $1`, w.admin.ID); n != 2 {
		t.Fatalf("%d pause/resume audit rows, want 2", n)
	}
	if r := w.as(w.owner).Do(http.MethodPost, "/api/office/accounts/"+w.player.PublicID+"/pause", nil, ""); r.Status != http.StatusOK {
		t.Fatalf("owner pauses a player: %d %s", r.Status, r.Raw)
	}
}

func TestSignOutRevokesSession(t *testing.T) {
	w := newWorld(t)
	counter := w.as(w.admin)
	r := w.as(w.sa1).Do(http.MethodPost, "/api/office/accounts/"+w.admin.PublicID+"/sign-out", nil, "")
	if r.Status != http.StatusOK {
		t.Fatalf("sign out: %d %s", r.Status, r.Raw)
	}
	if r := counter.Do(http.MethodPost, "/api/office/funds-requests", map[string]any{"amountMillimes": 1000, "note": ""}, ""); r.Status != http.StatusUnauthorized {
		t.Fatalf("signed-out counter's next request: %d, want 401", r.Status)
	}
	if n := w.count(`SELECT count(*) FROM audit_log WHERE action = 'account.sign_out' AND target_id = $1 AND actor_id = $2`, w.admin.ID, w.sa1.ID); n != 1 {
		t.Fatalf("%d sign-out audit rows, want 1", n)
	}
	if n := w.count(`SELECT count(*) FROM accounts WHERE id = $1 AND status = 'active'`, w.admin.ID); n != 1 {
		t.Fatal("signing out paused the account")
	}
}

func TestCursorPagination(t *testing.T) {
	w := newWorld(t)
	for i := range 5 {
		w.newPlayer(fmt.Sprintf("Player %d", i), fmt.Sprintf("2%d 000 00%d", i, i))
	}
	owner := w.as(w.owner)
	seen, cursor := map[string]bool{}, ""
	for page := 0; ; page++ {
		r := get(owner, "/api/office/accounts?role=player&limit=2&cursor="+url.QueryEscape(cursor))
		if r.Status != http.StatusOK || page > 5 {
			t.Fatalf("page %d: %d %s", page, r.Status, r.Raw)
		}
		for _, id := range ids(r, "accounts") {
			if seen[id] {
				t.Fatalf("%s on two pages", id)
			}
			seen[id] = true
		}
		next, _ := r.Body["nextCursor"].(string)
		if next == "" {
			break
		}
		cursor = next
	}
	if len(seen) != 6 {
		t.Fatalf("%d players across pages, want 6", len(seen))
	}
	if r := get(owner, "/api/office/accounts?cursor=not-a-cursor"); r.Status != http.StatusBadRequest {
		t.Fatalf("bad cursor: %d, want 400", r.Status)
	}
}
