package auth

import (
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"soussabet/backend/internal/accounts"
	"soussabet/backend/internal/audit"
	"soussabet/backend/internal/httpx"
)

// Handler registers the sign-in routes on mux and returns it behind what every API request goes through: the
// same-site check for changes, then the session. Feature routes are registered on the same mux.
func (s *Service) Handler(mux *http.ServeMux) http.Handler {
	mux.HandleFunc("GET /api/session", s.getSession)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	mux.HandleFunc("POST /api/auth/device-takeover", s.takeover)
	mux.HandleFunc("POST /api/auth/totp", s.totp)
	mux.HandleFunc("POST /api/office/me/totp/enroll", s.enroll)
	mux.HandleFunc("POST /api/office/me/totp/confirm", s.confirmEnrollment)
	mux.HandleFunc("POST /api/auth/password-reset-requests", s.requestReset)
	mux.HandleFunc("POST /api/auth/password", s.changePassword)
	mux.Handle("POST /api/office/accounts/{id}/password", RequireRole(accounts.Owner, accounts.SuperAdmin)(http.HandlerFunc(s.staffReset)))
	mux.Handle("GET /api/office/password-reset-requests", RequireRole(accounts.Owner)(http.HandlerFunc(s.resetQueue)))
	mux.Handle("GET /api/office/audit", RequireRole(accounts.Owner)(audit.ListHandler(s.Pool)))
	return sameSite(s.Session(httpx.RecordRoute(mux)))
}

func (s *Service) getSession(w http.ResponseWriter, r *http.Request) {
	st, _ := r.Context().Value(stateKey{}).(*state)
	if !signedIn(w, st) {
		return
	}
	writeJSON(w, st.body)
}

func (s *Service) logout(w http.ResponseWriter, r *http.Request) {
	if st, ok := r.Context().Value(stateKey{}).(*state); ok && st.stage != "" {
		reason := "LOGOUT"
		if err := New(s.Pool).Revoke(r.Context(), RevokeParams{ID: st.actor.SessionID, RevokeReason: &reason}); err != nil {
			internal(w, err)
			return
		}
	}
	setCookie(w, sessionCookie, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

// sameSite refuses changes that don't come from our own pages (spec §8.1, CSRF): the Origin must be this host
// (without an Origin, Sec-Fetch-Site must say same-origin or same-site), and a body must be JSON.
func sameSite(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		ok := false
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			ok = err == nil && u.Hostname() == hostname(r.Host)
		} else {
			site := r.Header.Get("Sec-Fetch-Site")
			ok = site == "same-origin" || site == "same-site"
		}
		if ok && r.ContentLength != 0 {
			media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			ok = err == nil && media == "application/json"
		}
		if !ok {
			httpx.WriteProblem(w, http.StatusForbidden, "FORBIDDEN", "This request must come from the SoussaBet365 site.", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func hostname(hostport string) string {
	if u, err := url.Parse("//" + hostport); err == nil {
		return u.Hostname()
	}
	return hostport
}

// Lang picks a language from the browser's: en, fr or ar, French otherwise. Texts to a player use the language they
// chose (notify.Language); this is the fallback, and the language of texts to staff and of a sign-up's first code.
func Lang(r *http.Request) string {
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		tag := strings.ToLower(strings.TrimSpace(strings.SplitN(part, ";", 2)[0]))
		for _, l := range []string{"en", "fr", "ar"} {
			if tag == l || strings.HasPrefix(tag, l+"-") {
				return l
			}
		}
	}
	return "fr"
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			httpx.WriteProblem(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "The request is too large.", nil)
			return false
		}
		httpx.WriteProblem(w, http.StatusBadRequest, "VALIDATION", "The request isn't valid JSON.", nil)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(v)
}

func internal(w http.ResponseWriter, err error) {
	slog.Error("auth", "error", err.Error())
	httpx.WriteProblem(w, http.StatusInternalServerError, "INTERNAL", "Something went wrong. Please try again.", nil)
}
