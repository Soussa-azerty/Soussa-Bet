package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/money"
)

// EmailByDefault are the topics that go by email until the player chooses (player.defaults must agree; its test
// checks). Security always goes by email when the player has an address.
var EmailByDefault = []string{"money"}

// Emails sends an email copy of in-app notifications (migration 0022): Plan picks which new notifications get one,
// Dispatch sends what's due with retries. Site is the players' site, linked from every email.
type Emails struct {
	Keys *crypto.Keyring
	Site string
}

// planLookback is how far back Plan looks for notifications without a row: past it, an email would come too late.
const planLookback = 24 * time.Hour

// Plan gives every notification of the last day without an email row its row, queued or skipped, and says how many.
func (e Emails) Plan(ctx context.Context, q DBTX, now time.Time) (int64, error) {
	n, err := New(q).PlanEmails(ctx, PlanEmailsParams{DefaultTopics: EmailByDefault, Since: now.Add(-planLookback)})
	if err != nil {
		return 0, fmt.Errorf("notify: plan emails: %w", err)
	}
	return n, nil
}

// Dispatch sends every email that's due and returns how many went out; each is its own transaction, locked while
// it's sent. A failure is retried with the SMS backoff and kept as dead after 8 attempts, or at once when the
// provider refuses it for good (ErrPermanent).
func (e Emails) Dispatch(ctx context.Context, pool *pgxpool.Pool, s EmailSender) (int, error) {
	return e.dispatch(ctx, pool, s, time.Now)
}

func (e Emails) dispatch(ctx context.Context, pool *pgxpool.Pool, s EmailSender, now func() time.Time) (int, error) {
	sent := 0
	for {
		done := false
		err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
			q := New(tx)
			m, err := q.NextEmail(ctx, now())
			if errors.Is(err, pgx.ErrNoRows) {
				done = true
				return nil
			}
			if err != nil {
				return err
			}
			to, sendErr := e.Keys.Open(m.EmailEnc, emailAAD(m.PlayerID), m.KeyID)
			var subject, body, providerID string
			if sendErr == nil {
				subject, body, sendErr = renderEmail(m.Template, m.Lang, m.Data, e.Site)
				if sendErr != nil {
					sendErr = errors.Join(ErrPermanent, sendErr) // a template bug won't fix itself on retry
				}
			}
			if sendErr == nil {
				providerID, sendErr = s.SendEmail(ctx, string(to), subject, body, "notification-"+strconv.FormatInt(m.NotificationID, 10))
			}
			if sendErr == nil {
				sent++
				return q.MarkEmailSent(ctx, MarkEmailSentParams{NotificationID: m.NotificationID, ProviderID: &providerID, SentAt: ptr(now())})
			}
			attempts, reason := m.Attempts+1, sendErr.Error()
			if attempts >= maxAttempts || errors.Is(sendErr, ErrPermanent) {
				return q.MarkEmailDead(ctx, MarkEmailDeadParams{NotificationID: m.NotificationID, Attempts: attempts, LastError: &reason})
			}
			return q.RetryEmail(ctx, RetryEmailParams{NotificationID: m.NotificationID, Attempts: attempts,
				NextAttemptAt: now().Add(backoff(int(attempts))), LastError: &reason})
		})
		if err != nil {
			return sent, fmt.Errorf("notify: dispatch emails: %w", err)
		}
		if done {
			return sent, nil
		}
	}
}

// emailAAD is office.ContactAAD("email", id): the sealed email is bound to its account (notify can't import office).
func emailAAD(accountID int64) []byte {
	return []byte("contacts.email:" + strconv.FormatInt(accountID, 10))
}

// renderEmail is a notification's subject and plain-text body in lang. Data values become placeholders: a
// "…Millimes" number is formatted as money under the name without the suffix ({amount}); {site} is the site. A
// template without an email of its own gets the generic "notification" one, which shows none of the data.
func renderEmail(template, lang string, data []byte, site string) (subject, body string, err error) {
	texts, ok := emailTexts[lang]
	if !ok {
		texts = emailTexts["fr"]
	}
	if _, ok := texts[template+".subject"]; !ok {
		template = "notification"
	}
	var raw map[string]any
	if len(data) > 0 {
		if err := json.Unmarshal(data, &raw); err != nil {
			return "", "", fmt.Errorf("notify: %s data: %w", template, err)
		}
	}
	values := map[string]string{"site": site}
	for k, v := range raw {
		switch v := v.(type) {
		case float64:
			if name, isMoney := strings.CutSuffix(k, "Millimes"); isMoney {
				values[strings.ToLower(name)] = money.Format(money.Millimes(int64(v)), lang)
			} else {
				values[strings.ToLower(k)] = strconv.FormatFloat(v, 'f', -1, 64)
			}
		case string:
			values[strings.ToLower(k)] = v
		}
	}
	if subject, err = fill(texts[template+".subject"], values); err != nil {
		return "", "", fmt.Errorf("notify: %s: %w", template, err)
	}
	if body, err = fill(texts[template+".body"], values); err != nil {
		return "", "", fmt.Errorf("notify: %s: %w", template, err)
	}
	return subject, body, nil
}

// fill replaces each {name} of text once (a value containing braces stays as it is); a missing value is an error.
func fill(text string, values map[string]string) (string, error) {
	var missing []string
	out := slot.ReplaceAllStringFunc(strings.ReplaceAll(text, `\n`, "\n"), func(s string) string {
		v, ok := values[s[1:len(s)-1]]
		if !ok {
			missing = append(missing, s)
		}
		return v
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("needs %s", strings.Join(missing, ", "))
	}
	return out, nil
}

// emailTexts[lang]["<template>.subject" | "<template>.body"], from templates/email_<lang>.txt (key = text per line,
// \n for a line break in a body).
var emailTexts = func() map[string]map[string]string {
	all := map[string]map[string]string{}
	for _, lang := range []string{"en", "fr", "ar"} {
		b, err := files.ReadFile("templates/email_" + lang + ".txt")
		if err != nil {
			panic(err) // embedded at build time
		}
		all[lang] = map[string]string{}
		for _, line := range strings.Split(string(b), "\n") {
			if key, text, ok := strings.Cut(line, " = "); ok && !strings.HasPrefix(line, "#") {
				all[lang][strings.TrimSpace(key)] = strings.TrimSpace(text)
			}
		}
	}
	return all
}()
