//go:build integration

package office_test

import (
	"context"
	"net/http"
	"testing"
	"time"
	"uuid"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/reports"
)

// contract checks real answers against backend/api/openapi.yaml, the file the frontend's schemas and mocks follow.
type contract struct {
	t   *testing.T
	doc *openapi3.T
}

func newContract(t *testing.T) contract {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return contract{t, doc}
}

// check: r is the documented answer of method path (the openapi template, e.g. /office/accounts/{id}).
func (c contract) check(method, path string, r authtest.Reply) {
	c.t.Helper()
	item := c.doc.Paths.Value(path)
	if item == nil {
		c.t.Errorf("%s %s isn't in openapi.yaml", method, path)
		return
	}
	resp := item.GetOperation(method).Responses.Status(r.Status)
	if resp == nil {
		c.t.Errorf("%s %s answered %d, which openapi.yaml doesn't list: %s", method, path, r.Status, r.Raw)
		return
	}
	media := resp.Value.Content.Get("application/json")
	if media == nil || media.Schema == nil {
		c.t.Errorf("%s %s %d has no JSON schema", method, path, r.Status)
		return
	}
	if err := media.Schema.Value.VisitJSON(r.Body); err != nil {
		c.t.Errorf("%s %s %d doesn't match openapi.yaml: %v\n%s", method, path, r.Status, err, r.Raw)
	}
}

func TestOfficeAnswersMatchContract(t *testing.T) {
	w := newWorld(t)
	c := newContract(t)
	owner, sa, counter := w.as(w.owner), w.as(w.sa1), w.as(w.admin)
	do := func(b *authtest.Browser, method, url, template string, body any, idem bool) authtest.Reply {
		key := ""
		if idem {
			key = uuid.New().String()
		}
		r := b.Do(method, url, body, key)
		c.check(method, template, r)
		return r
	}
	post := func(b *authtest.Browser, url, template string, body any) {
		do(b, http.MethodPost, url, template, body, true)
	}

	post(owner, "/api/office/reserve/additions", "/office/reserve/additions", map[string]any{"amountMillimes": 9_000_000, "totpCode": demoTOTP})
	post(owner, "/api/office/reserve/additions", "/office/reserve/additions", map[string]any{"amountMillimes": 0, "totpCode": demoTOTP})
	post(owner, "/api/office/transfers", "/office/transfers", map[string]any{"toId": w.sa1.PublicID, "amountMillimes": 3_000_000, "note": "float"})
	post(owner, "/api/office/transfers", "/office/transfers", map[string]any{"toId": w.sa1.PublicID, "amountMillimes": 99_000_000, "note": ""})
	post(owner, "/api/office/transfers/take-back", "/office/transfers/take-back", map[string]any{"fromId": w.sa1.PublicID, "amountMillimes": 500_000})
	ask := do(sa, http.MethodPost, "/api/office/funds-requests", "/office/funds-requests", map[string]any{"amountMillimes": 400_000, "note": "derby"}, false)
	do(owner, http.MethodGet, "/api/office/send-context", "/office/send-context", nil, false)
	do(owner, http.MethodGet, "/api/office/recipients?q=yas", "/office/recipients", nil, false)
	do(owner, http.MethodGet, "/api/office/recipients?q=y", "/office/recipients", nil, false)
	ref, _ := ask.Body["ref"].(string)
	post(owner, "/api/office/funds-requests/"+ref+"/fill", "/office/funds-requests/{ref}/fill", nil)
	do(owner, http.MethodPost, "/api/office/funds-requests/"+ref+"/decline", "/office/funds-requests/{ref}/decline", nil, false)
	ask2 := do(sa, http.MethodPost, "/api/office/funds-requests", "/office/funds-requests", map[string]any{"amountMillimes": 100_000, "note": ""}, false)
	do(owner, http.MethodPost, "/api/office/funds-requests/"+ask2.Body["ref"].(string)+"/decline", "/office/funds-requests/{ref}/decline", nil, false)

	post(owner, "/api/office/super-admins", "/office/super-admins", map[string]any{"name": "Cap Bon", "region": "Nabeul", "mobile": "28 000 888", "password": "Pack-4410-Rue", "openingFundsMillimes": 0})
	post(sa, "/api/office/admins", "/office/admins", adminBody("29 100 200", 200_000))
	post(sa, "/api/office/admins", "/office/admins", adminBody("29 100 200", 0)) // mobile taken: 400
	post(counter, "/api/office/players", "/office/players", playerBody("23 456 789", adult().Format(time.DateOnly), 0))

	do(owner, http.MethodGet, "/api/office/network", "/office/network", nil, false)
	do(owner, http.MethodGet, "/api/office/accounts?limit=2", "/office/accounts", nil, false)
	do(owner, http.MethodGet, "/api/office/accounts?role=boss", "/office/accounts", nil, false)
	do(owner, http.MethodGet, "/api/office/accounts/"+w.admin.PublicID, "/office/accounts/{id}", nil, false)
	do(sa, http.MethodGet, "/api/office/accounts/"+w.sa2.PublicID, "/office/accounts/{id}", nil, false)
	do(owner, http.MethodPost, "/api/office/accounts/"+w.player.PublicID+"/sign-out", "/office/accounts/{id}/sign-out", nil, false)
	do(sa, http.MethodPost, "/api/office/accounts/"+w.admin.PublicID+"/pause", "/office/accounts/{id}/pause", nil, false)
	do(sa, http.MethodPost, "/api/office/accounts/"+w.admin.PublicID+"/resume", "/office/accounts/{id}/resume", nil, false)
	do(sa, http.MethodPost, "/api/office/accounts/"+w.player.PublicID+"/pause", "/office/accounts/{id}/pause", nil, false)

	w.exec(`INSERT INTO sign_in_events (ref, account_id, ip, result) VALUES ('SI-' || nextval('ref_si'), $1, '41.226.1.77', 'device_in_use')`, w.player.ID)
	w.exec(`INSERT INTO password_reset_requests (ref, kind, account_id, status, handled_by) VALUES ('PW-' || nextval('ref_pw'), 'staff', $1, 'done', $2)`, w.admin.ID, w.sa1.ID)
	do(owner, http.MethodGet, "/api/office/ledger?limit=3", "/office/ledger", nil, false)
	do(owner, http.MethodGet, "/api/office/ledger", "/office/ledger", nil, false)
	do(owner, http.MethodGet, "/api/office/ledger?events=XX", "/office/ledger", nil, false)

	do(owner, http.MethodGet, "/api/office/settings", "/office/settings", nil, false)
	do(owner, http.MethodPut, "/api/office/settings", "/office/settings", validSettings(), false)
	bad := validSettings()
	bad["cashback"].(map[string]any)["rateBP"] = 20_000
	do(owner, http.MethodPut, "/api/office/settings", "/office/settings", bad, false)
	do(owner, http.MethodGet, "/api/office/rtp", "/office/rtp", nil, false)
	do(owner, http.MethodPut, "/api/office/rtp", "/office/rtp", map[string]any{"floorBP": 9200, "ceilingBP": 9800, "targetBP": 9600, "cooldownMinutes": 10, "overrides": map[string]int{"crash-royale": 9750}}, false)

	ctx := context.Background()
	if err := db.WithTx(ctx, w.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		return w.auth.SetLogin(ctx, tx, w.owner.ID, "20 000 001", "Carthage-2026-Owner", false)
	}); err != nil {
		t.Fatal(err)
	}
	do(owner, http.MethodPost, "/api/office/me/password", "/office/me/password", map[string]any{"current": "nope", "next": "Medina-5521-Sfax", "totpCode": demoTOTP}, false)
	do(owner, http.MethodPost, "/api/office/me/password", "/office/me/password", map[string]any{"current": "Carthage-2026-Owner", "next": "Medina-5521-Sfax", "totpCode": demoTOTP}, false)

	if err := reports.AggregateHour(ctx, w.pool, time.Now()); err != nil {
		t.Fatal(err)
	}
	do(sa, http.MethodGet, "/api/office/overview", "/office/overview", nil, false)
	do(owner, http.MethodGet, "/api/office/reports/gaming", "/office/reports/gaming", nil, false)
	do(owner, http.MethodGet, "/api/office/reports/transfers", "/office/reports/transfers", nil, false)
	do(w.as(w.admin), http.MethodGet, "/api/office/reports/counter-games", "/office/reports/counter-games", nil, false) // paused earlier: a new session
	do(owner, http.MethodGet, "/api/office/reports/games/aviator", "/office/reports/games/{game}", nil, false)
	if _, err := w.super.Exec(ctx, `INSERT INTO games (provider, provider_game_id, slug, title, studio, kind, rtp_variants, rtp_bp, synced_at)
		VALUES ('fake', 'fake-bulldog-bonanza', 'bulldog-bonanza', 'Bulldog Bonanza', 'S', 'slots', '{9600}', 9600, now())`); err != nil {
		t.Fatal(err)
	}
	do(owner, http.MethodGet, "/api/office/reports/games/bulldog-bonanza", "/office/reports/games/{game}", nil, false)
}
