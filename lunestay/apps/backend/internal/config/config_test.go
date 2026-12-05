package config_test

import (
	"strings"
	"testing"

	"github.com/Centrine-O/lunestay/apps/backend/internal/config"
)

// envFrom turns a map into the getenv function Load takes.
func envFrom(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func validEnv() map[string]string {
	return map[string]string{
		"DATABASE_URL": "postgres://lunestay:lunestay@localhost:5433/lunestay?sslmode=disable",
		"REDIS_URL":    "redis://localhost:6379/0",
		"APP_BASE_URL": "http://localhost:3000",
		"MAIL_FROM":    "Lunestay <no-reply@lunestay.local>",
		"SMTP_HOST":    "localhost",
	}
}

func TestLoadMissingVars(t *testing.T) {
	_, err := config.Load(envFrom(map[string]string{}))
	if err == nil {
		t.Fatal("expected an error when every required variable is missing")
	}
	for _, name := range []string{"DATABASE_URL", "REDIS_URL", "APP_BASE_URL", "MAIL_FROM", "SMTP_HOST"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error should name the missing variable %s; got: %v", name, err)
		}
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := config.Load(envFrom(validEnv()))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q, want \":8080\"", cfg.HTTPAddr)
	}
	if cfg.Env != "development" {
		t.Errorf("Env = %q, want \"development\"", cfg.Env)
	}
	if cfg.SMTP.Port != 1025 {
		t.Errorf("SMTP.Port = %d, want 1025", cfg.SMTP.Port)
	}
	if cfg.IsProd() {
		t.Error("IsProd() = true for a development config")
	}
}

func TestLoadIsProd(t *testing.T) {
	env := validEnv()
	env["APP_ENV"] = "production"
	cfg, err := config.Load(envFrom(env))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.IsProd() {
		t.Error("IsProd() = false for APP_ENV=production")
	}
}

func TestLoadRejectsUnknownEnv(t *testing.T) {
	env := validEnv()
	env["APP_ENV"] = "staging"
	if _, err := config.Load(envFrom(env)); err == nil {
		t.Fatal("expected an error for APP_ENV=staging")
	}
}

func TestLoadTrustedProxies(t *testing.T) {
	env := validEnv()
	env["TRUSTED_PROXIES"] = "10.0.0.0/8, 127.0.0.1/32"

	cfg, err := config.Load(envFrom(env))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.TrustedProxies) != 2 {
		t.Fatalf("TrustedProxies = %v, want 2 prefixes", cfg.TrustedProxies)
	}
	if got := cfg.TrustedProxies[0].String(); got != "10.0.0.0/8" {
		t.Errorf("first prefix = %q, want \"10.0.0.0/8\"", got)
	}

	env["TRUSTED_PROXIES"] = "bogus"
	if _, err := config.Load(envFrom(env)); err == nil {
		t.Fatal("expected an error for TRUSTED_PROXIES=bogus")
	}
}
