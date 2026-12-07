package player

import (
	"bufio"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/maxwin"
	"soussabet/backend/internal/office"
	"soussabet/backend/internal/tunis"
)

const (
	page    = 50  // movements per page by default
	maxPage = 200 // spec §8.1
	csvPage = 500 // rows per query while streaming the statement
)

// historyTypes are the history's filters (the Transfers page chips) as reference prefixes; none is every one.
var historyTypes = map[string][]string{"deposits": {"DP"}, "cash": {"TP"}, "withdrawals": {"WD", "CC"}, "cashback": {"CB"}, "": {"TP", "DP", "WD", "CC", "CB", "TX"}}

// getWallet is GET /api/wallet: the balances and the waiting cash-out code (without its digits, spec §5.7).
// Withdrawable is the cash, and nothing while money is owed (spec §5.12); held cash is the hold's.
func (s *Service) getWallet(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	b, err := New(s.Pool).Balances(ctx, &actor.AccountID)
	if err != nil {
		fail(w, err)
		return
	}
	withdrawable := b.Cash
	if b.Debt < 0 {
		withdrawable = 0
	}
	out := map[string]any{"cashMillimes": b.Cash, "bonusMillimes": b.Bonus, "holdMillimes": b.Hold, "debtMillimes": -b.Debt,
		"withdrawableMillimes": withdrawable, "code": nil}
	c, err := (&cashout.Codes{}).Current(ctx, s.Pool, actor.AccountID) // Current only reads
	var p httpx.Problem
	switch {
	case errors.As(err, &p) && p.Code == "NOT_FOUND":
	case err != nil:
		fail(w, err)
		return
	default:
		out["code"] = map[string]any{"ref": c.Ref, "amountMillimes": c.Amount, "createdAt": c.CreatedAt.UTC(), "expiresAt": c.ExpiresAt.UTC(),
			"counter": map[string]string{"id": c.CounterID, "name": c.CounterName}}
	}
	// This Tunis month's winnings against the monthly maximum (spec 2026-12-05 § C).
	now := s.Now()
	left, err := maxwin.Left(ctx, s.Pool, actor.AccountID, now)
	if err != nil {
		fail(w, err)
		return
	}
	_, resets := tunis.MonthOf(now)
	out["monthly"] = map[string]any{"paidMillimes": maxwin.Cap - left, "capMillimes": maxwin.Cap, "resetsAt": resets}
	office.WriteJSON(w, out)
}

// movementParams reads ?type&from&to&cursor&limit; from and to are Tunis days, both included.
func movementParams(r *http.Request, playerID int64) (MovementsParams, error) {
	in := r.URL.Query()
	p := MovementsParams{PlayerID: playerID, Lim: page, FromAt: time.Unix(0, 0).UTC(), ToAt: time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)}
	var ok bool
	if p.Types, ok = historyTypes[in.Get("type")]; !ok {
		return p, invalid("type", "common.validation.events")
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

// Movement is one row of the player's transfer history.
type Movement struct {
	At             time.Time `json:"at"`
	Kind           string    `json:"kind"`   // cashTopUp | deposit | cashOut (counter or code) | withdrawal (online) | cashback | received
	Ref            string    `json:"ref"`    // TP-, DP-, WD-, CC-, CB-, TX-
	Status         string    `json:"status"` // completed | paid, notPaid (cashback) | waiting | collected | cancelled | expired (codes)
	AmountMillimes int64     `json:"amountMillimes"`
}

func movement(x MovementsRow) Movement {
	m := Movement{At: x.At.UTC(), Ref: x.Ref, Status: "completed", AmountMillimes: x.Amount}
	switch x.Type {
	case "TP":
		m.Kind = "cashTopUp"
	case "DP":
		m.Kind = "deposit"
	case "TX":
		m.Kind = "received" // sent by the owner or a super admin (2026-11-28)
	case "CB":
		m.Kind, m.Status = "cashback", "paid"
		if x.NotPaid {
			m.Status = "notPaid" // "Not paid · withdrawal within 24h", 0.000 TND (spec §5.9)
		}
	case "WD":
		m.Kind = "withdrawal"
		if x.Channel == "counter" {
			m.Kind = "cashOut"
		}
		switch x.PaymentStatus { // an online one: its payment's progress
		case "unsent", "pending", "manual":
			m.Status = "pending"
		case "failed":
			m.Status, m.AmountMillimes = "failed", 0 // the hold came back
		}
	case "CC":
		m.Kind, m.Status = "cashOut", map[string]string{"waiting": "waiting", "paid": "collected", "cancelled": "cancelled", "expired": "expired"}[x.CodeStatus]
		if x.CodeStatus == "cancelled" || x.CodeStatus == "expired" {
			m.AmountMillimes = 0 // the hold came back
		}
	}
	return m
}

func nextCursor(x MovementsRow) string {
	return base64.RawURLEncoding.EncodeToString([]byte(x.At.UTC().Format(time.RFC3339Nano) + "|" + x.Ref))
}

// movements is GET /api/wallet/movements: one page of the player's own history, newest first.
func (s *Service) movements(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFrom(r.Context())
	p, err := movementParams(r, actor.AccountID)
	if err != nil {
		fail(w, err)
		return
	}
	rows, err := New(s.Pool).Movements(r.Context(), p)
	if err != nil {
		fail(w, err)
		return
	}
	list := make([]Movement, 0, len(rows))
	for _, x := range rows {
		list = append(list, movement(x))
	}
	out := map[string]any{"rows": list}
	if len(rows) == int(p.Lim) {
		out["nextCursor"] = nextCursor(rows[len(rows)-1])
	}
	office.WriteJSON(w, out)
}

// statement is GET /api/wallet/statement.csv: the same filters, every page, streamed with the ledger export's
// rules (UTF-8 BOM, CRLF, every cell quoted, formula-like text escaped). Amounts are numbers the server wrote, so
// a minus sign stays a minus sign.
func (s *Service) statement(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFrom(r.Context())
	p, err := movementParams(r, actor.AccountID)
	if err != nil {
		fail(w, err)
		return
	}
	p.Lim = csvPage
	q := New(s.Pool)
	rows, err := q.Movements(r.Context(), p)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="statement.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	out := bufio.NewWriter(w)
	line := func(cells ...string) {
		for i, c := range cells {
			if i > 0 {
				_ = out.WriteByte(',')
			}
			_, _ = out.WriteString(c)
		}
	}
	_, _ = out.WriteString(string(rune(0xFEFF)))
	line(office.CSVCell("When (Tunis)"), office.CSVCell("Type"), office.CSVCell("Ref"), office.CSVCell("Status"), office.CSVCell("Amount (TND)"))
	for {
		for _, x := range rows {
			m := movement(x)
			_, _ = out.WriteString("\r\n") // CRLF between lines, none after the last, like the ledger export
			line(office.CSVCell(tunis.In(m.At).Format("2006-01-02 15:04:05")), office.CSVCell(m.Kind), office.CSVCell(m.Ref),
				office.CSVCell(m.Status), `"`+office.PlainTND(m.AmountMillimes)+`"`)
		}
		if len(rows) < csvPage {
			break
		}
		last := rows[len(rows)-1]
		p.AfterAt, p.AfterRef = &last.At, &last.Ref
		if err = out.Flush(); err == nil {
			rows, err = q.Movements(r.Context(), p)
		}
		if err != nil {
			// The status is already sent: the download ends short and the log says why.
			slog.Error("player: statement export", "error", err.Error())
			return
		}
	}
	_ = out.Flush()
}
