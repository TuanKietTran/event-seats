package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// Config holds runtime configuration read from the environment.
type Config struct {
	DatabaseURL   string
	Addr          string
	AdminPassword string
	SessionSecret string
	// CookieSecure forces the session cookie Secure attribute:
	// "auto" (derive from TLS / X-Forwarded-Proto), "true" or "false".
	CookieSecure string
	// SMTPURL configures outgoing mail; empty disables mail. Never log it:
	// it may embed credentials.
	SMTPURL string
	// MailFrom is the envelope/header sender for outgoing mail.
	MailFrom string
	// PublicBaseURL is the externally visible origin used in emailed links.
	PublicBaseURL string
	// CancelLinkTTL is how long an emailed cancel link stays valid.
	CancelLinkTTL time.Duration
	// HoldTTL is how long a seat hold stays valid (HOLD_TTL).
	HoldTTL time.Duration
	// SeedDemo adds the missing demo events at startup (SEED_DEMO=true).
	SeedDemo bool
}

// AdminEnabled reports whether an admin password is configured.
func (c Config) AdminEnabled() bool {
	return c.AdminPassword != ""
}

// adminPasswordFromEnv resolves the admin password: ADMIN_PASSWORD wins,
// otherwise ADMIN_PASSWORD_FILE is read and trimmed. An unreadable file is
// treated as no password.
func adminPasswordFromEnv() string {
	if pw := os.Getenv("ADMIN_PASSWORD"); pw != "" {
		return pw
	}
	path := os.Getenv("ADMIN_PASSWORD_FILE")
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// Load reads configuration from the environment and validates it.
func Load() (Config, error) {
	cfg := Config{
		DatabaseURL:   os.Getenv("DATABASE_URL"),
		AdminPassword: adminPasswordFromEnv(),
		SessionSecret: os.Getenv("SESSION_SECRET"),
		CookieSecure:  os.Getenv("COOKIE_SECURE"),
		SMTPURL:       os.Getenv("SMTP_URL"),
		MailFrom:      os.Getenv("MAIL_FROM"),
		PublicBaseURL: strings.TrimRight(os.Getenv("PUBLIC_BASE_URL"), "/"),
		CancelLinkTTL: time.Hour,
		HoldTTL:       10 * time.Minute,
		SeedDemo:      os.Getenv("SEED_DEMO") == "true",
	}
	if cfg.MailFrom == "" {
		cfg.MailFrom = "seats@localhost"
	}
	if cfg.PublicBaseURL == "" {
		cfg.PublicBaseURL = "http://localhost:8080"
	}
	if raw := os.Getenv("CANCEL_LINK_TTL"); raw != "" {
		ttl, err := time.ParseDuration(raw)
		if err != nil || ttl <= 0 {
			return Config{}, fmt.Errorf("CANCEL_LINK_TTL must be a positive Go duration")
		}
		cfg.CancelLinkTTL = ttl
	}
	if raw := os.Getenv("HOLD_TTL"); raw != "" {
		ttl, err := time.ParseDuration(raw)
		if err != nil || ttl <= 0 {
			return Config{}, fmt.Errorf("HOLD_TTL must be a positive Go duration")
		}
		cfg.HoldTTL = ttl
	}
	if cfg.CookieSecure == "" {
		cfg.CookieSecure = "auto"
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	cfg.Addr = ":" + port
	return cfg, nil
}
