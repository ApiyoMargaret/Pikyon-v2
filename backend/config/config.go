package config

import (
	"fmt"
	"os"
	"time"
)

type Config struct {
	Environment          string        `json:"environment"`
	Port                 string        `json:"port"`
	DatabaseURL          string        `json:"-"`
	JWTSecret            string        `json:"-"`
	AccessTokenDuration  time.Duration `json:"access_token_duration"`
	RefreshTokenDuration time.Duration `json:"refresh_token_duration"`
	RotationGracePeriod  time.Duration `json:"rotation_grace_period"`
	FrontendBaseURL      string        `json:"frontend_base_url"`
	GoogleClientID       string        `json:"-"`
	GoogleClientSecret   string        `json:"-"`
	GoogleRedirectURL    string        `json:"-"`
	BrevoSMTPHost        string        `json:"-"`
	BrevoSMTPPort        string        `json:"-"`
	BrevoSMTPUsername    string        `json:"-"`
	BrevoSMTPPassword    string        `json:"-"`
	BrevoAPIKey          string        `json:"-"`
	EmailFrom            string        `json:"-"`
	EmailFromName        string        `json:"-"`
}

func Load() (*Config, error) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return nil, fmt.Errorf("REQUIRED environment variable DATABASE_URL is missing")
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		return nil, fmt.Errorf("REQUIRED environment variable JWT_SECRET is missing")
	}
	if len(jwtSecret) < 32 {
		return nil, fmt.Errorf("JWT_SECRET must be at least 32 characters long for HMAC-SHA256 security")
	}

	// Accept both the original *_TTL names and the *_DURATION aliases.
	accessTokenDur, err := time.ParseDuration(getEnvFirst("15m", "ACCESS_TOKEN_TTL", "ACCESS_TOKEN_DURATION"))
	if err != nil {
		return nil, fmt.Errorf("invalid ACCESS_TOKEN_TTL format: %w", err)
	}

	refreshTokenDur, err := time.ParseDuration(getEnvFirst("168h", "REFRESH_TOKEN_TTL", "REFRESH_TOKEN_DURATION")) // 7 days
	if err != nil {
		return nil, fmt.Errorf("invalid REFRESH_TOKEN_TTL format: %w", err)
	}

	gracePeriodDur, err := time.ParseDuration(getEnv("ROTATION_GRACE_PERIOD", "30s"))
	if err != nil {
		return nil, fmt.Errorf("invalid ROTATION_GRACE_PERIOD format: %w", err)
	}

	cfg := &Config{
		Environment:          getEnv("APP_ENV", "development"),
		Port:                 getEnv("PORT", "8080"),
		DatabaseURL:          dbURL,
		JWTSecret:            jwtSecret,
		AccessTokenDuration:  accessTokenDur,
		RefreshTokenDuration: refreshTokenDur,
		RotationGracePeriod:  gracePeriodDur,
		FrontendBaseURL:      getEnv("FRONTEND_BASE_URL", "http://localhost:5173"),
		GoogleClientID:       os.Getenv("GOOGLE_CLIENT_ID"),
		GoogleClientSecret:   os.Getenv("GOOGLE_CLIENT_SECRET"),
		GoogleRedirectURL:    getEnv("GOOGLE_REDIRECT_URL", "http://localhost:8080/api/v1/auth/google/callback"),
		BrevoSMTPHost:        os.Getenv("BREVO_SMTP_HOST"),
		BrevoSMTPPort:        os.Getenv("BREVO_SMTP_PORT"),
		BrevoSMTPUsername:    os.Getenv("BREVO_SMTP_USERNAME"),
		BrevoSMTPPassword:    os.Getenv("BREVO_SMTP_PASSWORD"),
		BrevoAPIKey:          os.Getenv("BREVO_API_KEY"),
		EmailFrom:            os.Getenv("EMAIL_FROM"),
		EmailFromName:        getEnv("EMAIL_FROM_NAME", "Pikyon"),
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok && val != "" {
		return val
	}
	return fallback
}

// getEnvFirst returns the first non-empty environment variable among keys.
func getEnvFirst(fallback string, keys ...string) string {
	for _, key := range keys {
		if val, ok := os.LookupEnv(key); ok && val != "" {
			return val
		}
	}
	return fallback
}
