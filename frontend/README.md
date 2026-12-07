# SoussaBet frontend

> Picking this up? Start with [`../HANDOFF.md`](../HANDOFF.md): what's built, what's left, and the conventions.

Web app for every role in the build brief (`../Screens.md`): player site (desktop + mobile web), owner, super admin and admin back offices. One codebase, one login, routes split by role.

## Run it

```sh
npm install
npm run dev        # http://localhost:5173 (players) and http://office.localhost:5173 (staff), against the Go API
npm test           # Vitest + Testing Library, against the fake API in src/mocks
npm run typecheck
npm run lint
npm run build
```

`npm run dev` sends `/api` to the Go backend on port 8080: start it first (backend/README.md: the dev database,
`soussabet migrate`, `soussabet seed --demo`, `soussabet api`). The seed has the same demo logins as below. Staff
sign in on `office.localhost:5173` only (the API refuses them on the player site). Set `VITE_API_MOCKS=on` to run
the fake API in the browser instead (screens whose endpoints don't exist yet).

Staff then confirm with an authenticator code. The fake API accepts **123456**. The real API asks for an
authenticator on first sign-in (the setup key is shown on screen) and its codes after that. In dev, SMS codes are
listed at `office.localhost:5173/api/dev/sms`. Turnstile appears only when `VITE_TURNSTILE_SITE_KEY` is set.

Settings: copy `.env.development.example` to `.env.development` (this PC) and `.env.production.example` to
`.env.production` (the Cloudflare deploy). Git ignores the copies.

### Demo logins (fake API and `soussabet seed --demo`)

| Role | Mobile | Password |
| --- | --- | --- |
| Owner | 50 000 001 | owner-demo |
| Super admin · SA-01 Tunis North | 50 000 002 | super-demo |
| Admin · 0142 Ariana Soghra | 50 000 003 | admin-demo |
| Super admins · SA-02 Sahel, SA-03 North West, SA-04 South (seed only) | 50 000 004 to 50 000 006 | super-demo |
| Admins · one counter in each other governorate, 0001 to 0023 (seed only) | 50 000 101 to 50 000 123, in that order | admin-demo |
| Player · Amira Ben Salah | 22 123 456 | player-demo |
| Player · Yassine Mansouri (already on an iPhone → refused) | 20 123 456 | password12 |

## Stack

| Concern | Choice | Why |
| --- | --- | --- |
| Build | Vite 8, React 19, TypeScript 7 (strict, `noUncheckedIndexedAccess`) | Fast, standard, type errors caught before runtime |
| Routing | React Router 7 (data router) | Nested layouts per role, guards as route elements |
| Server state | TanStack Query 5 | Caching, retries, one place to react to "signed out" |
| Forms | React Hook Form + Zod 4 | Same schema validates the form and normalises input (mobile → +216…) |
| API contract | Zod schemas on every response | A backend change fails loudly instead of showing wrong balances |
| Styling | Tailwind CSS 4, tokens from brief §06 in `src/index.css` | No CSS files to keep in sync with the design |
| Fake API | MSW 3 | Same handlers in the browser (dev) and in tests; never shipped |
| Tests | Vitest + Testing Library + user-event | Tests drive the real routes and pages like a user |
| Lint | oxlint | Fast; hooks rules on |

## Structure

```
src/
  app/        Wiring: route table, query client, error boundary. Nothing else imports from here.
  routes/     Screens, one folder per area (auth/, owner/, super-admin/, admin/, player/, account/). Thin: compose features + ui.
  layouts/    Page shells: AuthLayout, BackOfficeLayout (all staff roles), PlayerLayout, AccountLayout (player account pages).
  features/   One folder per domain: API calls + Zod schemas + hooks + domain components. Today: auth/ (real API),
              ledger/, reports/, transfers/, betting/, casino/, player/ (all on the API).
  shared/     No business logic. ui/ (UI kit), api/ (fetch client), lib/ (format, validation), assets/.
  mocks/      Fake backend for dev and tests. Dev only.
  test/       Test setup.
```

Imports only point down: `app → routes → layouts → features → shared`. A feature never imports another feature's internals or anything in `routes/`.

## Rules the code enforces

- **Session** lives in an httpOnly cookie set by the API; the app never stores a token. Any `UNAUTHENTICATED` answer clears every cached query and the guards send the user to log in.
- **One device per account**: the API refuses with `409 DEVICE_IN_USE` and the log-in page shows where the account is live.
- **Mutations are never retried automatically** (could move money twice). Queries retry only network and 5xx errors.
- **Times** always render in Africa/Tunis.
- **Placeholders** from brief §07 (`[LICENCE NUMBER & REGULATOR]`, …) stay as written.

## API contract used so far

| Call | Success | Errors |
| --- | --- | --- |
| `GET /api/session` | `{ accountId, role, name, parentName }` | 401 `UNAUTHENTICATED` |
| `POST /api/auth/login` `{ mobile: "+216…", password, remember }` | session | 401 `INVALID_CREDENTIALS`, 409 `DEVICE_IN_USE` + `details` |
| `POST /api/auth/logout` | 204 | |
| `POST /api/auth/password-reset-requests` `{ mobile, cinLast4 }` | 202 `{ reference, createdAt, maskedMobile }` (same for unknown accounts) | |

Error bodies are always `{ code, message, details? }`.
