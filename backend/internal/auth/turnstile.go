// Package auth signs people in (spec §5.4–§5.5, §10.3): Turnstile on the public forms, Cloudflare Access on the
// office host, sessions with the one-device and one-IP rules, staff TOTP and password resets.
package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

var ErrTurnstile = errors.New("auth: the Turnstile check failed") // 403 TURNSTILE_FAILED

const siteverifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// VerifyTurnstile asks Cloudflare whether token is a challenge passed from ip. Anything but a clear yes fails.
func VerifyTurnstile(ctx context.Context, client *http.Client, secret, token, ip string) error {
	if token == "" || secret == "" {
		return ErrTurnstile
	}
	form := url.Values{"secret": {secret}, "response": {token}, "remoteip": {ip}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, siteverifyURL, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrTurnstile, err)
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		Success bool `json:"success"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || !out.Success {
		return ErrTurnstile
	}
	return nil
}

// Turnstile is the check as the handlers use it. Without a secret it fails closed, except in dev (Dev true),
// where there is no widget to pass.
type Turnstile struct {
	Secret string
	Dev    bool
	Client *http.Client
}

func (t Turnstile) Verify(ctx context.Context, token, ip string) error {
	if t.Dev && t.Secret == "" {
		return nil
	}
	client := t.Client
	if client == nil {
		client = http.DefaultClient
	}
	return VerifyTurnstile(ctx, client, t.Secret, token, ip)
}
