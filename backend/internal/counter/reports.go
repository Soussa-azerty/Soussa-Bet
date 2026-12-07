package counter

import (
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"time"

	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/office"
	"soussabet/backend/internal/tunis"
)

const (
	defaultPage = 50
	maxPage     = 200
)

func invalid(w http.ResponseWriter, field, key string) {
	httpx.WriteProblem(w, http.StatusBadRequest, "VALIDATION", "Check the highlighted fields.", map[string]any{"fields": map[string]string{field: key}})
}

// playerList is GET /api/office/players?filter=all|today|onBreak&q&cursor&limit: everyone registered at this
// counter, newest first, with the chip counts. There's no ID-check filter (spec §5.8: no ID checks).
func (s *Service) playerList(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	in := r.URL.Query()
	start, end := tunis.Bounds(tunis.DayOf(time.Now()))
	p := CounterPlayersParams{CounterID: actor.AccountID, Lim: defaultPage}
	filter := in.Get("filter")
	switch filter {
	case "", "all", "onBreak":
	case "today":
		// "Played today": staked today (a bet or a casino debit), not any money moved.
		p.ActiveFrom, p.ActiveTo = &start, &end
	default:
		invalid(w, "filter", "common.validation.filter")
		return
	}
	if q := strings.TrimSpace(in.Get("q")); q != "" {
		pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q) + "%"
		p.Pattern = &pattern
		if e164, err := crypto.NormalizeMobile(q); err == nil {
			p.MobileBidx = s.Keys.MobileIndex(e164)
		}
	}
	if v := in.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxPage {
			invalid(w, "limit", "common.validation.limit")
			return
		}
		p.Lim = int32(n) //nolint:gosec // 1–200, checked above
	}
	if v := in.Get("cursor"); v != "" {
		raw, err := base64.RawURLEncoding.DecodeString(v)
		at, id, found := strings.Cut(string(raw), "|")
		t, timeErr := time.Parse(time.RFC3339Nano, at)
		if err != nil || !found || id == "" || timeErr != nil {
			invalid(w, "cursor", "common.validation.cursor")
			return
		}
		p.AfterAt, p.AfterID = &t, &id
	}
	q := New(s.Pool)
	counts, err := q.CounterPlayerCounts(ctx, CounterPlayerCountsParams{CounterID: actor.AccountID, ActiveFrom: start, ActiveTo: end})
	if err != nil {
		internal(w, err)
		return
	}
	p.OnBreakOnly = filter == "onBreak"
	rows, err := q.CounterPlayers(ctx, p)
	if err != nil {
		internal(w, err)
		return
	}
	type player struct {
		ID           string            `json:"id"`
		Name         string            `json:"name"`
		MaskedMobile string            `json:"maskedMobile"`
		CashMillimes int64             `json:"cashMillimes"`
		LastTopUpAt  *string           `json:"lastTopUpAt"`
		Device       map[string]string `json:"device"` // the signed-in device (IP masked), or null
		Status       string            `json:"status"` // onBreak (a break or self-exclusion running) | new (never signed in) | active| active | onBreak (M7)
		CreatedAt    string            `json:"createdAt"`
	}
	list := make([]player, 0, len(rows))
	for _, row := range rows {
		v := player{ID: row.PublicID, Name: row.DisplayName, CashMillimes: row.Cash, Status: "active", CreatedAt: row.CreatedAt.UTC().Format(timeFormat)}
		if row.MobileEnc != nil && row.KeyID != nil {
			m, err := s.Keys.Open(row.MobileEnc, auth.MobileAAD(row.ID), *row.KeyID)
			if err != nil {
				internal(w, err)
				return
			}
			v.MaskedMobile = maskMobile(string(m))
		}
		if row.LastTopUp.Unix() != 0 {
			at := row.LastTopUp.UTC().Format(timeFormat)
			v.LastTopUpAt = &at
		}
		if row.DeviceLabel != "" {
			v.Device = map[string]string{"label": row.DeviceLabel, "ip": auth.MaskIP(row.DeviceIp)}
		}
		switch {
		case row.OnBreak:
			v.Status = "onBreak"
		case !row.SignedIn:
			v.Status = "new"
		}
		list = append(list, v)
	}
	out := map[string]any{"players": list, "counts": map[string]int64{"all": counts.Total, "today": counts.Today, "onBreak": counts.OnBreak}}
	if len(rows) == int(p.Lim) {
		last := rows[len(rows)-1]
		out["nextCursor"] = base64.RawURLEncoding.EncodeToString([]byte(last.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + last.PublicID))
	}
	office.WriteJSON(w, out)
}
