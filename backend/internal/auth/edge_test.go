package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

// toServer sends every request to srv, whatever URL it was for (here: Cloudflare's siteverify).
type toServer struct{ srv *httptest.Server }

func (s toServer) RoundTrip(r *http.Request) (*http.Response, error) {
	u, _ := url.Parse(s.srv.URL)
	r.URL.Scheme, r.URL.Host = u.Scheme, u.Host
	return http.DefaultTransport.RoundTrip(r)
}

func siteverify(t *testing.T, success bool) (*http.Client, *url.Values) {
	t.Helper()
	got := &url.Values{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/turnstile/v0/siteverify" || r.Method != http.MethodPost {
			t.Errorf("request to %s %s", r.Method, r.URL.Path)
		}
		_ = r.ParseForm()
		*got = r.PostForm
		_ = json.NewEncoder(w).Encode(map[string]any{"success": success})
	}))
	t.Cleanup(srv.Close)
	return &http.Client{Transport: toServer{srv}}, got
}

func TestTurnstileSuccessAndFailure(t *testing.T) {
	client, sent := siteverify(t, true)
	if err := VerifyTurnstile(context.Background(), client, "secret-1", "token-1", "196.203.1.14"); err != nil {
		t.Fatalf("passed challenge: %v", err)
	}
	if sent.Get("secret") != "secret-1" || sent.Get("response") != "token-1" || sent.Get("remoteip") != "196.203.1.14" {
		t.Fatalf("siteverify got %v", *sent)
	}
	client, _ = siteverify(t, false)
	if err := VerifyTurnstile(context.Background(), client, "secret-1", "token-1", "196.203.1.14"); !errors.Is(err, ErrTurnstile) {
		t.Fatalf("failed challenge: %v, want ErrTurnstile", err)
	}
	if err := VerifyTurnstile(context.Background(), client, "secret-1", "", "196.203.1.14"); !errors.Is(err, ErrTurnstile) {
		t.Fatalf("no token: %v, want ErrTurnstile", err)
	}
}

func TestTurnstileBypassOnlyInDev(t *testing.T) {
	if err := (Turnstile{Dev: true}).Verify(context.Background(), "", "127.0.0.1"); err != nil {
		t.Fatalf("dev without a secret: %v, want the check skipped", err)
	}
	if err := (Turnstile{}).Verify(context.Background(), "token", "127.0.0.1"); !errors.Is(err, ErrTurnstile) {
		t.Fatalf("staging/prod without a secret: %v, want ErrTurnstile (fail closed)", err)
	}
}

// accessToken signs a Cloudflare Access-style JWT (RS256) with key.
func accessToken(t *testing.T, key *rsa.PrivateKey, aud string, exp time.Time) string {
	t.Helper()
	enc := func(v any) string {
		b, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	head := enc(map[string]string{"alg": "RS256", "typ": "JWT", "kid": "test"})
	body := enc(map[string]any{"iss": "https://team.cloudflareaccess.com", "aud": []string{aud},
		"email": "staff@example.tn", "exp": exp.Unix(), "iat": time.Now().Unix()})
	sum := sha256.Sum256([]byte(head + "." + body))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return head + "." + body + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func accessGuard(t *testing.T) (http.Handler, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	v := oidc.NewVerifier("https://team.cloudflareaccess.com", &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}},
		&oidc.Config{ClientID: "app-aud"})
	return RequireAccess(v)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })), key
}

func call(h http.Handler, jwt string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/api/office/overview", nil)
	if jwt != "" {
		r.Header.Set("Cf-Access-Jwt-Assertion", jwt)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestAccessMissingHeader401(t *testing.T) {
	h, _ := accessGuard(t)
	if rec := call(h, ""); rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "UNAUTHENTICATED") {
		t.Fatalf("no Access JWT: %d %s, want 401", rec.Code, rec.Body)
	}
}

func TestAccessValidJWT(t *testing.T) {
	h, key := accessGuard(t)
	if rec := call(h, accessToken(t, key, "app-aud", time.Now().Add(time.Hour))); rec.Code != http.StatusNoContent {
		t.Fatalf("valid Access JWT: %d %s, want the handler", rec.Code, rec.Body)
	}
	if rec := call(h, accessToken(t, key, "app-aud", time.Now().Add(-time.Minute))); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired Access JWT: %d, want 401", rec.Code)
	}
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	if rec := call(h, accessToken(t, other, "app-aud", time.Now().Add(time.Hour))); rec.Code != http.StatusUnauthorized {
		t.Fatalf("JWT signed by another key: %d, want 401", rec.Code)
	}
}

func TestAccessWrongAUD401(t *testing.T) {
	h, key := accessGuard(t)
	if rec := call(h, accessToken(t, key, "another-app", time.Now().Add(time.Hour))); rec.Code != http.StatusUnauthorized {
		t.Fatalf("JWT for another Access app: %d, want 401", rec.Code)
	}
}
