// Aggregator wallet callbacks (spec §11.4, plan 13.2 Step 1): 2,000 a second (1,000 rounds: a debit, then its
// credit), p99 < 100 ms. Staging set-up and how to run: lib.js; also:
// - the hooks host blocks everyone until provider_ip_ranges (deploy/terraform/cloudflare) lists the k6 box's IP;
// - CALLBACK_SECRET: the fake aggregator's key in hex, keys.CodeHMAC("casino", "fake-aggregator-callback") of
//   staging's keyring (cmd/soussabet/main.go) — derive it on the staging box, never commit it;
// - GAME: a real-mode game slug of the fake catalogue (default bulldog-bonanza).
import http from 'k6/http';
import k6crypto from 'k6/crypto';
import { check } from 'k6';
import exec from 'k6/execution';
import { PLAYER, HOOKS, players, need, params, signIn } from './lib.js';

const game = __ENV.GAME || 'bulldog-bonanza';

export const options = {
  setupTimeout: '10m',
  scenarios: {
    callbacks: {
      executor: 'constant-arrival-rate',
      exec: 'round',
      rate: 1000,
      timeUnit: '1s',
      duration: __ENV.DURATION || '15m',
      preAllocatedVUs: 300,
      maxVUs: 1000,
    },
  },
  thresholds: {
    http_req_failed: ['rate==0'],
    'http_req_duration{name:callback}': ['p(99)<100'],
    checks: ['rate>0.99'],
  },
};

const hex = (s) => new Uint8Array(s.match(/../g).map((b) => parseInt(b, 16))).buffer;

// setup opens the game in real mode for players from the end of the list (VUs sign in from its start: lib.js mine);
// the launch URL carries the token the callbacks name.
export function setup() {
  need(players, 'PLAYERS_FILE');
  if (!__ENV.CALLBACK_SECRET) throw new Error('CALLBACK_SECRET is unset: see wallet-callbacks.js');
  const tokens = [];
  for (const who of players.slice(-Number(__ENV.PLAYERS || 200))) {
    if (signIn(PLAYER, who).status !== 200) continue;
    const r = http.post(`${PLAYER}/api/games/${game}/launch`, JSON.stringify({ mode: 'real', language: 'en' }), params(PLAYER));
    const m = r.status === 200 && /[?&]token=([^&]+)/.exec(r.json('url'));
    if (m) tokens.push(decodeURIComponent(m[1]));
    http.cookieJar().clear(PLAYER);
  }
  if (tokens.length === 0) throw new Error('no game token: did the launches fail?');
  return { tokens };
}

function call(op, body) {
  const raw = JSON.stringify({ op, ...body, gameId: `fake-${game}`, at: new Date().toISOString() });
  const t = Math.floor(Date.now() / 1000);
  const sig = k6crypto.hmac('sha256', hex(__ENV.CALLBACK_SECRET), `${t}.${raw}`, 'hex');
  return http.post(`${HOOKS}/hooks/casino/fake/${op}`, raw, {
    headers: { 'Content-Type': 'application/json', 'Fake-Signature': `t=${t},v1=${sig}` },
    tags: { name: 'callback', op },
  });
}

// round stakes 0.100 TND and wins it back, so a player's cash holds for the whole run.
export function round(data) {
  const token = data.tokens[exec.scenario.iterationInTest % data.tokens.length];
  const id = `load-${exec.vu.idInTest}-${exec.vu.iterationInScenario}-${Date.now()}`;
  const debit = call('debit', { token, txnId: `${id}-d`, roundId: id, amountMillimes: 100 });
  const credit = call('credit', { token, txnId: `${id}-c`, roundId: id, amountMillimes: 100 });
  check(debit, { 'debit taken': (r) => r.status === 200 });
  check(credit, { 'credit paid': (r) => r.status === 200 });
}
