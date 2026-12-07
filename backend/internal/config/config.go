// Package config reads the service's settings from the environment, once, at start-up.
package config

import (
	"errors"
	"fmt"
	"strconv"
)

// Secret holds a sensitive value. It prints as "[redacted]"; call Reveal to use it.
type Secret string

func (s Secret) String() string   { return "[redacted]" }
func (s Secret) GoString() string { return `"[redacted]"` }

// Reveal returns the real value. Never log it.
func (s Secret) Reveal() string { return string(s) }

type Config struct {
	Env             string // dev | staging | prod
	HTTPAddr        string
	DatabaseURL     Secret
	TrustCloudflare bool // read the client IP from CF-Connecting-IP (origin reachable only through the Tunnel)
	Hosts           struct{ Player, Office, Hooks string }
	Access          struct{ TeamDomain, AUD string }
	TurnstileSecret Secret
	Keyring         Secret // KEYRING: base64 of the keyring JSON (crypto.KeyFile); ENV=dev without it uses a fixed dev keyring
	Argon2          Argon2
	R2              struct {
		Endpoint, Bucket     string
		AccessKey, SecretKey Secret
	}
	OTLPEndpoint string
	// RedisURL (REDIS_URL, optional): sign-in, SMS and reset rate limits count in Redis; empty counts in PostgreSQL.
	RedisURL Secret
	// Email (optional): RESEND_API_KEY turns on the email copy of notifications, sent from EMAIL_FROM (an address on
	// a domain verified in Resend).
	Email struct {
		ResendAPIKey Secret
		From         string
	}
}

// Argon2 is the password-hashing cost (ARGON2_MEMORY_KIB, ARGON2_TIME, ARGON2_THREADS). The defaults follow
// RFC 9106's second recommendation; tune them to about 250 ms on the production VMs (spec §10.3).
type Argon2 struct {
	MemoryKiB uint32
	Time      uint32
	Threads   uint8
}

// Load builds the configuration from getenv (os.Getenv in production) and reports every problem at once.
func Load(getenv func(string) string) (Config, error) {
	var cfg Config
	var problems []error
	required := func(key string) string {
		v := getenv(key)
		if v == "" {
			problems = append(problems, fmt.Errorf("%s is required", key))
		}
		return v
	}

	cfg.Env = getenv("ENV")
	if cfg.Env == "" {
		cfg.Env = "dev"
	}
	if cfg.Env != "dev" && cfg.Env != "staging" && cfg.Env != "prod" {
		problems = append(problems, fmt.Errorf("ENV must be dev, staging or prod, not %q", cfg.Env))
	}
	cfg.HTTPAddr = getenv("HTTP_ADDR")
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":8080"
	}
	cfg.DatabaseURL = Secret(required("DATABASE_URL"))
	if v := getenv("TRUST_CLOUDFLARE"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			problems = append(problems, fmt.Errorf("TRUST_CLOUDFLARE must be true or false, not %q", v))
		}
		cfg.TrustCloudflare = b
	}
	if cfg.Env == "prod" && !cfg.TrustCloudflare {
		problems = append(problems, errors.New("TRUST_CLOUDFLARE must be true in prod (the origin is only reachable through the Tunnel)"))
	}
	cfg.Hosts.Player = required("HOST_PLAYER")
	cfg.Hosts.Office = required("HOST_OFFICE")
	cfg.Hosts.Hooks = required("HOST_HOOKS")
	cfg.Access.TeamDomain = getenv("ACCESS_TEAM_DOMAIN")
	cfg.Access.AUD = getenv("ACCESS_AUD")
	cfg.TurnstileSecret = Secret(getenv("TURNSTILE_SECRET"))
	cfg.Keyring = Secret(getenv("KEYRING"))
	cfg.R2.Endpoint = getenv("R2_ENDPOINT")
	cfg.R2.Bucket = getenv("R2_BUCKET")
	cfg.R2.AccessKey = Secret(getenv("R2_ACCESS_KEY"))
	cfg.R2.SecretKey = Secret(getenv("R2_SECRET_KEY"))
	cfg.OTLPEndpoint = getenv("OTLP_ENDPOINT")
	cfg.RedisURL = Secret(getenv("REDIS_URL"))
	cfg.Email.ResendAPIKey = Secret(getenv("RESEND_API_KEY"))
	cfg.Email.From = getenv("EMAIL_FROM")
	if cfg.Email.ResendAPIKey != "" && cfg.Email.From == "" {
		problems = append(problems, errors.New("EMAIL_FROM is required with RESEND_API_KEY"))
	}
	if cfg.Env != "dev" {
		// Sign-in fails closed outside dev: no dev keyring, no unchecked office requests, no Turnstile bypass.
		for _, key := range []string{"KEYRING", "ACCESS_TEAM_DOMAIN", "ACCESS_AUD", "TURNSTILE_SECRET"} {
			required(key)
		}
	}
	number := func(key string, def, maxValue uint64) uint64 {
		v := getenv(key)
		if v == "" {
			return def
		}
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil || n == 0 || n > maxValue {
			problems = append(problems, fmt.Errorf("%s must be a whole number from 1 to %d, not %q", key, maxValue, v))
			return def
		}
		return n
	}
	cfg.Argon2 = Argon2{
		MemoryKiB: uint32(number("ARGON2_MEMORY_KIB", 65536, 4<<20)), //nolint:gosec // bounded above
		Time:      uint32(number("ARGON2_TIME", 3, 100)),             //nolint:gosec // bounded above
		Threads:   uint8(number("ARGON2_THREADS", 2, 64)),            //nolint:gosec // bounded above
	}

	return cfg, errors.Join(problems...)
}
