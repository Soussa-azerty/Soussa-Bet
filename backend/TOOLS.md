# Pinned versions

Looked up on 2026-10-31 (Task 1.1, "verify at setup"): Go from the official installer, modules from the Go module proxy (`go list -m <module>@latest`), PostgreSQL from postgresql.org/support/versioning. Change a version only on purpose, here and in CI together.

| Tool / dependency | Version | Notes |
| --- | --- | --- |
| Go | **1.27.4** | `go 1.27.0` (language) + `toolchain go1.27.4` in `go.mod`; the go command downloads 1.27.4 automatically. Plan floor ≥ 1.26 |
| PostgreSQL | **18.6** | Newest stable major; 19 is only a release candidate (RC 1, 2026-10-15). Plan floor ≥ 17 |
| `github.com/jackc/pgx/v5` | v5.12.0 | Database driver + pool |
| `github.com/sqlc-dev/sqlc` | v1.31.1 | SQL → Go code generator (tool); `make gen` runs it with `go run …@v1.31.1` (directive in `migrations/migrations.go`, config `sqlc.yaml`), no install needed |
| `github.com/golang-migrate/migrate/v4` | v4.20.1 | Migrations |
| `github.com/oapi-codegen/oapi-codegen/v2` | v2.8.1 | OpenAPI → Go server types (tool) |
| `github.com/oapi-codegen/runtime` | v1.8.0 | Runtime for generated code |
| `github.com/golangci/golangci-lint/v2` | v2.15.0 | Linter (tool) |
| `golang.org/x/vuln` (`govulncheck`) | v1.9.0 | Vulnerability scan (tool) |
| `github.com/zricethezav/gitleaks/v8` | v8.30.1 | Secret scan (tool) |
| `github.com/testcontainers/testcontainers-go` | v0.44.0 | Real PostgreSQL in integration tests |
| `pgregory.net/rapid` | v1.3.0 | Property-based tests |
| `golang.org/x/crypto` | v0.58.0 | Argon2id (was pulled in at v0.54.0 by test dependencies; raised in Task 1.7) |
| `go.opentelemetry.io/otel` (+ `sdk`, `sdk/metric`, `sdk/log`, `log`, `metric`, `trace`, exporters `otlptracehttp`, `otlpmetrichttp`) | v1.47.0 | Traces, metrics, logs over OTLP/HTTP (Task 2.6) |
| `go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp` | v0.23.0 | Logs exporter (still versioned 0.x) |
| `go.opentelemetry.io/contrib/bridges/otelslog` | v0.21.0 | OpenTelemetry's own slog bridge: sends the existing `log/slog` records over OTLP, so the collector needs no access to Docker's log files |
| `github.com/getkin/kin-openapi` | v0.152.0 | Test-only: validate responses against `openapi.yaml` |
| `github.com/coreos/go-oidc/v3` | v3.21.0 | Checks the Cloudflare Access JWT on the office host (Task 4.7; brings `go-jose/v4` v4.1.4). Looked up 2026-11-02 at the module proxy (`go list -m …@latest`) |

## Install the tools (Go bin folder, nothing system-wide)

```sh
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1
go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@v4.20.1
go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.1
go install golang.org/x/vuln/cmd/govulncheck@v1.9.0
go install github.com/zricethezav/gitleaks/v8@v8.30.1
```

## Infrastructure tools (M2)

Run from pinned Docker images, so nothing is installed on Windows (the user's choice, 2026-10-31). Versions looked up on 2026-10-31 at each project's own release page (HashiCorp checkpoint API, Terraform registry, GitHub releases).

| Tool | Version | How it runs |
| --- | --- | --- |
| Terraform | **1.17.1** | `docker run --rm -v "$PWD:/w" -w /w hashicorp/terraform:1.17.1 <cmd>` (Git Bash: `MSYS_NO_PATHCONV=1`) |
| Cloudflare Terraform provider | **5.28.1** | pinned in `deploy/terraform/cloudflare/main.tf` + `.terraform.lock.hcl` |
| ShellCheck | **v0.11.0** | `koalaman/shellcheck:v0.11.0` |
| OpenTelemetry Collector (core) | **0.164.0** | image `otel/opentelemetry-collector:0.164.0` in `deploy/compose/app.yml`; `validate --config` checks `deploy/observability/otel-collector.yaml` |
| promtool | **v3.15.1** | image `prom/prometheus:v3.15.1` (`--entrypoint /bin/promtool`): `test rules deploy/observability/alerts_test.yaml` |
| Build image | **golang:1.27.4-trixie** `@sha256:430985542100…` | `backend/Dockerfile` (tag + digest; dependabot `docker` updates both) |
| Runtime image | **gcr.io/distroless/static-debian13:nonroot** `@sha256:18f4cc26c9ff…` | same |
| cloudflared | **2026.10.7** | image `cloudflare/cloudflared:2026.10.7` in `deploy/compose/app.yml`; CI binary sha256 `1f99fb51…91872` |
| sops | **v3.13.3** | image `ghcr.io/getsops/sops:v3.13.3`; CI binary sha256 `e5bec334…7fef6b` (= the release's checksums.txt) |
| age | **v1.3.2** | release tarball, only to make keys (`age-keygen`) |
| cosign | **v3.1.4** | `sigstore/cosign-installer@v4` with `cosign-release: v3.1.4` |
| SBOM | `anchore/sbom-action@v0` (v0.24.3, syft inside) | SPDX JSON, attached to the image with `cosign attest` |
| `docker/login-action` | **v4** (v4.7.0) | GHCR login in CI |
| Registry (deploy test only) | **registry:3.1.2** | `deploy/scripts/deploy_test.sh` |
| OVH Terraform provider | **2.24.0** | pinned in `deploy/terraform/ovh/main.tf` + lock file |
| ansible-core | **2.21.5** | in a Python venv inside a throwaway Debian 13 container (no official image) |
| ansible-lint | **26.10.1** | same container |
| Docker Engine on the VMs | **29.9.2** (`docker-ce`), containerd.io **2.4.2-3**, Compose plugin **5.6.1** | `deploy/ansible/roles/docker/defaults/main.yml`, from download.docker.com's Debian 13 (trixie) index; held with `apt-mark hold` |
| `cf` (Cloudflare CLI, beta) | **1.0.0-beta.26** | frontend devDependency, exact pin: `npx cf deploy --mode staging` |
| `@cloudflare/vite-plugin` (beta) | **2.0.0-beta.v.8** | frontend devDependency, exact pin (what `cf init` adds) |
| k6 | **2.4.0** | `docker run --rm -v "$PWD/deploy/load:/load" -w /load grafana/k6:2.4.0 <cmd>` (`inspect` parses a script, `run` loads staging) |
| xk6-sse (k6 community extension) | **v0.2.0** | `"use k6 with k6/x/sse = 0.2.0"` in `deploy/load/sse.js` and `mixed.js`; k6 fetches a build with it at run time |

## Windows notes

- No `make` on the development PC: run the Makefile's commands directly (CI on Linux uses `make`).
- `go test -race` needs a 64-bit C compiler; the PC's MinGW gcc 6.3 is 32-bit, so the race detector runs in CI only. Installing a 64-bit gcc would enable it locally.
- Integration tests need Docker Desktop running.
- Generate code with `CGO_ENABLED=0 go generate ./...` (what `make gen` runs): the PC's default `CGO_ENABLED=1` makes sqlc build its cgo parser, which the 32-bit gcc can't compile.

## Findings from "verify at setup" steps

(Each task that verifies something adds a line here.)

- Task 1.1: versions above.
- Task 1.4: `oapi-codegen` v2 supports `std-http-server` together with `strict-server` (the strict server wraps a non-strict one) and has initial OpenAPI 3.1 support (its README). Output paths in `api/oapi-codegen.yaml` are relative to where `go generate` runs (`internal/apigen`).
- Task 1.4: frontend generator = **`@hey-api/openapi-ts` 0.99.0, `zod` plugin** — generates Zod 4 by default since v0.80.0 (Hey API docs, migration notes). It needs TypeScript 5.5–6's compiler API and the app uses TypeScript 7 (native, no JS API), so it lives in its own folder `frontend/tools/gen-api` with TypeScript 6.0.3: `npm --prefix tools/gen-api ci` once, then `npm run gen:api`.
- Task 1.7: `govulncheck` caught that the Windows installer's Go 1.27.0 lacked security patches (HTTP/2, TLS, x509 fixed in 1.27.2–1.27.3) — the 1.1 lookup used the installer's version instead of go.dev/dl. Fixed with `toolchain go1.27.3`, x/crypto v0.58.0, moby/go-archive v0.3.0, moby/sys/user v0.4.1. Result: 0 reachable vulnerabilities; 1 unreachable one in x/crypto (GO-2026-5932) has no fix yet. Look versions up at go.dev/dl, not in a package manager.
- Task 1.7: gitleaks' one finding is the Create admin screen's demo password; allowlisted by fingerprint in `/.gitleaksignore`.
- Task 1.7: GitHub Actions: `actions/checkout@v7`, `actions/setup-go@v7`, `actions/setup-node@v7` (latest majors on 2026-10-31).
- Task 1.4: `Millimes` is `type: integer` bounded to ±9007199254740991 with `x-go-type: int64`, not `format: int64` — the frontend generator turns int64 into `BigInt`, which breaks arithmetic in the app.
- Task 2.2 (developers.cloudflare.com, 2026-10-31): on **Business**, the Cloudflare Managed Ruleset and the OWASP Core Ruleset are available; Super Bot Fight Mode is available (zone-wide; a custom rule with the skip action and phase `http_request_sbfm` turns it off for the hooks hosts); rate limiting has 5 rules, counting by IP or "IP with NAT support" (`cf.unique_visitor_id`, with `cf.colo.id` mandatory), periods up to 10 min and timeouts up to 1 day, and challenge actions force timeout 0. Access (Zero Trust) is free up to 50 users; the 51st user moves every seat to $7/month. R2 EU buckets use `https://<account>.eu.r2.cloudflarestorage.com` and the jurisdiction can't change after creation. Whether Business allows a custom response body on rate-limit blocks is not stated: the first `terraform plan` will tell.
- Task 2.2: provider v5 resource names come from `terraform providers schema -json` (e.g. `cloudflare_zero_trust_tunnel_cloudflared_config`, `cloudflare_ruleset`, `cloudflare_zone_setting`, `cloudflare_bot_management`). `terraform test` with `mock_provider` needs 32-hex account and zone IDs.
- Task 2.3 (developers.cloudflare.com + the `cf` CLI, 2026-10-31): (a) Workers Static Assets reads `_headers` from the assets directory (`frontend/public/_headers`), up to 100 rules and 2,000 characters a line; it applies to asset responses only, and `! Name` removes a header set by a broader rule. (b) `/api/*` reaches the Tunnel through a Workers route with **no Worker**: it beats the SPA Worker's `<host>/*` as the more specific pattern and goes on to the proxied Tunnel record (Terraform `cloudflare_workers_route.api_to_origin`). `run_worker_first` isn't needed. (c) `cf cli search "deploy static assets"` → `cf deploy`; `cf init .` sets up a Vite project with `@cloudflare/vite-plugin`, whose build writes `.cloudflare/output/v0/` (not `dist/`); `cf deploy --dry-run` builds and checks without uploading. Config: `frontend/cloudflare.config.ts` (`defineConfig(({ mode }) => …)`, `triggers.fetch({ pattern, zone })`, `workersDev`/`previewUrls` off). `.assetsignore` couldn't be checked offline (the dry run's file count stays the same); `edge.sh` checks it live.
- Task 2.3: Vite 8's proxy string shorthand (`'/api': 'http://…'`) sets `changeOrigin: true` and rewrites `Host`; the object form with `changeOrigin: false` keeps it, so `office.localhost:5173` reaches the staff routes (found while checking the plugin; the comment in `vite.config.ts` had claimed so since Task 1.8).
- Task 2.4 (docs.ovhcloud.com, 2026-10-31): Public Cloud Databases for PostgreSQL offer versions 15–18 (18 = our pin), vRack private networking on every plan (fixed at creation), TLS on every connection, and point-in-time recovery within the plan's backup retention, which can't be changed: API plan `discovery` = 1 node, 2 days · `production` = 2 nodes (primary + standby), 14 days · `advanced` = 3 nodes, 30 days. The admin user `avnadmin` can create roles and databases and replicate but isn't a superuser; users made through the API get no rights until granted in SQL. `pg_stat_statements` is available and needs `CREATE EXTENSION`. So `deploy/db/bootstrap.sql` runs once as `avnadmin`: it creates the group roles of migration 0001 first, so the migrate login needs only database ownership, no CREATEROLE. PostgreSQL 16+ also requires `GRANT <owner> TO CURRENT_USER WITH SET TRUE` before `CREATE DATABASE … OWNER` (the test proves it fails without).
- Task 2.4: the OVH provider deprecates the `ovh_cloud_project_*` network and instance resources for `ovh_cloud_*` (API v2), but the v2 subnet has no `no_gateway`; the v1 ones are kept (state-only migration later, per the provider's migration guide). Terraform's `mock_provider` can't fill the provider's nested-set attributes (image and flavor lists), so the offline tests target the database; the VM lookups are checked by the first live plan.
- Task 2.4: on Debian 13, `/etc/systemd/journald.conf.d` doesn't exist and `deb822_repository` needs `python3-debian` (both found by running the playbook in a Debian 13 systemd container). `systemd-timesyncd` doesn't start in containers (`ConditionVirtualization=!container`), so in that test bench only, its task reports a change on every run.
- Task 2.5: the distroless runtime has no shell or curl, so the container health check is `soussabet health` (GETs `/readyz`, exit 0/1). Image: 23.7 MB, user `nonroot`, runs with a read-only root; `time/tzdata` is imported in `main.go` so the binary has the zone database even before `tunis` is linked in. Rolling order per VM: pull → stop this VM's cloudflared (its tunnel connections drain, so Cloudflare sends traffic to the other replica) → `up -d --wait api` (the health check) → check the api publishes no port and isn't on the host network → start cloudflared. Measured locally with `deploy/scripts/deploy_test.sh`: rollback in 11–12 s.
- Task 2.5: Git Bash on Windows rewrites `/paths` passed to `docker exec`/`docker run` (use `MSYS_NO_PATHCONV=1`), and NTFS shows every file as mode 644, so the deploy test checks the `install -m 600` it sends, not the file's mode.
- Task 2.6: Collector 0.164.0 renamed components to snake_case (`otlp_http` exporter, `memory_limiter`, `file_log`); the core image has `otlp` and `prometheus` receivers, so no contrib image is needed. Go 1.27 has `slog.NewMultiHandler` (stderr JSON + OTLP); `go.opentelemetry.io/otel/log/global` is deprecated for `otel.SetLoggerProvider`.
- Task 3.1–3.2: sqlc v1.31.1 built with `CGO_ENABLED=0` uses its pure-Go (WebAssembly) PostgreSQL parser and reads the migrations as they are (DO blocks, `PARTITION BY`, `UNIQUE NULLS NOT DISTINCT`; down files ignored). A parameter with two casts must be written `sqlc.arg(x)::text::regclass`: `@x::text::regclass` breaks its rewriter ("syntax error at or near xt"). sqlc resolves `schema`/`queries` paths from the config file's folder. Generated files: `sqlc_db.go`, `sqlc_models.go`, `<file>.sql.go` next to each package's queries.
- Task 2.6 (grafana.com docs, 2026-10-31): Grafana Cloud turns dots and dashes in OTLP metric and label names into underscores, puts `service.namespace/service.name` in the `job` label and `service.instance.id` in `instance`, and other resource attributes on `target_info`. The OTel-to-Prometheus spec adds the unit (`s` → `_seconds`) and the histogram suffixes, so `http.server.request.duration` is queried as `http_server_request_duration_seconds_{bucket,count,sum}`; Grafana's page doesn't spell out the `s` → `seconds` step: confirm with the first live query. Stored names: `soussabet_ready`, `db_client_connection_count` / `_max` (label `db_client_connection_state`), `cloudflared_tunnel_ha_connections`. The OTLP endpoint and Basic-auth value come from the stack's OpenTelemetry tile (region-specific URL, `https://otlp-gateway-<region>.grafana.net/otlp`).
- Task 7.4 (developers.cloudflare.com, 2026-11-08: r2/api/s3/presigned-urls, r2/reference/data-location), "R2 presigned uploads": the EU jurisdiction endpoint is `https://<ACCOUNT_ID>.eu.r2.cloudflarestorage.com` (a bucket's jurisdiction is set at creation and can't change; a jurisdiction endpoint reaches only that jurisdiction's buckets). Presigned PUT can sign `Content-Type` (a different one gets 403 SignatureDoesNotMatch); **POST policies (multipart form uploads, where `content-length-range` lives) aren't supported**, and the docs don't say R2 enforces a signed content length — so the upload check (`player.CheckUploads`: size ≤ 10 MB and magic bytes, on a copy) is the size guard. A presigned URL can be reused until it expires (so the check works on `review/<id>`, a key the player's URL can't write), and presigned URLs don't work on custom domains (only `*.r2.cloudflarestorage.com`). No R2 adapter yet: `aws-sdk-go-v2` isn't added until the uploads bucket and its keys exist (M2's live steps); dev and tests use `storage.Fake`, production answers 503 on uploads.
- Task 13.2 (github.com/grafana/k6 and github.com/phymbert/xk6-sse releases, 2026-11-25): k6 v2.4.0 (2026-11-12) is the latest; its core HTTP client buffers whole responses and no 2.x release adds a streaming body, so the SSE scenario uses the xk6-sse extension (v0.2.0, 2026-09-12), which k6 2.x resolves by itself from the import (automatic extension resolution: it downloads a k6 build from Grafana's service at run time). `k6 inspect` parsed the four scripts without it; `sse.js` and `mixed.js` were only parsed by `node --check` (fetching that build was declined in S8), so the `use k6 with` line is checked by the first run.
- Task 13.3 (vuln.go.dev and go.dev/dl, 2026-11-25): govulncheck finds GO-2026-6865 (klauspost/compress < v1.20.2; tag v1.20.2 exists) only through testcontainers (`go list -deps ./cmd/soussabet` has no klauspost), and GO-2026-6859 (net/http MaxBytesReader race, every request goes through httpx's MaxBytesReader) fixed in go1.27.4, which go.dev/dl lists. The Go bump comes right after S5, before S6's full suite (`toolchain go1.27.4` with the Dockerfile's golang image tag and digest; the user's choice in S8); compress v1.20.2 after S7.
- Task 13.3 (vuln.go.dev's GO-2026-6865 and github.com/klauspost/compress tags, 2026-11-25, S8 after S6): `klauspost/compress` v1.18.7 → v1.20.2, the advisory's first fixed version (tag v1.20.2 = fix commit 7f5d852, released 2026-10-12, `go 1.25`), not the newest (v1.20.5); indirect, test-only (testcontainers). With go1.27.4 (S6), govulncheck v1.9.0 exits 0: no reachable vulnerability; the one module-level entry left is GO-2026-5932 (x/crypto/openpgp, never imported), "fixed" only in an untagged pseudo-version.
