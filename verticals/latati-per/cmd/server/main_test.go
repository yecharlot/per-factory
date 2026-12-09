package main

import "testing"

func setProductionEnv(t *testing.T) {
	t.Helper()
	t.Setenv("LATATI_ENV", "production")
	t.Setenv("PER_STORE_DIR", "/var/data/per")
	t.Setenv("LATATI_ADMIN_PIN", "test-pin")
	t.Setenv("LATATI_ADMIN_TOKEN", "01234567890123456789012345678901")
	t.Setenv("LATATI_ALLOWED_ORIGINS", "https://shop.example.com")
}

func TestValidateConfigAcceptsPersistentPERProductionConfig(t *testing.T) {
	setProductionEnv(t)
	if err := validateConfig(); err != nil {
		t.Fatalf("valid production config rejected: %v", err)
	}
}

func TestValidateConfigRejectsMissingPersistentDirectory(t *testing.T) {
	setProductionEnv(t)
	t.Setenv("PER_STORE_DIR", "")
	if err := validateConfig(); err == nil {
		t.Fatal("expected missing PER_STORE_DIR to be rejected")
	}
}

func TestValidateConfigRejectsWeakToken(t *testing.T) {
	setProductionEnv(t)
	t.Setenv("LATATI_ADMIN_TOKEN", "short")
	if err := validateConfig(); err == nil {
		t.Fatal("expected short admin token to be rejected")
	}
}

func TestValidateConfigRejectsWildcardOrNonHTTPSOrigin(t *testing.T) {
	for _, origin := range []string{"*", "https://*.example.com", "http://shop.example.com", "https://shop.example.com/path"} {
		t.Run(origin, func(t *testing.T) {
			setProductionEnv(t)
			t.Setenv("LATATI_ALLOWED_ORIGINS", origin)
			if err := validateConfig(); err == nil {
				t.Fatalf("expected invalid origin %q to be rejected", origin)
			}
		})
	}
}

func TestValidateConfigAllowsDevelopmentDefaults(t *testing.T) {
	t.Setenv("LATATI_ENV", "development")
	t.Setenv("PER_STORE_DIR", "")
	t.Setenv("LATATI_ADMIN_PIN", "")
	t.Setenv("LATATI_ADMIN_TOKEN", "")
	t.Setenv("LATATI_ALLOWED_ORIGINS", "")
	if err := validateConfig(); err != nil {
		t.Fatalf("development config should not require production secrets: %v", err)
	}
}
