package office

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/settings"
	"soussabet/backend/internal/tunis"
)

func settingsBody(s settings.Settings) map[string]any {
	return map[string]any{"settings": s, "placeholders": append([]string{}, settings.Placeholders(s)...)}
}

// getSettings is GET /api/office/settings (owner): the settings in force and which are still placeholders.
func (s *Service) getSettings(w http.ResponseWriter, r *http.Request) {
	set, err := settings.Get(r.Context(), s.Pool)
	if err != nil {
		internal(w, err)
		return
	}
	writeJSON(w, settingsBody(set))
}

// putSettings is PUT /api/office/settings (owner): the whole settings document; each changed section is versioned,
// kept in settings_history and audited (settings.Update). A null value stays a placeholder.
func (s *Service) putSettings(w http.ResponseWriter, r *http.Request) {
	var next settings.Settings
	if !readJSON(w, r, &next) {
		return
	}
	actor, _ := auth.ActorFrom(r.Context())
	s.plainTx(w, r, func(tx pgx.Tx) (int, any, error) {
		// The RTP section is the RTP page's (its routes check 2-step approval): kept as saved, read under the lock.
		if _, err := settings.New(tx).LockSections(r.Context()); err != nil {
			return 0, nil, err
		}
		was, err := settings.Get(r.Context(), tx)
		if err != nil {
			return 0, nil, err
		}
		next.RTP = was.RTP
		if err = validateSettings(next); err != nil {
			return 0, nil, err
		}
		saved, err := settings.Update(r.Context(), tx, actor.AccountID, httpx.ClientIP(r), next)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusOK, settingsBody(saved), nil
	})
}

// checks collects the first failing rule of a settings document.
type checks struct{ err error }

func (c *checks) need(ok bool, field string) {
	if c.err == nil && !ok {
		c.err = invalid(field, "common.validation.range")
	}
}

func between(v *int, lo, hi int) bool { return v == nil || (*v >= lo && *v <= hi) }

func validateSettings(s settings.Settings) error {
	var c checks
	c.need(s.SignIn.SecondDevice == "refuse" || s.SignIn.SecondDevice == "kick", "signIn.secondDevice")
	c.need(s.Counters.DailyCashOutLimit == nil || *s.Counters.DailyCashOutLimit > 0, "counters.dailyCashOutLimitMillimes")
	c.need(between(s.Counters.CodeValidHours, 1, 72), "counters.codeValidHours")
	c.need(between(s.Cashback.RateBP, 0, 10_000), "cashback.rateBP")
	if s.Cashback.PayoutAt != nil {
		_, err := tunis.At(tunis.Day{Year: 2000, Month: 1, Day: 1}, *s.Cashback.PayoutAt)
		c.need(err == nil, "cashback.payoutAt")
	}
	known, seen := map[string]bool{"sports": true, "casino": true, "liveCasino": true}, map[string]bool{}
	for _, p := range s.Cashback.Products {
		c.need(known[p] && !seen[p], "cashback.products")
		seen[p] = true
	}
	c.need(s.Betting.MaxStake == nil || *s.Betting.MaxStake > 0, "betting.maxStakeMillimes")
	c.need(s.Betting.MaxPayout == nil || *s.Betting.MaxPayout > 0, "betting.maxPayoutMillimes")
	c.need(between(s.Betting.LiveDelaySeconds, 0, 60), "betting.liveDelaySeconds")
	c.need(between(s.Betting.CashOutMarginBP, 0, 10_000), "betting.cashOutMarginBP")
	c.need(s.SMS.PerMobilePerDay == nil || *s.SMS.PerMobilePerDay > 0, "sms.perMobilePerDay")
	c.need(s.SMS.PerIPPerDay == nil || *s.SMS.PerIPPerDay > 0, "sms.perIpPerDay")
	c.need(s.PasswordReset.Mode == nil || *s.PasswordReset.Mode == "auto" || *s.PasswordReset.Mode == "queue", "passwordReset.mode")
	for _, b := range s.Promos.Terms {
		c.need(b.MatchBP > 0 && b.MaxMillimes > 0 && b.MinDepositMillimes >= 0 && b.WageringX >= 0 && b.WageringX <= 100, "promos.terms")
	}
	if c.err != nil {
		return c.err
	}
	return validateRTP(s.RTP)
}
