// Package config reads settings from environment variables (stdlib only).
package config

import (
	"errors"
	"net/url"
	"os"
	"strings"
)

type Config struct {
	Addr          string
	DatabasePath  string
	UploadsDir    string
	BaseURL       string
	SessionSecret string
	AdminEmail    string
	SMTPURL       string // smtp://user:pass@host:587?from=hello@acme.com ; empty = console mailer
	WebhookURL    string
	WebhookSecret string
	SiteName      string
	Plan          string // standard (unlimited) | free (3 admin seats)
	UpgradeURL    string // shown to free-plan admins when seats run out
	Env           string // dev | prod
	TrustProxy    bool   // trust X-Forwarded-For / X-Real-IP from a reverse proxy
}

func (c Config) IsDev() bool { return c.Env != "prod" }

func Load() (Config, error) {
	c := Config{
		Addr:          env("ADDR", ":8080"),
		DatabasePath:  env("DATABASE_PATH", "feedback.db"),
		UploadsDir:    os.Getenv("UPLOADS_DIR"),
		BaseURL:       strings.TrimRight(env("BASE_URL", "http://localhost:5173"), "/"),
		SessionSecret: os.Getenv("SESSION_SECRET"),
		AdminEmail:    strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))),
		SMTPURL:       os.Getenv("SMTP_URL"),
		WebhookURL:    strings.TrimSpace(os.Getenv("WEBHOOK_URL")),
		WebhookSecret: os.Getenv("WEBHOOK_SECRET"),
		SiteName:      env("SITE_NAME", "Feedback"),
		Plan:          env("PLAN", "standard"),
		UpgradeURL:    strings.TrimSpace(os.Getenv("UPGRADE_URL")),
		Env:           env("ENV", "dev"),
		TrustProxy:    envBool("TRUST_PROXY"),
	}
	if c.Plan != "standard" && c.Plan != "free" {
		return c, errors.New("PLAN must be standard or free")
	}
	if c.UpgradeURL != "" {
		u, err := url.Parse(c.UpgradeURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto") {
			return c, errors.New("UPGRADE_URL must start with http://, https://, or mailto:")
		}
	}
	if !c.IsDev() {
		if len(c.SessionSecret) < 32 {
			return c, errors.New("SESSION_SECRET must be at least 32 characters in prod")
		}
		if c.SMTPURL == "" {
			return c, errors.New("SMTP_URL is required in prod")
		}
	}
	return c, nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envBool(key string) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	return v == "1" || v == "true" || v == "yes"
}
