package casino

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/audit"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/idem"
	"soussabet/backend/internal/money"
	"soussabet/backend/internal/office"
)

// jackpotWeek is how long a saved jackpot runs (spec 2026-11-28 §3).
const jackpotWeek = 7 * 24 * time.Hour

// maxJackpot keeps a saved total far inside int64 when it's split by percent.
const maxJackpot = money.Millimes(1_000_000_000_000_000)

// bannerTTL is how long the banner's answer is reused (piece B): every open lobby asks for it every 15 seconds.
const bannerTTL = 10 * time.Second

type dropView struct {
	Tier            string         `json:"tier"`
	AmountMillimes  money.Millimes `json:"amountMillimes"`  // the starting amount
	CurrentMillimes money.Millimes `json:"currentMillimes"` // paid once won, else grown so far (piece B)
	WonBy           *string        `json:"wonBy,omitempty"` // the winner's public ID
	Game            *string        `json:"game,omitempty"`
	WonAt           *time.Time     `json:"wonAt,omitempty"`
}

type weekView struct {
	StartsAt     time.Time  `json:"startsAt"`
	EndsAt       time.Time  `json:"endsAt"`
	StakeShareBP int64      `json:"stakeShareBP"` // the week's share of each stake, both tiers, in basis points
	Drops        []dropView `json:"drops"`
}

type winView struct {
	Tier         string         `json:"tier"`
	Name         string         `json:"name"` // MaskName of the winner's display name
	WonAt        time.Time      `json:"wonAt"`
	PaidMillimes money.Millimes `json:"paidMillimes"`
}

type bannerView struct {
	MinorMillimes money.Millimes `json:"minorMillimes"`
	MajorMillimes money.Millimes `json:"majorMillimes"`
	Wins          []winView      `json:"wins"`
}

// bannerCache is the banner's last answer on this instance.
type bannerCache struct {
	mu   sync.Mutex
	at   time.Time
	view *bannerView
}

// jackpotPool is GET /api/casino/jackpot (anyone): the Minor and Major amounts a stake can win now, grown with their
// share of the stakes, and the running week's winners as "First L." with what they were paid. Computed at most once
// per bannerTTL on an instance; misses wait on each other, so one computes.
func (s *Service) jackpotPool(w http.ResponseWriter, r *http.Request) {
	now := s.Now()
	s.banner.mu.Lock()
	defer s.banner.mu.Unlock()
	if s.banner.view == nil || now.Before(s.banner.at) || now.Sub(s.banner.at) >= bannerTTL {
		v, err := s.readBanner(r.Context(), now)
		if err != nil {
			internal(w, r, err)
			return
		}
		s.banner.at, s.banner.view = now, &v
	}
	office.WriteJSON(w, s.banner.view)
}

func (s *Service) readBanner(ctx context.Context, now time.Time) (bannerView, error) {
	q := New(s.Pool)
	drops, err := q.JackpotPool(ctx, now)
	if err != nil {
		return bannerView{}, err
	}
	v := bannerView{Wins: []winView{}}
	for _, d := range drops {
		var amount money.Millimes
		if amount, err = AmountNow(ctx, q, d.Amount, d.StakeSharePpm, d.StartsAt, d.EndsAt, now); err != nil {
			return bannerView{}, err
		}
		if d.Tier == "minor" {
			v.MinorMillimes += amount
		} else {
			v.MajorMillimes += amount
		}
	}
	wins, err := q.JackpotWins(ctx, now)
	if err != nil {
		return bannerView{}, err
	}
	for _, x := range wins {
		v.Wins = append(v.Wins, winView{Tier: x.Tier, Name: MaskName(x.DisplayName), WonAt: x.WonAt.UTC(), PaidMillimes: money.Millimes(x.Paid)})
	}
	return v, nil
}

// jackpotWeeks is GET /api/office/jackpot (the owner): the running week, the next one when saved, and past weeks,
// each tier with its winner once won. Never the drop moments.
func (s *Service) jackpotWeeks(w http.ResponseWriter, r *http.Request) {
	rows, err := New(s.Pool).JackpotWeeks(r.Context())
	if err != nil {
		internal(w, r, err)
		return
	}
	now := s.Now()
	out := struct {
		Current *weekView  `json:"current,omitempty"`
		Next    *weekView  `json:"next,omitempty"`
		Past    []weekView `json:"past"`
	}{Past: []weekView{}}
	var weeks []*weekView
	for _, row := range rows {
		if len(weeks) == 0 || !weeks[len(weeks)-1].StartsAt.Equal(row.StartsAt) {
			weeks = append(weeks, &weekView{StartsAt: row.StartsAt.UTC(), EndsAt: row.EndsAt.UTC()})
		}
		d := dropView{Tier: row.Tier, AmountMillimes: money.Millimes(row.Amount), CurrentMillimes: money.Millimes(row.Amount), WonBy: row.Winner, Game: row.GameRow}
		switch {
		case row.WonAt.Valid:
			at := row.WonAt.Time.UTC()
			d.WonAt = &at
			if row.Paid != nil {
				d.CurrentMillimes = money.Millimes(*row.Paid)
			}
		case !row.StartsAt.After(now):
			if d.CurrentMillimes, err = AmountNow(r.Context(), New(s.Pool), row.Amount, row.StakeSharePpm, row.StartsAt, row.EndsAt, now); err != nil {
				internal(w, r, err)
				return
			}
		}
		weeks[len(weeks)-1].StakeShareBP += int64(row.StakeSharePpm)
		weeks[len(weeks)-1].Drops = append(weeks[len(weeks)-1].Drops, d)
	}
	for _, wk := range weeks {
		wk.StakeShareBP /= 100 // the tiers' parts per million add up to the week's basis points × 100
		switch {
		case wk.StartsAt.After(now):
			out.Next = wk
		case wk.EndsAt.After(now):
			out.Current = wk
		default:
			out.Past = append(out.Past, *wk)
		}
	}
	office.WriteJSON(w, out)
}

// setJackpot is POST /api/office/jackpot (the owner, Idempotency-Key) {totalMillimes, minorPercent}: a week of
// jackpot starting now, or when the running one ends; one week ahead at most. Each tier's drop moment is drawn
// uniformly inside its week with crypto/rand and never leaves the database. Answers 201 with the week.
func (s *Service) setJackpot(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TotalMillimes money.Millimes `json:"totalMillimes"`
		MinorPercent  int64          `json:"minorPercent"`
		StakeShareBP  int64          `json:"stakeShareBP"` // optional (piece B): 0–1000, a share of 0–10 % of each stake
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		httpx.WriteProblem(w, http.StatusBadRequest, "VALIDATION", "The request body couldn't be read.", nil)
		return
	}
	minor := in.TotalMillimes * money.Millimes(in.MinorPercent) / 100
	switch {
	case in.MinorPercent < 1 || in.MinorPercent > 99:
		invalid(w, "minorPercent", "common.validation.range")
		return
	case in.TotalMillimes <= 0 || in.TotalMillimes > maxJackpot || minor <= 0:
		invalid(w, "totalMillimes", "common.validation.range")
		return
	case in.StakeShareBP < 0 || in.StakeShareBP > 1000:
		invalid(w, "stakeShareBP", "common.validation.range")
		return
	}
	// Each tier's share in parts per million of a stake, split as the amounts are.
	minorPpm := int32(in.StakeShareBP * in.MinorPercent) //nolint:gosec // ≤ 1000 × 99
	majorPpm := int32(in.StakeShareBP*100) - minorPpm    //nolint:gosec // ≤ 1000 × 100
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	req, _ := idem.FromContext(ctx)
	var status int
	var body []byte
	err := db.WithTx(ctx, s.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		var txErr error
		status, body, txErr = idem.Do(ctx, tx, actor.AccountID, req.Key, req.Hash, func() (int, []byte, error) {
			week, err := s.saveWeek(ctx, tx, actor.AccountID, in.TotalMillimes, minor, minorPpm, majorPpm)
			if err != nil {
				return 0, nil, err
			}
			if err = audit.Record(ctx, tx, audit.Entry{ActorID: actor.AccountID, Action: "jackpot.set", IP: httpx.ClientIP(r),
				After: map[string]any{"totalMillimes": in.TotalMillimes, "minorPercent": in.MinorPercent, "stakeShareBP": in.StakeShareBP, "startsAt": week.StartsAt, "endsAt": week.EndsAt}}); err != nil {
				return 0, nil, err
			}
			out, err := json.Marshal(week)
			return http.StatusCreated, out, err
		})
		return txErr
	})
	var p httpx.Problem
	switch {
	case errors.As(err, &p):
		httpx.WriteProblem(w, p.Status, p.Code, p.Message, p.Details)
	case err != nil && idem.WriteError(w, err):
	case err != nil:
		internal(w, r, err)
	default:
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(status)
		_, _ = w.Write(bytes.TrimSpace(body))
	}
}

// saveWeek stores the week after the last one saved (now when none runs), both tiers with their drop moments and
// their shares of each stake.
func (s *Service) saveWeek(ctx context.Context, tx pgx.Tx, owner int64, total, minor money.Millimes, minorPpm, majorPpm int32) (weekView, error) {
	q := New(tx)
	if err := q.LockJackpot(ctx); err != nil {
		return weekView{}, err
	}
	now := s.Now().UTC().Truncate(time.Microsecond)
	start := now
	last, err := q.LastJackpotWeek(ctx)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return weekView{}, err
	case last.StartsAt.After(now):
		return weekView{}, httpx.Problem{Status: http.StatusConflict, Code: "CONFLICT", Message: "The next week's jackpot is already saved.",
			Details: map[string]any{"reason": "NEXT_SAVED"}}
	case last.EndsAt.After(now):
		start = last.EndsAt.UTC()
	}
	week := weekView{StartsAt: start, EndsAt: start.Add(jackpotWeek), StakeShareBP: int64(minorPpm+majorPpm) / 100}
	ppm := map[string]int32{"minor": minorPpm, "major": majorPpm}
	for _, d := range []dropView{{Tier: "minor", AmountMillimes: minor, CurrentMillimes: minor}, {Tier: "major", AmountMillimes: total - minor, CurrentMillimes: total - minor}} {
		n, err := rand.Int(rand.Reader, big.NewInt(jackpotWeek.Microseconds()))
		if err != nil {
			return weekView{}, err
		}
		if err = q.InsertJackpotDrop(ctx, InsertJackpotDropParams{Tier: d.Tier, Amount: int64(d.AmountMillimes), StartsAt: week.StartsAt,
			EndsAt: week.EndsAt, DropAt: start.Add(time.Duration(n.Int64()) * time.Microsecond), SetBy: owner, StakeSharePpm: ppm[d.Tier]}); err != nil {
			return weekView{}, err
		}
		week.Drops = append(week.Drops, d)
	}
	return week, nil
}
