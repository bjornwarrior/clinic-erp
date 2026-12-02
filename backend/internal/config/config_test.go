package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadFailFastWithoutRequiredVars(t *testing.T) {
	// Run inside a temp dir without .env so godotenv does not re-populate cleared vars.
	origDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	tmpDir := t.TempDir()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origDir) })

	t.Setenv("DATABASE_URL", "")
	t.Setenv("JWT_SECRET", "some-secret")
	if _, err := Load(); err == nil {
		t.Fatal("expected error when DATABASE_URL is empty")
	}

	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/db?sslmode=disable")
	t.Setenv("JWT_SECRET", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected error when JWT_SECRET is empty")
	}
}

func TestLoadReadsDotEnvAndParsesValues(t *testing.T) {
	origDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	tmpDir := t.TempDir()
	envPath := filepath.Join(tmpDir, ".env")
	content := `
APP_PORT=9090
APP_ENV=staging
DATABASE_URL=postgres://u:p@localhost:5432/erp?sslmode=disable
JWT_SECRET=test-secret-value-at-least-32-chars
JWT_ACCESS_TTL_MINUTES=20
JWT_REFRESH_TTL_HOURS=48
COOKIE_SECURE=true
CORS_ALLOWED_ORIGINS=http://localhost:5173, https://erp.example.com
SESSION_IDLE_TIMEOUT_HOURS=24
RATE_LIMIT_GLOBAL_RPS=30
RATE_LIMIT_GLOBAL_BURST=60
RATE_LIMIT_AUTH_RPM=8
MAX_REQUEST_BODY_SIZE=4M
REQUEST_TIMEOUT_SECONDS=25
`
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origDir) })

	for _, k := range []string{
		"APP_PORT", "APP_ENV", "DATABASE_URL", "JWT_SECRET",
		"JWT_ACCESS_TTL_MINUTES", "JWT_REFRESH_TTL_HOURS",
		"COOKIE_SECURE", "CORS_ALLOWED_ORIGINS",
		"SESSION_IDLE_TIMEOUT_HOURS", "RATE_LIMIT_GLOBAL_RPS",
		"RATE_LIMIT_GLOBAL_BURST", "RATE_LIMIT_AUTH_RPM",
		"MAX_REQUEST_BODY_SIZE", "REQUEST_TIMEOUT_SECONDS",
	} {
		t.Setenv(k, "")
		_ = os.Unsetenv(k)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.AppPort != "9090" || cfg.AppEnv != "staging" {
		t.Fatalf("unexpected app port/env: %+v", cfg)
	}
	if cfg.JWTAccessTTL != 20*time.Minute || cfg.JWTRefreshTTL != 48*time.Hour {
		t.Fatalf("unexpected TTLs: access=%v refresh=%v", cfg.JWTAccessTTL, cfg.JWTRefreshTTL)
	}
	if !cfg.CookieSecure {
		t.Fatal("expected CookieSecure=true")
	}
	if len(cfg.CORSAllowedOrigins) != 2 || cfg.CORSAllowedOrigins[1] != "https://erp.example.com" {
		t.Fatalf("unexpected CORS origins: %#v", cfg.CORSAllowedOrigins)
	}
	if cfg.SessionIdleTimeoutHours != 24 || cfg.RateLimitGlobalRPS != 30 || cfg.RateLimitGlobalBurst != 60 || cfg.RateLimitAuthRPM != 8 || cfg.MaxRequestBodySize != "4M" || cfg.RequestTimeoutSeconds != 25 {
		t.Fatalf("unexpected security config: %+v", cfg)
	}
}
