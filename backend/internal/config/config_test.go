package config

import (
	"fmt"
	"strings"
	"testing"
)

// env returns a getenv over a complete, valid dev configuration with the given overrides ("" deletes a key).
func env(overrides map[string]string) func(string) string {
	vals := map[string]string{
		"ENV":          "dev",
		"DATABASE_URL": "postgres://app:topsecret@localhost:5432/soussabet",
		"HOST_PLAYER":  "localhost",
		"HOST_OFFICE":  "office.localhost",
		"HOST_HOOKS":   "hooks.localhost",
	}
	for k, v := range overrides {
		vals[k] = v
	}
	return func(k string) string { return vals[k] }
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	_, err := Load(env(map[string]string{"DATABASE_URL": ""}))
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("err = %v, want an error naming DATABASE_URL", err)
	}
}

func TestProdRequiresTrustCloudflare(t *testing.T) {
	_, err := Load(env(map[string]string{"ENV": "prod", "TRUST_CLOUDFLARE": "false"}))
	if err == nil || !strings.Contains(err.Error(), "TRUST_CLOUDFLARE") {
		t.Fatalf("err = %v, want an error naming TRUST_CLOUDFLARE", err)
	}
}

func TestSecretRedacted(t *testing.T) {
	cfg, err := Load(env(map[string]string{"TURNSTILE_SECRET": "turnstile-xyz", "R2_SECRET_KEY": "r2-xyz"}))
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		printed := fmt.Sprintf(format, cfg)
		for _, secret := range []string{"topsecret", "turnstile-xyz", "r2-xyz"} {
			if strings.Contains(printed, secret) {
				t.Errorf("%s output contains secret %q: %s", format, secret, printed)
			}
		}
	}
	if cfg.DatabaseURL.Reveal() != "postgres://app:topsecret@localhost:5432/soussabet" {
		t.Errorf("Reveal() = %q, want the real value", cfg.DatabaseURL.Reveal())
	}
}

func TestHostsRequired(t *testing.T) {
	for _, key := range []string{"HOST_PLAYER", "HOST_OFFICE", "HOST_HOOKS"} {
		t.Run(key, func(t *testing.T) {
			_, err := Load(env(map[string]string{key: ""}))
			if err == nil || !strings.Contains(err.Error(), key) {
				t.Fatalf("err = %v, want an error naming %s", err, key)
			}
		})
	}
}

func TestUnknownEnvRejected(t *testing.T) {
	if _, err := Load(env(map[string]string{"ENV": "production"})); err == nil {
		t.Fatal("ENV=production accepted, want an error (dev|staging|prod)")
	}
}

// Outside dev, sign-in has no fallback: the keyring, Cloudflare Access and Turnstile must be configured.
func TestSignInSecretsRequiredOutsideDev(t *testing.T) {
	staging := map[string]string{"ENV": "staging"}
	_, err := Load(env(staging))
	for _, key := range []string{"KEYRING", "ACCESS_TEAM_DOMAIN", "ACCESS_AUD", "TURNSTILE_SECRET"} {
		if err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("staging without %s: err = %v, want it named", key, err)
		}
	}
	full := map[string]string{"ENV": "staging", "KEYRING": "eyJjdXJyZW50IjoiazEifQ==", "ACCESS_TEAM_DOMAIN": "team.cloudflareaccess.com",
		"ACCESS_AUD": "aud", "TURNSTILE_SECRET": "secret"}
	if _, err := Load(env(full)); err != nil {
		t.Fatalf("complete staging config: %v", err)
	}
}

func TestArgon2Settings(t *testing.T) {
	cfg, err := Load(env(nil))
	if err != nil || cfg.Argon2 != (Argon2{MemoryKiB: 65536, Time: 3, Threads: 2}) {
		t.Fatalf("Argon2 defaults = %+v, %v; want m=65536 t=3 p=2", cfg.Argon2, err)
	}
	cfg, err = Load(env(map[string]string{"ARGON2_MEMORY_KIB": "131072", "ARGON2_TIME": "2", "ARGON2_THREADS": "4"}))
	if err != nil || cfg.Argon2 != (Argon2{MemoryKiB: 131072, Time: 2, Threads: 4}) {
		t.Fatalf("Argon2 from env = %+v, %v", cfg.Argon2, err)
	}
	if _, err := Load(env(map[string]string{"ARGON2_TIME": "0"})); err == nil || !strings.Contains(err.Error(), "ARGON2_TIME") {
		t.Fatalf("ARGON2_TIME=0: err = %v, want it refused", err)
	}
}

func TestRedisAndEmailSettings(t *testing.T) {
	cfg, err := Load(env(map[string]string{"REDIS_URL": "redis://default:pw@redis:6379", "RESEND_API_KEY": "re_x", "EMAIL_FROM": "B <no-reply@example.tn>"}))
	if err != nil || cfg.RedisURL.Reveal() != "redis://default:pw@redis:6379" || cfg.Email.ResendAPIKey.Reveal() != "re_x" || cfg.Email.From != "B <no-reply@example.tn>" {
		t.Fatalf("cfg = %+v, %v", cfg, err)
	}
	if printed := fmt.Sprintf("%+v", cfg); strings.Contains(printed, "re_x") || strings.Contains(printed, ":pw@") {
		t.Errorf("secrets printed: %s", printed)
	}
	if _, err := Load(env(map[string]string{"RESEND_API_KEY": "re_x"})); err == nil || !strings.Contains(err.Error(), "EMAIL_FROM") {
		t.Fatalf("RESEND_API_KEY without EMAIL_FROM: err = %v, want it named", err)
	}
	if cfg, err := Load(env(nil)); err != nil || cfg.RedisURL != "" || cfg.Email.ResendAPIKey != "" {
		t.Fatalf("both optional: %+v, %v", cfg, err)
	}
}

func TestDefaults(t *testing.T) {
	cfg, err := Load(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q, want :8080", cfg.HTTPAddr)
	}
	if cfg.TrustCloudflare {
		t.Error("TrustCloudflare defaults to true, want false outside prod")
	}
}
