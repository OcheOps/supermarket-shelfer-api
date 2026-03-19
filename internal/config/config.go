package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	App      AppConfig
	DB       DBConfig
	JWT      JWTConfig
	CORS     CORSConfig
	WhatsApp WhatsAppConfig
}

type WhatsAppConfig struct {
	Provider     string // "noop", "gowa", "whapi", "meta"
	GowaBaseURL  string
	GowaDeviceID string
	WhapiToken   string
}

type AppConfig struct {
	Env               string
	Port              string
	LogLevel          string
	RunMigrationsOnStart bool
}

type DBConfig struct {
	Host            string
	Port            int
	User            string
	Password        string
	Name            string
	SSLMode         string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

func (c DBConfig) DSN() string {
	return fmt.Sprintf(
		"postgres://%s:%s@%s:%d/%s?sslmode=%s",
		c.User, c.Password, c.Host, c.Port, c.Name, c.SSLMode,
	)
}

type JWTConfig struct {
	Secret          string
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
}

type CORSConfig struct {
	AllowedOrigins   []string
	AllowedMethods   []string
	AllowedHeaders   []string
	AllowCredentials bool
}

func Load() (*Config, error) {
	cfg := &Config{
		App: AppConfig{
			Env:               envOrDefault("APP_ENV", "development"),
			Port:              envOrDefault("APP_PORT", "8080"),
			LogLevel:          envOrDefault("APP_LOG_LEVEL", "info"),
			RunMigrationsOnStart: envOrDefault("RUN_MIGRATIONS_ON_START", "") == "true",
		},
		DB: DBConfig{
			Host:            envOrDefault("DB_HOST", "localhost"),
			Port:            envIntOrDefault("DB_PORT", 5432),
			User:            envOrDefault("DB_USER", "shelfer"),
			Password:        envOrDefault("DB_PASSWORD", "shelfer_secret"),
			Name:            envOrDefault("DB_NAME", "shelfer_db"),
			SSLMode:         envOrDefault("DB_SSL_MODE", "disable"),
			MaxOpenConns:    envIntOrDefault("DB_MAX_OPEN_CONNS", 25),
			MaxIdleConns:    envIntOrDefault("DB_MAX_IDLE_CONNS", 5),
			ConnMaxLifetime: envDurationOrDefault("DB_CONN_MAX_LIFETIME", 5*time.Minute),
		},
		JWT: JWTConfig{
			Secret:          envOrDefault("JWT_SECRET", ""),
			AccessTokenTTL:  envDurationOrDefault("JWT_ACCESS_TOKEN_TTL", 15*time.Minute),
			RefreshTokenTTL: envDurationOrDefault("JWT_REFRESH_TOKEN_TTL", 168*time.Hour),
		},
		CORS: CORSConfig{
			AllowedOrigins:   envSliceOrDefault("CORS_ALLOWED_ORIGINS", []string{"http://localhost:3000", "http://localhost:5173"}),
			AllowedMethods:   envSliceOrDefault("CORS_ALLOWED_METHODS", []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}),
			AllowedHeaders:   envSliceOrDefault("CORS_ALLOWED_HEADERS", []string{"Accept", "Authorization", "Content-Type", "X-Request-ID"}),
			AllowCredentials: envOrDefault("CORS_ALLOW_CREDENTIALS", "true") == "true",
		},
	}

	cfg.WhatsApp = WhatsAppConfig{
		Provider:     envOrDefault("WHATSAPP_PROVIDER", "noop"),
		GowaBaseURL:  envOrDefault("GOWA_BASE_URL", ""),
		GowaDeviceID: envOrDefault("GOWA_DEVICE_ID", ""),
		WhapiToken:   envOrDefault("WHAPI_TOKEN", ""),
	}

	if cfg.JWT.Secret == "" {
		return nil, fmt.Errorf("JWT_SECRET is required")
	}

	return cfg, nil
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envIntOrDefault(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	i, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return i
}

func envDurationOrDefault(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}

func envSliceOrDefault(key string, fallback []string) []string {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	parts := strings.Split(v, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	if len(result) == 0 {
		return fallback
	}
	return result
}
