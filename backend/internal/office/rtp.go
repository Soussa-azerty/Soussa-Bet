package office

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/settings"
)

// RTP guardrails, in basis points: the frontend RTP page's limits (floor 80–99 %, at least a point below the
// ceiling) and its cooldown choices.
const (
	minFloorBP   = 8_000
	maxCeilingBP = 9_900
	minBandBP    = 100
	maxCooldown  = 60 // minutes
)

// validateRTP: guardrails within limits, and every target (network-wide and per game) inside them.
func validateRTP(r settings.RTP) error {
	var c checks
	if r.FloorBP != nil {
		c.need(*r.FloorBP >= minFloorBP, "rtp.floorBP")
	}
	if r.CeilingBP != nil {
		c.need(*r.CeilingBP <= maxCeilingBP, "rtp.ceilingBP")
	}
	if r.FloorBP != nil && r.CeilingBP != nil {
		c.need(*r.CeilingBP-*r.FloorBP >= minBandBP, "rtp.floorBP")
	}
	inBand := func(v int) bool {
		return r.FloorBP != nil && r.CeilingBP != nil && v >= *r.FloorBP && v <= *r.CeilingBP
	}
	if r.TargetBP != nil {
		c.need(inBand(*r.TargetBP), "rtp.targetBP")
	}
	c.need(between(r.CooldownMinutes, 1, maxCooldown), "rtp.cooldownMinutes")
	for game, v := range r.Overrides {
		c.need(game != "" && len(game) <= 64 && inBand(v), "rtp.overrides")
	}
	return c.err
}

// rtpAnswer is the RTP page: the saved section, its change log and, with the casino wired, every game's certified
// variants.
type rtpAnswer struct {
	settings.RTP
	History []rtpSave `json:"history"`
	Games   any       `json:"games,omitempty"`
}

// rtpSave is one save of the RTP section, as settings_history keeps it.
type rtpSave struct {
	Version int32         `json:"version"`
	At      time.Time     `json:"at"`
	Before  *settings.RTP `json:"before,omitempty"` // none before the section's first save
	After   settings.RTP  `json:"after"`
}

// rtpHistoryLen is how many saves the page's change log shows.
const rtpHistoryLen = 50

func (s *Service) rtpAnswer(ctx context.Context, tx pgx.Tx, rtp settings.RTP) (int, any, error) {
	out := rtpAnswer{RTP: rtp, History: []rtpSave{}}
	saves, err := settings.New(tx).History(ctx, settings.HistoryParams{Key: "rtp", Lim: rtpHistoryLen})
	if err != nil {
		return 0, nil, err
	}
	for _, h := range saves {
		save := rtpSave{Version: h.Version, At: h.ChangedAt.Time.UTC()}
		if err := json.Unmarshal(h.Value, &save.After); err != nil {
			return 0, nil, err
		}
		if h.Previous != nil && string(h.Previous) != "null" {
			save.Before = &settings.RTP{}
			if err := json.Unmarshal(h.Previous, save.Before); err != nil {
				return 0, nil, err
			}
		}
		out.History = append(out.History, save)
	}
	if s.Games != nil {
		games, err := s.Games.List(ctx, tx)
		if err != nil {
			return 0, nil, err
		}
		out.Games = games
	}
	return http.StatusOK, out, nil
}

// getRTP is GET /api/office/rtp (owner).
func (s *Service) getRTP(w http.ResponseWriter, r *http.Request) {
	s.plainTx(w, r, func(tx pgx.Tx) (int, any, error) {
		set, err := settings.Get(r.Context(), tx)
		if err != nil {
			return 0, nil, err
		}
		return s.rtpAnswer(r.Context(), tx, set.RTP)
	})
}

// putRTP is PUT /api/office/rtp (owner): the RTP section only, saved like any setting (versioned, audited); the
// per-game choices must be certified variants (Games.Plan), and what the save changes goes to the aggregator once it
// has committed (Games.Push), so a slow aggregator never holds the settings locked. The answer is GET's, after that.
func (s *Service) putRTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		settings.RTP
		TotpCode string `json:"totpCode"` // never saved: it would land in settings_history and the audit log
	}
	if !readJSON(w, r, &body) {
		return
	}
	in := body.RTP
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	if body.TotpCode != "" && !s.totpLimited(w, r, actor.AccountID) {
		return
	}
	var plan any
	err := db.WithTx(ctx, s.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if err := validateRTP(in); err != nil {
			return err
		}
		// Lock the sections before reading them, so a concurrent change to another section isn't written back stale.
		if _, err := settings.New(tx).LockSections(ctx); err != nil {
			return err
		}
		set, err := settings.Get(ctx, tx)
		if err != nil {
			return err
		}
		// 2-step approval on: every save needs the code, turning it off too; turning it on needs none.
		if set.RTP.TwoStep != nil && *set.RTP.TwoStep {
			if s.Auth.VerifyTOTP(ctx, tx, actor.AccountID, body.TotpCode) != nil {
				return errTOTP
			}
		}
		if in.TwoStep == nil {
			in.TwoStep = set.RTP.TwoStep // left out: kept
		}
		if s.Games != nil {
			if plan, err = s.Games.Plan(ctx, tx, set.RTP.Overrides, in); err != nil {
				return err
			}
		}
		in.PlayerMinBP, in.PlayerMaxBP = set.RTP.PlayerMinBP, set.RTP.PlayerMaxBP // the flags' own route sets them
		set.RTP = in
		_, err = settings.Update(ctx, tx, actor.AccountID, httpx.ClientIP(r), set)
		return err
	})
	if err != nil {
		reply(w, 0, nil, err)
		return
	}
	if s.Games != nil {
		s.Games.Push(ctx, s.Pool, plan)
	}
	s.getRTP(w, r)
}

// maxPlayerBP caps the per-player flags at 10 000 % (a lucky player's real return can be many times the stake).
const maxPlayerBP = 1_000_000

// putPlayerFlags is PUT /api/office/rtp/player-flags (owner) {playerMinBP?, playerMaxBP?}: the per-player RTP report's
// flags (casino extras, piece 4), saved like any setting; one left out is cleared. 0 ≤ min < max ≤ 1 000 000. The
// answer is GET /api/office/rtp's.
func (s *Service) putPlayerFlags(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PlayerMinBP *int `json:"playerMinBP"`
		PlayerMaxBP *int `json:"playerMaxBP"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	var c checks
	c.need(between(in.PlayerMinBP, 0, maxPlayerBP), "playerMinBP")
	c.need(between(in.PlayerMaxBP, 1, maxPlayerBP), "playerMaxBP")
	c.need(in.PlayerMinBP == nil || in.PlayerMaxBP == nil || *in.PlayerMinBP < *in.PlayerMaxBP, "playerMaxBP")
	if c.err != nil {
		reply(w, 0, nil, c.err)
		return
	}
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	err := db.WithTx(ctx, s.Pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if _, err := settings.New(tx).LockSections(ctx); err != nil {
			return err
		}
		set, err := settings.Get(ctx, tx)
		if err != nil {
			return err
		}
		set.RTP.PlayerMinBP, set.RTP.PlayerMaxBP = in.PlayerMinBP, in.PlayerMaxBP
		_, err = settings.Update(ctx, tx, actor.AccountID, httpx.ClientIP(r), set)
		return err
	})
	if err != nil {
		reply(w, 0, nil, err)
		return
	}
	s.getRTP(w, r)
}

// RTPGames is the casino's side of the RTP page (Task 10.6, spec §5.13).
type RTPGames interface {
	// Plan checks the owner's per-game choices (old: the saved ones; rtp: the section being saved) inside the save's
	// transaction and returns what to send the aggregator once it has committed; a refusal is a VALIDATION problem.
	Plan(ctx context.Context, tx pgx.Tx, old map[string]int, rtp settings.RTP) (any, error)
	// Push sends the aggregator what Plan returned, outside any transaction, recording what it applied.
	Push(ctx context.Context, pool *pgxpool.Pool, plan any)
	// List is every game with its certified variants, the one in force and whether the owner can change it.
	List(ctx context.Context, tx pgx.Tx) (any, error)
}
