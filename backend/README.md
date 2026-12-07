# SoussaBet365 backend

Go + PostgreSQL. One binary, `soussabet`, run as `api` (HTTP) or `worker` (jobs). Read first:

- Description: `docs/superpowers/specs/2026-10-31-backend-description.md`
- Plan: `docs/superpowers/plans/2026-10-31-backend/00-index.md`
- Pinned versions and setup findings: `TOOLS.md`
- Contract: `api/openapi.yaml` (Go types in `internal/apigen` and the frontend's Zod schemas are generated from it)

## Run it locally

Needs Go (the `toolchain` line in `go.mod` downloads the right version) and Docker Desktop running.

```sh
make dev        # PostgreSQL in Docker, migrations, then the API on http://localhost:8080
make dev-down   # stop PostgreSQL (data stays in the pgdata volume)
```

Windows has no `make`; the same steps in Git Bash, from `backend/`:

```sh
docker compose -f ../deploy/compose/dev.yml up -d --wait
cp -n .env.example .env              # once; git ignores .env
set -a && . ./.env && set +a         # in every new terminal: the binary reads the environment, not the file
go run ./cmd/soussabet migrate
go run ./cmd/soussabet seed --demo   # optional, once, on an empty database: sample accounts and activity (dev/staging only)
go run ./cmd/soussabet api
go run ./cmd/soussabet worker        # background jobs and, outside production, the fake sports feed; one instance leads
go run ./cmd/soussabet reconcile 2026-12-05   # checks the ledger for a Tunis day now (the worker does it at 00:30)
```

Run the worker alongside the API: the API takes sports prices only from the worker's feed, and after 45 s without
one every market shows as closed.

Check: `curl http://localhost:8080/readyz` → `ready`.

### With the frontend

The frontend (`cd frontend && npm run dev`) uses this backend: Vite forwards `/api` to `http://localhost:8080`.
`VITE_API_MOCKS=on` (`frontend/.env.development`) uses its fake API instead. Staff screens run on
`http://office.localhost:5173` (browsers send `*.localhost` to this PC).

Routes the backend doesn't serve yet answer 404 (the plan index lists what's left); keep the fake API for UI work on
those.

### All in Docker

`docker compose -f deploy/compose/dev.yml --profile stack up -d --build` (from the repo root) runs PostgreSQL,
migrations, the API, the worker and the built SPA behind nginx: players on `http://localhost:8000`, staff on
`http://office.localhost:8000`. The header of `deploy/compose/dev.yml` has the seed and stop commands.

## Checks

```sh
make lint       # golangci-lint, includes integration-test files; bans floats in money code
make test       # unit tests with the race detector (CI; needs a 64-bit C compiler locally)
make test-int   # unit + integration tests against real PostgreSQL (Docker)
make cover      # ≥ 90 % coverage of the money packages (generated code excluded)
make vuln       # govulncheck
make gen        # regenerate internal/apigen (after api/openapi.yaml; then `npm run gen:api` in frontend/) and the
                # sqlc code (after a migration or a .sql query); on Windows: CGO_ENABLED=0 go generate ./...
```

## Rules

- Money is `money.Millimes` (integer millimes); payouts and percentages round down; no floats in money packages.
- SQL lives in `.sql` files, parameterized; no row-level security, triggers, views or stored procedures.
- Every migration in `migrations/` needs a human schema review before merge.
- The full list is "Global Constraints" in the plan index.
