package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// ErrPermanent marks a send the provider refused for good (a bad address, an unverified domain, a revoked key):
// Dispatch gives up at once instead of retrying.
var ErrPermanent = errors.New("notify: refused by the email provider")

// EmailSender is an email provider. idempotencyKey lets it drop an email we retried after it already sent it.
type EmailSender interface {
	SendEmail(ctx context.Context, to, subject, text, idempotencyKey string) (providerID string, err error)
}

// ResendSender sends through Resend's API (https://resend.com/docs/api-reference/emails/send-email).
type ResendSender struct {
	APIKey  string
	From    string // "SoussaBet <no-reply@example.tn>", on a domain verified in Resend
	BaseURL string // empty: https://api.resend.com
	Client  *http.Client
}

func (s *ResendSender) SendEmail(ctx context.Context, to, subject, text, idempotencyKey string) (string, error) {
	body, err := json.Marshal(map[string]any{"from": s.From, "to": []string{to}, "subject": subject, "text": text})
	if err != nil {
		return "", err
	}
	base := s.BaseURL
	if base == "" {
		base = "https://api.resend.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/emails", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+s.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", idempotencyKey)
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("resend: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode/100 != 2 {
		var e struct{ Name, Message string }
		_ = json.Unmarshal(raw, &e)
		err := fmt.Errorf("resend %d %s: %s", resp.StatusCode, e.Name, e.Message)
		// 4xx is our request or account; 429 (rate limit) and 5xx pass with time.
		if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
			return "", errors.Join(ErrPermanent, err)
		}
		return "", err
	}
	var out struct{ ID string }
	if err := json.Unmarshal(raw, &out); err != nil || out.ID == "" {
		return "", fmt.Errorf("resend: unexpected answer %q", raw)
	}
	return out.ID, nil
}
