// Package config reads settings from environment variables (stdlib only).
package config

import (
	"errors"
	"os"
	"strings"
)

type Config struct {
	Addr          string
	DatabasePath  string
	BaseURL       string
	SessionSecret string
	AdminEmail    string
	SMTPURL       string // smtp://user:pass@host:587?from=hello@acme.com ; empty = console mailer
	SiteName      string
	Env           string // dev | prod
}

func (c Config) IsDev() bool { return c.Env != "prod" }

func Load() (Config, error) {
	c := Config{
		Addr:          env("ADDR", ":8080"),
		DatabasePath:  env("DATABASE_PATH", "feedback.db"),
		BaseURL:       strings.TrimRight(env("BASE_URL", "http://localhost:5173"), "/"),
		SessionSecret: os.Getenv("SESSION_SECRET"),
		AdminEmail:    strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))),
		SMTPURL:       os.Getenv("SMTP_URL"),
		SiteName:      env("SITE_NAME", "Feedback"),
		Env:           env("ENV", "dev"),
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
