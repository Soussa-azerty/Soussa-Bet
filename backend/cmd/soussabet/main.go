// Command soussabet is the SoussaBet365 backend: one binary, run as `api` (HTTP) or `worker` (jobs).
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // business days are Africa/Tunis; the distroless image has no zone database

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"soussabet/backend/internal/auth"
	"soussabet/backend/internal/buildinfo"
	"soussabet/backend/internal/cashback"
	"soussabet/backend/internal/cashout"
	"soussabet/backend/internal/casino"
	casinofake "soussabet/backend/internal/casino/fake"
	"soussabet/backend/internal/casino/wallet"
	"soussabet/backend/internal/config"
	"soussabet/backend/internal/counter"
	"soussabet/backend/internal/crypto"
	"soussabet/backend/internal/db"
	"soussabet/backend/internal/httpx"
	"soussabet/backend/internal/jobs"
	"soussabet/backend/internal/ledger"
	"soussabet/backend/internal/notify"
	"soussabet/backend/internal/office"
	"soussabet/backend/internal/otp"
	"soussabet/backend/internal/payments"
	"soussabet/backend/internal/payments/fake"
	"soussabet/backend/internal/player"
	"soussabet/backend/internal/promos"
	"soussabet/backend/internal/ratelimit"
	"soussabet/backend/internal/realtime"
	"soussabet/backend/internal/reports"
	"soussabet/backend/internal/safer"
	"soussabet/backend/internal/seed"
	"soussabet/backend/internal/settings"
	"soussabet/backend/internal/sports"
	"soussabet/backend/internal/sports/betting"
	sportsfake "soussabet/backend/internal/sports/feed/fake"
	"soussabet/backend/internal/sports/ingest"
	"soussabet/backend/internal/sports/prices"
	"soussabet/backend/internal/storage"
	"soussabet/backend/internal/telemetry"
	"soussabet/backend/internal/tunis"
)

const usage = "usage: soussabet <api|worker|migrate [up]|owner <mobile> <name>|reconcile <day>|seed --demo|health [url]|version>"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run dispatches a subcommand and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	switch args[0] {
	case "version":
		fmt.Fprintln(stdout, buildinfo.Version)
		return 0
	case "migrate":
		// Only up: production rolls back by redeploying the previous image (migrations are expand/contract).
		if len(args) > 1 && args[1] != "up" {
			fmt.Fprintf(stderr, "unknown migrate direction %q\n%s\n", args[1], usage)
			return 2
		}
		// MIGRATE_DATABASE_URL (the schema owner's login) when set, so the api's own DATABASE_URL can stay least-privilege.
		return migrateUp(cmp.Or(os.Getenv("MIGRATE_DATABASE_URL"), os.Getenv("DATABASE_URL")), stdout, stderr)
	case "api":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return serveAPI(ctx, os.Getenv, stderr)
	case "health":
		// The container health check: the distroless image has no shell or curl.
		url := "http://127.0.0.1:8080/readyz"
		if len(args) > 1 {
			url = args[1]
		}
		return health(url, stderr)
	case "worker":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return runWorker(ctx, os.Getenv, stderr)
	case "owner":
		if len(args) != 3 {
			fmt.Fprintf(stderr, "usage: soussabet owner <mobile> <display name>\n")
			return 2
		}
		return createOwner(os.Getenv("ENV"), os.Getenv("DATABASE_URL"), os.Getenv("KEYRING"), args[1], args[2], stdout, stderr)
	case "reconcile":
		day, err := time.Parse(time.DateOnly, strings.Join(args[1:], " "))
		if err != nil {
			fmt.Fprintln(stderr, "usage: soussabet reconcile <YYYY-MM-DD> (a day in Tunis)")
			return 2
		}
		return reconcileDay(os.Getenv("DATABASE_URL"), tunis.Day{Year: day.Year(), Month: day.Month(), Day: day.Day()}, stdout, stderr)
	case "seed":
		if len(args) < 2 || args[1] != "--demo" {
			fmt.Fprintf(stderr, "seed needs --demo\n%s\n", usage)
			return 2
		}
		return seedDemo(os.Getenv("ENV"), os.Getenv("DATABASE_URL"), os.Getenv("KEYRING"), stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n%s\n", args[0], usage)
		return 2
	}
}

func health(url string, stderr io.Writer) int {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// G704: the URL is the operator's own CLI argument (the container health check), not request input.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil) //nolint:gosec // see above
	if err != nil {
		fmt.Fprintf(stderr, "health: %v\n", err)
		return 1
	}
	resp, err := http.DefaultClient.Do(req) //nolint:gosec // see above
	if err != nil {
		fmt.Fprintf(stderr, "health: %v\n", err)
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(stderr, "health: %s answered %d\n", url, resp.StatusCode)
		return 1
	}
	return 0
}

func migrateUp(databaseURL string, stdout, stderr io.Writer) int {
	if databaseURL == "" {
		fmt.Fprintln(stderr, "migrate: DATABASE_URL is required")
		return 1
	}
	if err := db.Migrate(databaseURL); err != nil {
		fmt.Fprintf(stderr, "migrate: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, "migrations up to date")
	return 0
}

// createOwner creates the owner on an empty database (seed.Owner) and prints the first password once.
func createOwner(env, databaseURL, keyringB64, mobile, name string, stdout, stderr io.Writer) int {
	if databaseURL == "" {
		fmt.Fprintln(stderr, "owner: DATABASE_URL is required")
		return 1
	}
	keys, err := keyring(config.Config{Env: env, Keyring: config.Secret(keyringB64),
		Argon2: config.Argon2{MemoryKiB: 65536, Time: 3, Threads: 2}})
	if err != nil {
		fmt.Fprintf(stderr, "owner: %v\n", err)
		return 1
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, databaseURL)
	if err != nil {
		fmt.Fprintf(stderr, "owner: %v\n", err)
		return 1
	}
	defer pool.Close()
	password, err := seed.Owner(ctx, pool, keys, mobile, name)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "owner created; first password (change it at the first sign-in): %s\n", password)
	return 0
}

// reconcileDay runs the 00:30 job's check on demand (after a restore, a failover or a correction) and prints its
// report. Exit 1 when the books don't add up. It pages nobody: this process exports no metrics.
func reconcileDay(databaseURL string, day tunis.Day, stdout, stderr io.Writer) int {
	if databaseURL == "" {
		fmt.Fprintln(stderr, "reconcile: DATABASE_URL is required")
		return 1
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, databaseURL)
	if err != nil {
		fmt.Fprintf(stderr, "reconcile: %v\n", err)
		return 1
	}
	defer pool.Close()
	rep, err := ledger.Reconcile(ctx, pool, day)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil || !rep.Clean {
		return 1
	}
	return 0
}

// seedDemo fills an empty dev or staging database with the sample data (seed.Demo) and its logins, sealed with the
// keyring the api uses (KEYRING; in dev without it, the dev keyring).
func seedDemo(env, databaseURL, keyringB64 string, stdout, stderr io.Writer) int {
	if err := seed.CheckEnv(env); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if databaseURL == "" {
		fmt.Fprintln(stderr, "seed: DATABASE_URL is required")
		return 1
	}
	cfg := config.Config{Env: env, Keyring: config.Secret(keyringB64), Argon2: config.Argon2{MemoryKiB: 65536, Time: 3, Threads: 2}}
	keys, err := keyring(cfg)
	if err != nil {
		fmt.Fprintf(stderr, "seed: %v\n", err)
		return 1
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, databaseURL)
	if err != nil {
		fmt.Fprintf(stderr, "seed: %v\n", err)
		return 1
	}
	defer pool.Close()
	if err := seed.Demo(ctx, pool, keys); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stdout, "demo network seeded")
	return 0
}

// serveAPI runs the HTTP API until ctx ends (SIGINT/SIGTERM), then lets requests in flight finish for up to 30 s.
func serveAPI(ctx context.Context, getenv func(string) string, stderr io.Writer) int {
	cfg, log, pool, stopAll, ok := start(ctx, "api", getenv, stderr)
	if !ok {
		return 1
	}
	defer stopAll() // after the server has drained, so the last requests' spans and logs are flushed

	keys, err := keyring(cfg)
	if err != nil {
		log.Error("keyring", "error", err.Error())
		return 1
	}
	// REDIS_URL: the sign-in, SMS and reset limits count in Redis (PostgreSQL whenever it's unreachable, so a Redis
	// outage never opens them nor takes the api down: it isn't a readiness check).
	if url := cfg.RedisURL.Reveal(); url != "" {
		opts, err := redis.ParseURL(url)
		if err != nil {
			log.Error("REDIS_URL", "error", "unparsable") // never log the URL: it holds the password
			return 1
		}
		rdb := redis.NewClient(opts)
		defer func() { _ = rdb.Close() }()
		if err := rdb.Ping(ctx).Err(); err != nil {
			log.Warn("redis unreachable at start; rate limits count in PostgreSQL until it answers", "error", err.Error())
		}
		ratelimit.UseRedis(rdb)
	}
	svc := &auth.Service{Pool: pool, Keys: keys, Codes: &otp.Codes{Keys: keys, Now: time.Now, Dev: cfg.Env == "dev"}, SMS: notify.Outbox{Keys: keys},
		Turnstile: auth.Turnstile{Secret: cfg.TurnstileSecret.Reveal(), Dev: cfg.Env == "dev"}, PlayerHost: strings.ToLower(cfg.Hosts.Player)}
	// The counter's side commits (code attempts, the brute-force count) run while a request's transaction holds a
	// connection of pool: a pool of their own, so no request waits on pool for a second connection.
	side, err := db.Open(ctx, cfg.DatabaseURL.Reveal())
	if err != nil {
		log.Error("database", "error", err.Error())
		return 1
	}
	defer side.Close()
	mux := http.NewServeMux()
	// No aggregator until O4: outside production the fake (its wallet callbacks signed with a key from the keyring);
	// in production the lobby lists what's synced (nothing yet), launches answer 503 and there are no callbacks.
	games := &casino.Service{Pool: pool, Now: time.Now}
	if cfg.Env != "prod" {
		games.Aggregator = &casinofake.Fake{Secret: keys.CodeHMAC("casino", []byte("fake-aggregator-callback")), Now: time.Now}
		games.Provider = "fake"
	}
	(&office.Service{Pool: pool, Auth: svc, Keys: keys, Games: &casino.RTP{Aggregator: games.Aggregator, Provider: games.Provider}}).Routes(mux)
	(&reports.Service{Pool: pool}).Routes(mux)
	// No uploads bucket yet (the R2 adapter waits for M2's live steps): outside production a fake one, checked here
	// every few seconds; in production the upload routes answer 503 until the adapter lands.
	var store storage.Store
	if cfg.Env != "prod" {
		fake := &storage.Fake{}
		store = fake
		go every(ctx, log, "upload check", 5*time.Second, func(ctx context.Context) error { return player.CheckUploads(ctx, pool, fake, time.Now()) })
	}
	(&player.Service{Pool: pool, Auth: svc, Keys: keys, Codes: svc.Codes, SMS: svc.SMS, Turnstile: svc.Turnstile, Store: store, Now: time.Now}).Routes(mux)
	(&safer.Service{Pool: pool, Now: time.Now}).Routes(mux)
	(&counter.Service{Pool: pool, Keys: keys,
		Cashout: &cashout.Codes{Keys: keys, SMS: svc.SMS, Now: time.Now}, Side: side, Now: time.Now}).Routes(mux)
	(&cashback.Service{Pool: pool, Now: time.Now}).Routes(mux)
	(&promos.Service{Pool: pool, Now: time.Now}).Routes(mux)
	// No payment provider until O5: outside production the fake (its hosted page under /api/dev/pay, its webhooks
	// signed with a key from the keyring); in production payments answer 503 and the hooks host has no route.
	pay := &payments.Service{Pool: pool, Now: time.Now}
	if cfg.Env != "prod" {
		f := &fake.Fake{Secret: keys.CodeHMAC("payments", []byte("fake-gateway-webhook")), Now: time.Now}
		pay.Gateway, pay.Provider, pay.Dev = f, "fake", f
	}
	pay.Routes(mux)
	games.Routes(mux)
	// Live prices (spec §6.4): this instance's cache follows the price bus and feeds the browsers' streams.
	hub := &realtime.Hub{}
	cache := &prices.Cache{Pool: pool, Bus: &prices.PG{Pool: pool}, Hub: hub, Reload: 3 * time.Second, Silence: 45 * time.Second, Now: time.Now, Log: log}
	go func() { _ = cache.Run(ctx) }() // until ctx ends
	// Wallet and bet events, from whichever instance's transaction made them (realtime.Notify, ledger.Post).
	go func() { _ = (&realtime.Relay{Pool: pool, Hub: hub, Log: log, Retry: 3 * time.Second}).Run(ctx) }()
	(&sports.Catalog{Pool: pool, Prices: cache}).Routes(mux)
	(&betting.Service{Pool: pool, Prices: cache, Now: time.Now}).Routes(mux)
	(&realtime.Stream{Hub: hub, Heartbeat: 20 * time.Second, MaxAge: 15 * time.Minute}).Routes(mux)
	// The wallet callbacks on the hooks host; outside production also the fake's game page that launches open.
	wal := &wallet.Service{Pool: pool, Aggregator: games.Aggregator, Provider: games.Provider, Dev: cfg.Env != "prod", Now: time.Now}
	wal.Routes(mux)
	hooksMux := http.NewServeMux()
	pay.Hooks(hooksMux)
	wal.Hooks(hooksMux)
	api := svc.Handler(mux)
	officeMux := http.NewServeMux()
	officeMux.Handle("/", api)
	if cfg.Env != "prod" {
		// No SMS provider yet (O5): outside production a fake "sends" the queue and lists it to staff.
		// shortcut: each api replica's fake only lists what that replica sent; the worker dispatches once O5 is chosen.
		fake := &notify.FakeSender{}
		officeMux.Handle("GET /api/dev/sms", fake)
		go every(ctx, log, "sms dispatch", 2*time.Second, func(ctx context.Context) error { _, err := svc.SMS.Dispatch(ctx, pool, fake); return err })
	}
	var officeHost http.Handler = officeMux
	if cfg.Access.TeamDomain != "" {
		officeHost = auth.RequireAccess(auth.NewAccessVerifier(ctx, cfg.Access.TeamDomain, cfg.Access.AUD))(officeMux)
	}
	hooks := httpx.RecordRoute(hooksMux) // provider callbacks only (payments, games)
	checks := []httpx.ReadyCheck{func(ctx context.Context) error { return pool.Ping(ctx) }}
	if cfg.Env == "prod" {
		checks = append(checks, settings.ReadyCheck(pool)) // spec §5.16: no placeholder settings in production
	}
	srv := httpx.NewServer(cfg, api, officeHost, hooks, checks...)

	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	log.Info("api listening", "addr", cfg.HTTPAddr, "env", cfg.Env, "version", buildinfo.Version)
	select {
	case err := <-failed:
		log.Error("api stopped", "error", err.Error())
		return 1
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil {
		log.Error("shutdown", "error", err.Error())
		return 1
	}
	log.Info("api stopped")
	return 0
}

// keyring is the app's encryption keyring: KEYRING, or in dev without it a fixed dev keyring (config refuses an
// empty KEYRING elsewhere).
func keyring(cfg config.Config) (*crypto.Keyring, error) {
	p := crypto.Argon2(cfg.Argon2)
	if cfg.Keyring.Reveal() == "" && cfg.Env == "dev" {
		return crypto.DevKeyring(p), nil
	}
	return crypto.ParseKeyring(cfg.Keyring.Reveal(), p)
}

// every runs fn each interval until ctx ends, logging what fails (the api's dev-only loops).
func every(ctx context.Context, log *slog.Logger, name string, interval time.Duration, fn func(context.Context) error) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if err := fn(ctx); err != nil && ctx.Err() == nil {
				log.Warn(name, "error", err.Error())
			}
		}
	}
}

// start is what the api and the worker share: JSON logs on stderr, the configuration, telemetry (logs then also go
// over OTLP) and the database pool. stop closes the pool, then flushes telemetry; ok is false when start failed
// (already reported).
func start(ctx context.Context, name string, getenv func(string) string, stderr io.Writer) (
	cfg config.Config, log *slog.Logger, pool *pgxpool.Pool, stop func(), ok bool) {
	jsonLogs := slog.NewJSONHandler(stderr, nil)
	log = slog.New(jsonLogs)
	slog.SetDefault(log)
	cfg, err := config.Load(getenv)
	if err != nil {
		fmt.Fprintf(stderr, "%s: configuration: %v\n", name, err)
		return cfg, log, nil, nil, false
	}
	stopTelemetry, err := telemetry.Init(ctx, cfg)
	if err != nil {
		log.Error("telemetry", "error", err.Error())
		return cfg, log, nil, nil, false
	}
	flush := func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if ferr := stopTelemetry(flushCtx); ferr != nil {
			log.Warn("telemetry flush", "error", ferr.Error())
		}
	}
	log = slog.New(slog.NewMultiHandler(jsonLogs, telemetry.LogHandler()))
	slog.SetDefault(log)
	pool, err = db.Open(ctx, cfg.DatabaseURL.Reveal())
	if err != nil {
		log.Error("database unavailable", "error", err.Error())
		flush()
		return cfg, log, nil, nil, false
	}
	return cfg, log, pool, func() { pool.Close(); flush() }, true
}

// workerLock and ingestLock are the advisory locks the worker instances compete for: one runs the jobs, one (maybe
// the same) the sports feed's ingestion, and the others wait.
const (
	workerLock = 1
	ingestLock = 2
)

// lead runs run on whichever instance holds lockKey, taking the lock again after losing it or after run fails,
// until ctx ends.
func lead(ctx context.Context, log *slog.Logger, pool *pgxpool.Pool, lockKey int64, name string, run func(context.Context) error) {
	for ctx.Err() == nil {
		err := jobs.Leader(ctx, pool, lockKey, func(ctx context.Context) error {
			log.Info(name+" leading", "version", buildinfo.Version)
			return run(ctx)
		})
		if err != nil && ctx.Err() == nil {
			log.Warn(name+" lost the lead; waiting for it again", "error", err.Error())
			select {
			case <-ctx.Done():
			case <-time.After(5 * time.Second):
			}
		}
	}
}

// runWorker runs the background jobs on whichever instance holds workerLock, until ctx ends (SIGINT/SIGTERM).
func runWorker(ctx context.Context, getenv func(string) string, stderr io.Writer) int {
	cfg, log, pool, stopAll, ok := start(ctx, "worker", getenv, stderr)
	if !ok {
		return 1
	}
	defer stopAll()
	// 00:30 in Tunis: yesterday's books are closed.
	reconcile, err := jobs.Daily("reconcile", "00:30", func(ctx context.Context) error {
		today, _ := tunis.Bounds(tunis.DayOf(time.Now()))
		rep, err := ledger.Reconcile(ctx, pool, tunis.DayOf(today.Add(-time.Hour)))
		if err == nil && !rep.Clean {
			log.Error("ledger reconciliation found mismatches", "day", rep.Day)
		}
		return err
	})
	if err != nil {
		log.Error("jobs", "error", err.Error())
		return 1
	}
	// The longest rate-limit window is a day; two days back nothing is still counting.
	sweep, err := jobs.Daily("ratelimit-sweep", "03:00", func(ctx context.Context) error {
		_, sweepErr := ratelimit.Sweep(ctx, pool, time.Now().Add(-48*time.Hour))
		return sweepErr
	})
	if err != nil {
		log.Error("jobs", "error", err.Error())
		return 1
	}
	// Five past each hour: report_daily catches up to now (today and yesterday, or every day since the last run).
	aggregate := jobs.Hourly("reports-aggregate", 5, func(ctx context.Context) error {
		return reports.AggregateHour(ctx, pool, time.Now())
	})
	// Every minute: expired cash-out codes give their hold back (spec §5.7).
	expire := jobs.Every("cashout-expiry", time.Minute, func(ctx context.Context) error {
		_, err := cashout.Expire(ctx, pool, time.Now())
		return err
	})
	// Every minute: each day's cashback once D+1 at the payout time has passed (spec §5.9); a run that failed or
	// stopped halfway is picked up the next minute, missed days in order.
	pay := jobs.Every("cashback", time.Minute, (&cashback.Job{Pool: pool, Now: time.Now}).Run)
	all := []jobs.Job{reconcile, sweep, aggregate, expire, pay}
	// RESEND_API_KEY: every 15 s, new notifications get their email copy (migration 0022), sent with retries.
	if key := cfg.Email.ResendAPIKey.Reveal(); key != "" {
		keys, err := keyring(cfg)
		if err != nil {
			log.Error("keyring", "error", err.Error())
			return 1
		}
		mail := notify.Emails{Keys: keys, Site: "https://" + cfg.Hosts.Player}
		sender := &notify.ResendSender{APIKey: key, From: cfg.Email.From}
		all = append(all, jobs.Every("email", 15*time.Second, func(ctx context.Context) error {
			if _, err := mail.Plan(ctx, pool, time.Now()); err != nil {
				return err
			}
			_, err := mail.Dispatch(ctx, pool, sender)
			return err
		}))
	}
	// Every 15 minutes: the aggregator's catalog (spec §5.13); the fake's outside production until O4.
	if cfg.Env != "prod" {
		all = append(all, jobs.Every("casino-catalog", 15*time.Minute, func(ctx context.Context) error {
			return casino.Sync(ctx, pool, &casinofake.Fake{Now: time.Now}, "fake", time.Now())
		}))
	}
	// The sports feed (spec §5.12): the fake's matches outside production until O3; no feed, no ingestion in production.
	ingested := make(chan struct{})
	if cfg.Env != "prod" {
		matches := sportsfake.New(sportsfake.Matches(time.Now()))
		matches.Tick = 5 * time.Second
		in := &ingest.Ingest{Pool: pool, Feed: matches, Bus: &prices.PG{Pool: pool}, Provider: "fake", Flush: time.Second,
			Silence: time.Minute, Keepalive: 15 * time.Second, Log: log, Now: time.Now}
		go func() { defer close(ingested); lead(ctx, log, pool, ingestLock, "sports ingestion", in.Run) }()
	} else {
		close(ingested)
	}
	lead(ctx, log, pool, workerLock, "worker", func(ctx context.Context) error { return jobs.Run(ctx, log, all...) })
	<-ingested // before the pool closes
	log.Info("worker stopped")
	return 0
}
