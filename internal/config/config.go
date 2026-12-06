// Package config reads settings from environment variables (stdlib only).
package config

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Addr                string
	DatabasePath        string
	UploadsDir          string
	BaseURL             string
	SessionSecret       string
	AdminEmail          string
	SMTPURL             string // smtp://user:pass@host:587?from=hello@acme.com ; empty = console mailer
	StorageQuotaMB      int64  // attachment storage cap; 0 = unlimited
	WebhookURL          string
	WebhookSecret       string
	WebhookAllowPrivate bool // allow loopback/RFC1918 webhook targets (self-hosted n8n)
	SiteName            string
	Plan                string // standard (unlimited) | free (3 admin seats)
	UpgradeURL          string // shown to free-plan admins when seats run out
	Env                 string // dev | prod
	TrustProxy          bool   // trust X-Forwarded-For / X-Real-IP from a reverse proxy
}

func (c Config) IsDev() bool { return c.Env != "prod" }

func Load() (Config, error) {
	c := Config{
		Addr:          env("ADDR", ":8080"),
		DatabasePath:  env("DATABASE_PATH", "feedback.db"),
		UploadsDir:    os.Getenv("UPLOADS_DIR"),
		BaseURL:       strings.TrimRight(strings.TrimSpace(env("BASE_URL", "http://localhost:5173")), "/"),
		SessionSecret: os.Getenv("SESSION_SECRET"),
		AdminEmail:    strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))),
		SMTPURL:       strings.TrimSpace(os.Getenv("SMTP_URL")),
		WebhookURL:    strings.TrimSpace(os.Getenv("WEBHOOK_URL")),
		WebhookSecret: os.Getenv("WEBHOOK_SECRET"),
		SiteName:      env("SITE_NAME", "Feedback"),
		Plan:          strings.ToLower(strings.TrimSpace(env("PLAN", "standard"))),
		UpgradeURL:    strings.TrimSpace(os.Getenv("UPGRADE_URL")),
		Env:           strings.ToLower(strings.TrimSpace(env("ENV", "dev"))),
	}
	var err error
	if c.TrustProxy, err = envBool("TRUST_PROXY"); err != nil {
		return c, err
	}
	if c.WebhookAllowPrivate, err = envBool("WEBHOOK_ALLOW_PRIVATE"); err != nil {
		return c, err
	}
	if c.StorageQuotaMB, err = envInt64("STORAGE_QUOTA_MB", 1000); err != nil || c.StorageQuotaMB < 0 || c.StorageQuotaMB > 1<<40 {
		return c, errors.New("STORAGE_QUOTA_MB must be a non-negative integer")
	}
	if c.Env != "dev" && c.Env != "prod" {
		return c, errors.New("ENV must be dev or prod")
	}
	if c.Plan != "standard" && c.Plan != "free" {
		return c, errors.New("PLAN must be standard or free")
	}
	for _, raw := range strings.Split(c.AdminEmail, ",") {
		if raw = strings.TrimSpace(raw); raw != "" {
			addr, err := mail.ParseAddress(raw)
			if err != nil || !strings.EqualFold(addr.Address, raw) {
				return c, errors.New("ADMIN_EMAIL must be a comma-separated list of email addresses")
			}
		}
	}
	if err := validateBaseURL(c.BaseURL); err != nil {
		return c, err
	}
	if c.UpgradeURL != "" {
		u, err := url.Parse(c.UpgradeURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto") ||
			((u.Scheme == "http" || u.Scheme == "https") && u.Host == "") {
			return c, errors.New("UPGRADE_URL must be an http(s) URL or a mailto: address")
		}
	}
	if c.SMTPURL != "" {
		if err := validateSMTPURL(c.SMTPURL); err != nil {
			return c, err
		}
	}
	if !c.IsDev() {
		if u, _ := url.Parse(c.BaseURL); u.Scheme != "https" {
			return c, errors.New("BASE_URL must use https in prod")
		}
		if len(strings.TrimSpace(c.SessionSecret)) < 32 {
			return c, errors.New("SESSION_SECRET must be at least 32 characters in prod")
		}
		if c.SMTPURL == "" {
			return c, errors.New("SMTP_URL is required in prod")
		}
	}
	return c, nil
}

func validateBaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("BASE_URL must be an absolute http:// or https:// URL")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return errors.New("BASE_URL must not include a query or fragment")
	}
	return nil
}

func validateSMTPURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "smtp" && u.Scheme != "smtps") {
		return errors.New("SMTP_URL must look like smtp://user:pass@host:587?from=hello@example.com (or smtps:// on port 465)")
	}
	from := u.Query().Get("from")
	if from == "" {
		return errors.New("SMTP_URL needs a ?from= address")
	}
	if _, err := mail.ParseAddress(from); err != nil {
		return errors.New("SMTP_URL ?from= must be a valid email address")
	}
	switch u.Query().Get("tls") {
	case "":
	case "off":
		if u.Scheme == "smtps" {
			return errors.New("SMTP_URL: ?tls=off cannot be used with smtps://")
		}
	default:
		return errors.New(`SMTP_URL: tls must be "off" or omitted`)
	}
	return nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envBool(key string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "", "0", "false", "no", "off":
		return false, nil
	case "1", "true", "yes", "on":
		return true, nil
	}
	return false, fmt.Errorf("%s must be true or false", key)
}

func envInt64(key string, def int64) (int64, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return def, nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer", key)
	}
	return v, nil
}
