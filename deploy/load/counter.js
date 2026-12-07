// Counter flows (plan 13.2 Step 1; no §11.4 figure of its own, so the read and write targets): staff at their desks
// look up players and take cash top-ups. Staging set-up and how to run: lib.js; also:
// - the office host is behind Cloudflare Access: give the staging office app a service-token policy for the run
//   (today it has only the staff policy, and edge.tftest.hcl checks that) and pass ACCESS_CLIENT_ID and
//   ACCESS_CLIENT_SECRET; take the policy off afterwards;
// - STAFF_FILE: one counter admin per VU (TOTP enrolled), PLAYERS_FILE: players of those counters (search by mobile).
// Cash-outs are left out: each needs the SMS code the player receives, and five wrong codes lock the desk and page.
import http from 'k6/http';
import { check, sleep } from 'k6';
import { OFFICE, staff, players, need, mine, params, key, signIn } from './lib.js';

const access = { 'CF-Access-Client-Id': __ENV.ACCESS_CLIENT_ID || '', 'CF-Access-Client-Secret': __ENV.ACCESS_CLIENT_SECRET || '' };

export const options = {
  scenarios: {
    desks: {
      executor: 'constant-vus',
      exec: 'desk',
      vus: Number(__ENV.DESKS || 50),
      duration: __ENV.DURATION || '15m',
    },
  },
  thresholds: {
    http_req_failed: ['rate==0'],
    'http_req_duration{kind:read}': ['p(99)<150'],
    'http_req_duration{kind:write}': ['p(99)<300'],
    checks: ['rate>0.99'],
  },
};

export function setup() {
  need(staff, 'STAFF_FILE');
  need(players, 'PLAYERS_FILE');
  if (!__ENV.ACCESS_CLIENT_ID) throw new Error('ACCESS_CLIENT_ID is unset: see counter.js');
}

let signedIn = false;
const get = (path, name) => http.get(`${OFFICE}${path}`, params(OFFICE, { headers: access, tags: { name, kind: 'read' } }));

// desk is one customer at the desk: the dashboard, a search, the player, a 5.000 TND top-up, then a pause.
export function desk() {
  if (!signedIn) signedIn = signIn(OFFICE, mine(staff), { headers: access }).status === 200;
  if (!signedIn) return;
  check(get('/api/office/counter', 'dashboard'), { dashboard: (r) => r.status === 200 });
  const p = players[Math.floor(Math.random() * players.length)];
  const found = get(`/api/office/counter/players?q=${p.mobile}`, 'search');
  const id = found.status === 200 ? found.json('players.0.id') : undefined;
  if (!id) return;
  check(get(`/api/office/counter/players/${id}`, 'player'), { player: (r) => r.status === 200 });
  const r = http.post(`${OFFICE}/api/office/counter/top-ups`, JSON.stringify({ playerId: id, amountMillimes: 5000 }),
    params(OFFICE, { headers: { ...access, ...key() }, tags: { name: 'top-up', kind: 'write' } }));
  check(r, { 'topped up': (res) => res.status === 201 });
  sleep(5 + Math.random() * 10);
}
