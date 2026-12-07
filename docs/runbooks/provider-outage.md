# Provider outages (M13 Task 13.4, spec §11.6)

What each provider's outage does, what to check and what to tell people. The drills (13.4 Step 5) run against the
fake providers in tests; the test that proves each behaviour is named, and "no test yet" marks a gap.

## Odds feed (O3; the fake until then)

- **Does:** after 60 s with nothing from the feed (keepalives count), live markets are suspended: no bets on stale
  prices (`TestFeedSilenceSuspendsLiveMarkets`). If ingestion stops altogether (no price bus traffic for 45 s), the
  api's price cache stops all betting, pre-match too. Results that can't settle wait and retry every 15 s.
- **Signal:** the worker's Error log `sports feed silent; live markets suspended` (`FeedSilent` in
  [alerts.md](alerts.md)).
- **Do:** the provider's status page and support [FEED PROVIDER SUPPORT]; nothing to switch on our side.
- **Recovery:** on reconnect the feed sends a snapshot first; it's authoritative (markets it leaves out stay
  suspended) and repeats each market's latest result, so missed results settle then (`TestResultsAreSettled`).
- **Tell:** players see markets suspended; open bets settle when results arrive.

## Game aggregator (O4; the fake until then)

- **Does:** game launches answer 503 PROVIDER_UNAVAILABLE (`TestAggregatorDown503`, `TestScriptedOutageAndSlowness`);
  the catalog sync (every 15 minutes) keeps the last catalog. Rounds in flight settle when the aggregator's
  callbacks resume, hours later and retried at once: the win paid once (even to a player who began a break
  meanwhile), a cancelled round's stake back once, launches working again (`TestAggregatorOutageRoundsSettleOnRecovery`);
  debits, credits and rollbacks are idempotent on its transaction IDs (wallet tests).
- **Do:** the aggregator's status page and support [AGGREGATOR SUPPORT]. Rounds still open hours later: the
  aggregator's round history, then an engineer (docs/MISSING.md "Known shortcuts": refused rollbacks).
- **Tell:** casino games can't open for now; money in a game round comes back when the provider returns.

## Payment gateway (O5; the fake until then)

- **Does:** new deposits and withdrawals answer 503 PROVIDER_UNAVAILABLE (`TestProviderDownForDeposits`); pending
  withdrawals stay held, never paid twice (`TestPayoutProviderDownStaysHeld`). Late webhooks credit a deposit once
  however many times and however late they come (`TestDuplicateWebhookCreditsOnce`,
  `TestConcurrentWebhooksCreditOnce`); a webhook held back two days leaves the deposit pending, nothing gives up on
  it, and it's credited once when the success and its retries come (`TestDelayedWebhookCreditsOnce`).
- **Do:** the provider's status page and support [PAYMENT PROVIDER SUPPORT]; `PaymentFlagged` if it recovers with
  contradicting events.
- **Tell:** online deposits and withdrawals are paused; counters still take cash and pay codes.

## SMS (O5; the fake until then)

- **Does:** SMS queue in `sms_messages` and retry; after a queued SMS fails 3 times the provider counts as down
  (`TestDownAfterThreeFailures`), and after 8 an SMS is given up (`dead`). While it's down, counter cash-outs answer
  PROVIDER_UNAVAILABLE (`TestSMSDownMeansUnavailable`): the code can't reach the player. Sign-up OTPs, password
  resets and device-takeover codes wait in the queue.
- **Do:** the provider's status and support [SMS PROVIDER SUPPORT]; `SmsDeadLetters` in [alerts.md](alerts.md).
- **Tell:** counters can't pay out until SMS is back; players can still play and withdraw online.

## Upload storage (R2)

- **Does:** proof-of-address uploads answer 503 PROVIDER_UNAVAILABLE without storage (today in production: no R2
  adapter yet, docs/security.md "When the R2 adapter lands"). Unchecked uploads wait for the check.
- **Do:** Cloudflare's status page.

Call: on-call engineer; the owner when an outage lasts more than an hour.
