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

func prodEnv(t *testing.T) {
	t.Helper()
	clearRequired(t)
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SECRET_KEY", "secret")
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://app.example.com")
	t.Setenv("SESSION_IDLE_TIMEOUT_MINUTES", "")
	t.Setenv("ENABLE_MOCK_LOGIN", "")
}

func TestSessionIdleTimeoutDefaultsToThirtyMinutes(t *testing.T) {
	prodEnv(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Auth.SessionIdleTimeout.Minutes() != 30 {
		t.Errorf("idle timeout = %v, want 30m", cfg.Auth.SessionIdleTimeout)
	}
}

func TestSessionIdleTimeoutIsConfigurableAndStrict(t *testing.T) {
	prodEnv(t)
	t.Setenv("SESSION_IDLE_TIMEOUT_MINUTES", "45")
	cfg, err := Load()
	if err != nil || cfg.Auth.SessionIdleTimeout.Minutes() != 45 {
		t.Fatalf("got %v, %v; want 45m", cfg.Auth.SessionIdleTimeout, err)
	}
	// A typo in a security setting must stop the server, not quietly use the default.
	for _, bad := range []string{"abc", "0", "-5", "1.5"} {
		t.Setenv("SESSION_IDLE_TIMEOUT_MINUTES", bad)
		if _, err := Load(); err == nil {
			t.Errorf("SESSION_IDLE_TIMEOUT_MINUTES=%q was accepted", bad)
		}
	}
}

func TestMockLoginIsDevelopmentOnly(t *testing.T) {
	// Production: off by default, and off even when someone sets it.
	prodEnv(t)
	cfg, err := Load()
	if err != nil || cfg.Auth.EnableMockLogin {
		t.Fatalf("production default: mock=%v err=%v, want off", cfg.Auth.EnableMockLogin, err)
	}
	t.Setenv("ENABLE_MOCK_LOGIN", "true")
	cfg, err = Load()
	if err != nil || cfg.Auth.EnableMockLogin {
		t.Fatalf("ENABLE_MOCK_LOGIN=true in production: mock=%v err=%v, want it ignored", cfg.Auth.EnableMockLogin, err)
	}
	t.Setenv("APP_ENV", "staging")
	if cfg, err = Load(); err != nil || cfg.Auth.EnableMockLogin {
		t.Fatalf("staging: mock=%v err=%v, want off", cfg.Auth.EnableMockLogin, err)
	}

	// Development: on by default, and can be switched off.
	clearRequired(t)
	t.Setenv("APP_ENV", "development")
	t.Setenv("ENABLE_MOCK_LOGIN", "")
	if cfg, err = Load(); err != nil || !cfg.Auth.EnableMockLogin {
		t.Fatalf("development default: mock=%v err=%v, want on", cfg.Auth.EnableMockLogin, err)
	}
	t.Setenv("ENABLE_MOCK_LOGIN", "false")
	if cfg, err = Load(); err != nil || cfg.Auth.EnableMockLogin {
		t.Fatalf("development with false: mock=%v err=%v, want off", cfg.Auth.EnableMockLogin, err)
	}
	t.Setenv("ENABLE_MOCK_LOGIN", "maybe")
	if _, err = Load(); err == nil {
		t.Error("ENABLE_MOCK_LOGIN=maybe was accepted")
	}
}
