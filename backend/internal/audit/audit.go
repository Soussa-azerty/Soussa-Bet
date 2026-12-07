// Package audit is the staff action log (spec §5.17): who did what to whom, before and after, from which IP.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Entry is one staff action. ActorID 0 is the system; Before and After are any JSON-able values.
type Entry struct {
	ActorID  int64
	Action   string
	TargetID *int64
	Before   any
	After    any
	IP       netip.Addr
}

// Record writes e in tx, the transaction of the change itself, so both commit or neither does. Fields whose names
// say they hold a secret (passwords, codes, tokens, secrets) are dropped at any depth.
func Record(ctx context.Context, tx pgx.Tx, e Entry) error {
	before, err := scrub(e.Before)
	if err != nil {
		return fmt.Errorf("audit: before: %w", err)
	}
	after, err := scrub(e.After)
	if err != nil {
		return fmt.Errorf("audit: after: %w", err)
	}
	p := InsertParams{Action: e.Action, TargetID: e.TargetID, Before: before, After: after}
	if e.ActorID != 0 {
		p.ActorID = &e.ActorID
	}
	if e.IP.IsValid() {
		p.Ip = &e.IP
	}
	if err := New(tx).Insert(ctx, p); err != nil {
		return fmt.Errorf("audit: %w", err)
	}
	return nil
}

func scrub(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var tree any
	if err := json.Unmarshal(b, &tree); err != nil {
		return nil, err
	}
	return json.Marshal(drop(tree))
}

func drop(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			if secret(k) {
				delete(t, k)
			} else {
				t[k] = drop(child)
			}
		}
	case []any:
		for i := range t {
			t[i] = drop(t[i])
		}
	}
	return v
}

func secret(key string) bool {
	k := strings.ToLower(key)
	return strings.Contains(k, "password") || strings.Contains(k, "secret") || strings.Contains(k, "token") ||
		strings.Contains(k, "otp") || strings.HasSuffix(k, "code") || k == "pin"
}
