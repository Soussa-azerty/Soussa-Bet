# Run from backend/. CI (Linux) uses these targets; on Windows without make, run the commands directly.
VERSION ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)
LDFLAGS := -s -w -X soussabet/backend/internal/buildinfo.Version=$(VERSION)

# Local settings for `make dev` (see .env.example for every variable).
DEV_ENV := ENV=dev DATABASE_URL=postgres://postgres:postgres@127.0.0.1:5433/soussabet?sslmode=disable \
	HOST_PLAYER=localhost HOST_OFFICE=office.localhost HOST_HOOKS=hooks.localhost

.PHONY: dev dev-down lint test test-int cover gen run-api run-worker vuln build

dev:
	docker compose -f ../deploy/compose/dev.yml up -d --wait
	$(DEV_ENV) go run ./cmd/soussabet migrate
	$(DEV_ENV) go run ./cmd/soussabet api

dev-down:
	docker compose -f ../deploy/compose/dev.yml down

lint:
	golangci-lint run --build-tags=integration ./...

test:
	go test -race ./...

test-int:
	go test -race -tags=integration ./...

# Coverage gate (plan Global Constraints): ≥ 90 % of the hand-written statements of each money package (sqlc's
# generated files don't count). Add each gated package here when it lands.
COVER_PKGS := ./internal/money/ ./internal/ledger/ ./internal/cashout/ ./internal/counter/ ./internal/cashback/ ./internal/casino/wallet/ ./internal/sports/settlement/ ./internal/promos/

cover:
	@dir=$$(mktemp -d); for p in $(COVER_PKGS); do \
	  go test -tags=integration -coverprofile=$$dir/all.out $$p > /dev/null || exit 1; \
	  grep -v -E 'sqlc_db\.go|\.sql\.go' $$dir/all.out > $$dir/hand.out; \
	  pct=$$(go tool cover -func=$$dir/hand.out | awk '/^total:/ { sub("%", "", $$3); print $$3 }'); \
	  echo "$$p $$pct %"; \
	  awk -v p=$$pct 'BEGIN { exit !(p >= 90) }' || { echo "coverage of $$p is below 90 %"; exit 1; }; \
	done; rm -rf $$dir

gen:
	CGO_ENABLED=0 go generate ./...

run-api:
	go run ./cmd/soussabet api

run-worker:
	go run ./cmd/soussabet worker

vuln:
	govulncheck ./...

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/soussabet ./cmd/soussabet
