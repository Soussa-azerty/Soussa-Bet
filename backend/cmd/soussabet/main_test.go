package main

import (
	"bytes"
	"strings"
	"testing"

	"soussabet/backend/internal/buildinfo"
)

func TestVersionCommandPrintsVersion(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{"version"}, &out, &errOut)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %q)", code, errOut.String())
	}
	if got, want := out.String(), buildinfo.Version+"\n"; got != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
}

func TestUnknownCommandFails(t *testing.T) {
	var out, errOut bytes.Buffer
	code := run([]string{"nope"}, &out, &errOut)
	if code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
	if !strings.Contains(errOut.String(), "usage") {
		t.Fatalf("stderr = %q, want usage text", errOut.String())
	}
}

func TestMigrateWithoutDatabaseURLFails(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("MIGRATE_DATABASE_URL", "")
	var out, errOut bytes.Buffer
	if code := run([]string{"migrate"}, &out, &errOut); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "DATABASE_URL") {
		t.Fatalf("stderr = %q, want it to name DATABASE_URL", errOut.String())
	}
}

func TestMigrateUnknownDirectionFails(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"migrate", "sideways"}, &out, &errOut); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
}

func TestAPIBadConfigFails(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/x")
	t.Setenv("HOST_PLAYER", "")
	var out, errOut bytes.Buffer
	if code := run([]string{"api"}, &out, &errOut); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "HOST_PLAYER") {
		t.Fatalf("stderr = %q, want it to name HOST_PLAYER", errOut.String())
	}
}

func TestWorkerBadConfigFails(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/x")
	t.Setenv("HOST_PLAYER", "")
	var out, errOut bytes.Buffer
	if code := run([]string{"worker"}, &out, &errOut); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "HOST_PLAYER") {
		t.Fatalf("stderr = %q, want it to name HOST_PLAYER", errOut.String())
	}
}

func TestSeedNeedsDemoFlag(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"seed"}, &out, &errOut); code != 2 {
		t.Fatalf("exit code = %d, want 2 (usage)", code)
	}
}

func TestSeedRefusedInProduction(t *testing.T) {
	t.Setenv("ENV", "prod")
	t.Setenv("DATABASE_URL", "postgres://localhost/x")
	var out, errOut bytes.Buffer
	if code := run([]string{"seed", "--demo"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "prod") {
		t.Fatalf("exit code = %d, stderr %q; want 1 naming the environment", code, errOut.String())
	}
}

func TestReconcileNeedsADay(t *testing.T) {
	for _, args := range [][]string{{"reconcile"}, {"reconcile", "yesterday"}, {"reconcile", "2026-02-30"}} {
		var out, errOut bytes.Buffer
		if code := run(args, &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "YYYY-MM-DD") {
			t.Errorf("%v: exit %d, stderr %q; want 2 naming the day's format", args, code, errOut.String())
		}
	}
}

func TestNoCommandFails(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run(nil, &out, &errOut); code != 2 {
		t.Fatalf("exit code = %d, want 2", code)
	}
}

// With ENV forgotten the owner command must not fall back to the dev keyring, whose keys are in this repository.
func TestOwnerWithoutEnvNeedsAKeyring(t *testing.T) {
	t.Setenv("ENV", "")
	t.Setenv("KEYRING", "")
	t.Setenv("DATABASE_URL", "postgres://x:y@127.0.0.1:1/none?connect_timeout=1")
	var out, errOut bytes.Buffer
	if code := run([]string{"owner", "50 000 001", "Owner"}, &out, &errOut); code != 1 {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "KEYRING") {
		t.Fatalf("stderr = %q, want it to name KEYRING", errOut.String())
	}
}
