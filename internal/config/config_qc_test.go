package config_test

import (
	"strings"
	"testing"

	"wada-feedback/internal/config"
)

func devEnv(t *testing.T) {
	t.Helper()
	t.Setenv("ENV", "dev")
	t.Setenv("PLAN", "standard")
	t.Setenv("UPGRADE_URL", "")
	t.Setenv("BASE_URL", "")
	t.Setenv("SESSION_SECRET", "")
	t.Setenv("SMTP_URL", "")
	t.Setenv("TRUST_PROXY", "")
	t.Setenv("ADMIN_EMAIL", "")
	t.Setenv("STORAGE_QUOTA_MB", "")
}

func prodEnv(t *testing.T) {
	t.Helper()
	t.Setenv("ENV", "prod")
	t.Setenv("PLAN", "standard")
	t.Setenv("UPGRADE_URL", "")
	t.Setenv("BASE_URL", "https://feedback.example.com")
	t.Setenv("SESSION_SECRET", strings.Repeat("s", 32))
	t.Setenv("SMTP_URL", "smtp://user:pass@mail.example.com:587?from=hello%40example.com")
	t.Setenv("TRUST_PROXY", "")
	t.Setenv("ADMIN_EMAIL", "")
	t.Setenv("STORAGE_QUOTA_MB", "")
}

func TestLoadValidatesBaseURL(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{"default", "", false},
		{"https", "https://feedback.example.com", false},
		{"http with port", "http://localhost:8080", false},
		{"missing scheme", "feedback.example.com", true},
		{"wrong scheme", "ftp://feedback.example.com", true},
		{"missing host", "https://", true},
		{"query", "https://feedback.example.com/?x=1", true},
		{"fragment", "https://feedback.example.com/#top", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			devEnv(t)
			t.Setenv("BASE_URL", tc.value)
			if _, err := config.Load(); (err != nil) != tc.wantErr {
				t.Fatalf("Load() err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestProdRequiresHTTPSBaseURL(t *testing.T) {
	prodEnv(t)
	t.Setenv("BASE_URL", "http://feedback.example.com")
	if _, err := config.Load(); err == nil {
		t.Fatal("prod BASE_URL must use https")
	}
}

func TestLoadRejectsInvalidEnv(t *testing.T) {
	for _, value := range []string{"production", "staging", "PROD!"} {
		t.Run(value, func(t *testing.T) {
			prodEnv(t)
			t.Setenv("ENV", value)
			if _, err := config.Load(); err == nil {
				t.Fatalf("ENV=%q should fail", value)
			}
		})
	}
}

func TestLoadNormalizesEnvCase(t *testing.T) {
	prodEnv(t)
	t.Setenv("ENV", " PROD ")
	c, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.IsDev() || c.Env != "prod" {
		t.Fatalf("Env = %q, want prod", c.Env)
	}
}

func TestLoadValidatesProdRequirements(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		prodEnv(t)
		if _, err := config.Load(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("short secret", func(t *testing.T) {
		prodEnv(t)
		t.Setenv("SESSION_SECRET", strings.Repeat("s", 31))
		if _, err := config.Load(); err == nil {
			t.Fatal("short SESSION_SECRET should fail")
		}
	})
	t.Run("whitespace secret", func(t *testing.T) {
		prodEnv(t)
		t.Setenv("SESSION_SECRET", strings.Repeat(" ", 32))
		if _, err := config.Load(); err == nil {
			t.Fatal("whitespace SESSION_SECRET should fail")
		}
	})
	t.Run("missing smtp", func(t *testing.T) {
		prodEnv(t)
		t.Setenv("SMTP_URL", "")
		if _, err := config.Load(); err == nil {
			t.Fatal("missing SMTP_URL should fail")
		}
	})
	t.Run("invalid base url", func(t *testing.T) {
		prodEnv(t)
		t.Setenv("BASE_URL", "feedback.example.com")
		if _, err := config.Load(); err == nil {
			t.Fatal("invalid BASE_URL should fail")
		}
	})
}

func TestLoadValidatesSMTPURL(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantErr bool
	}{
		{"valid", "smtp://user:pass@mail.example.com:587?from=hello%40example.com", false},
		{"valid named from", "smtp://mail.example.com?from=Feedback%20%3Chello%40example.com%3E", false},
		{"valid smtps", "smtps://mail.example.com?from=hello%40example.com", false},
		{"valid plaintext opt-out", "smtp://localhost:2525?tls=off&from=hello%40example.com", false},
		{"smtps with tls off", "smtps://mail.example.com?tls=off&from=hello%40example.com", true},
		{"unknown tls mode", "smtp://mail.example.com?tls=bogus&from=hello%40example.com", true},
		{"wrong scheme", "http://mail.example.com?from=hello%40example.com", true},
		{"missing host", "smtp://?from=hello%40example.com", true},
		{"missing from", "smtp://mail.example.com:587", true},
		{"invalid from", "smtp://mail.example.com?from=not-an-address", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			devEnv(t)
			t.Setenv("SMTP_URL", tc.value)
			if _, err := config.Load(); (err != nil) != tc.wantErr {
				t.Fatalf("Load() err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestLoadStorageQuota(t *testing.T) {
	devEnv(t)
	c, err := config.Load()
	if err != nil || c.StorageQuotaMB != 1000 {
		t.Fatalf("default quota = %d err=%v", c.StorageQuotaMB, err)
	}
	t.Setenv("STORAGE_QUOTA_MB", "250")
	if c, err = config.Load(); err != nil || c.StorageQuotaMB != 250 {
		t.Fatalf("quota = %d err=%v", c.StorageQuotaMB, err)
	}
	for _, bad := range []string{"-1", "lots"} {
		t.Setenv("STORAGE_QUOTA_MB", bad)
		if _, err := config.Load(); err == nil {
			t.Fatalf("STORAGE_QUOTA_MB=%q should fail", bad)
		}
	}
}

func TestLoadValidatesAdminEmail(t *testing.T) {
	devEnv(t)
	t.Setenv("ADMIN_EMAIL", "boss@example.com, ops@example.com")
	if _, err := config.Load(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ADMIN_EMAIL", "not-an-email")
	if _, err := config.Load(); err == nil {
		t.Fatal("invalid ADMIN_EMAIL should fail")
	}
	t.Setenv("ADMIN_EMAIL", "Boss <boss@example.com>")
	if _, err := config.Load(); err == nil {
		t.Fatal("ADMIN_EMAIL with a display name should fail")
	}
}

func TestLoadParsesTrustProxyStrictly(t *testing.T) {
	tests := []struct {
		value   string
		want    bool
		wantErr bool
	}{
		{"", false, false},
		{"0", false, false},
		{"false", false, false},
		{"off", false, false},
		{"1", true, false},
		{"true", true, false},
		{"YES", true, false},
		{"on", true, false},
		{"ture", false, true},
	}
	for _, tc := range tests {
		t.Run(tc.value, func(t *testing.T) {
			devEnv(t)
			t.Setenv("TRUST_PROXY", tc.value)
			c, err := config.Load()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Load() err = %v, wantErr %v", err, tc.wantErr)
			}
			if err == nil && c.TrustProxy != tc.want {
				t.Fatalf("TrustProxy = %v, want %v", c.TrustProxy, tc.want)
			}
		})
	}
}
