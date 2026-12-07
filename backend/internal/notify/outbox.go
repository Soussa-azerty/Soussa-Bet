package notify

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/settings"
	"soussabet/backend/internal/tunis"
)

var (
	ErrNotTunisianMobile = errors.New("notify: SMS go to Tunisian mobiles only")
	ErrSMSCap            = errors.New("notify: this mobile reached its daily SMS cap") // 409 LIMIT_REACHED SMS_CAP
)

// SMS is a message to queue: To is a mobile as typed, Template a key of templates/<Lang>.txt.
type SMS struct {
	To       string
	Template string
	Lang     string
	Data     map[string]string
}

// Outbox queues and sends SMS; Keys seals the number and the text while they wait.
type Outbox struct {
	Keys *crypto.Keyring
}

const maxAttempts = 8

// AAD per column: a sealed number can't be passed off as a sealed text.
var aadMobile, aadBody = []byte("sms_messages.mobile"), []byte("sms_messages.body")

// Enqueue writes m in tx, the transaction of the change it announces: rolled back, it's never sent. The owner's
// daily cap per mobile (Tunis day) applies; an unset cap (a placeholder) caps nothing.
// shortcut: the cap is counted, not locked, so two SMS queued at the same instant can pass it by one.
func (o Outbox) Enqueue(ctx context.Context, tx pgx.Tx, m SMS) error {
	to, err := crypto.NormalizeMobile(m.To)
	if err != nil {
		return ErrNotTunisianMobile
	}
	text, err := Render(m.Template, m.Lang, m.Data)
	if err != nil {
		return err
	}
	s, err := settings.Get(ctx, tx)
	if err != nil {
		return err
	}
	q, bidx := New(tx), o.Keys.MobileIndex(to)
	if limit := s.SMS.PerMobilePerDay; limit != nil {
		start, _ := tunis.Bounds(tunis.DayOf(time.Now()))
		n, countErr := q.CountSince(ctx, CountSinceParams{MobileBidx: bidx, CreatedAt: start})
		if countErr != nil {
			return fmt.Errorf("notify: cap: %w", countErr)
		}
		if n >= int64(*limit) {
			return ErrSMSCap
		}
	}
	mobileEnc, keyID, err := o.Keys.Seal([]byte(to), aadMobile)
	if err != nil {
		return err
	}
	bodyEnc, _, err := o.Keys.Seal([]byte(text), aadBody)
	if err != nil {
		return err
	}
	if err := q.Insert(ctx, InsertParams{MobileEnc: mobileEnc, MobileBidx: bidx, BodyEnc: bodyEnc, KeyID: keyID,
		Template: m.Template, Lang: m.Lang}); err != nil {
		return fmt.Errorf("notify: queue: %w", err)
	}
	return nil
}

// Dispatch sends every message that's due and returns how many went out. Each message is its own transaction,
// locked while it's sent; a failure is retried with backoff and, after 8 attempts, kept as dead. Sent or dead,
// the text is wiped.
func (o Outbox) Dispatch(ctx context.Context, pool *pgxpool.Pool, s Sender) (int, error) {
	return o.dispatch(ctx, pool, s, time.Now)
}

func (o Outbox) dispatch(ctx context.Context, pool *pgxpool.Pool, s Sender, now func() time.Time) (int, error) {
	sent := 0
	for {
		done := false
		err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
			q := New(tx)
			m, err := q.NextDue(ctx, now())
			if errors.Is(err, pgx.ErrNoRows) {
				done = true
				return nil
			}
			if err != nil {
				return err
			}
			to, err := o.Keys.Open(m.MobileEnc, aadMobile, m.KeyID)
			if err != nil {
				return err
			}
			text, err := o.Keys.Open(m.BodyEnc, aadBody, m.KeyID)
			if err != nil {
				return err
			}
			providerID, sendErr := s.Send(ctx, string(to), string(text), fmt.Sprintf("sms-%d", m.ID))
			if sendErr == nil {
				sent++
				return q.MarkSent(ctx, MarkSentParams{ID: m.ID, ProviderID: &providerID, SentAt: ptr(now())})
			}
			attempts, reason := m.Attempts+1, sendErr.Error()
			if attempts >= maxAttempts {
				return q.MarkDead(ctx, MarkDeadParams{ID: m.ID, Attempts: attempts, LastError: &reason})
			}
			return q.Retry(ctx, RetryParams{ID: m.ID, Attempts: attempts, NextAttemptAt: now().Add(backoff(int(attempts))), LastError: &reason})
		})
		if err != nil {
			return sent, fmt.Errorf("notify: dispatch: %w", err)
		}
		if done {
			return sent, nil
		}
	}
}

// backoff after the attempt-th failure: 1 s, 3 s, 9 s … ×3 each time, capped at 5 min, so the 8 attempts span
// from a second to five minutes apart.
func backoff(attempt int) time.Duration {
	d := time.Second
	for i := 1; i < attempt && d < 5*time.Minute; i++ {
		d *= 3
	}
	return min(d, 5*time.Minute)
}

func ptr[T any](v T) *T { return &v }

// Down says whether the SMS provider is failing: a queued message has failed three times (about 13 s of retries).
// Counter cash-outs wait while it is (spec §11.6: their code couldn't reach the player); other SMS just queue.
// shortcut: one number the provider keeps refusing also reads as down until that message goes dead (~10 min).
func Down(ctx context.Context, q DBTX) (bool, error) {
	down, err := New(q).ProviderFailing(ctx)
	if err != nil {
		return false, fmt.Errorf("notify: down: %w", err)
	}
	return down, nil
}

// Language is the language a player chose for their texts (players.language). Staff have no players row: they get
// fallback, the browser's language (auth.Lang).
func Language(ctx context.Context, q DBTX, accountID int64, fallback string) (string, error) {
	lang, err := New(q).PlayerLanguage(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fallback, nil
	}
	return lang, err
}
