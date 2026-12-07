package office

import (
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/audit"
	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/httpx"
)

const (
	defaultPage = 50
	maxPage     = 200
)

type accountView struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Role         string            `json:"role"`
	Status       string            `json:"status"`
	CreatedAt    string            `json:"createdAt"`
	ReportsTo    map[string]string `json:"reportsTo"`
	LastSignInAt string            `json:"lastSignInAt,omitempty"`
	Device       map[string]string `json:"device,omitempty"` // the signed-in device, if any (IP masked)
	Wallets      []map[string]any  `json:"wallets,omitempty"`
}

func view(a ListAccountsRow) accountView {
	v := accountView{ID: a.PublicID, Name: a.DisplayName, Role: a.Role, Status: a.Status, CreatedAt: a.CreatedAt.UTC().Format(timeFormat),
		ReportsTo: map[string]string{"id": a.ParentPublicID, "name": a.ParentName, "role": a.ParentRole}}
	if a.LastSignIn.Unix() != 0 {
		v.LastSignInAt = a.LastSignIn.UTC().Format(timeFormat)
	}
	if a.DeviceLabel != "" {
		v.Device = map[string]string{"label": a.DeviceLabel, "ip": auth.MaskIP(a.DeviceIp)}
	}
	return v
}

// cursor is the last row of a page: its created_at and public ID (no internal key leaves the server).
func cursor(a ListAccountsRow) string {
	return base64.RawURLEncoding.EncodeToString([]byte(a.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + a.PublicID))
}

func parseCursor(s string) (*time.Time, *string, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	at, id, found := strings.Cut(string(raw), "|")
	if err != nil || !found || id == "" {
		return nil, nil, false
	}
	t, err := time.Parse(time.RFC3339Nano, at)
	return &t, &id, err == nil
}

// likePattern finds q anywhere, with ILIKE's wildcards in q taken literally.
func likePattern(q string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q) + "%"
}

// listAccounts is GET /api/office/accounts?role&status&q&cursor&limit: accounts below the actor, newest first.
// q matches the name or public ID, or the mobile through its blind index when it reads as a Tunisian number.
func (s *Service) listAccounts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	in := r.URL.Query()
	p := ListAccountsParams{ActorID: actor.AccountID, Lim: defaultPage}
	if v := in.Get("role"); v != "" {
		if v != string(accounts.SuperAdmin) && v != string(accounts.Admin) && v != string(accounts.Player) {
			reply(w, 0, nil, invalid("role", "common.validation.role"))
			return
		}
		p.Role = &v
	}
	if v := in.Get("status"); v != "" {
		if v != "active" && v != "paused" && v != "closed" {
			reply(w, 0, nil, invalid("status", "common.validation.status"))
			return
		}
		p.Status = &v
	}
	if q := strings.TrimSpace(in.Get("q")); q != "" {
		pattern := likePattern(q)
		p.Pattern = &pattern
		if e164, err := crypto.NormalizeMobile(q); err == nil {
			p.MobileBidx = s.Keys.MobileIndex(e164)
		}
	}
	if v := in.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxPage {
			reply(w, 0, nil, invalid("limit", "common.validation.limit"))
			return
		}
		p.Lim = int32(n) //nolint:gosec // 1–200, checked above
	}
	if v := in.Get("cursor"); v != "" {
		at, id, ok := parseCursor(v)
		if !ok {
			reply(w, 0, nil, invalid("cursor", "common.validation.cursor"))
			return
		}
		p.AfterAt, p.AfterID = at, id
	}
	rows, err := New(s.Pool).ListAccounts(ctx, p)
	if err != nil {
		internal(w, err)
		return
	}
	list := make([]accountView, 0, len(rows))
	for _, a := range rows {
		list = append(list, view(a))
	}
	out := map[string]any{"accounts": list}
	if len(rows) == int(p.Lim) {
		out["nextCursor"] = cursor(rows[len(rows)-1])
	}
	writeJSON(w, out)
}

// account is GET /api/office/accounts/{id}: one account below the actor, with its wallets.
func (s *Service) account(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	id := r.PathValue("id")
	q := New(s.Pool)
	rows, err := q.ListAccounts(ctx, ListAccountsParams{ActorID: actor.AccountID, PublicID: &id, Lim: 1})
	if err != nil {
		internal(w, err)
		return
	}
	if len(rows) == 0 {
		reply(w, 0, nil, errNotFound)
		return
	}
	wallets, err := q.Wallets(ctx, id)
	if err != nil {
		internal(w, err)
		return
	}
	v := view(rows[0])
	for _, wl := range wallets {
		v.Wallets = append(v.Wallets, map[string]any{"kind": wl.Kind, "balanceMillimes": wl.Balance})
	}
	writeJSON(w, v)
}

// findBelow finds the account {id} strictly below the actor, in tx; anything else is 404.
func findBelow(r *http.Request, tx pgx.Tx, actorID int64) (BelowRow, error) {
	a, err := New(tx).Below(r.Context(), BelowParams{PublicID: r.PathValue("id"), ActorID: actorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return a, errNotFound
	}
	return a, err
}

var errForbidden = problem{http.StatusForbidden, "FORBIDDEN", "You can't do that for this account.", nil}

// setStatus serves POST /api/office/accounts/{id}/pause and …/resume. The owner pauses anyone below; a super admin
// its admins only (spec §4). Pausing ends every session; signing in stays refused until resumed.
func (s *Service) setStatus(status, action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		actor, _ := auth.ActorFrom(ctx)
		s.plainTx(w, r, func(tx pgx.Tx) (int, any, error) {
			a, err := findBelow(r, tx, actor.AccountID)
			if err != nil {
				return 0, nil, err
			}
			if actor.Role == accounts.SuperAdmin && a.Role != string(accounts.Admin) {
				return 0, nil, errForbidden
			}
			now, err := New(tx).SetStatus(ctx, SetStatusParams{ID: a.ID, Status: status})
			if errors.Is(err, pgx.ErrNoRows) {
				return 0, nil, problem{http.StatusConflict, "CONFLICT", "This account is closed.", map[string]string{"reason": "CLOSED"}}
			} else if err != nil {
				return 0, nil, err
			}
			if status == "paused" {
				reason := "PAUSED"
				if err = auth.New(tx).RevokeAll(ctx, auth.RevokeAllParams{AccountID: a.ID, RevokeReason: &reason}); err != nil {
					return 0, nil, err
				}
			}
			if err = audit.Record(ctx, tx, audit.Entry{ActorID: actor.AccountID, Action: action, TargetID: &a.ID, IP: httpx.ClientIP(r),
				Before: map[string]any{"status": a.Status}, After: map[string]any{"status": now}}); err != nil {
				return 0, nil, err
			}
			return http.StatusOK, map[string]any{"id": r.PathValue("id"), "status": now}, nil
		})
	}
}

// signOut is POST /api/office/accounts/{id}/sign-out: end every session of an account below the actor.
func (s *Service) signOut(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := auth.ActorFrom(ctx)
	s.plainTx(w, r, func(tx pgx.Tx) (int, any, error) {
		a, err := findBelow(r, tx, actor.AccountID)
		if err != nil {
			return 0, nil, err
		}
		reason := "STAFF_SIGN_OUT"
		if err = auth.New(tx).RevokeAll(ctx, auth.RevokeAllParams{AccountID: a.ID, RevokeReason: &reason}); err != nil {
			return 0, nil, err
		}
		if err = audit.Record(ctx, tx, audit.Entry{ActorID: actor.AccountID, Action: "account.sign_out", TargetID: &a.ID, IP: httpx.ClientIP(r)}); err != nil {
			return 0, nil, err
		}
		return http.StatusOK, map[string]any{"id": r.PathValue("id")}, nil
	})
}
