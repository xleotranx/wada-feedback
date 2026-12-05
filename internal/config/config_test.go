package config_test

import (
	"testing"

	"wada-feedback/internal/config"
)

func TestPlanAndUpgradeURL(t *testing.T) {
	t.Setenv("ENV", "dev")
	t.Setenv("PLAN", "free")
	t.Setenv("UPGRADE_URL", "mailto:hosting@example.com")
	c, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Plan != "free" || c.UpgradeURL != "mailto:hosting@example.com" {
		t.Fatalf("config = %+v", c)
	}

	t.Setenv("PLAN", "bogus")
	if _, err := config.Load(); err == nil {
		t.Fatal("invalid plan should fail")
	}

	t.Setenv("PLAN", "standard")
	t.Setenv("UPGRADE_URL", "javascript:alert(1)")
	if _, err := config.Load(); err == nil {
		t.Fatal("invalid upgrade URL should fail")
	}
}
