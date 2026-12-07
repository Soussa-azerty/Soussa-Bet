//go:build integration

package office_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/db"
)

func validSettings() map[string]any {
	return map[string]any{
		"signIn":        map[string]any{"oneDevice": true, "oneIp": true, "secondDevice": "refuse"},
		"counters":      map[string]any{"dailyCashOutLimitMillimes": 2_000_000, "codeValidHours": 24},
		"cashback":      map[string]any{"rateBP": 1000, "payoutAt": "09:00", "products": []string{"sports", "casino"}},
		"betting":       map[string]any{"maxStakeMillimes": nil, "maxPayoutMillimes": nil, "liveDelaySeconds": nil, "cashOutMarginBP": nil},
		"sms":           map[string]any{"perMobilePerDay": nil, "perIpPerDay": nil},
		"passwordReset": map[string]any{"mode": "queue"},
		"rtp":           map[string]any{"floorBP": 9200, "ceilingBP": 9800},
	}
}

func TestSettingsOwnerOnly(t *testing.T) {
	w := newWorld(t)
	if r := get(w.as(w.sa1), "/api/office/settings"); r.Status != http.StatusForbidden {
		t.Fatalf("super admin reads settings: %d, want 403", r.Status)
	}
	if r := w.as(w.sa1).Do(http.MethodPut, "/api/office/settings", validSettings(), ""); r.Status != http.StatusForbidden {
		t.Fatalf("super admin writes settings: %d, want 403", r.Status)
	}
	r := get(w.as(w.owner), "/api/office/settings")
	if ph, _ := r.Body["placeholders"].([]any); r.Status != http.StatusOK || len(ph) == 0 || r.Body["settings"] == nil {
		t.Fatalf("owner reads settings: %d %s", r.Status, r.Raw)
	}
}

func TestSettingsValidation(t *testing.T) {
	w := newWorld(t)
	owner := w.as(w.owner)
	set := func(section, field string, v any) map[string]any {
		s := validSettings()
		s[section].(map[string]any)[field] = v
		return s
	}
	for _, c := range []struct {
		body  map[string]any
		field string
	}{
		{set("cashback", "rateBP", 10_001), "cashback.rateBP"},
		{set("cashback", "rateBP", -1), "cashback.rateBP"},
		{set("cashback", "payoutAt", "25:00"), "cashback.payoutAt"},
		{set("cashback", "payoutAt", "9h"), "cashback.payoutAt"},
		{set("cashback", "products", []string{"lottery"}), "cashback.products"},
		{set("cashback", "products", []string{"virtuals"}), "cashback.products"}, // removed in M10
		{set("counters", "codeValidHours", 0), "counters.codeValidHours"},
		{set("counters", "codeValidHours", 73), "counters.codeValidHours"},
		{set("counters", "dailyCashOutLimitMillimes", 0), "counters.dailyCashOutLimitMillimes"},
		{set("signIn", "secondDevice", "maybe"), "signIn.secondDevice"},
		{set("passwordReset", "mode", "sometimes"), "passwordReset.mode"},
	} {
		r := owner.Do(http.MethodPut, "/api/office/settings", c.body, "")
		if r.Status != http.StatusBadRequest || fieldErr(r, c.field) == "" {
			t.Errorf("%s: %d %s, want 400 on %s", c.field, r.Status, r.Raw, c.field)
		}
	}
	r := owner.Do(http.MethodPut, "/api/office/settings", validSettings(), "")
	saved, _ := r.Body["settings"].(map[string]any)
	cb, _ := saved["cashback"].(map[string]any)
	if r.Status != http.StatusOK || cb["rateBP"] != float64(1000) || cb["payoutAt"] != "09:00" {
		t.Fatalf("valid settings: %d %s", r.Status, r.Raw)
	}
	again := get(owner, "/api/office/settings")
	if s, _ := again.Body["settings"].(map[string]any); s["counters"].(map[string]any)["codeValidHours"] != float64(24) {
		t.Fatalf("read back: %s", again.Raw)
	}
}

func TestSettingsChangeAudited(t *testing.T) {
	w := newWorld(t)
	owner := w.as(w.owner)
	if r := owner.Do(http.MethodPut, "/api/office/settings", validSettings(), ""); r.Status != http.StatusOK {
		t.Fatal(r.Raw)
	}
	before := w.count(`SELECT count(*) FROM audit_log WHERE action = 'settings.update'`)
	body := validSettings()
	body["cashback"].(map[string]any)["rateBP"] = 1500
	if r := owner.Do(http.MethodPut, "/api/office/settings", body, ""); r.Status != http.StatusOK {
		t.Fatal(r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM audit_log WHERE action = 'settings.update'`) - before; n != 1 {
		t.Fatalf("%d audit rows for one changed section, want 1", n)
	}
	if n := w.count(`SELECT count(*) FROM settings_history WHERE key = 'cashback'`); n != 2 {
		t.Fatalf("%d cashback history rows, want 2 (first save and the change)", n)
	}
}

func TestRTPWithinGuardrails(t *testing.T) {
	w := newWorld(t)
	owner := w.as(w.owner)
	ok := map[string]any{"floorBP": 9200, "ceilingBP": 9800, "targetBP": 9600, "cooldownMinutes": 10, "overrides": map[string]int{"crash-royale": 9750}}
	r := owner.Do(http.MethodPut, "/api/office/rtp", ok, "")
	if r.Status != http.StatusOK || r.Body["targetBP"] != float64(9600) {
		t.Fatalf("valid RTP: %d %s", r.Status, r.Raw)
	}
	if g := get(owner, "/api/office/rtp"); g.Body["ceilingBP"] != float64(9800) {
		t.Fatalf("read back: %s", g.Raw)
	}
	for name, change := range map[string]map[string]any{
		"override above the ceiling": {"overrides": map[string]int{"crash-royale": 9900}},
		"override below the floor":   {"overrides": map[string]int{"crash-royale": 9100}},
		"target outside":             {"targetBP": 9850},
		"floor at the ceiling":       {"floorBP": 9800},
		"floor under 80%":            {"floorBP": 7900},
		"ceiling over 99%":           {"ceilingBP": 9950},
		"no cooldown":                {"cooldownMinutes": 0},
	} {
		body := map[string]any{}
		for k, v := range ok {
			body[k] = v
		}
		for k, v := range change {
			body[k] = v
		}
		if r := owner.Do(http.MethodPut, "/api/office/rtp", body, ""); r.Status != http.StatusBadRequest || r.Code() != "VALIDATION" {
			t.Errorf("%s: %d %s, want 400 VALIDATION", name, r.Status, r.Raw)
		}
	}
	if r := w.as(w.sa1).Do(http.MethodPut, "/api/office/rtp", ok, ""); r.Status != http.StatusForbidden {
		t.Fatalf("super admin sets RTP: %d, want 403", r.Status)
	}
}

// TestRTPHistory: the RTP page's change log is the section's saves (settings_history), newest first, each with the
// values before and after it; GET and PUT answer with it.
func TestRTPHistory(t *testing.T) {
	w := newWorld(t)
	owner := w.as(w.owner)
	first := map[string]any{"floorBP": 9200, "ceilingBP": 9800, "targetBP": 9600, "cooldownMinutes": 10, "overrides": map[string]int{"crash-royale": 9750}}
	if r := owner.Do(http.MethodPut, "/api/office/rtp", first, ""); r.Status != http.StatusOK {
		t.Fatalf("first save: %d %s", r.Status, r.Raw)
	}
	second := map[string]any{"floorBP": 9200, "ceilingBP": 9800, "targetBP": 9500, "cooldownMinutes": 10}
	saved := owner.Do(http.MethodPut, "/api/office/rtp", second, "")
	if saved.Status != http.StatusOK {
		t.Fatalf("second save: %d %s", saved.Status, saved.Raw)
	}
	read := get(owner, "/api/office/rtp")
	for name, body := range map[string]map[string]any{"PUT": saved.Body, "GET": read.Body} {
		history, _ := body["history"].([]any)
		if len(history) != 2 {
			t.Fatalf("%s history = %v, want the two saves", name, body["history"])
		}
		latest, earlier := history[0].(map[string]any), history[1].(map[string]any)
		before, after := latest["before"].(map[string]any), latest["after"].(map[string]any)
		overrides, _ := before["overrides"].(map[string]any)
		if latest["version"].(float64) <= earlier["version"].(float64) || latest["at"] == nil ||
			before["targetBP"] != float64(9600) || after["targetBP"] != float64(9500) ||
			overrides["crash-royale"] != float64(9750) || after["overrides"] != nil {
			t.Fatalf("%s latest save = %v, want 96 %% → 95 %% and crash-royale's choice dropped", name, latest)
		}
	}
}

// TestRTPTwoStep: with 2-step approval on, an RTP save needs the owner's authenticator code (turning it off too);
// turning it on needs none, and a save that leaves twoStep out keeps it.
func TestRTPTwoStep(t *testing.T) {
	w := newWorld(t)
	owner := w.as(w.owner)
	body := func(extra map[string]any) map[string]any {
		b := map[string]any{"floorBP": 9200, "ceilingBP": 9800, "targetBP": 9600, "cooldownMinutes": 10}
		for k, v := range extra {
			b[k] = v
		}
		return b
	}
	put := func(extra map[string]any) authtest.Reply {
		return owner.Do(http.MethodPut, "/api/office/rtp", body(extra), "")
	}
	if r := put(map[string]any{"twoStep": true}); r.Status != http.StatusOK || r.Body["twoStep"] != true {
		t.Fatalf("turning 2-step on: %d %s", r.Status, r.Raw)
	}
	for name, extra := range map[string]map[string]any{
		"no code":      {"targetBP": 9500},
		"wrong code":   {"targetBP": 9500, "totpCode": "000000"},
		"off, no code": {"twoStep": false},
	} {
		if r := put(extra); r.Status != http.StatusForbidden || details(r)["reason"] != "TOTP_INVALID" {
			t.Errorf("%s: %d %s, want 403 TOTP_INVALID", name, r.Status, r.Raw)
		}
	}
	if g := get(owner, "/api/office/rtp"); g.Body["targetBP"] != float64(9600) || g.Body["twoStep"] != true {
		t.Fatalf("a refused save changed RTP: %s", g.Raw)
	}
	if r := put(map[string]any{"targetBP": 9500, "totpCode": demoTOTP}); r.Status != http.StatusOK || r.Body["targetBP"] != float64(9500) || r.Body["twoStep"] != true {
		t.Fatalf("save with the code, twoStep left out: %d %s, want 95 %% and 2-step still on", r.Status, r.Raw)
	}
	if r := put(map[string]any{"twoStep": false, "totpCode": demoTOTP}); r.Status != http.StatusOK || r.Body["twoStep"] == true {
		t.Fatalf("turning 2-step off with the code: %d %s", r.Status, r.Raw)
	}
	if r := put(map[string]any{"targetBP": 9400}); r.Status != http.StatusOK {
		t.Fatalf("2-step off, no code: %d %s", r.Status, r.Raw)
	}
}

// TestSettingsSaveKeepsRTP: the RTP section is the RTP page's (its routes check 2-step); the settings save leaves it
// as it is, so it can't switch 2-step off or write back a stale target.
func TestSettingsSaveKeepsRTP(t *testing.T) {
	w := newWorld(t)
	owner := w.as(w.owner)
	rtp := map[string]any{"floorBP": 9300, "ceilingBP": 9800, "targetBP": 9600, "cooldownMinutes": 10, "twoStep": true}
	if r := owner.Do(http.MethodPut, "/api/office/rtp", rtp, ""); r.Status != http.StatusOK {
		t.Fatalf("RTP save: %d %s", r.Status, r.Raw)
	}
	if r := owner.Do(http.MethodPut, "/api/office/settings", validSettings(), ""); r.Status != http.StatusOK {
		t.Fatalf("settings save: %d %s", r.Status, r.Raw)
	}
	if g := get(owner, "/api/office/rtp"); g.Body["floorBP"] != float64(9300) || g.Body["targetBP"] != float64(9600) || g.Body["twoStep"] != true {
		t.Fatalf("the settings save changed RTP: %s", g.Raw)
	}
}

func TestOwnerPasswordNeedsCurrentAndTOTP(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	if err := db.WithTx(ctx, w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		return w.auth.SetLogin(ctx, tx, w.owner.ID, "20 000 001", "Carthage-2026-Owner", false)
	}); err != nil {
		t.Fatal(err)
	}
	owner := w.as(w.owner)
	try := func(current, next, code string) int {
		r := owner.Do(http.MethodPost, "/api/office/me/password", map[string]any{"current": current, "next": next, "totpCode": code}, "")
		return r.Status
	}
	if s := try("wrong-password", "Medina-5521-Sfax", demoTOTP); s != http.StatusBadRequest {
		t.Fatalf("wrong current password: %d, want 400", s)
	}
	if s := try("Carthage-2026-Owner", "Medina-5521-Sfax", "000000"); s != http.StatusForbidden {
		t.Fatalf("wrong authenticator code: %d, want 403", s)
	}
	if s := try("Carthage-2026-Owner", "short", demoTOTP); s != http.StatusBadRequest {
		t.Fatalf("7-character password: %d, want 400", s)
	}
	if s := try("Carthage-2026-Owner", "Medina-5521-Sfax", demoTOTP); s != http.StatusOK {
		t.Fatalf("right current password and code: %d, want 200", s)
	}
	if s := try("Carthage-2026-Owner", "Harbour-1000-Tun", demoTOTP); s != http.StatusBadRequest {
		t.Fatalf("the old password still works: %d, want 400", s)
	}
	if n := w.count(`SELECT count(*) FROM audit_log WHERE action = 'password.change' AND actor_id = $1`, w.owner.ID); n != 1 {
		t.Fatalf("%d password.change audit rows, want 1", n)
	}
	if r := w.as(w.sa1).Do(http.MethodPost, "/api/office/me/password", map[string]any{"current": "x", "next": "Medina-5521-Sfax", "totpCode": demoTOTP}, ""); r.Status != http.StatusForbidden {
		t.Fatalf("super admin uses the owner's screen: %d, want 403", r.Status)
	}
}
