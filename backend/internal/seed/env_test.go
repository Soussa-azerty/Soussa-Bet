package seed_test

import (
	"testing"

	"soussabet/backend/internal/seed"
)

func TestCheckEnvOnlyDevAndStaging(t *testing.T) {
	for env, ok := range map[string]bool{"dev": true, "staging": true, "prod": false, "": false, "production": false} {
		if err := seed.CheckEnv(env); (err == nil) != ok {
			t.Errorf("CheckEnv(%q) = %v, want allowed %v", env, err, ok)
		}
	}
}
