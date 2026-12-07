# Choosing the payment provider (O5)

No provider is named until the user decides O5 (spec §15). Until then the backend runs only the fake gateway
(`backend/internal/payments/fake`), outside production; in production the deposit and withdrawal routes answer
`503 PROVIDER_UNAVAILABLE`. A real provider plugs in as one adapter behind `payments.Gateway` and must pass
`contract.RunGatewayContract` (`backend/internal/payments/contract`) before it goes live.

Do not integrate a provider that works without a licence (Decisions: legal side last, O1).

## Checklist

Each line needs a yes, with the provider's documentation or contract as the source.

| # | Need | Why | Where it lands |
| --- | --- | --- | --- |
| 1 | **TND, with 3 decimals** (millimes), in and out | Amounts are whole millimes end to end (spec §5.1); a provider that rounds to 2 decimals or converts currency breaks the books | `money.Millimes` in `DepositRequest`, `PayoutRequest`, `Event.Amount` |
| 2 | **Hosted payment page** for card, e-wallet, mobile payment, bank transfer and voucher (the Deposit screen's five methods) | Card data never touches our servers; the player finishes on the provider's page (spec §5.14) | `CreateDeposit` → `redirectURL` |
| 3 | **Our reference echoed** in every webhook (merchant order ID / metadata) | Webhooks find the payment by our `DP-`/`WD-` reference, even when they beat our own commit or a payout's answer was lost | `Event.Ref` |
| 4 | **Signed webhooks**: HMAC (or better) over the raw body **and a timestamp**; we reject a skew over 60 s | Only a verified webhook credits a deposit; a replayed one must fail (spec §10.5) | `ParseWebhook` → `ErrBadSignature` |
| 5 | **Stable event IDs**: a retried webhook repeats its ID | One credit per event, retries included (Review Focus #2) | `Event.ID`, `payment_events (provider, event_id)` |
| 6 | **Retries** until we answer 2xx, ideally for a day or more | We answer 5xx when we can't apply an event yet; the retry finishes it | the webhook handler |
| 7 | **Source IPs published** (or mTLS) | The edge only lets the provider's addresses reach `hooks.[DOMAIN]` (spec §10.2, §10.5) | Cloudflare WAF hooks allowlist |
| 8 | **Payout API** to card, mobile payment and bank, **idempotent on our reference** — or the owner processes withdrawals by hand (O15) | A payout asked for twice must pay once; `ErrManual` sends it to the owner's queue | `CreatePayout` |
| 9 | **Definitive refusals told apart from outages** in the payout API | A refusal gives the hold back at once; an outage keeps it held until the webhook or the owner settles it (spec §11.6) | `ErrRefused` vs any other error |
| 10 | **Sandbox** with test cards and scriptable outcomes (success, failure, duplicate and late webhooks) | The contract suite and staging run against it | the adapter's contract harness |
| 11 | **Per-payment minimum and maximum** stated | No deposit limits of our own (Decided), only the provider's `[MIN]–[MAX]` | `ErrAmount` |
| 12 | **Data handling**: where card and personal data are stored and processed (EU or Tunisia), PCI DSS level, and a data-processing agreement | Hosting is in the EU with data encrypted (Decisions); cross-border storage is O2 | the contract with the provider |
| 13 | **Licensed** for real-money gaming payments in Tunisia | O1 | the lawyer's confirmation |

## When one is chosen

1. Write `backend/internal/payments/<provider>/` implementing `payments.Gateway`.
2. Run `contract.RunGatewayContract` against its sandbox (signing with the sandbox's test secret).
3. Register it in `cmd/soussabet/main.go` under its name (`/hooks/payments/<name>`), with its secrets in `deploy/secrets`.
4. Add its webhook source IPs to the hooks allowlist in `deploy/terraform/cloudflare`.
