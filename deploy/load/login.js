// Login spike (spec §11.4, plan 13.2 Step 1): 1,000 player sign-ins a minute, each signed out again so the next
// iteration can sign the same player in. Staging set-up and how to run: lib.js.
import http from 'k6/http';
import { check } from 'k6';
import exec from 'k6/execution';
import { PLAYER, players, need, params, signIn } from './lib.js';

export const options = {
  scenarios: {
    spike: {
      executor: 'ramping-arrival-rate',
      exec: 'login',
      timeUnit: '1m',
      startRate: 60,
      preAllocatedVUs: 50,
      maxVUs: 400,
      stages: [
        { target: 1000, duration: '2m' },
        { target: 1000, duration: '10m' },
        { target: 0, duration: '1m' },
      ],
    },
  },
  thresholds: {
    http_req_failed: ['rate==0'], // no 5xx
    'http_req_duration{name:login}': ['p(99)<300'], // a write (Argon2id ≈ 250 ms is most of it: tune it if this fails)
    checks: ['rate>0.99'],
  },
};

export function setup() {
  need(players, 'PLAYERS_FILE');
}

export function login() {
  // One player per iteration, in turn: with more players than iterations in flight, no two overlap.
  const who = players[exec.scenario.iterationInTest % players.length];
  const r = signIn(PLAYER, who);
  check(r, { 'signed in': (res) => res.status === 200 });
  if (r.status === 200) http.post(`${PLAYER}/api/auth/logout`, null, params(PLAYER, { tags: { name: 'logout' } }));
  http.cookieJar().clear(PLAYER);
}
