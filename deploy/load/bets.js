// Bets (spec §11.4, plan 13.2 Step 1): 200 bets a second, 20 % of them in-play. Staging set-up and how to run:
// lib.js; also the fake feed running live and upcoming matches, and players with cash for 1.000 TND stakes.
// In-play bets wait the in-play delay (5 s unset, O13) before their transaction: the write target (p99 < 300 ms,
// "excluding the live delay") is checked on pre-match bets, in-play ones get the delay on top.
import http from 'k6/http';
import { check } from 'k6';
import { PLAYER, players, need, mine, params, key, signIn } from './lib.js';

const delayMs = Number(__ENV.LIVE_DELAY_MS || 5000);

export const options = {
  scenarios: {
    bets: {
      executor: 'constant-arrival-rate',
      exec: 'bet',
      rate: 200,
      timeUnit: '1s',
      duration: __ENV.DURATION || '15m',
      preAllocatedVUs: 400, // ≈ 200/s × (0.8 × 0.3 s + 0.2 × 5.3 s), with room
      maxVUs: 800,
    },
  },
  thresholds: {
    http_req_failed: ['rate==0'],
    'http_req_duration{name:bet,live:no}': ['p(99)<300'],
    'http_req_duration{name:bet,live:yes}': [`p(99)<${delayMs + 300}`],
    'http_req_duration{name:events}': ['p(99)<150'],
    checks: ['rate>0.95'], // PRICE_CHANGED after the retry and LIMIT_REACHED are fine; anything else isn't
  },
};

export function setup() {
  need(players, 'PLAYERS_FILE');
}

// open outcomes of the main markets, live or not; refreshed by each VU every 30 s.
function outcomes(live) {
  const r = http.get(`${PLAYER}/api/events?live=${live}&limit=100`, { tags: { name: 'events' } });
  if (r.status !== 200) return [];
  return r.json('items').flatMap((e) => (e.main ? e.main.outcomes : [])).filter((o) => o.open && o.oddsCenti);
}

let signedIn = false;
let priced = { at: 0, live: [], upcoming: [] };

export function bet() {
  if (!signedIn) signedIn = signIn(PLAYER, mine(players)).status === 200;
  if (Date.now() - priced.at > 30000) priced = { at: Date.now(), live: outcomes(true), upcoming: outcomes(false) };
  const live = Math.random() < 0.2 && priced.live.length > 0;
  const pool = live ? priced.live : priced.upcoming;
  if (!signedIn || pool.length === 0) return;
  const o = pool[Math.floor(Math.random() * pool.length)];
  const place = (sel) =>
    http.post(
      `${PLAYER}/api/bets`,
      JSON.stringify({ mode: 'singles', stakeMillimes: 1000, acceptHigherOdds: true, selections: [sel] }),
      params(PLAYER, { headers: key(), tags: { name: 'bet', live: live ? 'yes' : 'no' } }),
    );
  let r = place({ outcomeId: o.id, oddsCenti: o.oddsCenti, priceVersion: o.version });
  if (r.status === 409 && r.json('code') === 'PRICE_CHANGED') {
    // Re-quote as the slip does, under a new key (the first one's answer is stored).
    const now = r.json('details.prices.0');
    r = place({ outcomeId: now.outcomeId, oddsCenti: now.oddsCenti, priceVersion: now.priceVersion });
  }
  const code = r.status === 201 ? '' : r.json('code');
  check(r, { 'placed or a normal refusal': () => r.status === 201 || ['PRICE_CHANGED', 'MARKET_SUSPENDED', 'LIMIT_REACHED'].includes(code) });
}
