package settings

import "soussabet/backend/internal/money"

// Settings are the owner's settings (spec §5.16). A nil pointer is a value the business hasn't decided yet (a
// [PLACEHOLDER] in the designs): Placeholders lists them, and production isn't ready until there are none.
type Settings struct {
	SignIn        SignIn        `json:"signIn"`
	Counters      Counters      `json:"counters"`
	Cashback      Cashback      `json:"cashback"`
	Betting       Betting       `json:"betting"`
	SMS           SMS           `json:"sms"`
	PasswordReset PasswordReset `json:"passwordReset"`
	RTP           RTP           `json:"rtp"`
	Promos        Promos        `json:"promos"`
}

// Promos: the bonus terms of each offer that grants bonus money, by promotion key (O12). An offer with no terms grants
// nothing; a grant keeps the terms it was given on.
type Promos struct {
	Terms map[string]BonusTerms `json:"terms"`
}

// BonusTerms: a deposit of at least MinDepositMillimes gets ⌊deposit × MatchBP ÷ 10 000⌋ of bonus, at most
// MaxMillimes, which turns into cash once the player has staked WageringX times the bonus.
type BonusTerms struct {
	MatchBP            int            `json:"matchBP"`
	MaxMillimes        money.Millimes `json:"maxMillimes"`
	MinDepositMillimes money.Millimes `json:"minDepositMillimes"`
	WageringX          int            `json:"wageringX"`
}

type SignIn struct {
	OneDevice    bool   `json:"oneDevice"`
	OneIP        bool   `json:"oneIp"`
	SecondDevice string `json:"secondDevice"` // refuse | kick (sign the first device out after an SMS code)
}

type Counters struct {
	DailyCashOutLimit *money.Millimes `json:"dailyCashOutLimitMillimes"`
	CodeValidHours    *int            `json:"codeValidHours"`
}

type Cashback struct {
	RateBP   *int     `json:"rateBP"`
	PayoutAt *string  `json:"payoutAt"` // HH:MM in Tunis
	Products []string `json:"products"`
}

type Betting struct {
	MaxStake         *money.Millimes `json:"maxStakeMillimes"`
	MaxPayout        *money.Millimes `json:"maxPayoutMillimes"`
	LiveDelaySeconds *int            `json:"liveDelaySeconds"`
	CashOutMarginBP  *int            `json:"cashOutMarginBP"`
}

type SMS struct {
	PerMobilePerDay *int `json:"perMobilePerDay"`
	PerIPPerDay     *int `json:"perIpPerDay"`
}

type PasswordReset struct {
	Mode *string `json:"mode"` // auto | queue (open decision O6; unset behaves as queue)
}

// RTP: the guardrails (floor, ceiling), the network-wide target, how long a change waits before it applies, and
// per-game targets; every target sits inside the guardrails. Pushed to the aggregator in Task 10.6.
type RTP struct {
	FloorBP         *int           `json:"floorBP"`
	CeilingBP       *int           `json:"ceilingBP"`
	TargetBP        *int           `json:"targetBP,omitempty"`
	CooldownMinutes *int           `json:"cooldownMinutes,omitempty"`
	Overrides       map[string]int `json:"overrides,omitempty"` // game ID → target, basis points
	// The per-player RTP report's flags (casino extras, piece 4): a player's real return below min or above max, in
	// basis points. Only PUT /api/office/rtp/player-flags sets them; the RTP page's main save keeps them.
	PlayerMinBP *int `json:"playerMinBP,omitempty"`
	PlayerMaxBP *int `json:"playerMaxBP,omitempty"`
	// TwoStep: an RTP save needs the owner's authenticator code while it's on (off until the owner turns it on).
	TwoStep *bool `json:"twoStep,omitempty"`
}

// Defaults are the brief's values and the user's later decisions; everything still open is a placeholder.
func Defaults() Settings {
	cashbackRate := 1000 // user, 2026-12-07: 10 %, as the player site's texts say (frontend/src/i18n)
	smsPerIP := 1000     // user, 2026-12-07: many players share a café's or a carrier's IP
	return Settings{
		// User, 2026-11-26: the newest sign-in wins, after an SMS code; 2026-12-07: any IP, mobile networks change them often.
		SignIn:   SignIn{OneDevice: true, OneIP: false, SecondDevice: "kick"},
		Cashback: Cashback{RateBP: &cashbackRate, Products: []string{"sports", "casino", "liveCasino"}},
		SMS:      SMS{PerIPPerDay: &smsPerIP},
	}
}

// Placeholders lists the settings still waiting for a decision, as section.field. Bonus terms aren't among them: no offer
// gives a bonus for now (user, 2026-12-07), and one without terms grants nothing.
func Placeholders(s Settings) []string {
	var keys []string
	for _, p := range []struct {
		key   string
		unset bool
	}{
		{"counters.dailyCashOutLimit", s.Counters.DailyCashOutLimit == nil},
		{"counters.codeValidHours", s.Counters.CodeValidHours == nil},
		{"cashback.rate", s.Cashback.RateBP == nil},
		{"cashback.payoutAt", s.Cashback.PayoutAt == nil},
		{"betting.maxStake", s.Betting.MaxStake == nil},
		{"betting.maxPayout", s.Betting.MaxPayout == nil},
		{"betting.liveDelaySeconds", s.Betting.LiveDelaySeconds == nil},
		{"betting.cashOutMargin", s.Betting.CashOutMarginBP == nil},
		{"sms.perMobilePerDay", s.SMS.PerMobilePerDay == nil},
		{"sms.perIpPerDay", s.SMS.PerIPPerDay == nil},
		{"passwordReset.mode", s.PasswordReset.Mode == nil},
		{"rtp.floor", s.RTP.FloorBP == nil},
		{"rtp.ceiling", s.RTP.CeilingBP == nil},
	} {
		if p.unset {
			keys = append(keys, p.key)
		}
	}
	return keys
}
