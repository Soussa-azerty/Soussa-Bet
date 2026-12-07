package settings_test

import (
	"slices"
	"testing"

	"soussabet/backend/internal/money"
	"soussabet/backend/internal/settings"
)

// complete is the defaults with every placeholder decided (test values, not business values). It has no bonus terms:
// no offer gives a bonus for now (user, 2026-12-07).
func complete() settings.Settings {
	s := settings.Defaults()
	limit, stake, payout := money.Millimes(2_000_000), money.Millimes(500_000), money.Millimes(50_000_000)
	hours, rate, delay, margin, perMobile, perIP, floor, ceiling := 48, 1000, 5, 500, 10, 50, 9000, 9700
	at, mode := "02:00", "queue"
	s.Counters = settings.Counters{DailyCashOutLimit: &limit, CodeValidHours: &hours}
	s.Cashback.RateBP, s.Cashback.PayoutAt = &rate, &at
	s.Betting = settings.Betting{MaxStake: &stake, MaxPayout: &payout, LiveDelaySeconds: &delay, CashOutMarginBP: &margin}
	s.SMS = settings.SMS{PerMobilePerDay: &perMobile, PerIPPerDay: &perIP}
	s.PasswordReset.Mode = &mode
	s.RTP = settings.RTP{FloorBP: &floor, CeilingBP: &ceiling}
	return s
}

func TestDefaultsAreBriefDefaults(t *testing.T) {
	s := settings.Defaults()
	if !s.SignIn.OneDevice || s.SignIn.OneIP || s.SignIn.SecondDevice != "kick" {
		t.Fatalf("sign-in defaults = %+v, want one device, any IP, a second device signs the first out (after an SMS code)", s.SignIn)
	}
	if !slices.Equal(s.Cashback.Products, []string{"sports", "casino", "liveCasino"}) {
		t.Fatalf("cashback products = %v, want every product (the design's chips are all ticked)", s.Cashback.Products)
	}
	if s.Cashback.RateBP == nil || *s.Cashback.RateBP != 1000 {
		t.Fatalf("cashback rate = %v, want 1000 (10 %%, as the player site says)", s.Cashback.RateBP)
	}
	if s.SMS.PerIPPerDay == nil || *s.SMS.PerIPPerDay != 1000 {
		t.Fatalf("SMS per IP per day = %v, want 1000 (many players share a café's or a carrier's IP)", s.SMS.PerIPPerDay)
	}
}

func TestPlaceholdersListed(t *testing.T) {
	got := settings.Placeholders(settings.Defaults())
	for _, key := range []string{"cashback.payoutAt", "counters.dailyCashOutLimit", "counters.codeValidHours",
		"betting.maxStake", "passwordReset.mode", "sms.perMobilePerDay"} {
		if !slices.Contains(got, key) {
			t.Errorf("placeholders %v miss %s", got, key)
		}
	}
	if slices.Contains(got, "signIn.oneDevice") {
		t.Error("a setting with a brief default is listed as a placeholder")
	}
	if left := settings.Placeholders(complete()); len(left) != 0 {
		t.Fatalf("a complete settings value still lists %v", left)
	}
}
