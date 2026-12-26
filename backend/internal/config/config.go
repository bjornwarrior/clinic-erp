package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Config holds centralized, environment-driven application configuration.
type Config struct {
	AppPort                 string
	AppEnv                  string
	DatabaseURL             string
	JWTSecret               string
	JWTAccessTTL            time.Duration
	JWTRefreshTTL           time.Duration
	CookieSecure            bool
	CORSAllowedOrigins      []string
	InitialAdminUsername    string
	InitialAdminEmail       string
	InitialAdminPassword    string
	SessionIdleTimeoutHours int
	RateLimitGlobalRPS      float64
	RateLimitGlobalBurst    int
	RateLimitAuthRPM        int
	MaxRequestBodySize      string
	RequestTimeoutSeconds   int
	StorageDriver           string
	StorageLocalRoot        string
	GotenbergURL            string
	GotenbergTimeoutSeconds int
}

// Load reads environment variables (optionally from .env via godotenv) and
// validates required secrets using fail-fast semantics.
func Load() (*Config, error) {
	// Ignore error if .env file is absent (e.g. inside Docker containers).
	_ = godotenv.Load()

	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		return nil, errors.New("required environment variable DATABASE_URL is missing or empty")
	}

	jwtSecret := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if jwtSecret == "" {
		return nil, errors.New("required environment variable JWT_SECRET is missing or empty")
	}

	appPort := strings.TrimSpace(os.Getenv("APP_PORT"))
	if appPort == "" {
		appPort = "8080"
	}

	appEnv := strings.TrimSpace(os.Getenv("APP_ENV"))
	if appEnv == "" {
		appEnv = "development"
	}

	accessMinutes, err := parsePositiveIntEnv("JWT_ACCESS_TTL_MINUTES", 15)
	if err != nil {
		return nil, err
	}

	refreshHours, err := parsePositiveIntEnv("JWT_REFRESH_TTL_HOURS", 168)
	if err != nil {
		return nil, err
	}

	idleTimeoutHours, err := parsePositiveIntEnv("SESSION_IDLE_TIMEOUT_HOURS", 12)
	if err != nil {
		return nil, err
	}

	globalRPS, err := parsePositiveFloatEnv("RATE_LIMIT_GLOBAL_RPS", 20)
	if err != nil {
		return nil, err
	}

	globalBurst, err := parsePositiveIntEnv("RATE_LIMIT_GLOBAL_BURST", 40)
	if err != nil {
		return nil, err
	}

	authRPM, err := parsePositiveIntEnv("RATE_LIMIT_AUTH_RPM", 5)
	if err != nil {
		return nil, err
	}

	requestTimeoutSec, err := parsePositiveIntEnv("REQUEST_TIMEOUT_SECONDS", 15)
	if err != nil {
		return nil, err
	}

	gotenbergURL := strings.TrimSpace(os.Getenv("GOTENBERG_URL"))
	if gotenbergURL == "" {
		gotenbergURL = "http://gotenberg:3000"
	}

	gotenbergTimeoutSec, err := parsePositiveIntEnv("GOTENBERG_TIMEOUT_SECONDS", 30)
	if err != nil {
		return nil, err
	}

	maxBodySize := strings.TrimSpace(os.Getenv("MAX_REQUEST_BODY_SIZE"))
	if maxBodySize == "" {
		maxBodySize = "2M"
	}

	storageDriver := strings.ToLower(strings.TrimSpace(os.Getenv("STORAGE_DRIVER")))
	if storageDriver == "" {
		storageDriver = "local"
	}
	if storageDriver != "local" {
		return nil, fmt.Errorf("STORAGE_DRIVER %q tidak didukung: hanya driver 'local' yang tersedia", storageDriver)
	}
	storageRoot := strings.TrimSpace(os.Getenv("STORAGE_LOCAL_ROOT"))
	if storageRoot == "" {
		storageRoot = "/var/lib/erp/storage"
	}

	cookieSecure := false
	if raw := strings.TrimSpace(os.Getenv("COOKIE_SECURE")); raw != "" {
		parsed, parseErr := strconv.ParseBool(raw)
		if parseErr != nil {
			return nil, fmt.Errorf("invalid COOKIE_SECURE value %q: %w", raw, parseErr)
		}
		cookieSecure = parsed
	}

	corsRaw := strings.TrimSpace(os.Getenv("CORS_ALLOWED_ORIGINS"))
	var corsOrigins []string
	if corsRaw != "" {
		for _, origin := range strings.Split(corsRaw, ",") {
			trimmed := strings.TrimSpace(origin)
			if trimmed != "" {
				corsOrigins = append(corsOrigins, trimmed)
			}
		}
	}
	if len(corsOrigins) == 0 {
		corsOrigins = []string{"http://localhost:5173"}
	}

	return &Config{
		AppPort:                 appPort,
		AppEnv:                  appEnv,
		DatabaseURL:             dbURL,
		JWTSecret:               jwtSecret,
		JWTAccessTTL:            time.Duration(accessMinutes) * time.Minute,
		JWTRefreshTTL:           time.Duration(refreshHours) * time.Hour,
		CookieSecure:            cookieSecure,
		CORSAllowedOrigins:      corsOrigins,
		InitialAdminUsername:    strings.TrimSpace(os.Getenv("INITIAL_ADMIN_USERNAME")),
		InitialAdminEmail:       strings.TrimSpace(os.Getenv("INITIAL_ADMIN_EMAIL")),
		InitialAdminPassword:    os.Getenv("INITIAL_ADMIN_PASSWORD"),
		SessionIdleTimeoutHours: idleTimeoutHours,
		RateLimitGlobalRPS:      globalRPS,
		RateLimitGlobalBurst:    globalBurst,
		RateLimitAuthRPM:        authRPM,
		MaxRequestBodySize:      maxBodySize,
		RequestTimeoutSeconds:   requestTimeoutSec,
		StorageDriver:           storageDriver,
		StorageLocalRoot:        storageRoot,
		GotenbergURL:            gotenbergURL,
		GotenbergTimeoutSeconds: gotenbergTimeoutSec,
	}, nil
}

// MustLoad loads configuration and exits immediately with status 1 on validation failure.
func MustLoad() *Config {
	cfg, err := Load()
	if err != nil {
		slog.Error("konfigurasi environment tidak valid", "error", err)
		os.Exit(1)
	}
	return cfg
}

func parsePositiveIntEnv(key string, fallback int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	val, err := strconv.Atoi(raw)
	if err != nil || val <= 0 {
		return 0, fmt.Errorf("environment variable %s must be a positive integer, got %q", key, raw)
	}
	return val, nil
}

func parsePositiveFloatEnv(key string, fallback float64) (float64, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	val, err := strconv.ParseFloat(raw, 64)
	if err != nil || val <= 0 {
		return 0, fmt.Errorf("environment variable %s must be a positive number, got %q", key, raw)
	}
	return val, nil
}
