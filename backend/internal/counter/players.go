package counter

import (
	"net/http"
	"strings"

	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/cashback"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/office"
)

type playerView struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Status       string `json:"status"`
	MaskedMobile string `json:"maskedMobile"`
	CashMillimes int64  `json:"cashMillimes"`
	HoldMillimes int64  `json:"holdMillimes"`
	DebtMillimes int64  `json:"debtMillimes"`
}

// view shows a player with the mobile masked to its last three digits ("" when the player has none).
func (s *Service) view(p PlayersRow) (playerView, error) {
	v := playerView{ID: p.PublicID, Name: p.DisplayName, Status: p.Status, CashMillimes: p.Cash, HoldMillimes: p.Hold, DebtMillimes: p.Debt}
	if p.MobileEnc != nil && p.KeyID != nil {
		m, err := s.Keys.Open(p.MobileEnc, auth.MobileAAD(p.ID), *p.KeyID)
		if err != nil {
			return v, err
		}
		v.MaskedMobile = maskMobile(string(m))
	}
	return v, nil
}

func maskMobile(e164 string) string { return "+216 •• ••• " + e164[max(len(e164)-3, 0):] }

// players is GET /api/office/counter/players?q: the counter's own players (50 at most), q matching the name or
// public ID, or the mobile through its blind index when it reads as a Tunisian number (spaces don't matter).
func (s *Service) players(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	p := PlayersParams{CounterID: actor.AccountID}
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q) + "%" // wildcards in q taken literally
		p.Pattern = &pattern
		if e164, err := crypto.NormalizeMobile(q); err == nil {
			p.MobileBidx = s.Keys.MobileIndex(e164)
		}
	}
	rows, err := New(s.Pool).Players(ctx, p)
	if err != nil {
		internal(w, err)
		return
	}
	out := make([]playerView, 0, len(rows))
	for _, row := range rows {
		v, err := s.view(row)
		if err != nil {
			internal(w, err)
			return
		}
		out = append(out, v)
	}
	office.WriteJSON(w, map[string]any{"players": out})
}

// player is GET /api/office/counter/players/{id}: one of the counter's own players; anyone else's is 404.
func (s *Service) player(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	id := r.PathValue("id")
	rows, err := New(s.Pool).Players(ctx, PlayersParams{CounterID: actor.AccountID, PublicID: &id})
	if err != nil {
		internal(w, err)
		return
	}
	if len(rows) == 0 {
		httpx.WriteProblem(w, errNotFound.Status, errNotFound.Code, errNotFound.Message, nil)
		return
	}
	v, err := s.view(rows[0])
	if err != nil {
		internal(w, err)
		return
	}
	// What a cash-out now would cost the player in cashback, for the counter's warning (spec §5.9).
	cb, err := cashback.Estimate(ctx, s.Pool, rows[0].ID, s.Now())
	if err != nil {
		internal(w, err)
		return
	}
	office.WriteJSON(w, struct {
		playerView
		Cashback cashback.Status `json:"cashback"`
	}{v, cb})
}
