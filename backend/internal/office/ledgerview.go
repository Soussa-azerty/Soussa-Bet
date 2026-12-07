package office

import (
	"bufio"
	"encoding/base64"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/tunis"
)

const csvPage = 500 // rows per query while streaming an export

// chips are the ledger's reference filters (spec §5.2).
var chips = map[string]bool{"TX": true, "TP": true, "DP": true, "WD": true, "CC": true, "CB": true, "RQ": true, "PW": true, "SI": true}

// ledgerParams reads ?events&q&from&to&cursor&limit. from and to are Tunis days, both included.
func ledgerParams(r *http.Request, actor auth.Actor) (LedgerRowsParams, error) {
	in := r.URL.Query()
	p := LedgerRowsParams{ActorID: actor.AccountID, IsOwner: actor.Role == accounts.Owner, Lim: defaultPage,
		FromAt: time.Unix(0, 0).UTC(), ToAt: time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)}
	if v := in.Get("events"); v != "" {
		for _, c := range strings.Split(v, ",") {
			if !chips[c] {
				return p, invalid("events", "common.validation.events")
			}
			p.Types = append(p.Types, c)
		}
	} else {
		// No filter is every chip, not every movement: bets (BT-), game rounds (GR-) and bonus money (BN-) aren't the
		// ledger's (they'd flood it, and the contract's type has no such value).
		for c := range chips {
			p.Types = append(p.Types, c)
		}
	}
	if q := strings.TrimSpace(in.Get("q")); q != "" {
		pattern := likePattern(q)
		p.Pattern = &pattern
	}
	day := func(name string) (*tunis.Day, error) {
		v := in.Get(name)
		if v == "" {
			return nil, nil
		}
		t, err := time.Parse(time.DateOnly, v)
		if err != nil {
			return nil, invalid(name, "common.validation.date")
		}
		return &tunis.Day{Year: t.Year(), Month: t.Month(), Day: t.Day()}, nil
	}
	from, err := day("from")
	if err != nil {
		return p, err
	}
	to, err := day("to")
	if err != nil {
		return p, err
	}
	if from != nil {
		p.FromAt, _ = tunis.Bounds(*from)
	}
	if to != nil {
		_, p.ToAt = tunis.Bounds(*to)
	}
	if !p.FromAt.Before(p.ToAt) {
		return p, invalid("to", "common.validation.period")
	}
	if v := in.Get("limit"); v != "" {
		n, convErr := strconv.Atoi(v)
		if convErr != nil || n < 1 || n > maxPage {
			return p, invalid("limit", "common.validation.limit")
		}
		p.Lim = int32(n) //nolint:gosec // 1–200, checked above
	}
	if v := in.Get("cursor"); v != "" {
		raw, decErr := base64.RawURLEncoding.DecodeString(v)
		at, ref, found := strings.Cut(string(raw), "|")
		t, parseErr := time.Parse(time.RFC3339Nano, at)
		if decErr != nil || !found || ref == "" || parseErr != nil {
			return p, invalid("cursor", "common.validation.cursor")
		}
		p.AfterAt, p.AfterRef = &t, &ref
	}
	return p, nil
}

func ledgerCursor(row LedgerRowsRow) string {
	return base64.RawURLEncoding.EncodeToString([]byte(row.At.UTC().Format(time.RFC3339Nano) + "|" + row.Ref))
}

// note is a row's note; a sign-in's is its device and masked IP.
func note(x LedgerRowsRow) string {
	if x.Ip == "" {
		return x.Note
	}
	if x.Note == "" {
		return auth.MaskIP(x.Ip)
	}
	return x.Note + " · " + auth.MaskIP(x.Ip)
}

func party(id, name string) map[string]string {
	if id == "" {
		return nil
	}
	return map[string]string{"id": id, "name": name}
}

// ledger is GET /api/office/ledger: one page of the actor's ledger (owner: the network; super admin: its region;
// admin: its counter), newest first.
func (s *Service) ledger(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFrom(r.Context())
	p, err := ledgerParams(r, actor)
	if err != nil {
		reply(w, 0, nil, err)
		return
	}
	rows, err := New(s.Pool).LedgerRows(r.Context(), p)
	if err != nil {
		internal(w, err)
		return
	}
	type row struct {
		At             string            `json:"at"`
		Type           string            `json:"type"`
		Kind           string            `json:"kind"`
		Ref            string            `json:"ref"`
		By             map[string]string `json:"by,omitempty"`
		From           map[string]string `json:"from,omitempty"`
		To             map[string]string `json:"to,omitempty"`
		AmountMillimes int64             `json:"amountMillimes,omitempty"`
		Note           string            `json:"note,omitempty"`
		Status         string            `json:"status,omitempty"` // RQ open/filled/declined, PW status, SI result
	}
	list := make([]row, 0, len(rows))
	for _, x := range rows {
		list = append(list, row{x.At.UTC().Format(timeFormat), x.Type, x.Kind, x.Ref, party(x.ByID, x.ByName), party(x.FromID, x.FromName),
			party(x.ToID, x.ToName), x.Amount, note(x), x.Status})
	}
	out := map[string]any{"rows": list}
	if len(rows) == int(p.Lim) {
		out["nextCursor"] = ledgerCursor(rows[len(rows)-1])
	}
	writeJSON(w, out)
}

// csvCell quotes every cell and doubles its quotes, like the frontend's toCsv (frontend/src/shared/lib/csv.ts). A cell
// that starts like a formula (= + - @, tab, CR) gets a leading apostrophe, so a spreadsheet shows a note or a name typed
// as "=HYPERLINK(…)" instead of running it. Amounts are never negative here, so numbers stay numbers.
func csvCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		s = "'" + s
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

func named(id, name string) string {
	if id == "" {
		return ""
	}
	return id + " · " + name
}

// plainTND is 1250.500 for 1 250 500 millimes: no grouping, a dot, for spreadsheets.
func plainTND(m int64) string {
	return strings.NewReplacer(",", "", " TND", "").Replace(money.Format(money.Millimes(m), "en"))
}

// ledgerCSV is GET /api/office/ledger.csv: the same filters, every page, streamed (UTF-8 BOM, CRLF, every cell
// quoted). Rows are read csvPage at a time, so an export of any size holds one page in memory.
func (s *Service) ledgerCSV(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFrom(r.Context())
	p, err := ledgerParams(r, actor)
	if err != nil {
		reply(w, 0, nil, err)
		return
	}
	p.Lim = csvPage
	q := New(s.Pool)
	rows, err := q.LedgerRows(r.Context(), p)
	if err != nil {
		internal(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="ledger.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	out := bufio.NewWriter(w)
	first := true
	line := func(cells ...string) { // CRLF between lines, none after the last, like toCsv
		if !first {
			_, _ = out.WriteString("\r\n")
		}
		first = false
		for i, c := range cells {
			if i > 0 {
				_ = out.WriteByte(',')
			}
			_, _ = out.WriteString(csvCell(c))
		}
	}
	_, _ = out.WriteString("\uFEFF")
	line("When (Tunis)", "Type", "Ref", "Event", "By", "From", "To", "Amount (TND)", "Note", "Status")
	for {
		for _, x := range rows {
			amount := ""
			if x.Amount != 0 {
				amount = plainTND(x.Amount)
			}
			line(tunis.In(x.At).Format("2006-01-02 15:04:05"), x.Type, x.Ref, x.Kind, named(x.ByID, x.ByName), named(x.FromID, x.FromName),
				named(x.ToID, x.ToName), amount, note(x), x.Status)
		}
		if len(rows) < csvPage {
			break
		}
		last := rows[len(rows)-1]
		p.AfterAt, p.AfterRef = &last.At, &last.Ref
		if err = out.Flush(); err == nil {
			rows, err = q.LedgerRows(r.Context(), p)
		}
		if err != nil {
			// The status is already sent: the download ends short and the log says why.
			slog.Error("office: ledger export", "error", err.Error())
			return
		}
	}
	_ = out.Flush()
}

// CSVCell and PlainTND serve the player's statement (package player) with the ledger export's rules.
func CSVCell(s string) string { return csvCell(s) }

func PlainTND(m int64) string { return plainTND(m) }
