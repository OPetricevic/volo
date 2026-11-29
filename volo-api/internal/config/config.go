package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port               string
	DatabaseURL        string
	RedisAddr          string
	RedisPassword      string
	RedisDB            int
	JWTSecret          string
	CORSOrigins        []string
	LogLevel           string
	GoogleClientID     string
	GoogleClientSecret string
	SentryDSN          string
	Environment        string
	ResendAPIKey       string
	ResetPasswordURL   string
	VerifyEmailURL     string
	// AutoMigrate applies pending SQL migrations at startup (VOLO_AUTO_MIGRATE, default true).
	AutoMigrate bool
	// AccountRetentionDays is how long a deactivated (soft-deleted) account is kept before it is
	// permanently erased (VOLO_ACCOUNT_RETENTION_DAYS, default 30). 0 disables the purge job.
	AccountRetentionDays int
}

func Load() *Config {
	return &Config{
		Port:                 getEnvAny([]string{"VOLO_PORT", "PORT"}, "8080"),
		DatabaseURL:          getEnvAny([]string{"VOLO_DATABASE_URL", "DATABASE_URL"}, "postgres://postgres:postgres@localhost:5432/volo?sslmode=disable"),
		RedisAddr:            getEnvAny([]string{"VOLO_REDIS_ADDR", "REDIS_ADDR"}, "localhost:6379"),
		RedisPassword:        getEnvAny([]string{"VOLO_REDIS_PASSWORD", "REDIS_PASSWORD"}, ""),
		RedisDB:              0,
		JWTSecret:            getEnvAny([]string{"VOLO_JWT_SECRET", "JWT_SECRET"}, "dev-secret-change-in-production"),
		CORSOrigins:          splitEnvAny([]string{"VOLO_CORS_ORIGINS", "CORS_ALLOWED_ORIGINS"}, "*"),
		LogLevel:             getEnvAny([]string{"VOLO_LOG_LEVEL", "LOG_LEVEL"}, "info"),
		GoogleClientID:       getEnvAny([]string{"VOLO_GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_ID"}, ""),
		GoogleClientSecret:   getEnvAny([]string{"VOLO_GOOGLE_CLIENT_SECRET", "GOOGLE_CLIENT_SECRET"}, ""),
		SentryDSN:            getEnvAny([]string{"VOLO_SENTRY_DSN", "SENTRY_DSN"}, ""),
		Environment:          getEnvAny([]string{"VOLO_ENVIRONMENT", "APP_ENV"}, "development"),
		ResendAPIKey:         getEnvAny([]string{"VOLO_RESEND_API_KEY", "RESEND_API_KEY"}, ""),
		ResetPasswordURL:     getEnvAny([]string{"VOLO_RESET_PASSWORD_URL", "RESET_PASSWORD_URL"}, "http://localhost:5173/reset"),
		VerifyEmailURL:       getEnvAny([]string{"VOLO_VERIFY_EMAIL_URL", "VERIFY_EMAIL_URL"}, "http://localhost:5173/verify"),
		AutoMigrate:          envBool([]string{"VOLO_AUTO_MIGRATE", "AUTO_MIGRATE"}, true),
		AccountRetentionDays: envInt([]string{"VOLO_ACCOUNT_RETENTION_DAYS"}, 30),
	}
}

// envBool reads a boolean env var. Accepts 1/true/yes/on and 0/false/no/off
// (case-insensitive); anything else, or unset, yields fallback.
func envBool(keys []string, fallback bool) bool {
	switch strings.ToLower(strings.TrimSpace(getEnvAny(keys, ""))) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return fallback
}

// envInt reads a non-negative integer env var; unset, invalid or negative values yield fallback.
func envInt(keys []string, fallback int) int {
	v := strings.TrimSpace(getEnvAny(keys, ""))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return fallback
	}
	return n
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvAny(keys []string, fallback string) string {
	for _, key := range keys {
		if v := os.Getenv(key); v != "" {
			return v
		}
	}
	return fallback
}

func splitEnvAny(keys []string, fallback string) []string {
	v := getEnvAny(keys, fallback)
	if v == "*" {
		return []string{"*"}
	}
	var result []string
	current := ""
	for _, ch := range v {
		if ch == ',' {
			if current != "" {
				result = append(result, current)
			}
			current = ""
		} else {
			current += string(ch)
		}
	}
	if current != "" {
		result = append(result, current)
	}
	return result
}

func splitEnv(key, fallback string) []string {
	return splitEnvAny([]string{key}, fallback)
}
