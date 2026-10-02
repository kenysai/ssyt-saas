package config

import "testing"

func clearRequired(t *testing.T) {
	t.Helper()
	for _, k := range []string{"APP_ENV", "DATABASE_URL", "JWT_SECRET_KEY", "CORS_ALLOWED_ORIGINS"} {
		t.Setenv(k, "")
	}
}

func TestLoadDefaultsToProductionAndRequiresSecrets(t *testing.T) {
	clearRequired(t)
	if _, err := Load(); err == nil {
		t.Fatal("expected missing-config error when APP_ENV is unset")
	}

	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SECRET_KEY", "secret")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://app.example.com")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Env != "production" || cfg.IsDevelopment() {
		t.Fatalf("expected production default, got %q", cfg.Env)
	}
}

func TestLoadNonDevelopmentEnvIsValidated(t *testing.T) {
	clearRequired(t)
	t.Setenv("APP_ENV", "staging")
	if _, err := Load(); err == nil {
		t.Fatal("expected staging to require production config")
	}
}

func TestLoadDevelopmentFallbacks(t *testing.T) {
	clearRequired(t)
	t.Setenv("APP_ENV", "development")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.JWT.SecretKey == "" || cfg.Database.URL == "" {
		t.Fatal("expected dev fallbacks to be applied")
	}
}
