# Production on Railway (API, worker, database) + Cloudflare (SPA, edge, Tunnel)

Decided 2026-12-06: the API and PostgreSQL run on Railway, the SPA on Cloudflare Workers Static Assets, the zone on
Cloudflare **Pro**. This replaces the OVH VMs of `deploy/ansible` and `deploy/compose/app.yml` (kept for reference).
Left out on purpose: the providers (SMS and payments O5, casino aggregator O4, sports feed O3, R2 uploads). Until
each lands, its routes answer 503 in production, as before; without SMS, online sign-up can't send its code.

```
player ──HTTPS──> Cloudflare (WAF, rate limits, bots) ──┬─ /*      → Worker "spa-prod" (frontend/)
                                                       └─ /api/*  → Tunnel → cloudflared (Railway)
                                                                              │ private network
                                                       api.railway.internal:8080 (api, no public domain)
                                                       worker (jobs, migrations) ──> Postgres (Railway volume)
```

The api has **no public Railway domain**: only cloudflared reaches it, over Railway's private network. That is what
makes `TRUST_CLOUDFLARE=true` (reading `CF-Connecting-IP`) safe. Never click "Generate Domain" on the api.

## 1. Railway project (region: EU West, the closest to Tunisia)

One project, one `production` environment, five services, set in the dashboard (Railway's `railway.json` is
deprecated for new services):

| Service | Source | Settings |
| --- | --- | --- |
| `Postgres` | Railway's PostgreSQL template, version **18** (what the tests run on) | Backups: daily, keep 7 (Service → Backups). |
| `api` | this repo, root directory `backend`, Dockerfile | Start command: empty (the image runs `api`). Healthcheck path `/healthz`. Public networking: **none**. Replicas: 1 (2 for HA, see the connection budget). Restart: on failure. Watch paths `backend/**`. Draining 35 s (the api drains for 30 s). |
| `worker` | this repo, root directory `backend`, Dockerfile | Start command `/soussabet worker`. Pre-deploy command `/soussabet migrate up`. No healthcheck, no public networking. Replicas: 1 (a second only waits on the leader lock). Watch paths `backend/**`. |
| `Redis` | Railway's Redis template (user, 2026-12-07) | No public networking. The api counts the sign-in, SMS and reset limits in it (`REDIS_URL`); PostgreSQL counts them whenever it's unreachable, so it's not a readiness check. |
| `cloudflared` | Docker image `cloudflare/cloudflared:2026.10.7` | Start command `cloudflared tunnel --no-autoupdate run` (a start command replaces the image's entrypoint). Replicas: 2. No public networking. |

The service **must be named `api`**: the Tunnel sends to `http://api.railway.internal:8080`
(`deploy/terraform/cloudflare/tunnel.tf`). Deploy the worker first when a release adds a migration: Railway deploys
services side by side, and the api's new code expects the migrated schema.

## 2. Database roles and the owner (once)

Railway's `postgres` login is a superuser; the app never uses it. Turn on Postgres's TCP proxy for a few minutes
(Postgres → Settings → Networking) and, from this repo on your PC:

```sh
# Passwords: the ones in shared.env and worker.env (section 3).
# Roles: soussabet_api (group app: no DDL, column-level grants) and soussabet_migrate (owns the schema).
psql "<Postgres DATABASE_PUBLIC_URL>" -v api_password="<API_DB_PASSWORD>" -v migrate_password="<MIGRATE_DB_PASSWORD>" \
     -f deploy/db/bootstrap.sql
psql "<the same URL with database soussabet>" -c "CREATE EXTENSION IF NOT EXISTS pg_stat_statements;"

# Schema, then the owner (prints a one-time password; the first sign-in changes it and enrols the authenticator).
cd backend
MIGRATE_DATABASE_URL="postgresql://soussabet_migrate:<migrate_password>@<proxy host:port>/soussabet" go run ./cmd/soussabet migrate up
ENV=prod KEYRING="<the production KEYRING>" DATABASE_URL="postgresql://soussabet_api:<api_password>@<proxy host:port>/soussabet" \
  go run ./cmd/soussabet owner "<owner mobile>" "<owner name>"
```

Then **remove the TCP proxy**: the database stays reachable only on the private network.

## 3. Variables

Copy each `*.env.example` of this folder without `.example` (git ignores the copies), fill it in, and paste it:

| File | Paste into | Fill in |
| --- | --- | --- |
| `shared.env` | Project Settings → Shared Variables | everything (each line says where its value comes from) |
| `api.env` | `api` → Variables → Raw Editor | nothing: it refers to the shared variables |
| `worker.env` | `worker` → Variables → Raw Editor | `MIGRATE_DB_PASSWORD` (the api never holds it) |
| `cloudflared.env` | `cloudflared` → Variables → Raw Editor | `TUNNEL_TOKEN` |

Keep an offline copy of `KEYRING`: it seals mobiles and peppers passwords, and losing it locks everyone out. Leave
`ARGON2_*` unset (64 MiB, t=3, p=2); the api runs at most 8 hashes at once (512 MiB).

**Connection budget.** Each api replica opens two pools (requests, and the counter's side commits), each up to
`pool_max_conns`; the worker one. With 15: one api = 30, two = 60, plus the worker = 75. Check the server's limit
with `SHOW max_connections;`, keep 10 spare for psql and Railway, and lower `pool_max_conns` before adding replicas.

## 3b. Email (Resend)

The worker emails a copy of each new in-app notification whose topic has email on (money by default, security
always) to players with an address (migration 0022). Add the domain in Resend, put its DNS records on Cloudflare,
then set the shared `RESEND_API_KEY` (a sending-only key for that domain); the worker's `EMAIL_FROM` is
`SoussaBet365 <no-reply@${{shared.DOMAIN}}>`. Without the key, no email job runs.

## 4. Cloudflare

1. In `deploy/terraform/cloudflare`: the real `account_id`, `zone_id`, `domain` and `access_team_name` in
   `terraform.tfvars`, and the owner's email (then each staff member's) in `staff.auto.tfvars` (the owner's
   is there). Only these addresses get Cloudflare's one-time PIN for the office site. Then `terraform apply`
   with the credentials of `.env` (from its `.env.example`) loaded.
   It creates the Tunnel (→ `api.railway.internal`), the WAF, the Pro plan's 2 rate-limiting rules, Super Bot Fight
   Mode, Access on the office host, Turnstile, TLS 1.2+ and HSTS.
2. SPA, with the Turnstile **site key** (`terraform output -json turnstile`, `prod.sitekey`; it's public). Without it
   the site sends no token and the api refuses every log-in, sign-up and password reset (403 `TURNSTILE_FAILED`):

   ```sh
   cd frontend && npm ci
   set -a && . ./.env.production && set +a   # from .env.production.example: DOMAIN, VITE_TURNSTILE_SITE_KEY
   npm run build && npx cf deploy --mode production
   ```

   Hashed `/assets/*` are cached a year at the edge and in browsers; `index.html` is revalidated on every load
   (`frontend/public/_headers`).

## 5. After the first deploy

- `https://<domain>/api/session` answers 401 `UNAUTHENTICATED`: the Tunnel and the api work.
- `https://<domain>/login` shows the Turnstile box: the build had its site key.
- `/readyz` stays 503 until the owner fills every placeholder setting (spec §5.16); Railway's healthcheck uses
  `/healthz`, so deploys don't wait on it.
- The owner signs in at `https://office.<domain>` (Cloudflare Access first, then mobile + the one-time password).
- **Until an SMS provider exists**, a second device can't log in: by default it needs an SMS code, for staff too. A
  new phone, another browser or cleared cookies all count as a second device, until the first session ends (12 h,
  30 days with "remember me") or staff use "sign out" on the account. Nobody is above the owner to do that: log out
  before changing browser, or turn off "one device" in Settings until SMS works.
- **Before connecting the SMS provider**, mark the old `queued` rows of `sms_messages` `dead`: they never expire, so
  every code queued since launch would be sent at once.

## Capacity (first month: ~10K players, up to 300 behind one carrier IP)

- **Edge** (`ratelimit.tf`, Pro counts by IP only): POSTs to sign-in, sign-up and reset 300 a minute per IP (block
  10 min); all API calls 6000 a minute per IP (block 1 min). An active player makes ~20 calls a minute.
- **API** (counted in PostgreSQL, shared by every replica; all behind Turnstile): per IP 300 sign-ins / 15 min,
  300 SMS codes / hour, 300 reset requests / hour; per mobile 5 sign-ins / 15 min, 5 codes / hour, 3 resets / day;
  per account 5 2-step codes / 15 min.
- **Caching**: SPA assets at the edge; live prices in each api's memory (`prices.Cache`); the jackpot banner
  reused 10 s per api; every API answer defaults to `Cache-Control: no-store` (money and personal data are never
  stored by Cloudflare or a browser). Redis counts the sign-in, SMS and reset limits (PostgreSQL when Redis is down); sessions and the cash-out code
  limits stay in PostgreSQL.
- **Indexes**: migration 0020 adds what `EXPLAIN (GENERIC_PLAN)` of all 311 queries showed missing (sessions by
  account, cash-out codes by hold, payments by player).
- **"One IP per session" is off by default** (`signIn.oneIp`; the user, 2026-12-07): mobile carriers rotate CGNAT
  addresses, so it would keep signing players out (`IP_CHANGED`). The owner can turn it on in Settings, for every role
  at once.
