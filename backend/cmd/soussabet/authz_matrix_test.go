//go:build integration

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/authtest"
	"soussabet/backend/internal/casino"
	casinofake "soussabet/backend/internal/casino/fake"
	"soussabet/backend/internal/config"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/db/dbtest"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/money"
)

// role is who asks, by where they stand to the objects a request names: the player and everything it owns sit under
// the admin, whose super admin is superAdmin. The "other" roles are the same kind of account elsewhere.
type role int

const (
	anon        role = iota
	self             // acts on itself and its own deposits, codes and bets
	otherPlayer      // another player, at another counter
	admin            // the player's counter
	otherAdmin       // another counter of the same super admin
	superAdmin       // the counter's super admin
	otherSA          // another super admin
	owner
	roleCount
)

var roleName = [roleCount]string{"anonymous", "player", "other player", "admin", "other counter's admin", "super admin",
	"other super admin", "owner"}

var (
	players  = []role{self, otherPlayer}
	staff    = []role{admin, otherAdmin, superAdmin, otherSA, owner}
	signedIn = slices.Concat(players, staff)
	everyone = slices.Concat([]role{anon}, signedIn)
)

// browsers are the row's signed-in browsers, one per role (anonymous gets a new one per request).
type browsers = [roleCount]*authtest.Browser

// rule is one operation's row, from spec §4 (the capability table; out-of-tree objects answer 404 NOT_FOUND, never
// 403) and openapi.yaml's summary of the operation. allow may use it: they get any answer but a refusal of who they
// are (401 UNAUTHENTICATED, 403 FORBIDDEN, 404 NOT_FOUND, 405) or a 5xx; whether that answer is the right one is
// the route's own package's test. hide get 404 NOT_FOUND. Everyone else gets 401 UNAUTHENTICATED signed out and 403
// FORBIDDEN signed in.
type rule struct {
	allow, hide []role
	want        map[role]int // an exact answer, where the route's own answer is a 404 (it has nothing to show)
	fresh       bool         // new sessions for this row: the route ends the caller's, or counts its wrong codes
	// call names the request; it may first make what the request acts on, and give a role another account (as).
	call func(m *matrix, as *browsers) (path string, body any)
}

func get(path string) func(*matrix, *browsers) (string, any) {
	return func(*matrix, *browsers) (string, any) { return path, nil }
}

func send(path string, body any) func(*matrix, *browsers) (string, any) {
	return func(*matrix, *browsers) (string, any) { return path, body }
}

var empty = map[string]any{}

// rows holds every operation in openapi.yaml, by method and path template (without /api).
var rows = map[string]rule{
	// Sign-in. The steps are open to anyone; the TOTP step and the forced password change belong to an unfinished
	// sign-in (internal/auth tests those stages), so a finished session is refused them.
	"GET /session":                        {allow: signedIn, call: get("/session")},
	"POST /auth/login":                    {allow: everyone, call: send("/auth/login", empty)},
	"POST /auth/device-takeover":          {allow: everyone, call: send("/auth/device-takeover", empty)},
	"POST /auth/totp":                     {call: send("/auth/totp", map[string]any{"code": "000000"})},
	"POST /office/me/totp/enroll":         {allow: staff, call: send("/office/me/totp/enroll", nil)},
	"POST /office/me/totp/confirm":        {allow: staff, call: send("/office/me/totp/confirm", map[string]any{"code": "000000"})},
	"POST /auth/password":                 {call: send("/auth/password", map[string]any{"newPassword": "a-new-password-1"})},
	"POST /auth/logout":                   {allow: everyone, fresh: true, call: send("/auth/logout", nil)},
	"POST /auth/password-reset-requests":  {allow: everyone, call: send("/auth/password-reset-requests", empty)},
	"GET /office/password-reset-requests": {allow: []role{owner}, call: get("/office/password-reset-requests")},
	"GET /office/audit":                   {allow: []role{owner}, call: get("/office/audit")},
	// Reset any password, sign a device out: the owner any account, a super admin its subtree.
	"POST /office/accounts/{id}/password": {allow: []role{owner, superAdmin}, hide: []role{otherSA},
		call: func(m *matrix, _ *browsers) (string, any) {
			return "/office/accounts/" + m.subject.PublicID + "/password", map[string]any{"generate": true}
		}},

	// Money between levels: the owner to super admins, a super admin to its own admins; both ask the level above.
	"POST /office/reserve/additions": {allow: []role{owner}, call: send("/office/reserve/additions",
		map[string]any{"amountMillimes": 1000, "totpCode": "000000"})},
	"GET /office/send-context": {allow: []role{owner, superAdmin, otherSA}, call: get("/office/send-context")},
	// The search only ever lists the caller's own subtree: another region's super admin gets an empty list, not a 404.
	"GET /office/recipients": {allow: []role{owner, superAdmin, otherSA}, call: get("/office/recipients?q=Player")},
	// Anyone below (2026-11-28): the owner may send to a counter too; take-back stays direct children only.
	"POST /office/transfers": {allow: []role{superAdmin, owner}, hide: []role{otherSA},
		call: func(m *matrix, _ *browsers) (string, any) {
			return "/office/transfers", map[string]any{"toId": m.acct[admin].PublicID, "amountMillimes": 1000}
		}},
	"POST /office/transfers/take-back": {allow: []role{superAdmin}, hide: []role{otherSA, owner},
		call: func(m *matrix, _ *browsers) (string, any) {
			return "/office/transfers/take-back", map[string]any{"fromId": m.acct[admin].PublicID, "amountMillimes": 1000}
		}},
	"POST /office/funds-requests": {allow: []role{superAdmin, otherSA, admin, otherAdmin},
		call: send("/office/funds-requests", map[string]any{"amountMillimes": 1000})},
	"POST /office/funds-requests/{ref}/fill": {allow: []role{superAdmin}, hide: []role{otherSA, owner},
		call: func(m *matrix, as *browsers) (string, any) {
			return "/office/funds-requests/" + m.fundsRequest(as[admin]) + "/fill", nil
		}},
	"POST /office/funds-requests/{ref}/decline": {allow: []role{superAdmin}, hide: []role{otherSA, owner},
		call: func(m *matrix, as *browsers) (string, any) {
			return "/office/funds-requests/" + m.fundsRequest(as[admin]) + "/decline", nil
		}},

	// Each level creates the level below.
	"POST /office/super-admins": {allow: []role{owner}, call: send("/office/super-admins", empty)},
	"POST /office/admins":       {allow: []role{superAdmin, otherSA}, call: send("/office/admins", empty)},
	"POST /office/players":      {allow: []role{admin, otherAdmin}, call: send("/office/players", empty)},
	"GET /office/players":       {allow: []role{admin, otherAdmin}, call: get("/office/players")},

	// The network below the actor.
	"GET /office/network":  {allow: []role{owner, superAdmin, otherSA}, call: get("/office/network")},
	"GET /office/accounts": {allow: []role{owner, superAdmin, otherSA}, call: get("/office/accounts")},
	"GET /office/accounts/{id}": {allow: []role{owner, superAdmin}, hide: []role{otherSA},
		call: func(m *matrix, _ *browsers) (string, any) { return "/office/accounts/" + m.acct[self].PublicID, nil }},
	"POST /office/accounts/{id}/sign-out": {allow: []role{owner, superAdmin}, hide: []role{otherSA},
		call: func(m *matrix, _ *browsers) (string, any) {
			return "/office/accounts/" + m.subject.PublicID + "/sign-out", nil
		}},
	// Pause and resume: the owner any account below, a super admin its admins.
	"POST /office/accounts/{id}/pause": {allow: []role{owner, superAdmin}, hide: []role{otherSA},
		call: func(m *matrix, _ *browsers) (string, any) {
			return "/office/accounts/" + m.subject.PublicID + "/pause", nil
		}},
	"POST /office/accounts/{id}/resume": {allow: []role{owner, superAdmin}, hide: []role{otherSA},
		call: func(m *matrix, _ *browsers) (string, any) {
			return "/office/accounts/" + m.subject.PublicID + "/resume", nil
		}},

	// Ledger and reports: the owner the network, a super admin its region, a counter its own (players: their history).
	"GET /office/ledger":         {allow: staff, call: get("/office/ledger")},
	"GET /office/ledger.csv":     {allow: staff, call: get("/office/ledger.csv")},
	"GET /office/overview":       {allow: staff, call: get("/office/overview")},
	"GET /office/reports/gaming": {allow: staff, call: get("/office/reports/gaming")},
	// openapi's summary says "(owner, super admin)"; §4 and the counter's Transfer report screen give admins theirs.
	"GET /office/reports/transfers":     {allow: staff, call: get("/office/reports/transfers")},
	"GET /office/reports/counter-games": {allow: []role{admin, otherAdmin}, call: get("/office/reports/counter-games")},
	"GET /office/reports/games/{game}": {allow: staff,
		call: func(m *matrix, _ *browsers) (string, any) { return "/office/reports/games/" + m.slug, nil }},

	// The owner's settings.
	"GET /office/settings":     {allow: []role{owner}, call: get("/office/settings")},
	"PUT /office/settings":     {allow: []role{owner}, call: send("/office/settings", empty)},
	"GET /office/rtp":          {allow: []role{owner}, call: get("/office/rtp")},
	"PUT /office/rtp":          {allow: []role{owner}, call: send("/office/rtp", empty)},
	"POST /office/me/password": {allow: []role{owner}, call: send("/office/me/password", empty)},

	// The counter: its own players only.
	"GET /office/counter":         {allow: []role{admin, otherAdmin}, call: get("/office/counter")},
	"GET /office/counter/players": {allow: []role{admin, otherAdmin}, call: get("/office/counter/players?q=Player")},
	"GET /office/counter/players/{id}": {allow: []role{admin}, hide: []role{otherAdmin},
		call: func(m *matrix, _ *browsers) (string, any) {
			return "/office/counter/players/" + m.acct[self].PublicID, nil
		}},
	"POST /office/counter/top-ups": {allow: []role{admin}, hide: []role{otherAdmin},
		call: func(m *matrix, _ *browsers) (string, any) {
			return "/office/counter/top-ups", map[string]any{"playerId": m.acct[self].PublicID, "amountMillimes": 1000}
		}},
	// One step since 2026-11-28 (no SMS code): another counter's player is unknown here.
	"POST /office/counter/cash-outs": {allow: []role{admin}, hide: []role{otherAdmin},
		call: func(m *matrix, _ *browsers) (string, any) {
			return "/office/counter/cash-outs", map[string]any{"playerId": m.acct[self].PublicID, "amountMillimes": 1000}
		}},
	"POST /office/counter/codes/check": {allow: []role{admin}, want: map[role]int{otherAdmin: http.StatusBadRequest}, fresh: true,
		call: func(m *matrix, as *browsers) (string, any) {
			_, code := m.waitingCode(as)
			return "/office/counter/codes/check", map[string]any{"code": code}
		}},
	"POST /office/counter/codes/{ref}/pay": {allow: []role{admin}, hide: []role{otherAdmin}, fresh: true,
		call: func(m *matrix, as *browsers) (string, any) {
			ref, code := m.waitingCode(as)
			return "/office/counter/codes/" + ref + "/pay", map[string]any{"code": code}
		}},

	// The owner's payments queue.
	"GET /office/payments": {allow: []role{owner}, call: get("/office/payments")},
	"POST /office/withdrawals/{ref}/paid": {allow: []role{owner},
		call: func(m *matrix, _ *browsers) (string, any) {
			return "/office/withdrawals/" + m.withdrawal + "/paid", nil
		}},
	"POST /office/withdrawals/{ref}/failed": {allow: []role{owner},
		call: func(m *matrix, _ *browsers) (string, any) {
			return "/office/withdrawals/" + m.withdrawal + "/failed", nil
		}},

	// The player's money.
	"POST /deposits": {allow: players, call: send("/deposits", map[string]any{"method": "card", "amountMillimes": 10_000})},
	"GET /deposits/{ref}": {allow: []role{self}, hide: []role{otherPlayer},
		call: func(m *matrix, _ *browsers) (string, any) { return "/deposits/" + m.deposit, nil }},
	"POST /withdrawals":    {allow: players, call: send("/withdrawals", map[string]any{"method": "card", "amountMillimes": 1000})},
	"POST /cash-out-codes": {allow: players, call: send("/cash-out-codes", map[string]any{"amountMillimes": 1000})},
	// The other player has no waiting code: the route's own 404.
	"GET /cash-out-codes/current": {allow: players, want: map[role]int{otherPlayer: http.StatusNotFound},
		call: func(m *matrix, as *browsers) (string, any) {
			m.waitingCode(as)
			return "/cash-out-codes/current", nil
		}},
	"POST /cash-out-codes/{ref}/resend": {allow: []role{self}, hide: []role{otherPlayer},
		call: func(m *matrix, as *browsers) (string, any) {
			ref, _ := m.waitingCode(as)
			return "/cash-out-codes/" + ref + "/resend", nil
		}},
	"DELETE /cash-out-codes/{ref}": {allow: []role{self}, hide: []role{otherPlayer},
		call: func(m *matrix, as *browsers) (string, any) {
			ref, _ := m.waitingCode(as)
			return "/cash-out-codes/" + ref, nil
		}},
	"GET /wallet":               {allow: players, call: get("/wallet")},
	"GET /wallet/movements":     {allow: players, call: get("/wallet/movements")},
	"GET /wallet/statement.csv": {allow: players, call: get("/wallet/statement.csv")},
	"GET /cashback/status":      {allow: players, call: get("/cashback/status")},

	// Signing up: signed out.
	"GET /counters":                  {allow: everyone, call: get("/counters?governorate=Tunis")},
	"POST /signup/mobile-challenges": {allow: everyone, call: send("/signup/mobile-challenges", empty)},
	"POST /signup/mobile-challenges/{id}/verify": {allow: everyone,
		call: func(m *matrix, _ *browsers) (string, any) {
			r := m.must(authtest.Anonymous(m.t, m.base, "localhost", m.ip), "/signup/mobile-challenges",
				map[string]any{"mobile": "22 123 456", "turnstileToken": "ok"}, http.StatusCreated)
			return fmt.Sprintf("/signup/mobile-challenges/%v/verify", r.Body["challengeId"]), map[string]any{"code": "000000"}
		}},
	"POST /signup": {allow: everyone, call: send("/signup", empty)},

	// The player's own account.
	"GET /me":              {allow: players, call: get("/me")},
	"PATCH /me":            {allow: players, call: send("/me", empty)},
	"GET /me/verification": {allow: players, call: get("/me/verification")},
	"POST /me/verification/proof-of-address/upload-url": {allow: players,
		call: send("/me/verification/proof-of-address/upload-url", map[string]any{"contentType": "image/png", "sizeBytes": 1000})},
	"POST /me/verification/proof-of-address": {allow: []role{self}, hide: []role{otherPlayer},
		call: func(m *matrix, as *browsers) (string, any) {
			r := m.must(as[self], "/me/verification/proof-of-address/upload-url",
				map[string]any{"contentType": "image/png", "sizeBytes": 1000}, http.StatusOK)
			return "/me/verification/proof-of-address", map[string]any{"objectKey": r.Body["objectKey"]}
		}},
	"GET /me/safer-gambling":                 {allow: players, call: get("/me/safer-gambling")},
	"PUT /me/safer-gambling/loss-limit":      {allow: players, call: send("/me/safer-gambling/loss-limit", empty)},
	"PUT /me/safer-gambling/reality-check":   {allow: players, call: send("/me/safer-gambling/reality-check", empty)},
	"POST /me/safer-gambling/break":          {allow: players, call: send("/me/safer-gambling/break", empty)},
	"POST /me/safer-gambling/self-exclusion": {allow: players, call: send("/me/safer-gambling/self-exclusion", empty)},
	"GET /me/session-summary":                {allow: players, call: get("/me/session-summary")},
	"GET /me/sessions":                       {allow: players, call: get("/me/sessions")},
	"GET /me/notifications":                  {allow: players, call: get("/me/notifications")},
	"PUT /me/notification-preferences":       {allow: players, call: send("/me/notification-preferences", empty)},
	"GET /me/favourites":                     {allow: players, call: get("/me/favourites")},
	"PUT /me/favourites/{slug}": {allow: players,
		call: func(m *matrix, _ *browsers) (string, any) { return "/me/favourites/" + m.slug, nil }},
	"DELETE /me/favourites/{slug}": {allow: players,
		call: func(m *matrix, _ *browsers) (string, any) { return "/me/favourites/" + m.slug, nil }},

	// Proof of address: the owner reviews (O7 is open).
	"GET /office/verifications": {allow: []role{owner}, call: get("/office/verifications")},
	"POST /office/verifications/{id}/approve": {allow: []role{owner},
		call: func(m *matrix, _ *browsers) (string, any) {
			return "/office/verifications/" + m.inReview() + "/approve", nil
		}},
	"POST /office/verifications/{id}/reject": {allow: []role{owner},
		call: func(m *matrix, _ *browsers) (string, any) {
			return "/office/verifications/" + m.inReview() + "/reject", map[string]any{"reason": "The address can't be read."}
		}},

	// Casino: the lobby is open to anyone, games (real money and demo) to players.
	"GET /games": {allow: everyone, call: get("/games")},
	"GET /games/{slug}": {allow: everyone,
		call: func(m *matrix, _ *browsers) (string, any) { return "/games/" + m.slug, nil }},
	"POST /games/{slug}/launch": {allow: players,
		call: func(m *matrix, _ *browsers) (string, any) {
			return "/games/" + m.slug + "/launch", map[string]any{"mode": "real", "language": "en"} // valid: it's read before the session
		}},
	"GET /me/demo-balance": {allow: players, call: get("/me/demo-balance")},
	// The weekly jackpot (casino extras, piece 3): the banner is public; the weeks are the owner's.
	"GET /casino/jackpot":  {allow: everyone, call: get("/casino/jackpot")},
	"GET /office/jackpot":  {allow: []role{owner}, call: get("/office/jackpot")},
	"POST /office/jackpot": {allow: []role{owner}, call: send("/office/jackpot", empty)},
	// The most-played row is public; players' returns and their flags are the owner's (piece 4).
	"GET /games/top":               {allow: everyone, call: get("/games/top")},
	"GET /office/rtp/players":      {allow: []role{owner}, call: get("/office/rtp/players")},
	"PUT /office/rtp/player-flags": {allow: []role{owner}, call: send("/office/rtp/player-flags", empty)},
	"GET /office/rtp/players/{id}": {allow: []role{owner},
		call: func(m *matrix, _ *browsers) (string, any) { return "/office/rtp/players/" + m.acct[self].PublicID, nil }},
	"GET /me/game-rounds": {allow: players, call: get("/me/game-rounds")},

	// Promotions (M12, S7's access): the list is public; opting in is a player's, on promotions every player shares.
	"GET /promotions": {allow: everyone, call: get("/promotions")},
	"POST /promotions/{id}/opt-in": {allow: players,
		call: func(m *matrix, _ *browsers) (string, any) {
			var id int64 // 0021 switched the offers off, and one that's off answers 404
			if err := m.super.QueryRow(context.Background(), `UPDATE promotions SET enabled = true WHERE key = 'acca' RETURNING id`).Scan(&id); err != nil {
				m.t.Fatal(err)
			}
			return "/promotions/" + strconv.FormatInt(id, 10) + "/opt-in", nil
		}},

	// Sports: the catalog is open to anyone, bets to players.
	"GET /sports": {allow: everyone, call: get("/sports")},
	"GET /events": {allow: everyone, call: get("/events")},
	"GET /events/{id}": {allow: everyone,
		call: func(m *matrix, _ *browsers) (string, any) { return "/events/" + m.event, nil }},
	"POST /bets": {allow: players, call: send("/bets", empty)},
	"GET /bets":  {allow: players, call: get("/bets")},
	"POST /bets/{ref}/cash-out": {allow: []role{self}, hide: []role{otherPlayer},
		call: func(m *matrix, _ *browsers) (string, any) {
			return "/bets/" + m.bet + "/cash-out", map[string]any{"expectedMillimes": 1000}
		}},
	// The wallet topic is the signed-in player's own.
	"GET /stream": {allow: players, call: get("/stream?topics=wallet")},
}

// TestAuthorizationMatrix asks every operation in openapi.yaml as every role, through the api command's own wiring
// (hosts, sessions, gates), and fails for an operation without a row or a row without an operation (plan Task
// 13.3 Step 1). /api/dev/* (outside production only) and /hooks/* (signed by the provider; their packages test the
// signatures) aren't in openapi.yaml.
func TestAuthorizationMatrix(t *testing.T) {
	ops := specOperations(t)
	for op := range rows {
		if !slices.Contains(ops, op) {
			t.Errorf("the matrix row %s isn't an operation in openapi.yaml", op)
		}
	}
	m := newMatrix(t)
	for _, op := range ops {
		r, ok := rows[op]
		if !ok {
			t.Errorf("%s has no row in the authorization matrix", op)
			continue
		}
		m.row(op, r)
	}
}

// specOperations lists openapi.yaml's operations ("POST /bets") in the file's order, which rows may rely on (the
// authenticator's enrolment comes before its confirmation). It reads the file's two-space layout and checks the
// result against the parsed document.
func specOperations(t *testing.T) []string {
	t.Helper()
	const file = "../../api/openapi.yaml"
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	pathLine, methodLine := regexp.MustCompile(`^  (/\S*):\s*$`), regexp.MustCompile(`^    (get|post|put|patch|delete):`)
	var ops []string
	path := ""
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		if p := pathLine.FindStringSubmatch(line); p != nil {
			path = p[1]
		} else if mt := methodLine.FindStringSubmatch(line); mt != nil && path != "" {
			ops = append(ops, strings.ToUpper(mt[1])+" "+path)
		} else if line != "" && !strings.HasPrefix(line, " ") {
			path = "" // past paths:
		}
	}
	n := 0
	for template, item := range authtest.Contract(t, file).Paths.Map() {
		for method := range item.Operations() {
			n++
			if !slices.Contains(ops, method+" "+template) {
				t.Fatalf("%s %s is in openapi.yaml but the file scan missed it", method, template)
			}
		}
	}
	if n != len(ops) {
		t.Fatalf("the file scan found %d operations, openapi.yaml has %d", len(ops), n)
	}
	return ops
}

// row asks op as every role, the refused ones first (an allowed answer may change the object).
func (m *matrix) row(op string, r rule) {
	m.t.Helper()
	method, _, _ := strings.Cut(op, " ")
	as := m.as
	if r.fresh {
		for ro := self; ro < roleCount; ro++ {
			as[ro] = m.signIn(m.acct[ro])
		}
	}
	path, body := r.call(m, &as)
	order := make([]role, 0, roleCount)
	for ro := anon; ro < roleCount; ro++ {
		if !slices.Contains(r.allow, ro) {
			order = append(order, ro)
		}
	}
	for _, ro := range append(order, r.allow...) {
		b := as[ro]
		if ro == anon {
			b = authtest.Anonymous(m.t, m.base, "localhost", m.ip)
		}
		got := m.ask(b, method, path, body)
		if msg := judge(r, ro, got); msg != "" {
			raw := got.Raw
			if len(raw) > 160 {
				raw = raw[:160]
			}
			m.t.Errorf("%s as %s: %d %s, want %s (%s)", op, roleName[ro], got.Status, got.Code(), msg, raw)
		}
	}
}

// judge says what's wrong with got for ro, or "" when it's what the row says.
func judge(r rule, ro role, got authtest.Reply) string {
	refusal := func(status int, code string) bool { return got.Status == status && got.Code() == code }
	// A FORBIDDEN with a reason is the route's own answer past the gates (a wrong authenticator code: TOTP_INVALID).
	details, _ := got.Body["details"].(map[string]any)
	gateForbidden := refusal(403, "FORBIDDEN") && details["reason"] == nil
	switch want, exact := r.want[ro]; {
	case exact:
		if got.Status != want {
			return strconv.Itoa(want)
		}
	case slices.Contains(r.allow, ro):
		if got.Status >= 500 || got.Status == http.StatusMethodNotAllowed || refusal(401, "UNAUTHENTICATED") ||
			gateForbidden || refusal(404, "NOT_FOUND") {
			return "an answer past the gates"
		}
	case slices.Contains(r.hide, ro):
		if !refusal(404, "NOT_FOUND") {
			return "404 NOT_FOUND"
		}
	case ro == anon:
		if !refusal(401, "UNAUTHENTICATED") {
			return "401 UNAUTHENTICATED"
		}
	default: // the gate's own 403, not a handler's (a refused role must never reach one)
		if !gateForbidden {
			return "the role gate's 403 FORBIDDEN (no details.reason)"
		}
	}
	return ""
}

// matrix is the api command on a fresh database holding the roles' accounts and what the rows act on.
type matrix struct {
	t       *testing.T
	base    string
	ip      string
	super   *pgxpool.Pool
	auth    *auth.Service // seals mobiles with the api's (dev) keyring
	acct    [roleCount]accounts.Account
	as      browsers
	subject accounts.Account // an admin of the super admin, for the rows that pause it, sign it out or reset its password
	mobiles int
	slug    string // a game
	event   string // a sports event
	bet     string // the player's open bet
	deposit string // the player's deposit
	// withdrawal is the player's, for the owner's queue
	withdrawal string
}

func newMatrix(t *testing.T) *matrix {
	t.Helper()
	ctx := context.Background()
	super := dbtest.New(t)
	keys, err := keyring(config.Config{Env: "dev", Argon2: config.Argon2{MemoryKiB: 8192, Time: 1, Threads: 1}})
	if err != nil {
		t.Fatal(err)
	}
	m := &matrix{t: t, ip: "196.203.1.14", super: super, auth: &auth.Service{Pool: super, Keys: keys}}
	err = db.WithTx(ctx, super, pgx.TxOptions{}, func(tx pgx.Tx) error {
		mk := func(parent accounts.Account, r accounts.Role, name string) accounts.Account {
			if err != nil {
				return accounts.Account{}
			}
			var a accounts.Account
			a, err = accounts.Create(ctx, tx, accounts.CreateInput{ParentID: parent.ID, Role: r, DisplayName: name, CreatedBy: parent.ID})
			return a
		}
		m.acct[owner] = mk(accounts.Account{}, accounts.Owner, "Owner")
		m.acct[superAdmin] = mk(m.acct[owner], accounts.SuperAdmin, "Tunis North")
		m.acct[otherSA] = mk(m.acct[owner], accounts.SuperAdmin, "Sfax")
		m.acct[admin] = mk(m.acct[superAdmin], accounts.Admin, "Ariana Soghra")
		m.acct[otherAdmin] = mk(m.acct[superAdmin], accounts.Admin, "La Marsa")
		m.subject = mk(m.acct[superAdmin], accounts.Admin, "Le Bardo")
		m.acct[self] = mk(m.acct[admin], accounts.Player, "Player One")
		m.acct[otherPlayer] = mk(m.acct[otherAdmin], accounts.Player, "Player Two")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	m.setMobile(m.acct[self])
	m.setMobile(m.acct[otherPlayer])
	for _, ro := range []role{superAdmin, admin, otherAdmin} {
		m.post(ledger.KindTransfer, ledger.PrefixTX, m.wallet(0, "mint"), m.wallet(m.acct[ro].ID, "balance"), 1_000_000)
	}
	m.topUp(m.acct[self], 100_000)
	if err := casino.Sync(ctx, super, &casinofake.Fake{Now: time.Now}, "fake", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := super.QueryRow(ctx, `SELECT slug FROM games WHERE enabled ORDER BY id LIMIT 1`).Scan(&m.slug); err != nil {
		t.Fatal(err)
	}
	m.sports()

	addr := freeAddr(t)
	m.base = "http://" + addr
	// The api runs as the app role, as in production; the fixtures above are written as the superuser.
	dsn := super.Config().ConnString()
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	env := map[string]string{"ENV": "dev", "HTTP_ADDR": addr, "DATABASE_URL": dsn + sep + "options=-c%20role%3Dapp",
		"TRUST_CLOUDFLARE": "true", "HOST_PLAYER": "localhost", "HOST_OFFICE": "office.localhost", "HOST_HOOKS": "hooks.localhost"}
	apiCtx, stop := context.WithCancel(ctx)
	var logs bytes.Buffer
	done := make(chan int, 1)
	go func() { done <- serveAPI(apiCtx, func(k string) string { return env[k] }, &logs) }()
	t.Cleanup(func() { stop(); <-done })
	if code := waitStatus(t, m.base+"/readyz"); code != http.StatusOK {
		t.Fatalf("/readyz = %d (logs: %s)", code, logs.String())
	}
	for ro := self; ro < roleCount; ro++ {
		m.as[ro] = m.signIn(m.acct[ro])
	}
	m.deposit = m.ref(m.must(m.as[self], "/deposits", map[string]any{"method": "card", "amountMillimes": 10_000},
		http.StatusCreated))
	m.withdrawal = m.ref(m.must(m.as[self], "/withdrawals", map[string]any{"method": "card", "amountMillimes": 1000},
		http.StatusCreated))
	return m
}

// ask sends the request as b: /api/office/* on the office host, everything else on the player host, whoever asks
// (the host router is a gate of its own; this matrix tests the ones behind it).
func (m *matrix) ask(b *authtest.Browser, method, path string, body any) authtest.Reply {
	m.t.Helper()
	b.Host = "localhost"
	if strings.HasPrefix(path, "/office/") {
		b.Host = "office.localhost"
	}
	if strings.HasPrefix(path, "/stream") {
		var first string
		_, status := b.Stream(method, "/api"+path, func(s *bufio.Scanner) int {
			if s.Scan() {
				first = s.Text()
			}
			return 0
		})
		r := authtest.Reply{Status: status, Raw: first}
		_ = json.Unmarshal([]byte(first), &r.Body)
		return r
	}
	key := ""
	if method != http.MethodGet {
		key = uuid.New().String()
	}
	return b.Do(method, "/api"+path, body, key)
}

// must POSTs and fails the test unless the answer is want (a fixture the rows need).
func (m *matrix) must(b *authtest.Browser, path string, body any, want int) authtest.Reply {
	m.t.Helper()
	r := m.ask(b, http.MethodPost, path, body)
	if r.Status != want {
		m.t.Fatalf("fixture POST %s: %d %s", path, r.Status, r.Raw)
	}
	return r
}

func (m *matrix) ref(r authtest.Reply) string {
	m.t.Helper()
	ref, _ := r.Body["ref"].(string)
	if ref == "" {
		m.t.Fatalf("fixture: no ref in %s", r.Raw)
	}
	return ref
}

func (m *matrix) signIn(a accounts.Account) *authtest.Browser {
	return authtest.SignIn(m.t, m.super, m.base, "localhost", a.ID, m.ip)
}

func (m *matrix) tx(fn func(pgx.Tx) error) {
	m.t.Helper()
	if err := db.WithTx(context.Background(), m.super, pgx.TxOptions{}, fn); err != nil {
		m.t.Fatal(err)
	}
}

// newPlayer is a new player of the admin's counter, named name.
func (m *matrix) newPlayer(name string) accounts.Account {
	m.t.Helper()
	var p accounts.Account
	m.tx(func(tx pgx.Tx) error {
		var err error
		p, err = accounts.Create(context.Background(), tx, accounts.CreateInput{ParentID: m.acct[admin].ID, Role: accounts.Player,
			DisplayName: name, CreatedBy: m.acct[admin].ID})
		return err
	})
	return p
}

// setMobile gives a a login mobile of its own (the player's cash-out code SMS goes to it).
func (m *matrix) setMobile(a accounts.Account) {
	m.t.Helper()
	m.mobiles++
	mobile := fmt.Sprintf("+216 20 %03d %03d", m.mobiles/1000, m.mobiles%1000)
	m.tx(func(tx pgx.Tx) error {
		return m.auth.SetLogin(context.Background(), tx, a.ID, mobile, "password-123", false)
	})
}

// wallet is an account's wallet of kind (account 0: the house's or the mint's).
func (m *matrix) wallet(account int64, kind string) int64 {
	m.t.Helper()
	var id int64
	if err := m.super.QueryRow(context.Background(), `SELECT id FROM wallets WHERE kind = $2 AND ($1 = 0 OR account_id = $1)`,
		account, kind).Scan(&id); err != nil {
		m.t.Fatal(err)
	}
	return id
}

func (m *matrix) post(kind ledger.Kind, prefix string, from, to int64, amount money.Millimes) {
	m.t.Helper()
	m.tx(func(tx pgx.Tx) error {
		_, err := ledger.Post(context.Background(), tx, ledger.Posting{Kind: kind, Prefix: prefix, InitiatorID: m.acct[owner].ID,
			Legs: []ledger.Leg{{WalletID: from, Amount: -amount}, {WalletID: to, Amount: amount}}})
		return err
	})
}

// topUp moves amount from the admin's float to p's cash, as its counter would.
func (m *matrix) topUp(p accounts.Account, amount money.Millimes) {
	m.post(ledger.KindTopUp, ledger.PrefixTP, m.wallet(m.acct[admin].ID, "balance"), m.wallet(p.ID, "cash"), amount)
}

// waitingCode makes a new player of the admin's counter, with cash and a waiting cash-out code, and makes it the
// row's player; it returns the code's reference and digits.
func (m *matrix) waitingCode(as *browsers) (ref, code string) {
	m.t.Helper()
	p := m.newPlayer("Player Three")
	m.setMobile(p)
	m.topUp(p, 50_000)
	as[self] = m.signIn(p)
	r := m.must(as[self], "/cash-out-codes", map[string]any{"amountMillimes": 5000}, http.StatusCreated)
	code, _ = r.Body["code"].(string)
	return m.ref(r), code
}

// fundsRequest is the admin's open request to its super admin.
func (m *matrix) fundsRequest(b *authtest.Browser) string {
	m.t.Helper()
	return m.ref(m.must(b, "/office/funds-requests", map[string]any{"amountMillimes": 1000}, http.StatusCreated))
}

// inReview is a proof of address waiting for the reviewer, from a new player.
func (m *matrix) inReview() string {
	m.t.Helper()
	p := m.newPlayer("Player Four")
	var id int64
	if err := m.super.QueryRow(context.Background(), `INSERT INTO verification_documents (player_id, object_key, content_type, status)
		VALUES ($1, $2, 'image/png', 'in_review') RETURNING id`, p.ID, "verif/"+p.PublicID+"/proof.png").Scan(&id); err != nil {
		m.t.Fatal(err)
	}
	return strconv.FormatInt(id, 10)
}

// sports seeds a football event an hour away with a 1x2 market, and the player's open single on its home win.
func (m *matrix) sports() {
	m.t.Helper()
	ctx := context.Background()
	stake := money.Millimes(2000)
	cash, house := m.wallet(m.acct[self].ID, "cash"), m.wallet(0, "house")
	m.tx(func(tx pgx.Tx) error {
		var event, market, outcome, bet int64
		if _, err := tx.Exec(ctx, `INSERT INTO sports (key) VALUES ('football')`); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `WITH c AS (INSERT INTO competitions (provider, provider_id, sport, name)
				VALUES ('fake', 'tn-l1', 'football', 'Ligue 1') RETURNING id)
			INSERT INTO events (provider, provider_id, competition_id, home, away, start_time, status)
			SELECT 'fake', 'f1', id, 'Home', 'Away', now() + interval '1 hour', 'not_started' FROM c RETURNING id`).Scan(&event); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO markets (provider, provider_id, event_id, type, status)
			VALUES ('fake', 'f1/1x2', $1, '1x2', 'open') RETURNING id`, event).Scan(&market); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO outcomes (market_id, provider_id, name) VALUES ($1, '1', '1') RETURNING id`,
			market).Scan(&outcome); err != nil {
			return err
		}
		txn, err := ledger.Post(ctx, tx, ledger.Posting{Kind: ledger.KindStake, Prefix: ledger.PrefixBT, Meta: map[string]any{"product": "sports"},
			Legs: []ledger.Leg{{WalletID: cash, Amount: -stake}, {WalletID: house, Amount: stake}}})
		if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO bets (ref, player_id, mode, stake, potential_return, stake_txn_id)
			VALUES ($1, $2, 'single', $3, $4, $5) RETURNING id`, txn.Ref, m.acct[self].ID, stake, 2*stake, txn.ID).Scan(&bet); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO bet_legs (bet_id, outcome_id, odds_centi, price_version) VALUES ($1, $2, 200, 1)`,
			bet, outcome); err != nil {
			return err
		}
		m.event, m.bet = strconv.FormatInt(event, 10), txn.Ref
		return nil
	})
}
