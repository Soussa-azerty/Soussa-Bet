"use k6 with k6/x/sse = 0.2.0";
// Live stream (spec §11.4, plan 13.2 Step 1): 10,000 open streams while prices change 500 times a second; a price
// reaches the browser in p95 < 1 s. Staging set-up and how to run: lib.js; also:
// - core k6 can't read a stream, so this uses the xk6-sse community extension: k6 2.x fetches a build with it on its
//   own for the "use k6 with" line above (network to Grafana's build service at run time);
// - a price's version is when ingestion took it, in µs (sports/ingest pricebook.go), so the delay is measured from
//   there to here: the k6 box and the worker must both run NTP;
// - 500 price changes a second need a feed that sends them: the fake feed only plays its scripted matches (a load
//   mode for it, or O3's sandbox, comes first).
import http from 'k6/http';
import sse from 'k6/x/sse';
import { check, sleep } from 'k6';
import { Trend, Counter } from 'k6/metrics';
import { PLAYER, players, need, mine, signIn } from './lib.js';

const priceDelay = new Trend('price_to_browser_ms', true);
const prices = new Counter('prices_received');
const perStream = Number(__ENV.EVENTS_PER_STREAM || 5);

export const options = {
  setupTimeout: '2m',
  scenarios: {
    streams: {
      executor: 'ramping-vus',
      exec: 'watch',
      startVUs: 0,
      stages: [
        { target: 10000, duration: '10m' }, // sign-ins at about the login spike's rate
        { target: 10000, duration: __ENV.HOLD || '30m' },
        { target: 0, duration: '2m' },
      ],
      gracefulRampDown: '30s',
    },
  },
  thresholds: {
    price_to_browser_ms: ['p(95)<1000'],
    'checks{check:stream opened}': ['rate>0.99'],
  },
};

export function setup() {
  need(players, 'PLAYERS_FILE');
  const r = http.get(`${PLAYER}/api/events?live=true&limit=100`);
  const live = r.status === 200 ? r.json('items').map((e) => e.id) : [];
  if (live.length === 0) throw new Error('no live events: is the feed running?');
  return { live };
}

let signedIn = false;

// watch holds one stream until the server ends it (every 15 minutes), then reconnects as the browser does.
export function watch(data) {
  if (!signedIn) signedIn = signIn(PLAYER, mine(players)).status === 200;
  if (!signedIn) return;
  const jar = http.cookieJar().cookiesForURL(PLAYER);
  const cookie = Object.entries(jar).map(([k, v]) => `${k}=${v[0]}`).join('; ');
  const events = [...data.live].sort(() => Math.random() - 0.5).slice(0, perStream);
  const topics = [...events.map((id) => `event:${id}`), 'wallet', 'bets'].join(',');
  const res = sse.open(`${PLAYER}/api/stream?topics=${topics}`, { headers: { Cookie: cookie, Origin: PLAYER }, tags: { name: 'stream' } }, (client) => {
    client.on('event', (e) => {
      if (e.name !== 'price') return;
      prices.add(1);
      priceDelay.add(Date.now() - JSON.parse(e.data).version / 1000);
    });
  });
  check(res, { 'stream opened': (r) => r && r.status === 200 });
  sleep(3); // the stream's retry
}
