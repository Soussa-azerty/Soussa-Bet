# Choosing the game aggregator (O4)

No aggregator is named until the user decides O4 (spec §15). Until then the backend runs only the fake aggregator
(`backend/internal/casino/fake`), outside production; in production the casino answers `503 PROVIDER_UNAVAILABLE`.
A real aggregator plugs in as one adapter behind `casino.Aggregator` and must pass `contract.RunAggregatorContract`
(`backend/internal/casino/contract`) before it goes live.

Do not integrate an aggregator, or carry a game studio, that works without a licence (Decisions: legal side last, O1).

## Checklist

Each line needs a yes, with the aggregator's documentation or contract as the source.

| # | Need | Why | Where it lands |
| --- | --- | --- | --- |
| 1 | **TND, with 3 decimals** (millimes), in every wallet call and report | Amounts are whole millimes end to end (spec §5.1); an aggregator that rounds to 2 decimals or converts currency breaks the books | `money.Millimes` in `Callback.Amount`, `Game.MinMillimes`/`MaxMillimes` |
| 2 | **Seamless wallet** (authenticate, balance, debit, credit, rollback): the money stays with us | The backend holds the money (spec §5.13); no transfer wallet at the aggregator | `/hooks/casino/{provider}/*` (Task 10.5) |
| 3 | **Idempotent transaction IDs**: a retried debit, credit or rollback repeats its ID | Each provider transaction is applied exactly once (Review Focus #2) | `Callback.TxnID`, `casino_wallet_txns (provider, provider_txn_id)` |
| 4 | **Rollbacks name the debit they cancel**, and may arrive before it | A rollback before its debit is recorded so the late debit is refused (spec §5.13) | `Callback.RefTxnID`, the tombstone row |
| 5 | **Signed callbacks**: HMAC (or better) over the raw body **and a timestamp**; we reject a skew over 60 s | Only a verified callback moves money; a replayed one must fail (spec §10.5) | `ParseCallback` → `ErrBadSignature` |
| 6 | **Wallet call timeout** stated (and its retry policy) | Our debit answers within it (p99 budget 100 ms); an unanswered debit is rolled back by the aggregator | the wallet handlers |
| 7 | **Certified RTP variants** per game, **and an API to choose one** | The owner's RTP page picks among them (spec §5.13); a game without the API is shown read-only | `Game.RTPVariants`, `SetRTP` → `ErrUnsupported` |
| 8 | **Live dealer** tables (roulette, blackjack, baccarat, game shows, poker) with stake limits | The Live casino screen and its table limits | `KindLive`, `MinMillimes`/`MaxMillimes` |
| 9 | ~~Virtuals~~ | Dropped 2026-11-23 (O14 closed): not a selection criterion | none |
| 10 | **Demo mode** that plays without the wallet; ideally **demo sessions that expire** | Players try a game for 3 minutes per game and day (spec §5.13, D14); a demo URL carries no token, so without expiry only our page closes it at the limit | `LaunchRequest.Mode` demo, no token; `demoLimit` in `launch.go` |
| 11 | **Launch** by our short-lived single-use token, in EN, FR and AR, with a return URL | The token proves the player (Task 10.4); the game speaks the player's language | `LaunchRequest` |
| 12 | **Round details** in callbacks (round ID; for crash games the cash-out and crash multipliers) | Game history (Task 10.7) | `Callback.RoundID` |
| 13 | **Source IPs published** (or mTLS) | The edge only lets the aggregator's addresses reach `hooks.[DOMAIN]` (spec §10.2, §10.5) | Cloudflare WAF hooks allowlist |
| 14 | **Game origins** (frame and image hosts) listed | They go into the CSP `frame-src`/`img-src` (Task 10.4) | the edge and API config |
| 15 | **Sandbox** with scriptable rounds (duplicate debits, a rollback before its debit, credits for unknown rounds, timeouts) | The contract suite and staging run against it | the adapter's contract harness |
| 16 | **Licensed** for real-money gaming in Tunisia, for every studio it carries | O1 | the lawyer's confirmation |

## When one is chosen

1. Write `backend/internal/casino/<aggregator>/` implementing `casino.Aggregator`; map its wallet protocol's paths and
   bodies onto `casino.Callback` (the internal wallet API doesn't change).
2. Run `contract.RunAggregatorContract` against its sandbox (signing with the sandbox's test secret).
3. Register it in `cmd/soussabet/main.go` under its name (`/hooks/casino/<name>/*`), with its secrets in `deploy/secrets`.
4. Add its callback source IPs to the hooks allowlist in `deploy/terraform/cloudflare`, and its game origins to the CSP.
