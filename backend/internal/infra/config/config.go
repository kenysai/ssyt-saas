package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Env      string
	Port     int
	Database DatabaseConfig
	Redis    RedisConfig
	WeCom    WeComConfig
	JWT      JWTConfig
	CORS     CORSConfig
	Storage  StorageConfig
	Report   ReportConfig
	Auth     AuthConfig
	AI       AIConfig
	TypeSafe TypeSafeConfig
	WebAuthn WebAuthnConfig
	Audit    AuditConfig
	Recruit  RecruitConfig
	// TrustedProxies is the comma-separated list of proxy IPs/CIDRs whose
	// X-Forwarded-For / X-Real-IP headers gin trusts when resolving ClientIP.
	TrustedProxies string
}

type DatabaseConfig struct {
	URL             string
	MaxConns        int
	MinConns        int
	MaxConnLifetime int
	MaxConnIdleTime int
}

type RedisConfig struct {
	URL      string
	PoolSize int
}

type WeComConfig struct {
	CorpID         string
	AgentID        int
	Secret         string
	Token          string
	EncodingAESKey string
	// ContactSecret is the secret of the address-book sync assistant (通讯录同步,
	// WECOM_CONTACTS_SECRET). It can read and write the whole address book, which the
	// application secret cannot: that one only reads the app's visible range. It is used
	// for the employee push only; approvals, messages and sign-in keep using Secret.
	ContactSecret string
	// APIBaseURL overrides the WeCom API endpoint (WECOM_API_BASE_URL). Empty
	// means the production endpoint; tests point it at a fake server.
	APIBaseURL string
}

type JWTConfig struct {
	SecretKey string
}

// AuthConfig holds sign-in policy that operators set through the environment.
type AuthConfig struct {
	// SessionIdleTimeout is how long a session may go without any authenticated
	// request before the user has to sign in again (SESSION_IDLE_TIMEOUT_MINUTES).
	SessionIdleTimeout time.Duration
	// EnableMockLogin turns on the development-only mock token (ENABLE_MOCK_LOGIN).
	// It is ignored outside the development environment.
	EnableMockLogin bool
	// InitialAdminUsername names the account created on the first start of an install
	// that has no administrator (INITIAL_ADMIN_USERNAME, default "admin").
	InitialAdminUsername string
}

type CORSConfig struct {
	AllowedOrigins string
	// WeComOAuthAllowedOrigins is a separate, security-sensitive allowlist for
	// validating WeCom OAuth/QR-login redirect_uri origins. It is intentionally
	// distinct from AllowedOrigins (general CORS) so that relaxing CORS to "*"
	// can never accidentally relax this open-redirect guard too. Falls back to
	// AllowedOrigins when unset.
	WeComOAuthAllowedOrigins string
}

type StorageConfig struct {
	// BaseDir is the local disk directory that uploaded files are written under.
	BaseDir string
}

type ReportConfig struct {
	// ExportDir holds generated report exports (REPORT_EXPORT_DIR); default <tmp>/dgt-report-exports.
	ExportDir string
}

type AIConfig struct {
	// APIKey is the AI provider API key. Empty means AI features fall back to
	// local heuristic scoring instead of calling out to the provider.
	APIKey  string
	BaseURL string
	Model   string
	// Timeout is the default deadline for a single AI call, a stream included (AI_TIMEOUT in whole seconds,
	// default 180). Callers may pass a shorter or longer one per call.
	Timeout time.Duration
}

type WebAuthnConfig struct {
	RPID        string
	RPOrigins   string
	DisplayName string
}

// AuditConfig configures the audit trail. Every field's zero value means "on, with the default", so a Config
// literal that never mentions auditing (a test, an older deployment) audits.
type AuditConfig struct {
	// Disabled turns the recorder off (AUDIT_ENABLED=false). The viewer API keeps working on what is stored.
	Disabled bool
	// SkipReads stops recording reads (AUDIT_LOG_READS=false); writes, sign-ins, exports and refusals stay.
	SkipReads bool
	// RetentionDays is how long events are kept (AUDIT_RETENTION_DAYS, default 365, floor 180).
	RetentionDays int
	// QueueSize is the in-memory queue before the batch writer (AUDIT_QUEUE_SIZE, default 10000).
	QueueSize int
	// ArchiveDir, when set (AUDIT_ARCHIVE_DIR), receives expired partitions as gzip NDJSON before they are dropped.
	ArchiveDir string
}

// RecruitConfig configures the background work of resume intake.
type RecruitConfig struct {
	// AIWorkers is how many analyses and batch-import files one instance works on at once (RECRUIT_AI_WORKERS,
	// default 2): every one is an AI call, and a big batch must not push the provider into rate limiting.
	AIWorkers int
	// WorkerDisabled keeps the background worker off (RECRUIT_WORKER_DISABLED=true): the integration tests run
	// the queue by hand, so that nothing happens behind a test's back.
	WorkerDisabled bool
}

type TypeSafeConfig struct {
	// APIKey is the TypeSafe API key. Empty means TypeSafe-backed features are
	// unavailable and callers should fall back accordingly.
	APIKey  string
	BaseURL string
	// Model is the model name sent with every request (TYPESAFE_MODEL). Aliases such as jev-latest move when a new
	// release ships; production should pin a version (jev-1.13.0) once any threshold has been tuned against it.
	Model string
	// Timeout is the deadline of each System One attempt (TYPESAFE_TIMEOUT_SECONDS, default 20).
	Timeout time.Duration
	// MaxRetries is how often a 408/429/5xx is retried after the first attempt (TYPESAFE_MAX_RETRIES, default 2,
	// 0 = never retry).
	MaxRetries int
}

func Load() (*Config, error) {
	// Load root .env (ignored if not found — Docker injects vars directly).
	_ = godotenv.Load("../.env")

	port, _ := strconv.Atoi(getEnv("APP_PORT", "8080"))
	agentID, _ := strconv.Atoi(getEnv("WECOM_AGENT_ID", "0"))

	// Default to production so a missing APP_ENV never enables dev-only
	// fallbacks (mock tokens, default JWT secret, wildcard CORS).
	env := getEnv("APP_ENV", "production")

	cfg := &Config{
		Env:  env,
		Port: port,
		Database: DatabaseConfig{
			URL:             getEnv("DATABASE_URL", ""),
			MaxConns:        25,
			MinConns:        5,
			MaxConnLifetime: 300,
			MaxConnIdleTime: 600,
		},
		Redis: RedisConfig{
			URL:      getEnv("REDIS_URL", "redis://localhost:6379/0"),
			PoolSize: 10,
		},
		WeCom: WeComConfig{
			CorpID:         getEnv("WECOM_CORP_ID", ""),
			AgentID:        agentID,
			Secret:         getEnv("WECOM_SECRET", ""),
			ContactSecret:  getEnv("WECOM_CONTACTS_SECRET", ""),
			Token:          getEnv("WECOM_TOKEN", ""),
			EncodingAESKey: getEnv("WECOM_ENCODING_AES_KEY", ""),
			APIBaseURL:     getEnv("WECOM_API_BASE_URL", ""),
		},
		JWT: JWTConfig{
			SecretKey: getEnv("JWT_SECRET_KEY", ""),
		},
		CORS: CORSConfig{
			AllowedOrigins:           getEnv("CORS_ALLOWED_ORIGINS", ""),
			WeComOAuthAllowedOrigins: getEnv("WECOM_OAUTH_ALLOWED_ORIGINS", ""),
		},
		Storage: StorageConfig{
			BaseDir: getEnv("STORAGE_BASE_DIR", "./data/uploads"),
		},
		Report: ReportConfig{
			ExportDir: getEnv("REPORT_EXPORT_DIR", filepath.Join(os.TempDir(), "dgt-report-exports")),
		},
		AI: AIConfig{
			APIKey:  getEnv("AI_API_KEY", ""),
			BaseURL: getEnv("AI_BASE_URL", "https://api.openai.com/v1"),
			Model:   getEnv("AI_MODEL", "gpt-4o"),
			Timeout: 180 * time.Second,
		},
		TypeSafe: TypeSafeConfig{
			APIKey:  getEnv("TYPESAFE_API_KEY", ""),
			BaseURL: getEnv("TYPESAFE_BASE_URL", "https://api.typesafe.ai/v1"),
			Model:   getEnv("TYPESAFE_MODEL", "jev-latest"),
		},
		WebAuthn: WebAuthnConfig{
			RPID:        getEnv("WEBAUTHN_RP_ID", "localhost"),
			RPOrigins:   getEnv("WEBAUTHN_RP_ORIGINS", "http://localhost:35173"),
			DisplayName: getEnv("WEBAUTHN_RP_DISPLAY_NAME", "DGT SaaS"),
		},
		TrustedProxies: getEnv("TRUSTED_PROXIES", "127.0.0.1/8,::1/128,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16"),
	}

	idle, err := positiveMinutes("SESSION_IDLE_TIMEOUT_MINUTES", 720)
	if err != nil {
		return nil, err
	}
	cfg.Auth.SessionIdleTimeout = idle
	aiSeconds, err := positiveInt("AI_TIMEOUT", 180)
	if err != nil {
		return nil, err
	}
	cfg.AI.Timeout = time.Duration(aiSeconds) * time.Second
	tsSeconds, err := positiveInt("TYPESAFE_TIMEOUT_SECONDS", 20)
	if err != nil {
		return nil, err
	}
	cfg.TypeSafe.Timeout = time.Duration(tsSeconds) * time.Second
	if cfg.TypeSafe.MaxRetries, err = nonNegativeInt("TYPESAFE_MAX_RETRIES", 2); err != nil {
		return nil, err
	}
	cfg.Auth.InitialAdminUsername = getEnv("INITIAL_ADMIN_USERNAME", "admin")
	recruitWorkers, err := positiveInt("RECRUIT_AI_WORKERS", 2)
	if err != nil {
		return nil, err
	}
	workerOff, err := boolEnv("RECRUIT_WORKER_DISABLED", false)
	if err != nil {
		return nil, err
	}
	cfg.Recruit = RecruitConfig{AIWorkers: recruitWorkers, WorkerDisabled: workerOff}
	enabled, err := boolEnv("AUDIT_ENABLED", true)
	if err != nil {
		return nil, err
	}
	logReads, err := boolEnv("AUDIT_LOG_READS", true)
	if err != nil {
		return nil, err
	}
	retention, err := positiveInt("AUDIT_RETENTION_DAYS", 0)
	if err != nil {
		return nil, err
	}
	queue, err := positiveInt("AUDIT_QUEUE_SIZE", 0)
	if err != nil {
		return nil, err
	}
	cfg.Audit = AuditConfig{
		Disabled:      !enabled,
		SkipReads:     !logReads,
		RetentionDays: retention,
		QueueSize:     queue,
		ArchiveDir:    getEnv("AUDIT_ARCHIVE_DIR", ""),
	}
	// Mock login is a development convenience: on by default there, and impossible
	// anywhere else even if the variable is set, so a stray value cannot leave a
	// passwordless backdoor in production.
	mock, err := boolEnv("ENABLE_MOCK_LOGIN", cfg.IsDevelopment())
	if err != nil {
		return nil, err
	}
	cfg.Auth.EnableMockLogin = mock && cfg.IsDevelopment()

	// Dev fallbacks (never applied in production)
	if cfg.IsDevelopment() {
		if cfg.Database.URL == "" {
			cfg.Database.URL = "postgres://dgt:dgt123@localhost:5432/dgt_saas?sslmode=disable"
		}
		if cfg.JWT.SecretKey == "" {
			cfg.JWT.SecretKey = "dgt-saas-dev-secret"
		}
		if cfg.CORS.AllowedOrigins == "" {
			cfg.CORS.AllowedOrigins = "*"
		}
	}

	// Every non-development env (production, staging, ...) must supply
	// required values explicitly.
	if !cfg.IsDevelopment() {
		var missing []string
		if cfg.Database.URL == "" {
			missing = append(missing, "DATABASE_URL")
		}
		if cfg.JWT.SecretKey == "" {
			missing = append(missing, "JWT_SECRET_KEY")
		}
		if cfg.CORS.AllowedOrigins == "" {
			missing = append(missing, "CORS_ALLOWED_ORIGINS")
		}
		if len(missing) > 0 {
			return nil, fmt.Errorf("missing required environment variables for %s: %s", cfg.Env, strings.Join(missing, ", "))
		}
	}

	return cfg, nil
}

func (c *Config) IsDevelopment() bool {
	return c.Env == "development"
}

func (c *Config) IsProduction() bool {
	return c.Env == "production"
}

// AllowedOrigins returns the list of allowed CORS origins
func (c *Config) AllowedOrigins() []string {
	if c.CORS.AllowedOrigins == "" {
		return []string{"*"}
	}
	origins := strings.Split(c.CORS.AllowedOrigins, ",")
	for i, o := range origins {
		origins[i] = strings.TrimSpace(o)
	}
	return origins
}

// TrustedProxyList returns the parsed TRUSTED_PROXIES entries.
func (c *Config) TrustedProxyList() []string {
	var proxies []string
	for _, p := range strings.Split(c.TrustedProxies, ",") {
		if p = strings.TrimSpace(p); p != "" {
			proxies = append(proxies, p)
		}
	}
	return proxies
}

// WeComOAuthAllowedOrigins returns the allowlist used to validate WeCom
// OAuth/QR-login redirect_uri origins. Falls back to AllowedOrigins() when
// WECOM_OAUTH_ALLOWED_ORIGINS is not set, but never falls back to "*" — an
// unset/empty allowlist here means no redirect_uri will validate, which is
// the safe default for this security-sensitive check.
func (c *Config) WeComOAuthAllowedOrigins() []string {
	raw := c.CORS.WeComOAuthAllowedOrigins
	if raw == "" {
		raw = c.CORS.AllowedOrigins
	}
	if raw == "" || raw == "*" {
		return nil
	}
	origins := strings.Split(raw, ",")
	for i, o := range origins {
		origins[i] = strings.TrimSpace(o)
	}
	return origins
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func MustLoad() *Config {
	cfg, err := Load()
	if err != nil {
		panic(fmt.Sprintf("Failed to load config: %v", err))
	}
	return cfg
}

// positiveMinutes reads a whole number of minutes (> 0) from the environment. An
// unparsable or non-positive value is an error, not a silent default: a typo in a
// security setting should stop the server, not quietly weaken it.
func positiveMinutes(key string, def int) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return time.Duration(def) * time.Minute, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive whole number of minutes, got %q", key, v)
	}
	return time.Duration(n) * time.Minute, nil
}

// positiveInt reads a whole number > 0 from the environment, def when unset (0 = "use the component's default").
func positiveInt(key string, def int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive whole number, got %q", key, v)
	}
	return n, nil
}

// nonNegativeInt reads a whole number >= 0 from the environment, def when unset (0 is a real value here).
func nonNegativeInt(key string, def int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s must be a whole number >= 0, got %q", key, v)
	}
	return n, nil
}

// boolEnv reads a boolean from the environment, with a default when unset.
func boolEnv(key string, def bool) (bool, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(strings.TrimSpace(v))
	if err != nil {
		return false, fmt.Errorf("%s must be true or false, got %q", key, v)
	}
	return b, nil
}
