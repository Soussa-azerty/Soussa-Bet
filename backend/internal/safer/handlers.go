package safer

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/office"
)

// Service serves the safer-gambling routes.
type Service struct {
	Pool *pgxpool.Pool
	Now  func() time.Time // time.Now in production
}

// Routes registers the player's safer-gambling routes on mux, the shared API mux (auth.Service.Handler wraps it).
func (s *Service) Routes(mux *http.ServeMux) {
	player := auth.RequireRole(accounts.Player)
	mux.Handle("GET /api/me/safer-gambling", player(http.HandlerFunc(s.get)))
	mux.Handle("PUT /api/me/safer-gambling/loss-limit", player(http.HandlerFunc(s.lossLimit)))
	mux.Handle("PUT /api/me/safer-gambling/reality-check", player(http.HandlerFunc(s.realityCheck)))
	mux.Handle("POST /api/me/safer-gambling/break", player(http.HandlerFunc(s.takeBreak)))
	mux.Handle("POST /api/me/safer-gambling/self-exclusion", player(http.HandlerFunc(s.exclude)))
	mux.Handle("GET /api/me/session-summary", player(http.HandlerFunc(s.summary)))
}

// Limit is a loss limit; in Pending, AmountMillimes nil removes the limit at From.
type Limit struct {
	Period         *string    `json:"period"`
	AmountMillimes *int64     `json:"amountMillimes"`
	From           *time.Time `json:"from,omitempty"`
}

// View is GET /api/me/safer-gambling (and every change's answer). Dates already past are null.
type View struct {
	LossLimit              *Limit     `json:"lossLimit"`
	Pending                *Limit     `json:"pending"`
	LossThisPeriodMillimes *int64     `json:"lossThisPeriodMillimes"` // within the limit's period; null without one
	RealityCheckMinutes    *int32     `json:"realityCheckMinutes"`
	BreakUntil             *time.Time `json:"breakUntil"`
	ExcludedUntil          *time.Time `json:"excludedUntil"`
}

func view(ctx context.Context, q DBTX, playerID int64, now time.Time) (View, error) {
	st, err := load(ctx, q, playerID, now)
	if err != nil {
		return View{}, err
	}
	v := View{RealityCheckMinutes: st.RealityCheckMinutes, BreakUntil: future(st.BreakUntil, now), ExcludedUntil: future(st.ExcludedUntil, now)}
	if st.LossLimit != nil {
		v.LossLimit = &Limit{Period: st.LossLimitPeriod, AmountMillimes: st.LossLimit}
		loss, err := lossIn(ctx, q, playerID, *st.LossLimitPeriod, now)
		if err != nil {
			return View{}, err
		}
		v.LossThisPeriodMillimes = &loss
	}
	if st.PendingFrom != nil {
		from := st.PendingFrom.UTC()
		v.Pending = &Limit{Period: st.PendingPeriod, AmountMillimes: st.PendingLimit, From: &from}
	}
	return v, nil
}

func future(t *time.Time, now time.Time) *time.Time {
	if t == nil || !now.Before(*t) {
		return nil
	}
	u := t.UTC()
	return &u
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) {
	actor, _ := auth.ActorFrom(r.Context())
	v, err := view(r.Context(), s.Pool, actor.AccountID, s.Now())
	if err != nil {
		fail(w, err)
		return
	}
	office.WriteJSON(w, v)
}

// change runs fn on the player's locked settings (pending changes due already applied), saves them and answers
// the new view.
func (s *Service) change(w http.ResponseWriter, r *http.Request, fn func(st *SettingsRow, now time.Time) error) {
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	now := s.Now()
	office.PlainTx(w, r, s.Pool, func(tx pgx.Tx) (int, any, error) {
		q := New(tx)
		if err := q.LockPlayer(ctx, actor.AccountID); err != nil {
			return 0, nil, err
		}
		st, err := load(ctx, tx, actor.AccountID, now)
		if err != nil {
			return 0, nil, err
		}
		if err = fn(&st, now); err != nil {
			return 0, nil, err
		}
		if err = q.Save(ctx, SaveParams{PlayerID: actor.AccountID, LossLimitPeriod: st.LossLimitPeriod, LossLimit: st.LossLimit,
			PendingPeriod: st.PendingPeriod, PendingLimit: st.PendingLimit, PendingFrom: st.PendingFrom,
			RealityCheckMinutes: st.RealityCheckMinutes, BreakUntil: st.BreakUntil, ExcludedUntil: st.ExcludedUntil, UpdatedAt: now}); err != nil {
			return 0, nil, err
		}
		v, err := view(ctx, tx, actor.AccountID, now)
		return http.StatusOK, v, err
	})
}

// lossLimit is PUT …/loss-limit {period, amountMillimes|null}. A first limit, or a stricter one (no more, over no
// shorter a period), applies now and cancels any pending change; anything else, removal included, applies 24 h
// later (spec §5.10).
func (s *Service) lossLimit(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Period         string          `json:"period"`
		AmountMillimes *money.Millimes `json:"amountMillimes"`
	}
	if !office.ReadJSON(w, r, &in) {
		return
	}
	days, ok := periodDays[in.Period]
	switch {
	case !ok && in.AmountMillimes != nil:
		fail(w, invalid("period", "common.validation.required"))
		return
	case in.AmountMillimes != nil && *in.AmountMillimes <= 0:
		fail(w, invalid("amountMillimes", "common.validation.amount"))
		return
	}
	var period *string
	var amount *int64
	if in.AmountMillimes != nil {
		a := int64(*in.AmountMillimes)
		period, amount = &in.Period, &a
	}
	s.change(w, r, func(st *SettingsRow, now time.Time) error {
		stricter := amount != nil && (st.LossLimit == nil || (*amount <= *st.LossLimit && days >= periodDays[*st.LossLimitPeriod]))
		switch {
		case st.LossLimit == nil && amount == nil: // nothing to remove
			st.PendingPeriod, st.PendingLimit, st.PendingFrom = nil, nil, nil
		case stricter:
			st.LossLimitPeriod, st.LossLimit = period, amount
			st.PendingPeriod, st.PendingLimit, st.PendingFrom = nil, nil, nil
		default:
			from := now.Add(coolOff)
			st.PendingPeriod, st.PendingLimit, st.PendingFrom = period, amount, &from
		}
		return nil
	})
}

// realityCheck is PUT …/reality-check {minutes|null}: the reminder's interval, 10 to 240 minutes, or none.
func (s *Service) realityCheck(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Minutes *int32 `json:"minutes"`
	}
	if !office.ReadJSON(w, r, &in) {
		return
	}
	if in.Minutes != nil && (*in.Minutes < 10 || *in.Minutes > 240) {
		fail(w, invalid("minutes", "common.validation.range"))
		return
	}
	s.change(w, r, func(st *SettingsRow, _ time.Time) error {
		st.RealityCheckMinutes = in.Minutes
		return nil
	})
}

var breaks = map[string]time.Duration{"24h": 24 * time.Hour, "7d": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour}

// takeBreak is POST …/break {length: 24h|7d|30d}: it starts now and can't be shortened (a longer break running
// stays).
func (s *Service) takeBreak(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Length string `json:"length"`
	}
	if !office.ReadJSON(w, r, &in) {
		return
	}
	d, ok := breaks[in.Length]
	if !ok {
		fail(w, invalid("length", "common.validation.required"))
		return
	}
	s.change(w, r, func(st *SettingsRow, now time.Time) error {
		if until := now.Add(d); st.BreakUntil == nil || until.After(*st.BreakUntil) {
			st.BreakUntil = &until
		}
		return nil
	})
}

// exclude is POST …/self-exclusion {months}: 6 months or more (up to 10 years), irreversible until it ends: it can
// be made longer, never shorter.
func (s *Service) exclude(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Months int `json:"months"`
	}
	if !office.ReadJSON(w, r, &in) {
		return
	}
	if in.Months < 6 || in.Months > 120 {
		fail(w, invalid("months", "common.validation.range"))
		return
	}
	s.change(w, r, func(st *SettingsRow, now time.Time) error {
		until := now.AddDate(0, in.Months, 0)
		if st.ExcludedUntil != nil && until.Before(*st.ExcludedUntil) {
			return invalid("months", "account.safer.exclusion.shorter")
		}
		st.ExcludedUntil = &until
		return nil
	})
}

// summary is GET /api/me/session-summary, for the reality check: when this sign-in began and the net result of
// play since (wins − stakes).
func (s *Service) summary(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	q := New(s.Pool)
	start, err := q.SessionStart(ctx, actor.SessionID)
	var loss int64
	if err == nil {
		loss, err = q.NetLoss(ctx, NetLossParams{AccountID: &actor.AccountID, FromAt: start, ToAt: s.Now()})
	}
	if err != nil {
		fail(w, err)
		return
	}
	office.WriteJSON(w, map[string]any{"signedInAt": start.UTC(), "netMillimes": -loss})
}

func invalid(field, key string) httpx.Problem {
	return httpx.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: "Check the highlighted fields.",
		Details: map[string]any{"fields": map[string]string{field: key}}}
}

// fail answers err: a refusal as itself, anything else as a 500 that names nothing inside.
func fail(w http.ResponseWriter, err error) {
	var p httpx.Problem
	if errors.As(err, &p) {
		httpx.WriteProblem(w, p.Status, p.Code, p.Message, p.Details)
		return
	}
	slog.Error("safer", "error", err.Error())
	httpx.WriteProblem(w, http.StatusInternalServerError, "INTERNAL", "Something went wrong. Please try again.", nil)
}
