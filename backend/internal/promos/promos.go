// Package promos is the promotions page and the bonus wallet (spec §5.11): offers, opt-ins, welcome and code grants,
// wagering and conversion, and the split of what bonus-funded stakes bring back. Terms are settings placeholders until
// O12 (settings.Promos).
package promos

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/idem"
	"soussabet/backend/internal/office"
	"soussabet/backend/internal/safer"
)

// Service serves the promotions routes.
type Service struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

var errNoOffer = httpx.Problem{Status: http.StatusNotFound, Code: "NOT_FOUND", Message: "Not found."}

// Routes registers the promotions page (for anyone) and the player's opt-in on mux, the shared API mux.
func (s *Service) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/promotions", s.list)
	mux.Handle("POST /api/promotions/{id}/opt-in", auth.RequireRole(accounts.Player)(idem.Require(http.HandlerFunc(s.optIn))))
}

type promotion struct {
	ID      int64  `json:"id"`
	Key     string `json:"key"`
	Area    string `json:"area"`
	Kind    string `json:"kind"`
	OptedIn bool   `json:"optedIn"`
}

// list is every enabled offer in page order; the page filters them by area itself (it counts each filter's offers).
func (s *Service) list(w http.ResponseWriter, r *http.Request) {
	var player int64
	if a, ok := auth.ActorFrom(r.Context()); ok && a.Role == accounts.Player {
		player = a.AccountID
	}
	rows, err := New(s.Pool).List(r.Context(), player)
	if err != nil {
		slog.ErrorContext(r.Context(), "promos", "error", err.Error())
		httpx.WriteProblem(w, http.StatusInternalServerError, "INTERNAL", "Something went wrong. Please try again.", nil)
		return
	}
	out := make([]promotion, len(rows))
	for i, p := range rows {
		out[i] = promotion(p)
	}
	office.WriteJSON(w, map[string]any{"promotions": out})
}

// optIn joins an enabled opt-in offer, once (spec §5.10: refused on a break or self-excluded). While the terms are
// placeholders (O12), joining records the opt-in and grants nothing.
func (s *Service) optIn(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpx.WriteProblem(w, errNoOffer.Status, errNoOffer.Code, errNoOffer.Message, nil)
		return
	}
	actor, _ := auth.ActorFrom(r.Context())
	office.InTx(w, r, s.Pool, func(tx pgx.Tx) (int, any, error) {
		ctx := r.Context()
		if err := safer.CheckAt(ctx, tx, actor.AccountID, safer.PromoOptIn, 0, s.Now()); err != nil {
			return 0, nil, err
		}
		q := New(tx)
		p, err := q.Offer(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (!p.Enabled || p.Kind != "opt_in")) {
			return 0, nil, errNoOffer
		}
		if err != nil {
			return 0, nil, err
		}
		if err := q.OptIn(ctx, OptInParams{PlayerID: actor.AccountID, PromotionID: id}); err != nil {
			return 0, nil, err
		}
		return http.StatusOK, promotion{ID: p.ID, Key: p.Key, Area: p.Area, Kind: p.Kind, OptedIn: true}, nil
	})
}
