package cashback

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/office"
	"soussabet/backend/internal/settings"
	"soussabet/backend/internal/tunis"
)

// Status is what a withdrawal made now would cost the player (spec §5.9): the cashback the next payout would pay
// them so far, when that payout is, and whether a withdrawal now cancels it (false once one already has).
// PayoutAt is nil while the rate or the payout time is unset, or cashback is off (rate 0 or no product).
type Status struct {
	PendingEstimate   money.Millimes `json:"pendingEstimateMillimes"`
	PayoutAt          *time.Time     `json:"payoutAt"`
	WithdrawalCancels bool           `json:"withdrawalCancels"`
}

// Estimate is the player's Status at now. Until today's payout time the next payout is today's, for yesterday's
// losses; after it, tomorrow's, for today's losses so far.
func Estimate(ctx context.Context, q DBTX, playerID int64, now time.Time) (Status, error) {
	s, err := settings.Get(ctx, q)
	if err != nil {
		return Status{}, err
	}
	c := s.Cashback
	if c.RateBP == nil || c.PayoutAt == nil || *c.RateBP == 0 || len(c.Products) == 0 {
		return Status{}, nil // unset, or switched off: nothing a withdrawal could cancel
	}
	day := before(tunis.DayOf(now))
	at, err := PayoutAt(day, *c.PayoutAt)
	if err == nil && at.Before(now) {
		day = after(day)
		at, err = PayoutAt(day, *c.PayoutAt)
	}
	if err != nil {
		return Status{}, err
	}
	in := Inputs{Day: day, RateBP: *c.RateBP, PayoutAt: at}
	// The page that starts just below the player begins with the player.
	page, err := Page(ctx, q, day, Terms{RateBP: *c.RateBP, PayoutAt: at, Products: c.Products}, playerID-1, 1)
	if err != nil {
		return Status{}, err
	}
	if len(page) == 1 && page[0].ID == playerID {
		in = page[0].Inputs
	}
	return Status{PendingEstimate: Compute(in).Amount, PayoutAt: &at, WithdrawalCancels: !withdrew(in)}, nil
}

// Service serves the player's cashback status.
type Service struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

func (s *Service) Routes(mux *http.ServeMux) {
	mux.Handle("GET /api/cashback/status", auth.RequireRole(accounts.Player)(http.HandlerFunc(s.status)))
}

// status is GET /api/cashback/status: the signed-in player's own Status (the withdraw and cash-out code warnings).
func (s *Service) status(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFrom(r.Context())
	st, err := Estimate(r.Context(), s.Pool, actor.AccountID, s.Now())
	if err != nil {
		slog.Error("cashback", "error", err.Error())
		httpx.WriteProblem(w, http.StatusInternalServerError, "INTERNAL", "Something went wrong. Please try again.", nil)
		return
	}
	office.WriteJSON(w, st)
}
