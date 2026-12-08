package config_test

import (
	"testing"

	"kibinotes/internal/config"
)

func TestLoadAllowSignup(t *testing.T) {
	t.Run("defaults to true", func(t *testing.T) {
		t.Setenv("ALLOW_SIGNUP", "")
		cfg, err := config.Load()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !cfg.AllowSignup {
			t.Fatal("expected AllowSignup to default to true")
		}
	})

	t.Run("parses false", func(t *testing.T) {
		t.Setenv("ALLOW_SIGNUP", "false")
		cfg, err := config.Load()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.AllowSignup {
			t.Fatal("expected AllowSignup to be false")
		}
	})

	t.Run("rejects invalid boolean", func(t *testing.T) {
		t.Setenv("ALLOW_SIGNUP", "maybe")
		if _, err := config.Load(); err == nil {
			t.Fatal("expected error for invalid ALLOW_SIGNUP value")
		}
	})
}
