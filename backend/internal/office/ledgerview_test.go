//go:build integration

package office_test

import (
	"bufio"
	"context"
	"net/http"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/tunis"
)

func refs(r authtest.Reply) []string {
	var out []string
	rows, _ := r.Body["rows"].([]any)
	for _, x := range rows {
		m, _ := x.(map[string]any)
		ref, _ := m["ref"].(string)
		out = append(out, ref)
	}
	return out
}

func (w *world) exec(sql string, args ...any) {
	w.t.Helper()
	if _, err := w.super.Exec(context.Background(), sql, args...); err != nil {
		w.t.Fatal(err)
	}
}

func TestLedgerShowsSubtreeOnly(t *testing.T) {
	w := newWorld(t)
	w.fund(10_000_000, 3_000_000)
	toSA2 := post(w.as(w.owner), "/api/office/transfers", map[string]any{"toId": w.sa2.PublicID, "amountMillimes": 1_000_000, "note": ""})
	toCounter := post(w.as(w.sa1), "/api/office/transfers", map[string]any{"toId": w.admin.PublicID, "amountMillimes": 500_000, "note": "float"})
	if toSA2.Status != http.StatusCreated || toCounter.Status != http.StatusCreated {
		t.Fatalf("transfers: %s / %s", toSA2.Raw, toCounter.Raw)
	}
	all := get(w.as(w.owner), "/api/office/ledger")
	if all.Status != http.StatusOK || len(refs(all)) != 4 {
		t.Fatalf("owner's ledger: %d %s, want the 4 transactions", all.Status, all.Raw)
	}
	sa := get(w.as(w.sa1), "/api/office/ledger")
	if got := refs(sa); len(got) != 2 || strings.Contains(sa.Raw, toSA2.Body["ref"].(string)+`"`) {
		t.Fatalf("SA-01's ledger %v: want its own 2, not SA-02's", got)
	}
	counter := get(w.as(w.admin), "/api/office/ledger")
	if got := refs(counter); len(got) != 1 || got[0] != toCounter.Body["ref"] {
		t.Fatalf("counter's ledger %v, want only %v", got, toCounter.Body["ref"])
	}
	rows, _ := counter.Body["rows"].([]any)
	row, _ := rows[0].(map[string]any)
	from, _ := row["from"].(map[string]any)
	to, _ := row["to"].(map[string]any)
	by, _ := row["by"].(map[string]any)
	if row["type"] != "TX" || row["amountMillimes"] != float64(500_000) || from["id"] != w.sa1.PublicID || to["id"] != w.admin.PublicID || by["id"] != w.sa1.PublicID || row["note"] != "float" {
		t.Fatalf("row %v", row)
	}
	if r := get(w.as(w.player), "/api/office/ledger"); r.Status != http.StatusForbidden && r.Status != http.StatusUnauthorized {
		t.Fatalf("player reads the office ledger: %d", r.Status)
	}
}

func TestEventFilters(t *testing.T) {
	w := newWorld(t)
	w.fund(10_000_000, 3_000_000)
	w.ask(1_000_000, "")
	post(w.as(w.sa1), "/api/office/transfers", map[string]any{"toId": w.admin.PublicID, "amountMillimes": 500_000, "note": ""})
	w.newPlayer("Amira Trabelsi", "23 456 789") // no top-up
	body := playerBody("24 456 789", adult().Format(time.DateOnly), 100_000)
	if r := post(w.as(w.admin), "/api/office/players", body); r.Status != http.StatusCreated {
		t.Fatalf("player with a top-up: %s", r.Raw)
	}
	w.exec(`INSERT INTO password_reset_requests (ref, kind, account_id, status, handled_by) VALUES ('PW-' || nextval('ref_pw'), 'staff', $1, 'done', $2)`, w.admin.ID, w.sa1.ID)
	w.exec(`INSERT INTO sign_in_events (ref, account_id, ip, result) VALUES ('SI-' || nextval('ref_si'), $1, '41.226.1.77', 'device_in_use')`, w.player.ID)
	w.exec(`INSERT INTO sign_in_events (ref, account_id, ip, result) VALUES ('SI-' || nextval('ref_si'), $1, '41.226.1.77', 'ok')`, w.player.ID)
	owner := w.as(w.owner)
	for chip, want := range map[string]int{"TX": 3, "TP": 1, "RQ": 1, "PW": 1, "SI": 1, "DP": 0, "WD": 0, "CC": 0, "CB": 0, "TX,RQ": 4} {
		r := get(owner, "/api/office/ledger?events="+chip)
		got := refs(r)
		if r.Status != http.StatusOK || len(got) != want {
			t.Errorf("events=%s: %d %v, want %d rows", chip, r.Status, got, want)
		}
		for _, ref := range got {
			if !strings.Contains(chip, ref[:2]) {
				t.Errorf("events=%s listed %s", chip, ref)
			}
		}
	}
	if si := get(owner, "/api/office/ledger?events=SI"); !strings.Contains(si.Raw, "41.226.•••.77") || strings.Contains(si.Raw, "41.226.1.77") {
		t.Fatalf("a sign-in row shows the IP unmasked: %s", si.Raw)
	}
	if r := get(owner, "/api/office/ledger?events=XX"); r.Status != http.StatusBadRequest {
		t.Fatalf("events=XX: %d, want 400", r.Status)
	}
	if r := get(w.as(w.sa2), "/api/office/ledger?events=PW,SI,RQ"); len(refs(r)) != 0 {
		t.Fatalf("SA-02 sees SA-01's side: %s", r.Raw)
	}
	if r := get(owner, "/api/office/ledger?q="+w.sa1.PublicID+"&events=RQ"); len(refs(r)) != 1 {
		t.Fatalf("search by account: %s", r.Raw)
	}
}

func TestPeriodUsesTunisDays(t *testing.T) {
	w := newWorld(t)
	w.fund(10_000_000, 0)
	// Move the addition to 00:30 in Tunis today, which is 23:30 UTC yesterday.
	today := tunis.DayOf(time.Now())
	start, _ := tunis.Bounds(today)
	at := start.Add(30 * time.Minute)
	w.exec(`UPDATE ledger_entries SET created_at = $1`, at)
	w.exec(`UPDATE ledger_txn_scopes SET created_at = $1`, at)
	w.exec(`UPDATE ledger_txns SET created_at = $1`, at)
	yesterday := tunis.DayOf(start.Add(-time.Hour))
	owner := w.as(w.owner)
	if r := get(owner, "/api/office/ledger?from="+today.String()+"&to="+today.String()); len(refs(r)) != 1 {
		t.Fatalf("today in Tunis: %s, want the addition", r.Raw)
	}
	if r := get(owner, "/api/office/ledger?from="+yesterday.String()+"&to="+yesterday.String()); r.Status != http.StatusOK || len(refs(r)) != 0 {
		t.Fatalf("yesterday in Tunis (the UTC date of the row): %s, want nothing", r.Raw)
	}
	for _, bad := range []string{"from=2026-13-01", "from=2026-11-05&to=2026-11-04"} {
		if r := get(owner, "/api/office/ledger?"+bad); r.Status != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", bad, r.Status)
		}
	}
}

func TestCSVMatchesFrontendFormat(t *testing.T) {
	w := newWorld(t)
	w.fund(10_000_000, 0)
	if r := post(w.as(w.owner), "/api/office/transfers", map[string]any{"toId": w.sa1.PublicID, "amountMillimes": 1_250_500, "note": `Saturday "derby", Sousse`}); r.Status != http.StatusCreated {
		t.Fatal(r.Raw)
	}
	r := get(w.as(w.owner), "/api/office/ledger.csv?events=TX")
	if r.Status != http.StatusOK || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/csv") || !strings.Contains(r.Header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("csv: %d %v", r.Status, r.Header)
	}
	if !strings.HasPrefix(r.Raw, "\uFEFF") {
		t.Fatal("no UTF-8 BOM")
	}
	lines := strings.Split(strings.TrimPrefix(r.Raw, "\uFEFF"), "\r\n")
	// The header, the transfer and the reserve addition (both TX-), CRLF between lines and none after the last.
	if len(lines) != 3 || !strings.Contains(lines[2], `"reserve_addition"`) {
		t.Fatalf("want a header and 2 rows joined by CRLF, got %q", r.Raw)
	}
	header := `"When (Tunis)","Type","Ref","Event","By","From","To","Amount (TND)","Note","Status"`
	if lines[0] != header {
		t.Fatalf("header %s", lines[0])
	}
	// Newest first: the transfer, quoted throughout with its quotes doubled.
	if !strings.Contains(lines[1], `,"TX","TX-`) || !strings.HasSuffix(lines[1], `,"OWNER · Owner","OWNER · Owner","SA-01 · Tunis North","1250.500","Saturday ""derby"", Sousse",""`) {
		t.Fatalf("row %s", lines[1])
	}
}

func TestCSVStreamsLargeExports(t *testing.T) {
	if testing.Short() {
		t.Skip("100 000 rows")
	}
	w := newWorld(t)
	const n = 100_000
	w.exec(`INSERT INTO ledger_txns (ref, kind, initiator_id, created_at)
		SELECT 'TX-' || (900000 + g), 'transfer', $1, now() - g * interval '1 second' FROM generate_series(1, $2::int) g`, w.owner.ID, n)
	w.exec(`INSERT INTO ledger_txn_scopes (ancestor_account_id, created_at, txn_id) SELECT $1, created_at, id FROM ledger_txns`, w.owner.ID)

	owner := w.as(w.owner)
	runtime.GC()
	var base, peak runtime.MemStats
	runtime.ReadMemStats(&base)
	var top atomic.Uint64
	done := make(chan struct{})
	go func() {
		var m runtime.MemStats
		for {
			select {
			case <-done:
				return
			case <-time.After(2 * time.Millisecond):
				runtime.ReadMemStats(&m)
				if m.HeapAlloc > top.Load() {
					top.Store(m.HeapAlloc)
				}
			}
		}
	}()
	lines, status := owner.Stream(http.MethodGet, "/api/office/ledger.csv", func(sc *bufio.Scanner) int {
		count := 0
		for sc.Scan() {
			count++
		}
		return count
	})
	close(done)
	peak.HeapAlloc = top.Load()
	if status != http.StatusOK || lines != n+1 {
		t.Fatalf("csv: %d, %d lines, want %d", status, lines, n+1)
	}
	var grew uint64
	if peak.HeapAlloc > base.HeapAlloc {
		grew = peak.HeapAlloc - base.HeapAlloc
	}
	t.Logf("heap grew %d MB at most while streaming %d rows", grew>>20, n)
	if grew > 40<<20 {
		t.Fatalf("heap grew %d MB: the export is held in memory, not streamed", grew>>20)
	}
}
