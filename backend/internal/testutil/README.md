# testutil — backend integration-test harness

Real gin engine (built via `app.Bootstrap`), real SQL, separate database `dgt_saas_test`
(never the dev DB `dgt_saas`).

## Setup / run
```
make test-db        # scripts/test-db.sh create + migrate + seed   (needs docker container dgt-postgres, `migrate` CLI)
make test-api       # go test -tags integration -p 1 ./internal/apitest/...
make test           # unit tests only; integration tests are NOT compiled (build tag) so no DB is needed
scripts/test-db.sh reset            # drop + create + migrate + seed
scripts/test-backend.sh up|down     # real backend binary for E2E on http://localhost:38110
```

## Interface
| item | value |
|---|---|
| `TEST_DATABASE_URL` | `postgres://$POSTGRES_USER:$POSTGRES_PASSWORD@localhost:5433/dgt_saas_test?sslmode=disable` (`scripts/test-db.sh url`) |
| `TEST_REDIS_URL` | default `redis://localhost:6379/14` (DB 0 refused; DB 14 is FLUSHed by the harness); required when `TEST_ENV_SLOT` is not 0 (`make test-api` passes it) |
| fake AI | `env.FakeAI` (package `testutil/fakeai`): a local server the app's `AI_*` settings point at; E2E: `backend/cmd/fakeai` on port `38190` (`TEST_FAKE_AI_PORT`, slot N: 38190+N), started and stopped with the test backend |
| fake TypeSafe | `env.FakeTS` (package `testutil/faketypesafe`) and `env.TypeSafe` (the app's own client, configured to use it); E2E: `backend/cmd/faketypesafe` on port `38170` (`TEST_FAKE_TS_PORT`, slot N: 38170+N), started and stopped with the test backend |
| E2E backend | port `38110` (`TEST_BACKEND_PORT`), `APP_ENV=development` => `Authorization: Bearer mock-dev-token` is admin; pid/log in `.local/test-backend.{pid,log}` |
| test slots | `TEST_ENV_SLOT=0..5` (default 0 = the values above): slot N uses `dgt_saas_test_N`, backend `38110+N`, Vite `35273+N`, Redis DB `14-N`, files under `.local/test-slot-N/`; `scripts/test-slot.sh` prints them. See `.claude/rules/testing.md` |
| gating | build tag `integration` (+ `t.Skip` when `TEST_DATABASE_URL` is unset or DB/Redis unreachable; fails if migrations are not at the latest version) |

## Harness (`testutil.New(t)`)
- Resets business data before every test (`sql/reset.sql`: TRUNCATE ... CASCADE, default company 我司 restored, counter back to 1, `base_cities` emptied and refilled from the `*_base_cities_seed` migration) and re-seeds test roles/users (`sql/seed_rbac.sql`). Tests must run with `-p 1` (one shared DB).
- Identities: `testutil.Anonymous`, `testutil.Admin` (mock token), `testutil.User(id)` = real JWT (app JWTManager) + Redis session; seeded users `t-none` (no permission), `t-full` (all business permissions), `t-dept` (employee:view, department data scope), `t-dept-empty`; recruitment: `t-rec-a` / `t-rec-b` (recruit view+edit+offer, recruit data scope `own`), `t-rec-view` (recruit:view only), `t-rec-dept` (view+edit, recruit scope `department`); audit: `t-audit` (`audit:view` only). `env.CreateUser(t, id, employeeID, roleCodes...)` for ad-hoc users.
- HTTP: `env.Do(t, identity, method, path, body)`, `env.DoHeader(...)` (extra request headers such as User-Agent), `env.DoRaw(...)` for a raw body with an explicit content type, `env.DoMultipart(...)` for an upload; `Resp.Decode/Map`.
- Builders (direct SQL): `Department`, `DeptTree`, `Company`, `DefaultCompanyID`, `Workplace`, `Employee`, `Client`, `Project` (code "" = NULL), `Assignment`; `Exec`, `QueryInt`.
- `scripts/test-db.sh seed` additionally loads `sql/seed_fixtures.sql` (E2E fixtures: departments 公司总部>研发中心>平台组 + 产品中心, employees 张三/李四/王五, 示例客户/示例项目). Go tests do NOT load these (they build their own data).

## Fake AI (no test ever reaches a real provider)
`env.FakeAI` answers the resume pipeline's calls like a cooperative model: it recognises the step from the system prompt (cleaning master, analysis master, structure parser; anything with images is a vision call) and returns valid JSON built from the resume text it was sent (name, phone, e-mail found by regex, one work and one project entry, a score of 78). `Reset` empties its call log, script and modes before every test.
- `env.FakeAI.Calls()` / `Count(fakeai.KindClean)` - what the app asked (model, temperature, max tokens, JSON mode, streaming, number of images, system and user text).
- `env.FakeAI.SetMode(kind, mode, times)` - `ModeEmpty` (valid reply, empty skeleton), `ModeTruncated` (JSON cut off, finish_reason `length`), `ModeError` (HTTP 500), `ModeHang` (never answers; the client's timeout ends it), for the next `times` requests of that step (0 = until reset).
- `env.FakeAI.Script(func(fakeai.Request) *fakeai.Reply)` - full control of one answer (status, content, finish reason, delay, hang, stream chunk size, `CutAfter` to drop a stream mid-way); return nil to answer by default.
- Streaming requests (`stream: true`) are answered as an SSE stream, with a usage frame and `[DONE]`.
- The written exam has two more steps, recognised by their system prompts (`KindExamGenerate` "笔试出题官", `KindExamGrade` "笔试判卷官"): by default the writer returns a paper with the counts its prompt asks for (choice questions with answers, short answers and code questions with scoring points as a list) and the grader gives every answered question its full score. `ModeEmpty`, `ModeTruncated`, `ModeError`, `ModeHang` and `SetDelay` work for them like for the others, and `Script` can return any paper or grading.
- E2E: the same fake runs as `backend/cmd/fakeai`; specs control it with `e2e/fake-ai.ts` (`fakeAI.reset()`, `setMode`, `count`, `calls`) through `/__fake/*` routes.

## Fake TypeSafe (no test ever reaches the real service)
`env.FakeTS` answers `POST /v1/systemone` like the real API: it validates the body (422 for a malformed question, 401 without a bearer key) and answers every question with a fixed, deterministic opinion (Noul 0.9 with no confidence, like the real API; the FIRST Choice option at 0.8, confidence 0.7; the top Score level at 0.8, confidence 0.7). It records what it received, in order. `Reset` empties its calls, script, mode and fixed answers before every test; `env.TypeSafe` is the client the app built from the config (key `fake-ts-key`, model `fake-model`, 2 retries).
- `env.FakeTS.Calls()` / `Count()` - `Request{Model, Authorization, StateJSON, Questions[{ID, Type, Instructions, Options (in the order sent), Levels}], Body}`; `req.State()` is the state as a string. Assert here that no phone number or e-mail was sent and that the options keep their order.
- `env.FakeTS.SetMode(mode, times)` - for the next `times` requests (0 = until reset): `ModeRateLimit` (429, Retry-After 0), `ModeOverloaded` (529), `ModeError` (500), `ModeUnauthorized` (401), `ModeTooLarge` (400 max_tokens_exceeded), `ModeHang` (never answers; the client's timeout ends it), `ModeMissing` (the last answer left out), `ModeWrongType`, `ModeNotJSON`, `ModeLowConf` (everything spread evenly: Noul 0.5, confidence 0); `SetDelay(d, times)` answers normally after d.
- `env.FakeTS.SetAnswer(id, faketypesafe.NoulAnswer(p) | ChoiceAnswer(name, probs, conf) | ScoreAnswer(score, probs, conf))` - a fixed answer for one question id; `env.FakeTS.Script(func(Request) *Reply)` - full control of one reply (status, headers, delay, hang, raw body, model, answers, dropped answers, usage); return nil to answer by default/mode.
- E2E: the same fake runs as `backend/cmd/faketypesafe`; specs control it with `e2e/fake-typesafe.ts` (`fakeTypeSafe.reset()`, `setMode`, `setAnswer`, `count`, `calls`) through `/__fake/*` routes.
- Offline evaluation against the real service is `backend/cmd/tseval` (manual, never in `make test`): `TYPESAFE_API_KEY=... go run ./cmd/tseval -spec .local/eval/x.spec.json -data .local/eval/x.csv`.

## Written exams in tests
`env.ExamSweep(t)` runs one pass of the sweeper that closes exams whose deadline and grace have passed (its loop is off in the tests, like the recruitment worker's) and returns how many it closed. A test makes time pass with SQL (`UPDATE written_exams SET deadline_at = now() - interval '2 minutes'`), never with a sleep. The public exam routes keep per-address and per-link counters in Redis under `ratelimit:exam-*`: `apitest` clears them before each call (`clearExamLimits`), the tests of the limits do not.

## Resume intake in tests
The recruitment worker (analyses of queued candidates, files of batch imports) is built with the app but its background loop is OFF in the tests (`RECRUIT_WORKER_DISABLED`): nothing happens behind a test's back.
- `env.DrainRecruit(t)` does everything that is queued, synchronously, with the production claims (so several `env.RecruitWorker.Drain(ctx)` in goroutines share the queue like several instances). `env.RecruitWorker.Start()` / `Stop()` run the real loop for a test about it (stop it again: `t.Cleanup(env.RecruitWorker.Stop)`).
- `env.DoMultipart(t, identity, method, path, fields, files...)` sends an upload; the stream endpoints (`upload-stream`, `upload-resume-stream`, `rescore-stream`, `parse-structure-stream`) answer 200 with `text/event-stream`: `apitest/recruit_intake_helpers_test.go` has `parseSSE` (it also checks the frame format).
- Uploaded resume files go to a temporary store: `env.StorageDir` (the `resumes/` part is emptied before every test; `storedFiles(t, env)` lists it).
- `raceGate` (same helpers file) holds up the insert of one phone number inside the database on an advisory lock, so that a test can commit a competing row between a pipeline's duplicate check and its insert (the unique-index race).

## Audit trail in tests
Every request through `env.Do` is audited like in production (middleware active), so `audit_events` fills as tests run; `Reset` flushes the recorder and then truncates the table.
- Count assertions must only look at business tables (never `audit_events`) unless the test is about auditing.
- Sign-ins, security writes (users/roles/admin) and exports are written synchronously: they can be read right away. Everything else (reads, ordinary writes, token refresh) is batched: call `env.AuditFlush(t)` before reading `audit_events`.
- Requests by nobody signed in that fail (forged tokens, failed sign-ins) are merged per address/method/route and bounded: only the first 20 per address and window are written synchronously, the rest are merged and need a flush. Every test comes from the same address; `AuditFlush` (and so `Reset`) closes the window.
- `env.Audit` is the app's `*audit.Recorder`: `SwapSink` injects a failing or stalled database, `Stats()` exposes the counters. Restore the sink (defer) when you swap it.
- `apitest/audit_helpers_test.go` has `auditRows`/`auditRowsNow`/`auditOne` and `passwordUser`; `audit_viewer_test.go` has `seedAudit` for inserting known rows.
