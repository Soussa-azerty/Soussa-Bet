# Choosing the odds feed (O3)

No odds feed is named until the user decides O3 (spec §15). Until then the backend runs only the fake feed
(`backend/internal/sports/feed/fake`, the frontend's sample matches), outside production. A real feed plugs in as one
adapter behind `feed.Feed` and must pass `contract.RunFeedContract` (`backend/internal/sports/feed/contract`) before it
goes live.

Do not integrate a feed that works without a licence (Decisions: legal side last, O1).

## Checklist

Each line needs a yes, with the provider's documentation or contract as the source.

| # | Need | Why | Where it lands |
| --- | --- | --- | --- |
| 1 | **Pre-match and live odds** for every market we show, pushed (not polled) | Live prices reach the slip within the SLO (spec §6.4, §11.4) | `feed.MarketUpdate` |
| 2 | **Decimal odds with their full precision** | We round down to hundredths ourselves, so a bet never pays more than the price shown (`money.RoundDownOdds`) | `feed.Price.Decimal` |
| 3 | **Bet stops** (goal, penalty, red card) and **market suspensions**, sent ahead of the new prices | No bet is taken on a stale price, during the in-play delay too (spec §5.12) | `feed.BetStop`, `feed.Suspended` |
| 4 | **Event status and score**: not started, live, finished | The brief's three live states, the same everywhere | `feed.Fixture` |
| 5 | **Official results** per market (won, lost, void for every outcome) | Automatic settlement (spec §5.12; void counts as odds 1.00) | `feed.Result` |
| 6 | **Result corrections** with a **version that only goes up** | Resettlement posts the difference; settlement is idempotent per market and version and ignores older ones (Review Focus #5) | `feed.Result.Version`, `markets.settled_version` |
| 7 | **Recovery after a disconnect**: a full state (or a replay) on reconnect, results included | Markets that moved while we were away are corrected, and no result is lost | `feed.Snapshot` |
| 8 | **Keepalives** on a quiet connection | 60 s without any message suspends every live market and alerts (Task 11.3); a calm match mustn't trip it | `feed.Alive` |
| 9 | **Market IDs unique across the feed** (or per event, with the event ID to join in) and stable outcome IDs | A result names only its market; bets point at outcomes | `feed.MarketUpdate.MarketID`, `outcomes (market_id, provider_id)` |
| 10 | **Coverage of the frontend's sports**: football, basketball, tennis, handball, volleyball, ice hockey, esports, boxing, cricket, American football; Tunisian Ligue 1 and the top European leagues | The sports page's chips and top leagues | `feed.Fixture.Sport`, competitions |
| 11 | **Competition country or region**, and competition, team and market names **in French and Arabic** as well as English | "Tunisia · Ligue 1" on the sports page; the site is EN/FR/AR | `feed.Fixture.Category`, names |
| 12 | **Latency** of live prices and bet stops stated (p99) | The in-play delay (O13, Recommended 5 s) must cover it | the in-play delay setting |
| 13 | **Sandbox** with scriptable matches (a correction after a result, a dropped connection) | The contract suite and staging run against it | the adapter's contract harness |
| 14 | **Licensed** to supply odds for real-money betting in Tunisia | O1 | the lawyer's confirmation |

## When one is chosen

1. Write `backend/internal/sports/feed/<provider>/` implementing `feed.Feed`: map its messages onto `feed.Fixture`,
   `MarketUpdate`, `BetStop`, `Result`, `Snapshot` and `Alive`, reconnecting by itself.
2. Run `contract.RunFeedContract` against its sandbox, with a harness that can drop the connection.
3. Register it in `cmd/soussabet/main.go` under its name, with its credentials in `deploy/secrets`.
4. If it connects to us (webhooks) rather than us to it, add its source IPs to the hooks allowlist in
   `deploy/terraform/cloudflare`.
