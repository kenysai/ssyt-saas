package config

import (
	"testing"
	"time"
)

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

func TestAITimeoutDefaultsTo180SecondsAndIsStrict(t *testing.T) {
	prodEnv(t)
	t.Setenv("AI_TIMEOUT", "")
	cfg, err := Load()
	if err != nil || cfg.AI.Timeout != 180*time.Second {
		t.Fatalf("default: got %v, %v; want 180s", cfg.AI.Timeout, err)
	}
	t.Setenv("AI_TIMEOUT", "240")
	if cfg, err = Load(); err != nil || cfg.AI.Timeout != 240*time.Second {
		t.Fatalf("AI_TIMEOUT=240: got %v, %v", cfg.AI.Timeout, err)
	}
	for _, bad := range []string{"abc", "0", "-1", "1.5", "3m"} {
		t.Setenv("AI_TIMEOUT", bad)
		if _, err := Load(); err == nil {
			t.Errorf("AI_TIMEOUT=%q was accepted", bad)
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

func TestAuditConfigDefaultsMeanOn(t *testing.T) {
	prodEnv(t)
	for _, k := range []string{"AUDIT_ENABLED", "AUDIT_LOG_READS", "AUDIT_RETENTION_DAYS", "AUDIT_QUEUE_SIZE", "AUDIT_ARCHIVE_DIR"} {
		t.Setenv(k, "")
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Audit.Disabled || cfg.Audit.SkipReads || cfg.Audit.RetentionDays != 0 || cfg.Audit.QueueSize != 0 || cfg.Audit.ArchiveDir != "" {
		t.Fatalf("unset must mean audit on with component defaults: %+v", cfg.Audit)
	}
}

func TestAuditConfigFromEnvironment(t *testing.T) {
	prodEnv(t)
	t.Setenv("AUDIT_ENABLED", "false")
	t.Setenv("AUDIT_LOG_READS", "false")
	t.Setenv("AUDIT_RETENTION_DAYS", "730")
	t.Setenv("AUDIT_QUEUE_SIZE", "500")
	t.Setenv("AUDIT_ARCHIVE_DIR", "/var/audit")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	a := cfg.Audit
	if !a.Disabled || !a.SkipReads || a.RetentionDays != 730 || a.QueueSize != 500 || a.ArchiveDir != "/var/audit" {
		t.Fatalf("%+v", a)
	}
}

func TestAuditConfigRejectsTypos(t *testing.T) {
	for k, v := range map[string]string{"AUDIT_ENABLED": "maybe", "AUDIT_LOG_READS": "x", "AUDIT_RETENTION_DAYS": "forever", "AUDIT_QUEUE_SIZE": "0"} {
		prodEnv(t)
		t.Setenv(k, v)
		if _, err := Load(); err == nil {
			t.Errorf("%s=%q must be rejected, a typo in a compliance setting should stop the server", k, v)
		}
	}
}

func TestRecruitWorkerConfig(t *testing.T) {
	clearRequired(t)
	t.Setenv("APP_ENV", "development")
	t.Setenv("RECRUIT_AI_WORKERS", "")
	t.Setenv("RECRUIT_WORKER_DISABLED", "")
	cfg, err := Load()
	if err != nil || cfg.Recruit.AIWorkers != 2 || cfg.Recruit.WorkerDisabled {
		t.Fatalf("defaults: 2 workers, running: %+v %v", cfg.Recruit, err)
	}
	t.Setenv("RECRUIT_AI_WORKERS", "5")
	t.Setenv("RECRUIT_WORKER_DISABLED", "true")
	cfg, err = Load()
	if err != nil || cfg.Recruit.AIWorkers != 5 || !cfg.Recruit.WorkerDisabled {
		t.Fatalf("set: %+v %v", cfg.Recruit, err)
	}
	for _, bad := range []string{"0", "-1", "two"} {
		t.Setenv("RECRUIT_AI_WORKERS", bad)
		if _, err := Load(); err == nil {
			t.Errorf("RECRUIT_AI_WORKERS=%q was accepted", bad)
		}
	}
	t.Setenv("RECRUIT_AI_WORKERS", "2")
	t.Setenv("RECRUIT_WORKER_DISABLED", "maybe")
	if _, err := Load(); err == nil {
		t.Error("a typo in RECRUIT_WORKER_DISABLED must stop the server, not silently run or stop the worker")
	}
}

func TestTypeSafeConfigDefaultsAndEnvironment(t *testing.T) {
	prodEnv(t)
	for _, k := range []string{"TYPESAFE_API_KEY", "TYPESAFE_BASE_URL", "TYPESAFE_MODEL", "TYPESAFE_TIMEOUT_SECONDS", "TYPESAFE_MAX_RETRIES"} {
		t.Setenv(k, "")
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	ts := cfg.TypeSafe
	if ts.APIKey != "" || ts.BaseURL != "https://api.typesafe.ai/v1" || ts.Model != "jev-latest" || ts.Timeout != 20*time.Second || ts.MaxRetries != 2 {
		t.Fatalf("defaults = %+v, want no key, the public API, jev-latest, 20s, 2 retries", ts)
	}
	t.Setenv("TYPESAFE_API_KEY", "k")
	t.Setenv("TYPESAFE_BASE_URL", "http://127.0.0.1:1/v1")
	t.Setenv("TYPESAFE_MODEL", "jev-1.13.0")
	t.Setenv("TYPESAFE_TIMEOUT_SECONDS", "45")
	t.Setenv("TYPESAFE_MAX_RETRIES", "0")
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	ts = cfg.TypeSafe
	if ts.APIKey != "k" || ts.BaseURL != "http://127.0.0.1:1/v1" || ts.Model != "jev-1.13.0" || ts.Timeout != 45*time.Second || ts.MaxRetries != 0 {
		t.Fatalf("from the environment = %+v (0 retries is a valid choice: it switches retrying off)", ts)
	}
}

func TestTypeSafeConfigRejectsTypos(t *testing.T) {
	prodEnv(t)
	for key, bad := range map[string][]string{
		"TYPESAFE_TIMEOUT_SECONDS": {"abc", "0", "-1", "1.5", "20s"},
		"TYPESAFE_MAX_RETRIES":     {"abc", "-1", "1.5", "two"},
	} {
		for _, v := range bad {
			t.Setenv(key, v)
			if _, err := Load(); err == nil {
				t.Errorf("%s=%q was accepted", key, v)
			}
		}
		t.Setenv(key, "")
	}
}
