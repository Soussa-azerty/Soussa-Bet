package auth

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/apigen"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/notify"
	"soussabet/backend/internal/otp"
	"soussabet/backend/internal/settings"
)

// Session lifetimes (spec R5): staff 12 h from sign-in; players who tick "remember me" 30 days, sliding; other
// players a browser-session cookie the server also ends after 12 h.
const (
	shortLife    = 12 * time.Hour
	rememberLife = 30 * 24 * time.Hour
	// pendingLife: a sign-in stopped at the TOTP or password step. It is not the live device and the next sign-in
	// replaces it, so a password alone can't lock the account.
	pendingLife = 15 * time.Minute
)

// Service signs people in and checks every request's session.
type Service struct {
	Pool      *pgxpool.Pool
	Keys      *crypto.Keyring
	Codes     *otp.Codes
	SMS       notify.Outbox
	Turnstile Turnstile
	// PlayerHost refuses staff sign-ins there: staff sign in on the office host, behind Cloudflare Access.
	PlayerHost string
}

// Actor is who a request acts for: an account fully signed in (password, and TOTP for staff).
type Actor struct {
	AccountID int64
	Role      accounts.Role
	SessionID int64
}

// state is what Session found for a request: an actor and its stage, or why there is none.
type state struct {
	actor  Actor
	stage  string // totp | password | active; "" without a session
	reason string // NO_SESSION, EXPIRED, IP_CHANGED, DEVICE_CHANGED, SIGNED_OUT_ELSEWHERE
	body   apigen.Session
	// enrolled: the account has a confirmed authenticator (at the TOTP step: type a code, or enrol first).
	enrolled bool
}

type stateKey struct{}

// ActorFrom is the request's actor once fully signed in.
func ActorFrom(ctx context.Context) (Actor, bool) {
	st, ok := ctx.Value(stateKey{}).(*state)
	if !ok || st.stage != "active" {
		return Actor{}, false
	}
	return st.actor, true
}

// Session finds the request's session from its cookie and enforces, on every request, the rules a session lives
// by: not revoked or expired, the same browser (device cookie) and, when the owner asks for it, the same IP. A
// session that breaks a rule is revoked here, so the next request gets the same answer.
func (s *Service) Session(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		st, err := s.resolve(w, r)
		if err != nil {
			httpx.WriteProblem(w, http.StatusInternalServerError, "INTERNAL", "Something went wrong. Please try again.", nil)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), stateKey{}, st)))
	})
}

func (s *Service) resolve(w http.ResponseWriter, r *http.Request) (*state, error) {
	ctx := r.Context()
	token := cookie(r, sessionCookie)
	if token == "" {
		return &state{reason: "NO_SESSION"}, nil
	}
	hash := crypto.HashToken(token)
	q := New(s.Pool)
	row, err := q.SessionByToken(ctx, hash[:])
	if errors.Is(err, pgx.ErrNoRows) {
		return &state{reason: "NO_SESSION"}, nil
	}
	if err != nil {
		return nil, err
	}
	revoke := func(reason string) (*state, error) {
		return &state{reason: reason}, q.Revoke(ctx, RevokeParams{ID: row.ID, RevokeReason: &reason})
	}
	now := time.Now()
	switch {
	case row.RevokedAt != nil:
		return &state{reason: publicReason(row.RevokeReason)}, nil
	case !now.Before(row.ExpiresAt):
		return &state{reason: "EXPIRED"}, nil
	}
	device := crypto.HashToken(cookie(r, deviceCookie))
	if string(device[:]) != string(row.DeviceToken) {
		return revoke("DEVICE_CHANGED")
	}
	set, err := settings.Get(ctx, s.Pool)
	if err != nil {
		return nil, err
	}
	if ip, perr := netip.ParseAddr(row.Ip); set.SignIn.OneIP && (perr != nil || ip != httpx.ClientIP(r)) {
		return revoke("IP_CHANGED")
	}
	role := accounts.Role(row.Role)
	if row.Remember && role == accounts.Player && row.ExpiresAt.Sub(now) < rememberLife-24*time.Hour {
		// Sliding "remember me", renewed at most once a day.
		if err := q.Slide(ctx, SlideParams{ID: row.ID, ExpiresAt: now.Add(rememberLife)}); err != nil {
			return nil, err
		}
		setCookie(w, sessionCookie, token, rememberLife)
	}
	st := &state{actor: Actor{AccountID: row.AccountID, Role: role, SessionID: row.ID}, stage: row.Stage, enrolled: row.TotpEnrolled,
		body: sessionBody(role, row.PublicID, row.DisplayName, row.ParentPublicID, row.ParentRole, row.ParentDisplayName)}
	return st, nil
}

// publicReason turns a stored revoke reason into the one the frontend explains (spec §8.2).
func publicReason(stored *string) string {
	if stored != nil {
		switch *stored {
		case "IP_CHANGED", "DEVICE_CHANGED", "SIGNED_OUT_ELSEWHERE":
			return *stored
		}
	}
	return "NO_SESSION" // logged out, or replaced by a new sign-in on this browser
}

// sessionBody is what GET /api/session answers: "SA-01 · Tunis North" for super admins and counters, the display
// name for the owner and players; the parent likewise.
func sessionBody(role accounts.Role, publicID, display string, parentID, parentRole, parentDisplay *string) apigen.Session {
	body := apigen.Session{AccountId: publicID, Role: apigen.Role(role), Name: staffName(role, publicID, display)}
	if parentID != nil && parentRole != nil && parentDisplay != nil {
		name := staffName(accounts.Role(*parentRole), *parentID, *parentDisplay)
		body.ParentName = &name
	}
	return body
}

func staffName(role accounts.Role, publicID, display string) string {
	if role == accounts.SuperAdmin || role == accounts.Admin {
		return publicID + " · " + display
	}
	return display
}

// RequireRole lets a request through only for a fully signed-in actor with one of roles (any role when none are
// given). Otherwise: 401 with the reason, 401 TOTP_REQUIRED / 403 MUST_CHANGE_PASSWORD for an unfinished
// sign-in, 403 FORBIDDEN for another role.
func RequireRole(roles ...accounts.Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			st, _ := r.Context().Value(stateKey{}).(*state)
			if !signedIn(w, st) {
				return
			}
			if len(roles) > 0 && !contains(roles, st.actor.Role) {
				httpx.WriteProblem(w, http.StatusForbidden, "FORBIDDEN", "Your account can't do this.", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// signedIn answers for a request without a finished sign-in and says whether to go on.
func signedIn(w http.ResponseWriter, st *state) bool {
	switch {
	case st == nil || st.stage == "":
		reason := "NO_SESSION"
		if st != nil {
			reason = st.reason
		}
		httpx.WriteProblem(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Log in to continue.", map[string]string{"reason": reason})
	case st.stage == "totp":
		totpRequired(w, st.enrolled)
	case st.stage == "password":
		httpx.WriteProblem(w, http.StatusForbidden, "MUST_CHANGE_PASSWORD", "Choose a new password to continue.", nil)
	default:
		return true
	}
	return false
}

func contains(roles []accounts.Role, r accounts.Role) bool {
	for _, x := range roles {
		if x == r {
			return true
		}
	}
	return false
}
