"use k6 with k6/x/sse = 0.2.0";
// The 4-hour mixed soak (plan 13.2 Steps 1–2): bets, wallet callbacks, live streams and counter desks at once, at
// about half their peaks, to see memory stay flat, no pool exhaustion, no 5xx, and a clean reconciliation after.
// Every set-up of the scripts it runs applies (lib.js and each script's header), and PLAYERS_FILE needs a player for
// every VU of the whole test (VU ids count across scenarios: about 3,920) plus 200 at its end for the callbacks'
// setup. Sign-ins aren't a scenario here: each VU signs in once, and the login spike (login.js) covers sign-in load.
import { setup as callbacksSetup, round } from './wallet-callbacks.js';
import { setup as streamsSetup, watch } from './sse.js';
import { setup as desksSetup, desk } from './counter.js';
import { bet } from './bets.js';

export { bet, round, watch, desk };

const soak = __ENV.DURATION || '4h';

export const options = {
  setupTimeout: '10m',
  scenarios: {
    bets: { executor: 'constant-arrival-rate', exec: 'bet', rate: 100, timeUnit: '1s', duration: soak, preAllocatedVUs: 200, maxVUs: 400 },
    callbacks: { executor: 'constant-arrival-rate', exec: 'round', rate: 500, timeUnit: '1s', duration: soak, preAllocatedVUs: 150, maxVUs: 500 },
    streams: {
      executor: 'ramping-vus',
      exec: 'watch',
      stages: [{ target: 3000, duration: '5m' }, { target: 3000, duration: soak }],
    },
    desks: { executor: 'constant-vus', exec: 'desk', vus: 20, duration: soak },
  },
  thresholds: {
    http_req_failed: ['rate==0'],
    'http_req_duration{name:bet,live:no}': ['p(99)<300'],
    'http_req_duration{name:callback}': ['p(99)<100'],
    'http_req_duration{kind:read}': ['p(99)<150'],
    price_to_browser_ms: ['p(95)<1000'],
  },
};

export function setup() {
  desksSetup();
  return { ...callbacksSetup(), ...streamsSetup() };
}
