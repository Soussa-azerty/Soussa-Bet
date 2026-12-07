// Shared by the k6 scripts in deploy/load (M13 Task 13.2; targets: spec §11.4). Not run yet: staging isn't live.
// Run from the pinned image (backend/TOOLS.md), e.g.
//   MSYS_NO_PATHCONV=1 docker run --rm -v "$PWD/deploy/load:/load" -w /load -e DOMAIN=example.tn \
//     -e PLAYERS_FILE=/load/players.json grafana/k6:2.4.0 run bets.js
//
// Staging must be set up for a run first (none of this exists yet):
// - PLAYERS_FILE: JSON [{ "mobile": "2xxxxxxx", "password": "…" }], test players with cash (topped up at a counter),
//   at least as many as a script's VUs (one session per VU: a second sign-in of the same player is DEVICE_IN_USE).
// - STAFF_FILE (counter.js): JSON [{ "mobile", "password", "totpSecret" (base32) }], one counter admin per VU.
// - Turnstile: staging's secret set to Cloudflare's always-pass test secret for the run; TURNSTILE_TOKEN defaults to
//   its dummy token.
// - Rate limits: every VU comes from the k6 box's IP, so the app's per-IP limits (login 30 / 15 min, spec §10.4, in
//   settings) and the edge's IP rules (deploy/terraform/cloudflare/ratelimit.tf) must be raised or skip that IP for
//   the run, or the run measures 429s. Put them back afterwards (Task 13.2 Step 4 tunes them from these runs).
// - k6 measures at the edge, the targets are at the origin: the pass criteria read the api's own
//   http_server_request_duration_seconds (Grafana), the thresholds here are a first look.
import http from 'k6/http';
import k6crypto from 'k6/crypto';
import exec from 'k6/execution';
import { SharedArray } from 'k6/data';

const domain = __ENV.DOMAIN || 'example.tn';
export const PLAYER = `https://staging.${domain}`;
export const OFFICE = `https://office-staging.${domain}`;
export const HOOKS = `https://hooks-staging.${domain}`;
const turnstile = __ENV.TURNSTILE_TOKEN || 'XXXX.DUMMY.TOKEN.XXXX';

// Only 5xx (and network errors) count as failed requests: a refusal (409 PRICE_CHANGED, 429) is an answer.
http.setResponseCallback(http.expectedStatuses({ min: 200, max: 499 }));

const list = (name, file) => new SharedArray(name, () => (file ? JSON.parse(open(file)) : []));
export const players = list('players', __ENV.PLAYERS_FILE);
export const staff = list('staff', __ENV.STAFF_FILE);

export function need(rows, name) {
  if (rows.length === 0) throw new Error(`${name} is empty: see deploy/load/lib.js`);
}

// The VU's own row, so no two VUs share an account.
export const mine = (rows) => rows[(exec.vu.idInTest - 1) % rows.length];

// The api refuses a write that didn't come from the site (Origin), and wants JSON.
export const params = (origin, extra = {}) => ({
  ...extra,
  headers: { Origin: origin, 'Content-Type': 'application/json', ...(extra.headers || {}) },
});
export const key = () => ({ 'Idempotency-Key': crypto.randomUUID() });

// signIn signs the VU's jar in (cookies __Host-sb_sess and __Host-sb_dev); staff answer the TOTP step too.
export function signIn(base, who, extra = {}) {
  const body = JSON.stringify({ mobile: who.mobile, password: who.password, remember: false, turnstileToken: turnstile });
  let r = http.post(`${base}/api/auth/login`, body, params(base, { ...extra, tags: { name: 'login' } }));
  if (r.status === 401 && r.json('code') === 'TOTP_REQUIRED') {
    r = http.post(`${base}/api/auth/totp`, JSON.stringify({ code: totp(who.totpSecret) }), params(base, { ...extra, tags: { name: 'totp' } }));
  }
  return r;
}

// totp is RFC 6238 (SHA-1, 30 s, 6 digits), what the staff's authenticator app shows.
export function totp(secret, now = Date.now()) {
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';
  let bits = '';
  for (const c of secret.replace(/=+$/, '').toUpperCase()) bits += alphabet.indexOf(c).toString(2).padStart(5, '0');
  const keyBytes = new Uint8Array(Math.floor(bits.length / 8)).map((_, i) => parseInt(bits.slice(i * 8, i * 8 + 8), 2));
  const counter = new Uint8Array(8);
  let step = Math.floor(now / 30000);
  for (let i = 7; i >= 0; i--, step = Math.floor(step / 256)) counter[i] = step % 256;
  const mac = new Uint8Array(k6crypto.hmac('sha1', keyBytes.buffer, counter.buffer, 'binary'));
  const o = mac[19] & 15;
  const n = ((mac[o] & 127) << 24) | (mac[o + 1] << 16) | (mac[o + 2] << 8) | mac[o + 3];
  return String(n % 1000000).padStart(6, '0');
}

// The RFC 6238 SHA-1 test vector (secret "12345678901234567890", T = 59 s → 287082), checked when the script loads.
if (totp('GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ', 59000) !== '287082') throw new Error('lib.js: totp is wrong');
