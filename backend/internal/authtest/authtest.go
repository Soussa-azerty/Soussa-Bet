// Package authtest gives feature tests a signed-in browser without the sign-in steps: it writes an active session
// for an account straight into the database (auth's own queries) and sends requests the way the frontend does.
package authtest

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/netip"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/crypto"
)

// Browser is one signed-in device on one host.
type Browser struct {
	t       testing.TB
	base    string
	Host    string
	IP      string
	session string
	device  string
	jar     bool // keeps the cookies the server sets (Anonymous)
}

// SignIn opens a fully signed-in session for accountID from ip on host (office.localhost for staff).
func SignIn(t testing.TB, pool *pgxpool.Pool, base, host string, accountID int64, ip string) *Browser {
	t.Helper()
	ctx := context.Background()
	device, deviceHash := crypto.NewToken()
	session, sessionHash := crypto.NewToken()
	q := auth.New(pool)
	deviceID, err := q.InsertDevice(ctx, auth.InsertDeviceParams{AccountID: accountID, TokenHash: deviceHash[:], Kind: "desktop", Label: "Windows · Chrome"})
	if err != nil {
		t.Fatal(err)
	}
	if err := q.InsertSession(ctx, auth.InsertSessionParams{AccountID: accountID, DeviceID: deviceID, TokenHash: sessionHash[:],
		Ip: netip.MustParseAddr(ip), Stage: "active", ExpiresAt: time.Now().Add(12 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	return &Browser{t: t, base: base, Host: host, IP: ip, session: session, device: device}
}

// Anonymous is a signed-out browser on host from ip. Like a real one it keeps the session and device cookies the
// server sets, so a sign-up or sign-in leaves it signed in.
func Anonymous(t testing.TB, base, host, ip string) *Browser {
	return &Browser{t: t, base: base, Host: host, IP: ip, jar: true}
}

// Reply is a decoded answer.
type Reply struct {
	Status int
	Header http.Header
	Body   map[string]any
	Raw    string
}

// Code is the problem code of an error answer.
func (r Reply) Code() string { s, _ := r.Body["code"].(string); return s }

// Do sends a request as the frontend would (same-site Origin, JSON, the session cookies). key, when not empty, is
// the Idempotency-Key.
func (b *Browser) Do(method, path string, body any, key string) Reply {
	b.t.Helper()
	resp := b.send(method, path, body, key)
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	r := Reply{Status: resp.StatusCode, Header: resp.Header, Raw: string(raw)}
	_ = json.Unmarshal(raw, &r.Body)
	return r
}

// Stream sends a request like Do and hands the body to read line by line, without keeping it (large exports). It
// returns read's result and the status.
func (b *Browser) Stream(method, path string, read func(*bufio.Scanner) int) (result, status int) {
	b.t.Helper()
	resp := b.send(method, path, nil, "")
	defer func() { _ = resp.Body.Close() }()
	return read(bufio.NewScanner(resp.Body)), resp.StatusCode
}

func (b *Browser) send(method, path string, body any, key string) *http.Response {
	b.t.Helper()
	var rd io.Reader
	if body != nil {
		buf, _ := json.Marshal(body)
		rd = bytes.NewReader(buf)
	}
	req, _ := http.NewRequest(method, b.base+path, rd)
	req.Host = b.Host
	req.Header.Set("CF-Connecting-IP", b.IP)
	req.Header.Set("Origin", "https://"+b.Host)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	req.AddCookie(&http.Cookie{Name: "__Host-sb_sess", Value: b.session}) //nolint:gosec // a client sending cookies back
	req.AddCookie(&http.Cookie{Name: "__Host-sb_dev", Value: b.device})   //nolint:gosec // a client sending cookies back
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		b.t.Fatal(err)
	}
	for _, c := range resp.Cookies() {
		switch {
		case !b.jar:
		case c.Name == "__Host-sb_sess":
			b.session = c.Value
		case c.Name == "__Host-sb_dev":
			b.device = c.Value
		}
	}
	return resp
}
