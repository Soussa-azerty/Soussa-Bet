// Package settings holds the owner's typed, versioned settings: defaults in code, the owner's changes in the
// database, each change kept in settings_history and audited.
package settings

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"

	"github.com/jackc/pgx/v5"

	"soussabet/backend/internal/audit"
)

// Get returns the defaults overlaid with what the owner changed.
// shortcut: reads the database on every call (a few tiny rows); add the plan's 10 s cache + NOTIFY when the
// per-request reads show up in latency.
func Get(ctx context.Context, q DBTX) (Settings, error) {
	rows, err := New(q).Sections(ctx)
	if err != nil {
		return Settings{}, fmt.Errorf("settings: %w", err)
	}
	s := Defaults()
	for _, r := range rows {
		if err := s.load(r.Key, r.Value); err != nil {
			return Settings{}, err
		}
	}
	return s, nil
}

// Update saves next. Each section that differs from what's in force gets a new version, a history row with the
// previous value and an audit row; unchanged sections write nothing.
func Update(ctx context.Context, tx pgx.Tx, actorID int64, ip netip.Addr, next Settings) (Settings, error) {
	q := New(tx)
	rows, err := q.LockSections(ctx)
	if err != nil {
		return Settings{}, fmt.Errorf("settings: %w", err)
	}
	current := Defaults()
	for _, r := range rows {
		if err := current.load(r.Key, r.Value); err != nil {
			return Settings{}, err
		}
	}
	was, now := current.sections(), next.sections()
	for _, key := range sectionKeys {
		before, err1 := json.Marshal(was[key])
		after, err2 := json.Marshal(now[key])
		if err1 != nil || err2 != nil {
			return Settings{}, fmt.Errorf("settings: %s: %w", key, err1)
		}
		if bytes.Equal(before, after) {
			continue
		}
		version, err := q.Save(ctx, SaveParams{Key: key, Value: after, UpdatedBy: actorID})
		if err != nil {
			return Settings{}, fmt.Errorf("settings: save %s: %w", key, err)
		}
		if err := q.AddHistory(ctx, AddHistoryParams{Key: key, Version: version, Previous: before, Value: after, ChangedBy: actorID}); err != nil {
			return Settings{}, fmt.Errorf("settings: history %s: %w", key, err)
		}
		if err := audit.Record(ctx, tx, audit.Entry{ActorID: actorID, Action: "settings.update", IP: ip,
			Before: map[string]json.RawMessage{key: before}, After: map[string]json.RawMessage{key: after}}); err != nil {
			return Settings{}, err
		}
	}
	return next, nil
}

// ReadyCheck fails while any setting still holds a placeholder; the api adds it to /readyz in production.
func ReadyCheck(q DBTX) func(context.Context) error {
	return func(ctx context.Context) error {
		s, err := Get(ctx, q)
		if err != nil {
			return err
		}
		if p := Placeholders(s); len(p) > 0 {
			return fmt.Errorf("settings still hold placeholders: %s", strings.Join(p, ", "))
		}
		return nil
	}
}

var sectionKeys = []string{"signIn", "counters", "cashback", "betting", "sms", "passwordReset", "rtp", "promos"}

func (s *Settings) sections() map[string]any {
	return map[string]any{"signIn": &s.SignIn, "counters": &s.Counters, "cashback": &s.Cashback, "betting": &s.Betting,
		"sms": &s.SMS, "passwordReset": &s.PasswordReset, "rtp": &s.RTP, "promos": &s.Promos}
}

// load overlays one stored section; fields missing from it keep their defaults, unknown sections are ignored.
func (s *Settings) load(key string, value []byte) error {
	if dst, ok := s.sections()[key]; ok {
		if err := json.Unmarshal(value, dst); err != nil {
			return fmt.Errorf("settings: section %s: %w", key, err)
		}
	}
	return nil
}
