// Package testutil is the integration-test harness for the DGT-SaaS backend.
// See README.md in this directory. Tests using it live in internal/apitest and
// are gated by the `integration` build tag plus TEST_DATABASE_URL.
package testutil

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dgt-saas/backend/internal/app"
	"github.com/dgt-saas/backend/internal/infra/config"
	"github.com/dgt-saas/backend/internal/infra/typesafe"
	"github.com/dgt-saas/backend/internal/modules/auth"
	"github.com/dgt-saas/backend/internal/modules/recruit"
	"github.com/dgt-saas/backend/internal/modules/report"
	"github.com/dgt-saas/backend/internal/pkg/audit"
	"github.com/dgt-saas/backend/internal/pkg/pinyinsort"
	"github.com/dgt-saas/backend/internal/testutil/fakeai"
	"github.com/dgt-saas/backend/internal/testutil/faketypesafe"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

//go:embed sql/reset.sql
var resetSQL string

//go:embed sql/seed_rbac.sql
var seedRBACSQL string

const jwtSecret = "test-jwt-secret"

// Env is the shared per-process test environment (real DB, real router).
type Env struct {
	Pool   *pgxpool.Pool
	Redis  *redis.Client
	Engine *gin.Engine
	JWT    *auth.JWTManager
	Sess   *auth.SessionManager
	// Audit is the app's audit recorder: tests flush it (AuditFlush) before reading audit_events, and may swap its sink.
	Audit *audit.Recorder
	// FakeAI is the stand-in for the AI provider (see package fakeai): the app's AI settings point at it, so no
	// test ever reaches a real one. Reset empties its call log, script and modes before every test.
	FakeAI *fakeai.Server
	// FakeTS is the stand-in for the TypeSafe System One API (package faketypesafe): the app's TypeSafe settings
	// point at it (key "fake-ts-key"), so no test ever reaches the real service. Reset empties it like FakeAI.
	FakeTS *faketypesafe.Server
	// TypeSafe is the app's own System One client (config -> bootstrap -> client), talking to FakeTS.
	TypeSafe *typesafe.Client
	// RecruitWorker is the worker of resume intake. The background loop is off in the tests (nothing may happen
	// behind a test's back): DrainRecruit runs everything that is queued, synchronously.
	RecruitWorker *recruit.Worker
	// ReportHandler is the app's report handler; Reset clears the cache of its recruitment reports.
	ReportHandler *report.Handler
	// ExamSweeper closes exams whose time ran out; its loop is off in the tests, ExamSweep runs one pass.
	ExamSweeper *recruit.ExamSweeper
	// RecruitModels is the AI settings page's model list cache; Reset empties it so a test fetches from its own FakeAI.
	RecruitModels *recruit.ModelCatalog
	// StorageDir is where the app keeps uploaded files (resume files); tests look in it to see what is stored.
	StorageDir string

	wecomMu    sync.Mutex
	wecomCodes map[string]string // login code -> WeCom userid; "" value = non-member
}

var (
	once    sync.Once
	shared  *Env
	initErr error
)

// New returns the shared Env after wiping business data and re-seeding the test
// roles/users. It skips the test when TEST_DATABASE_URL is unset or the DB /
// Redis is unreachable, and fails when migrations are not fully applied.
func New(t testing.TB) *Env {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; run `make test-db && make test-api`")
	}
	if _, err := testRedisURL(); err != nil {
		t.Fatal(err)
	}
	once.Do(func() { shared, initErr = build(url) })
	if initErr != nil {
		t.Skipf("integration environment unavailable: %v", initErr)
	}
	shared.Reset(t)
	return shared
}

// testRedisURL is TEST_REDIS_URL, else DB 14 (slot 0). The harness flushes that DB, so another test slot
// (TEST_ENV_SLOT, scripts/test-slot.sh) must name its own: falling back to 14 would wipe slot 0's sessions mid-run.
func testRedisURL() (string, error) {
	if u := os.Getenv("TEST_REDIS_URL"); u != "" {
		return u, nil
	}
	if slot := os.Getenv("TEST_ENV_SLOT"); slot != "" && slot != "0" {
		return "", fmt.Errorf("TEST_ENV_SLOT=%s needs TEST_REDIS_URL: run `make test-api`, or take it from scripts/test-slot.sh", slot)
	}
	return "redis://localhost:6379/14", nil
}

func build(dbURL string) (*Env, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dbURL)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("ping database: %w", err)
	}
	if err := assertMigrated(ctx, pool); err != nil {
		return nil, err
	}

	redisURL, err := testRedisURL()
	if err != nil {
		return nil, err
	}
	ropts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, err
	}
	if ropts.DB == 0 {
		return nil, fmt.Errorf("refusing to use redis DB 0 for tests (got %s)", redisURL)
	}
	rc := redis.NewClient(ropts)
	if err := rc.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("ping redis: %w", err)
	}
	rc.FlushDB(ctx) // test-owned DB index: clears rate-limit counters and sessions

	storageDir, err := os.MkdirTemp("", "dgt-test-uploads-")
	if err != nil {
		return nil, err
	}

	gin.SetMode(gin.TestMode)
	cfg := &config.Config{
		Env:      "development", // enables Bearer mock-dev-token => admin
		Auth:     config.AuthConfig{SessionIdleTimeout: 30 * time.Minute, EnableMockLogin: true},
		Port:     0,
		Database: config.DatabaseConfig{URL: dbURL, MaxConns: 10, MinConns: 1, MaxConnLifetime: 300, MaxConnIdleTime: 60},
		Redis:    config.RedisConfig{URL: redisURL, PoolSize: 5},
		// Dummy WeCom credentials so wecom routes are registered (the callback too); no real calls are made by tests.
		WeCom: config.WeComConfig{CorpID: weComCorpID, AgentID: 1, Secret: "test-secret",
			Token: weComCallbackToken, EncodingAESKey: weComCallbackAESKey},
		WebAuthn:       config.WebAuthnConfig{RPID: "localhost", RPOrigins: "http://localhost:35173", DisplayName: "DGT SaaS (test)"},
		JWT:            config.JWTConfig{SecretKey: jwtSecret},
		CORS:           config.CORSConfig{AllowedOrigins: "*"},
		Storage:        config.StorageConfig{BaseDir: storageDir},
		Recruit:        config.RecruitConfig{AIWorkers: 2, WorkerDisabled: true},
		Report:         config.ReportConfig{ExportDir: filepath.Join(storageDir, "exports")},
		TrustedProxies: "127.0.0.1/8",
	}
	env := &Env{wecomCodes: map[string]string{}, FakeAI: fakeai.Start(), FakeTS: faketypesafe.Start()}
	cfg.WeCom.APIBaseURL = env.startFakeWeCom().URL
	cfg.AI = config.AIConfig{APIKey: "fake-ai-key", BaseURL: env.FakeAI.URL, Model: "fake-model", Timeout: 10 * time.Second}
	cfg.TypeSafe = config.TypeSafeConfig{APIKey: "fake-ts-key", BaseURL: env.FakeTS.BaseURL(), Model: "fake-model",
		Timeout: 10 * time.Second, MaxRetries: 2}
	logger := zap.NewNop()
	if os.Getenv("TEST_LOG") != "" { // TEST_LOG=1 shows server logs while debugging a failing test
		logger, _ = zap.NewDevelopment()
	}
	zap.ReplaceGlobals(logger)
	application, err := app.Bootstrap(cfg, logger)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: %w", err)
	}
	env.Pool = pool
	env.Redis = rc
	env.Engine = application.Router.Engine
	env.JWT = auth.NewJWTManager(jwtSecret)
	env.Sess = auth.NewSessionManager(rc, 0)
	env.Audit = application.Audit
	env.RecruitWorker = application.RecruitWorker
	env.ReportHandler = application.ReportHandler
	env.ExamSweeper = application.ExamSweeper
	env.RecruitModels = application.RecruitModels
	env.TypeSafe = application.TypeSafe
	env.StorageDir = storageDir
	return env, nil
}

// startFakeWeCom serves the few WeCom endpoints the login flow calls. Codes are
// registered with WeComLoginCode; an unknown code answers 40029 like WeCom does, and the code
// WeComBusyCode answers -1 (WeCom's "system busy"), an outage on WeCom's side.
func (e *Env) startFakeWeCom() *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/gettoken", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","access_token":"fake-token","expires_in":7200}`))
	})
	lookup := func(w http.ResponseWriter, r *http.Request, field string) {
		if r.URL.Query().Get("code") == WeComBusyCode {
			_, _ = w.Write([]byte(`{"errcode":-1,"errmsg":"system busy"}`))
			return
		}
		e.wecomMu.Lock()
		userID, ok := e.wecomCodes[r.URL.Query().Get("code")]
		e.wecomMu.Unlock()
		if !ok || r.URL.Query().Get("access_token") != "fake-token" {
			_, _ = w.Write([]byte(`{"errcode":40029,"errmsg":"invalid code"}`))
			return
		}
		if userID == "" {
			_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","openid":"someone-outside"}`))
			return
		}
		_, _ = fmt.Fprintf(w, `{"errcode":0,"errmsg":"ok","%s":%q}`, field, userID)
	}
	// QR-code login (the documented endpoint) and web OAuth use different endpoints and field names.
	mux.HandleFunc("/auth/getuserinfo", func(w http.ResponseWriter, r *http.Request) { lookup(w, r, "userid") })
	mux.HandleFunc("/user/getuserinfo", func(w http.ResponseWriter, r *http.Request) { lookup(w, r, "UserId") })
	// The directory the outbound employee preview reads: one department with one member, and no local employee stands
	// for that member, so a test counts it as WeCom-only.
	mux.HandleFunc("/department/list", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","department":[{"id":1,"name":"Root","parentid":0}]}`))
	})
	mux.HandleFunc("/user/list", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"errcode":0,"errmsg":"ok","userlist":[{"UserId":"wx-root","name":"Root Member","department":[1],"main_department":1,"status":1}]}`))
	})
	srv := httptest.NewServer(mux)
	return srv
}

// WeComBusyCode is the login code the fake WeCom answers with errcode -1 (system busy).
const WeComBusyCode = "code-wecom-busy"

// WeComLoginCode registers a WeCom login code that resolves to wecomUserID
// ("" = a valid code for someone who is not a member of the enterprise).
func (e *Env) WeComLoginCode(code, wecomUserID string) {
	e.wecomMu.Lock()
	defer e.wecomMu.Unlock()
	e.wecomCodes[code] = wecomUserID
}

// migrationsDir is backend/migrations, found from this file's location.
func migrationsDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "migrations")
}

// assertMigrated fails fast when the DB lacks the latest migration.
func assertMigrated(ctx context.Context, pool *pgxpool.Pool) error {
	files, _ := filepath.Glob(filepath.Join(migrationsDir(), "*.up.sql"))
	latest := 0
	for _, f := range files {
		if n, err := strconv.Atoi(strings.SplitN(filepath.Base(f), "_", 2)[0]); err == nil && n > latest {
			latest = n
		}
	}
	var version int
	var dirty bool
	if err := pool.QueryRow(ctx, `SELECT version, dirty FROM schema_migrations`).Scan(&version, &dirty); err != nil {
		return fmt.Errorf("schema_migrations unreadable (run scripts/test-db.sh migrate): %w", err)
	}
	if dirty || version < latest {
		return fmt.Errorf("test DB at migration %d (dirty=%v), need %d: run scripts/test-db.sh reset", version, dirty, latest)
	}
	return nil
}

// ReadMigration returns the text of the one migration file matching a glob in backend/migrations (for tests that
// run a part of a migration on its own).
func ReadMigration(t testing.TB, glob string) string {
	t.Helper()
	matches, _ := filepath.Glob(filepath.Join(migrationsDir(), glob))
	if len(matches) != 1 {
		t.Fatalf("want exactly one migration matching %q, found %d", glob, len(matches))
	}
	b, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Reset wipes business data and re-seeds the test roles/users.
// resetWithRetry empties and seeds the tables, trying again when PostgreSQL killed the statement as a deadlock or
// serialization victim. The application's own workers (recruitment analysis, exam sweep, notifications) keep polling
// the same database while a test resets it, so a TRUNCATE can lose a deadlock that has nothing to do with the test;
// the statements are idempotent, so repeating one is safe. Anything else still fails at once.
func (e *Env) resetWithRetry(ctx context.Context, sql string) error {
	var err error
	for attempt := 0; attempt < 4; attempt++ {
		if _, err = e.Pool.Exec(ctx, sql); err == nil {
			return nil
		}
		if !isTransientDBError(err) {
			return err
		}
		time.Sleep(time.Duration(50*(attempt+1)) * time.Millisecond)
	}
	return err
}

// isTransientDBError reports the two conditions PostgreSQL raises when a statement was not run to the end but could
// simply be run again: deadlock_detected and serialization_failure.
func isTransientDBError(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return pgErr.Code == "40P01" || pgErr.Code == "40001"
}

func (e *Env) Reset(t testing.TB) {
	t.Helper()
	ctx := context.Background()
	// Events of the previous test may still be queued (reads are written in batches): write them out first, or they
	// would land in the table after it was emptied.
	e.AuditFlush(t)
	e.FakeAI.Reset()
	e.FakeTS.Reset()
	// the recruitment reports are cached per scope for a short time: a test must not read what another test cached
	e.ReportHandler.ResetRecruitCache()
	e.RecruitModels.Reset()
	if e.StorageDir != "" { // the files of the previous test: each test sees only what it stored itself
		_ = os.RemoveAll(filepath.Join(e.StorageDir, "resumes"))
	}
	for _, q := range []string{resetSQL, seedRBACSQL} {
		if err := e.resetWithRetry(ctx, q); err != nil {
			t.Fatalf("reset test data: %v", err)
		}
	}
	// Rate-limit counters are per client IP and every test comes from the same one, so a
	// counter left by an earlier test would make a later one fail with 429 depending only
	// on how many tests ran before it. Clear them like the data.
	keys, err := e.Redis.Keys(ctx, "ratelimit:*").Result()
	if err != nil {
		t.Fatalf("list rate-limit counters: %v", err)
	}
	if len(keys) > 0 {
		if err := e.Redis.Del(ctx, keys...).Err(); err != nil {
			t.Fatalf("clear rate-limit counters: %v", err)
		}
	}
}

// DrainRecruit does everything that is queued for the recruitment worker (analyses, batch import files) and
// returns when nothing is left; it fails the test on an error.
func (e *Env) DrainRecruit(t testing.TB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := e.RecruitWorker.Drain(ctx); err != nil {
		t.Fatalf("drain the recruitment queue: %v", err)
	}
}

// AuditFlush writes every queued audit event (and every open de-duplication window) to the database. Call it before
// reading audit_events; events of security-relevant requests (sign-in, exports, user/role changes) need no flush.
func (e *Env) AuditFlush(t testing.TB) {
	t.Helper()
	if e.Audit == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := e.Audit.Flush(ctx); err != nil {
		t.Fatalf("flush audit events: %v", err)
	}
}

// Exec runs SQL and fails the test on error.
func (e *Env) Exec(t testing.TB, sql string, args ...any) {
	t.Helper()
	if _, err := e.Pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

// QueryInt runs a single-int query.
func (e *Env) QueryInt(t testing.TB, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := e.Pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}
	return n
}

// ---------------------------------------------------------------- identities

// Identity selects who makes a request.
type Identity struct {
	kind   string // "anon" | "admin" | "user"
	userID string
}

var (
	Anonymous = Identity{kind: "anon"}
	Admin     = Identity{kind: "admin"} // mock-dev-token
)

// User is a seeded (or CreateUser-created) non-admin user; it gets a real JWT + Redis session.
// Seeded: "t-none" (no perms), "t-full" (all business perms), "t-dept" (employee:view, department scope),
// "t-dept-empty" (department scope, no employee).
func User(id string) Identity { return Identity{kind: "user", userID: id} }

// Token sends the given string as the bearer token as is (for the development mock tokens).
func Token(token string) Identity { return Identity{kind: "token", userID: token} }

// CreateUser inserts a user with the given role codes and optional employee link (0 = none).
func (e *Env) CreateUser(t testing.TB, id string, employeeID int, roleCodes ...string) Identity {
	t.Helper()
	var emp any
	if employeeID > 0 {
		emp = employeeID
	}
	e.Exec(t, `INSERT INTO users (id, name, status, employee_id) VALUES ($1,$1,'active',$2)
		ON CONFLICT (id) DO UPDATE SET employee_id = EXCLUDED.employee_id`, id, emp)
	for _, rc := range roleCodes {
		e.Exec(t, `INSERT INTO user_roles (user_id, role_id) SELECT $1, id FROM roles WHERE code=$2 ON CONFLICT DO NOTHING`, id, rc)
	}
	return User(id)
}

func (e *Env) token(t testing.TB, id Identity) string {
	t.Helper()
	ctx := context.Background()
	var name string
	var emp *int
	if err := e.Pool.QueryRow(ctx, `SELECT name, employee_id FROM users WHERE id=$1`, id.userID).Scan(&name, &emp); err != nil {
		t.Fatalf("unknown test user %q: %v", id.userID, err)
	}
	rows, err := e.Pool.Query(ctx, `SELECT r.code FROM roles r JOIN user_roles ur ON ur.role_id=r.id WHERE ur.user_id=$1`, id.userID)
	if err != nil {
		t.Fatal(err)
	}
	roles := []string{}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		roles = append(roles, c)
	}
	rows.Close()
	empID := 0
	if emp != nil {
		empID = *emp
	}
	tok, tokenID, err := e.JWT.GenerateAccessToken(id.userID, empID, name, roles)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Sess.CreateSession(ctx, &auth.Session{UserID: id.userID, EmployeeID: empID, Name: name, Roles: roles, TokenID: tokenID}); err != nil {
		t.Fatal(err)
	}
	return tok
}

// ---------------------------------------------------------------- HTTP

// Resp is a recorded response.
type Resp struct {
	Status int
	Body   []byte
	Header http.Header
}

// Decode unmarshals the `data` field of the success envelope into v.
func (r *Resp) Decode(t testing.TB, v any) {
	t.Helper()
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(r.Body, &env); err != nil {
		t.Fatalf("decode envelope: %v (%s)", err, r.Body)
	}
	if err := json.Unmarshal(env.Data, v); err != nil {
		t.Fatalf("decode data: %v (%s)", err, r.Body)
	}
}

// Map decodes `data` as an object.
func (r *Resp) Map(t testing.TB) map[string]any {
	t.Helper()
	m := map[string]any{}
	r.Decode(t, &m)
	return m
}

func (r *Resp) String() string { return fmt.Sprintf("%d %s", r.Status, r.Body) }

// Do sends a JSON request through the real engine. body may be nil, a string/[]byte (raw) or any JSON-marshalable value.
func (e *Env) Do(t testing.TB, id Identity, method, path string, body any) *Resp {
	t.Helper()
	return e.DoHeader(t, id, method, path, body, nil)
}

// DoHeader is Do with extra request headers (User-Agent, Content-Type of a raw body, ...).
func (e *Env) DoHeader(t testing.TB, id Identity, method, path string, body any, header map[string]string) *Resp {
	t.Helper()
	var rdr *bytes.Reader
	var ctype string
	switch b := body.(type) {
	case nil:
		rdr = bytes.NewReader(nil)
	case []byte:
		rdr = bytes.NewReader(b)
	case string:
		rdr = bytes.NewReader([]byte(b))
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		rdr, ctype = bytes.NewReader(raw), "application/json"
	}
	req := httptest.NewRequest(method, path, rdr)
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	e.authorize(t, req, id)
	return e.serve(req)
}

// DoRaw sends a request with an explicit content type and raw body (e.g. multipart).
func (e *Env) DoRaw(t testing.TB, id Identity, method, path, contentType string, body []byte) *Resp {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	e.authorize(t, req, id)
	return e.serve(req)
}

// FormFile is a file part of a multipart request.
type FormFile struct {
	Field string // the form field, e.g. "file" or "files"
	Name  string // the file name as the browser sends it
	Data  []byte
}

// DoMultipart sends a multipart/form-data request (an upload) with the text fields and the files.
func (e *Env) DoMultipart(t testing.TB, id Identity, method, path string, fields map[string]string, files ...FormFile) *Resp {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range files {
		part, err := w.CreateFormFile(f.Field, f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(f.Data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return e.DoRaw(t, id, method, path, w.FormDataContentType(), buf.Bytes())
}

// DoWithToken sends an authenticated JSON-less request using a raw Bearer token,
// e.g. the access token returned by a login endpoint.
func (e *Env) DoWithToken(t testing.TB, token, method, path string) *Resp {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	return e.serve(req)
}

func (e *Env) authorize(t testing.TB, req *http.Request, id Identity) {
	switch id.kind {
	case "admin":
		req.Header.Set("Authorization", "Bearer mock-dev-token")
	case "user":
		req.Header.Set("Authorization", "Bearer "+e.token(t, id))
	case "token":
		req.Header.Set("Authorization", "Bearer "+id.userID)
	}
}

func (e *Env) serve(req *http.Request) *Resp {
	w := httptest.NewRecorder()
	e.Engine.ServeHTTP(w, req)
	return &Resp{Status: w.Code, Body: w.Body.Bytes(), Header: w.Header()}
}

// ---------------------------------------------------------------- fixtures

// Department inserts a department (parentID 0 = root) and returns its id.
func (e *Env) Department(t testing.TB, name string, parentID int) int {
	t.Helper()
	var p any
	if parentID > 0 {
		p = parentID
	}
	// kind follows the tree, as the API derives it: a top-level department is a BU.
	return e.QueryInt(t, `INSERT INTO departments (name, parent_id, kind)
		VALUES ($1, $2, CASE WHEN $2::int IS NULL THEN 'bu' ELSE 'delivery' END) RETURNING id`, name, p)
}

// DeptTree builds a 3-level tree root > child > grandchild and returns the ids.
func (e *Env) DeptTree(t testing.TB) (root, child, grandchild int) {
	t.Helper()
	root = e.Department(t, "T-Root", 0)
	child = e.Department(t, "T-Child", root)
	grandchild = e.Department(t, "T-Grandchild", child)
	return
}

// DefaultCompanyID returns the id of the seeded default company 我司.
func (e *Env) DefaultCompanyID(t testing.TB) int {
	t.Helper()
	return e.QueryInt(t, `SELECT id FROM companies WHERE name='我司' AND deleted_at IS NULL`)
}

// Company inserts a non-synced company.
func (e *Env) Company(t testing.TB, name, prefix string, width, next int) int {
	t.Helper()
	return e.QueryInt(t, `INSERT INTO companies (name, employee_no_prefix, employee_no_width, employee_no_next)
		VALUES ($1,$2,$3,$4) RETURNING id`, name, prefix, width, next)
}

// Workplace inserts an active workplace of the company (with its pinyin sort key, like the API stores it) and returns
// its id.
func (e *Env) Workplace(t testing.TB, companyID int, name string) int {
	t.Helper()
	return e.QueryInt(t, `INSERT INTO workplaces (company_id, name, sort_key, type) VALUES ($1,$2,$3,'own') RETURNING id`,
		companyID, name, pinyinsort.Key(name))
}

// OnsiteWorkplace inserts an active on-site workplace of the client and returns its id.
func (e *Env) OnsiteWorkplace(t testing.TB, clientID int, name string) int {
	t.Helper()
	return e.QueryInt(t, `INSERT INTO workplaces (client_id, name, sort_key, type) VALUES ($1,$2,$3,'onsite') RETURNING id`,
		clientID, name, pinyinsort.Key(name))
}

var empSeq int

// Employee inserts an employee in the default company (employee_no auto "TST%05d"), linked to the given
// departments (first = primary). Returns the id.
func (e *Env) Employee(t testing.TB, name string, deptIDs ...int) int {
	t.Helper()
	empSeq++
	id := e.QueryInt(t, `INSERT INTO employees (name, employee_no, status, company_id, hire_date)
		VALUES ($1,$2,'active',$3,'2024-01-01') RETURNING id`, name, fmt.Sprintf("TST%05d", empSeq), e.DefaultCompanyID(t))
	for i, d := range deptIDs {
		e.Exec(t, `INSERT INTO employee_departments (employee_id, department_id, is_primary) VALUES ($1,$2,$3)`, id, d, i == 0)
		// and the record of it, as every write of a person's departments leaves one
		e.Exec(t, `INSERT INTO employee_postings (employee_id, department_id, is_primary, valid_from, source)
			VALUES ($1,$2,$3,'2024-01-01','baseline')`, id, d, i == 0)
	}
	return id
}

// Client inserts a client.
func (e *Env) Client(t testing.TB, name string) int {
	t.Helper()
	return e.QueryInt(t, `INSERT INTO clients (name, status) VALUES ($1,'active') RETURNING id`, name)
}

// InvoiceSeller inserts an invoice seller with made-up payment details; isDefault marks it the default.
func (e *Env) InvoiceSeller(t testing.TB, name string, isDefault bool) int {
	t.Helper()
	return e.QueryInt(t, `INSERT INTO invoice_sellers (name, address, phone, fax, vat_number, bank_name, bank_address,
		bank_account, account_name, swift_code, invoice_suffix, is_default)
		VALUES ($1, E'1 Test Road\nTest City', '+00-000', '+00-001', 'VAT-TEST', 'Test Bank', '2 Bank Street',
		'000111222', $1, 'TESTCNXX', 'SH', $2) RETURNING id`, name, isDefault)
}

// BU returns the id of a top-level department (a BU) that the test can file projects under: an existing one, so a
// fixture does not add a department the test counts on, or a new "T-BU" when the test has none.
func (e *Env) BU(t testing.TB) int {
	t.Helper()
	var id int
	err := e.Pool.QueryRow(context.Background(),
		`SELECT id FROM departments WHERE parent_id IS NULL AND deleted_at IS NULL ORDER BY id LIMIT 1`).Scan(&id)
	if err == nil {
		return id
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("find the test BU: %v", err)
	}
	return e.Department(t, "T-BU", 0)
}

// Project inserts an active project in a shared test BU (created on first use; the fixtures are wiped per test);
// code "" stores NULL.
func (e *Env) Project(t testing.TB, clientID int, name, code string) int {
	t.Helper()
	var c any
	if code != "" {
		c = code
	}
	return e.QueryInt(t, `WITH bu AS (
			SELECT id FROM departments WHERE parent_id IS NULL AND deleted_at IS NULL ORDER BY id LIMIT 1
		), new_bu AS (
			INSERT INTO departments (name, kind) SELECT 'T-BU', 'bu' WHERE NOT EXISTS (SELECT 1 FROM bu) RETURNING id
		)
		INSERT INTO projects (client_id, name, code, status, start_date, bu_id)
		VALUES ($1, $2, $3, 'active', '2024-01-01', COALESCE((SELECT id FROM bu), (SELECT id FROM new_bu)))
		RETURNING id`, clientID, name, c)
}

// Assignment inserts an active assignment (join/leave as YYYY-MM-DD; leave "" = open-ended).
func (e *Env) Assignment(t testing.TB, employeeID, projectID, pct int, join, leave string) int {
	t.Helper()
	var l any
	if leave != "" {
		l = leave
	}
	return e.QueryInt(t, `INSERT INTO project_assignments (employee_id, project_id, status, join_date, leave_date, allocation_pct)
		VALUES ($1,$2,'active',$3,$4,$5) RETURNING id`, employeeID, projectID, join, l, pct)
}

// ProjectTeam inserts a recruitment project team (no linked project, empty stability template).
func (e *Env) ProjectTeam(t testing.TB, name string) int {
	t.Helper()
	return e.QueryInt(t, `INSERT INTO recruit_project_teams (name) VALUES ($1) RETURNING id`, name)
}

// Job inserts an open (招聘中) vacancy of the team.
func (e *Env) Job(t testing.TB, title string, teamID int) int {
	t.Helper()
	return e.QueryInt(t, `INSERT INTO job_vacancies (title, project_team_id) VALUES ($1,$2) RETURNING id`, title, teamID)
}

var candidateSeq int

// Candidate inserts a pipeline candidate in status 待审 with a unique made-up phone number (139 + 8 digits).
// jobID 0 = no vacancy; createdBy "" = no recorded owner. Tests move it through other states with SQL.
func (e *Env) Candidate(t testing.TB, name string, jobID int, createdBy string) int {
	t.Helper()
	candidateSeq++
	var job, by any
	if jobID > 0 {
		job = jobID
	}
	if createdBy != "" {
		by = createdBy
	}
	return e.QueryInt(t, `INSERT INTO candidates (name, phone, job_id, created_by_user_id, resume_text)
		VALUES ($1::varchar,$2,$3,$4,'resume of '||$1::varchar) RETURNING id`, name, fmt.Sprintf("139%08d", candidateSeq), job, by)
}
