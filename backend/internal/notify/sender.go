// Package notify sends SMS (spec §5.15) through a transactional outbox: Enqueue writes the message in the same
// transaction as the business change, Dispatch sends what's due with retries. The SMS provider is open (O5): a
// fake stands in until it's chosen.
package notify

import "context"

// Sender is an SMS provider. idempotencyKey lets a provider drop a message we retried after it already sent it.
type Sender interface {
	Send(ctx context.Context, to, text, idempotencyKey string) (providerID string, err error)
}
