//go:build integration

package office_test

import (
	"net/http"
	"regexp"
	"testing"
	"time"

	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/tunis"
)

func adminBody(mobile string, opening int64) map[string]any {
	return map[string]any{"adminName": "Lafayette", "address": "12 Rue de Marseille, Tunis", "governorate": "Tunis",
		"managerName": "Karim Ben Salah", "mobile": mobile, "password": "Bulldog-7392-Kef", "openingFundsMillimes": opening}
}

func playerBody(mobile, dob string, topUp int64) map[string]any {
	return map[string]any{"fullName": "Amira Trabelsi", "dob": dob, "mobile": mobile, "password": "Kennel-1180-Ari", "firstTopUpMillimes": topUp}
}

// adult is a date of birth exactly 18 years before today in Tunis.
func adult() time.Time {
	d := tunis.DayOf(time.Now())
	return time.Date(d.Year-18, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
}

func TestCreateAdminWithOpeningFunds(t *testing.T) {
	w := newWorld(t)
	w.fund(10_000_000, 3_000_000)
	sa := w.as(w.sa1)
	accountsBefore := w.count(`SELECT count(*) FROM accounts`)
	if r := post(sa, "/api/office/admins", adminBody("22 123 456", 3_000_001)); r.Status != http.StatusConflict || r.Code() != "INSUFFICIENT_FUNDS" {
		t.Fatalf("opening funds beyond SA-01's balance: %d %s, want 409 INSUFFICIENT_FUNDS", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM accounts`); n != accountsBefore || w.count(`SELECT count(*) FROM contacts`) != 0 {
		t.Fatal("a refused creation left an account or a contact behind")
	}
	r := post(sa, "/api/office/admins", adminBody("22 123 456", 1_000_000))
	id, _ := r.Body["id"].(string)
	ref, _ := r.Body["ref"].(string)
	if r.Status != http.StatusCreated || !regexp.MustCompile(`^\d{4}$`).MatchString(id) || !regexp.MustCompile(`^TX-\d+$`).MatchString(ref) || r.Body["balanceMillimes"] != float64(2_000_000) {
		t.Fatalf("create admin: %d %s, want 201 {id 0NNN, ref TX-…, balanceMillimes 2000000}", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM accounts a JOIN wallets wl ON wl.account_id = a.id AND wl.kind = 'balance'
		JOIN account_profiles p ON p.account_id = a.id JOIN contacts c ON c.account_id = a.id JOIN credentials cr ON cr.account_id = a.id
		WHERE a.public_id = $1 AND a.parent_id = $2 AND a.role = 'admin' AND wl.balance = 1000000
		AND p.shop_address = '12 Rue de Marseille, Tunis' AND p.manager_name = 'Karim Ben Salah' AND p.governorate = 'Tunis'`, id, w.sa1.ID); n != 1 {
		t.Fatal("the admin, its wallet, profile, contact or credentials are missing")
	}
	if n := w.count(`SELECT count(*) FROM audit_log WHERE action = 'account.create' AND actor_id = $1`, w.sa1.ID); n != 1 {
		t.Fatalf("%d account.create audit rows, want 1", n)
	}
}

func TestCreatePlayerAt18(t *testing.T) {
	w := newWorld(t)
	counter := w.as(w.admin)
	short := adult().AddDate(0, 0, 1).Format(time.DateOnly)
	if r := post(counter, "/api/office/players", playerBody("23 456 789", short, 0)); r.Status != http.StatusBadRequest || fieldErr(r, "dob") != "common.validation.underage" {
		t.Fatalf("one day short of 18: %d %s, want 400 dob underage", r.Status, r.Raw)
	}
	for _, dob := range []string{"", "18/03/2001", "2001-02-30"} {
		if r := post(counter, "/api/office/players", playerBody("23 456 789", dob, 0)); r.Status != http.StatusBadRequest || fieldErr(r, "dob") != "common.validation.dob" {
			t.Errorf("dob %q: %d %s, want 400 dob", dob, r.Status, r.Raw)
		}
	}
	r := post(counter, "/api/office/players", playerBody("23 456 789", adult().Format(time.DateOnly), 0))
	if id, _ := r.Body["id"].(string); r.Status != http.StatusCreated || !regexp.MustCompile(`^P-\d{6}$`).MatchString(id) {
		t.Fatalf("18 today: %d %s, want 201 {id P-NNNNNN}", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM contacts c JOIN accounts a ON a.id = c.account_id WHERE a.public_id = $1 AND c.dob_enc IS NOT NULL AND c.email_enc IS NULL`, r.Body["id"]); n != 1 {
		t.Fatal("the player's sealed date of birth is missing")
	}
	// Task 7.2: a counter-made player has a players row too, with the defaults (no terms record, details open).
	if n := w.count(`SELECT count(*) FROM players p JOIN accounts a ON a.id = p.account_id WHERE a.public_id = $1
		AND p.language = 'fr' AND p.welcome_offer = 'none' AND p.terms_accepted_at IS NULL`, r.Body["id"]); n != 1 {
		t.Error("the player's players row is missing")
	}
}

func TestMobileUnique(t *testing.T) {
	w := newWorld(t)
	counter := w.as(w.admin)
	if r := post(counter, "/api/office/players", playerBody("24 000 111", adult().Format(time.DateOnly), 0)); r.Status != http.StatusCreated {
		t.Fatalf("first player: %d %s", r.Status, r.Raw)
	}
	// The same number written another way is the same mobile.
	if r := post(counter, "/api/office/players", playerBody("+216 24-000-111", adult().Format(time.DateOnly), 0)); r.Status != http.StatusBadRequest || fieldErr(r, "mobile") != "common.validation.mobileTaken" {
		t.Fatalf("taken mobile: %d %s, want 400 mobile mobileTaken", r.Status, r.Raw)
	}
	if r := post(counter, "/api/office/players", playerBody("1234", adult().Format(time.DateOnly), 0)); r.Status != http.StatusBadRequest || fieldErr(r, "mobile") != "common.validation.mobile" {
		t.Fatalf("bad mobile: %d %s, want 400 mobile", r.Status, r.Raw)
	}
}

func TestNoIDFields(t *testing.T) {
	w := newWorld(t)
	body := playerBody("25 000 222", adult().Format(time.DateOnly), 0)
	body["idNumber"] = "09876543"
	if r := post(w.as(w.admin), "/api/office/players", body); r.Status != http.StatusBadRequest || r.Code() != "VALIDATION" {
		t.Fatalf("payload with idNumber: %d %s, want 400 VALIDATION", r.Status, r.Raw)
	}
	if w.count(`SELECT count(*) FROM accounts WHERE role = 'player'`) != 1 {
		t.Fatal("a player was created from a payload with an ID number")
	}
}

func TestPasswordMin8(t *testing.T) {
	w := newWorld(t)
	body := playerBody("26 000 333", adult().Format(time.DateOnly), 0)
	body["password"] = "Kef-739"
	if r := post(w.as(w.admin), "/api/office/players", body); r.Status != http.StatusBadRequest || fieldErr(r, "password") != "common.validation.passwordShort" {
		t.Fatalf("7-character password: %d %s, want 400 password passwordShort", r.Status, r.Raw)
	}
}

func TestFirstTopUpOptional(t *testing.T) {
	w := newWorld(t)
	w.fund(10_000_000, 3_000_000)
	if r := post(w.as(w.sa1), "/api/office/transfers", map[string]any{"toId": w.admin.PublicID, "amountMillimes": 1_000_000, "note": ""}); r.Status != http.StatusCreated {
		t.Fatalf("float the counter: %d %s", r.Status, r.Raw)
	}
	counter := w.as(w.admin)
	txns := w.count(`SELECT count(*) FROM ledger_txns`)
	r := post(counter, "/api/office/players", playerBody("27 000 444", adult().Format(time.DateOnly), 0))
	if r.Status != http.StatusCreated || r.Body["ref"] != nil || w.count(`SELECT count(*) FROM ledger_txns`) != txns {
		t.Fatalf("no first top-up: %d %s, want 201 with no ref and no transaction", r.Status, r.Raw)
	}
	r = post(counter, "/api/office/players", playerBody("27 000 555", adult().Format(time.DateOnly), 250_000))
	ref, _ := r.Body["ref"].(string)
	if r.Status != http.StatusCreated || !regexp.MustCompile(`^TP-\d+$`).MatchString(ref) || r.Body["balanceMillimes"] != float64(750_000) {
		t.Fatalf("first top-up: %d %s, want 201 {ref TP-…, balanceMillimes 750000}", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM wallets wl JOIN accounts a ON a.id = wl.account_id WHERE a.public_id = $1 AND wl.kind = 'cash' AND wl.balance = 250000`, r.Body["id"]); n != 1 {
		t.Fatal("the first top-up isn't on the player's cash wallet")
	}
	// Cash taken at the desk (plan Task 6.3, spec §5.6): today's drawer counts the first top-up too.
	if n := w.count(`SELECT count(*) FROM drawer_days WHERE counter_id = $1 AND taken = 250000`, w.admin.ID); n != 1 {
		t.Fatal("the first top-up isn't in the counter's drawer")
	}
	if r := post(counter, "/api/office/players", playerBody("27 000 666", adult().Format(time.DateOnly), -1)); r.Status != http.StatusBadRequest {
		t.Fatalf("negative top-up: %d, want 400", r.Status)
	}
}

func TestCreateRoleChecks(t *testing.T) {
	w := newWorld(t)
	if r := post(w.as(w.admin), "/api/office/admins", adminBody("28 000 777", 0)); r.Status != http.StatusForbidden {
		t.Errorf("admin creates an admin: %d, want 403", r.Status)
	}
	if r := post(w.as(w.sa1), "/api/office/super-admins", map[string]any{"name": "Cap Bon", "region": "Nabeul", "mobile": "28 000 888", "password": "Pack-4410-Rue", "openingFundsMillimes": 0}); r.Status != http.StatusForbidden {
		t.Errorf("super admin creates a super admin: %d, want 403", r.Status)
	}
	if r := post(w.as(w.owner), "/api/office/players", playerBody("28 000 999", adult().Format(time.DateOnly), 0)); r.Status != http.StatusForbidden {
		t.Errorf("owner creates a player: %d, want 403", r.Status)
	}
	r := post(w.as(w.owner), "/api/office/super-admins", map[string]any{"name": "Cap Bon", "region": "Nabeul", "mobile": "28 000 888", "password": "Pack-4410-Rue", "openingFundsMillimes": 0})
	if id, _ := r.Body["id"].(string); r.Status != http.StatusCreated || !regexp.MustCompile(`^SA-\d{2,}$`).MatchString(id) {
		t.Fatalf("owner creates a super admin: %d %s, want 201 {id SA-NN}", r.Status, r.Raw)
	}
	if n := w.count(`SELECT count(*) FROM account_profiles p JOIN accounts a ON a.id = p.account_id WHERE a.public_id = $1 AND p.region = 'Nabeul'`, r.Body["id"]); n != 1 {
		t.Fatal("the super admin's region is missing")
	}
}

// fieldErr is the error key of one field in a VALIDATION answer.
func fieldErr(r authtest.Reply, field string) string {
	f, _ := details(r)["fields"].(map[string]any)
	s, _ := f[field].(string)
	return s
}
