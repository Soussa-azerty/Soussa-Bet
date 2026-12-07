// Package payments is online money (spec §5.14): deposits through a provider's hosted page, credited only from a
// verified webhook (DP-), and online withdrawals held from cash until the provider pays them out or the owner
// processes them (WD-). Providers sit behind Gateway; until O5 picks one, only the fake (package fake) exists.
package payments

import (
	"context"
	"errors"
	"net/http"
	"time"

	"soussabet/backend/internal/money"
)

// Gateway is a payment provider. Every real adapter must pass contract.RunGatewayContract (spec §12).
type Gateway interface {
	// CreateDeposit opens the provider's hosted page for a deposit; the player is sent to redirectURL.
	CreateDeposit(ctx context.Context, in DepositRequest) (redirectURL, providerRef string, err error)
	// CreatePayout asks the provider to pay a withdrawal out. The same Ref twice makes one payout. ErrManual: the
	// owner processes it (O15); ErrRefused: the provider definitively won't; any other error may have reached it.
	CreatePayout(ctx context.Context, in PayoutRequest) (providerRef string, err error)
	// ParseWebhook verifies a delivery's signature over its raw body and timestamp (ErrBadSignature, also when it was
	// signed more than 60 s away from now, spec §10.5) and reads its event.
	ParseWebhook(r *http.Request, body []byte) (Event, error)
}

// DepositRequest is a deposit as the provider gets it. Ref is ours (DP-…), the merchant reference the provider
// echoes in its events; ReturnURL is where its page sends the player back.
type DepositRequest struct {
	Ref       string
	Amount    money.Millimes
	Method    string // card | eWallet | mobile | bank | voucher
	ReturnURL string
}

// PayoutRequest is an online withdrawal as the provider gets it; Ref is ours (WD-…).
type PayoutRequest struct {
	Ref    string
	Amount money.Millimes
	Method string // card | mobile | bank
}

// Event is what a webhook says happened. ID is the provider's event ID (a retry repeats it); Ref is our reference.
type Event struct {
	ID, Ref, ProviderRef string
	Kind                 string
	Amount               money.Millimes
	At                   time.Time
}

// Event kinds.
const (
	DepositSucceeded = "deposit_succeeded"
	DepositFailed    = "deposit_failed"
	PayoutSucceeded  = "payout_succeeded"
	PayoutFailed     = "payout_failed"
)

var (
	ErrManual       = errors.New("payments: this payout is processed by the owner")
	ErrRefused      = errors.New("payments: the provider refused this payout")
	ErrBadSignature = errors.New("payments: the webhook's signature doesn't verify")
	ErrAmount       = errors.New("payments: the amount is outside the provider's minimum and maximum")
)
