package auth

import (
	"context"
	"net/http"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"

	"soussabet/backend/internal/httpx"
)

// NewAccessVerifier checks the JWT Cloudflare Access adds to every request it lets through to the office host:
// signed by the team's keys (fetched from <team>/cdn-cgi/access/certs and cached), issued by the team, for this
// application (aud = the Access application's AUD tag).
func NewAccessVerifier(ctx context.Context, teamDomain, aud string) *oidc.IDTokenVerifier {
	issuer := "https://" + strings.TrimSuffix(strings.TrimPrefix(teamDomain, "https://"), "/") // with or without the scheme
	keys := oidc.NewRemoteKeySet(ctx, issuer+"/cdn-cgi/access/certs")
	return oidc.NewVerifier(issuer, keys, &oidc.Config{ClientID: aud})
}

// RequireAccess refuses office requests that didn't come through Cloudflare Access (Cf-Access-Jwt-Assertion).
func RequireAccess(v *oidc.IDTokenVerifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			jwt := r.Header.Get("Cf-Access-Jwt-Assertion")
			if jwt == "" {
				httpx.WriteProblem(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Sign in through Cloudflare Access.", nil)
				return
			}
			if _, err := v.Verify(r.Context(), jwt); err != nil {
				httpx.WriteProblem(w, http.StatusUnauthorized, "UNAUTHENTICATED", "Sign in through Cloudflare Access.", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
