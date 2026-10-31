# DGT-SaaS

DGT-SaaS is an internal management platform for DGT. Only DGT staff use it.

The platform manages organizations, employees, projects, staff allocation, recruitment, assets, reports, permissions, and WeCom integration.

A Chinese version of this file is in [`README.zh-CN.md`](README.zh-CN.md).

## Features

- **Identity and permissions.** Local account sign-in, JWT sessions, Passkey (WebAuthn), roles, permissions, and data scope.
- **Organization and staff.** Companies, department tree, employee records, levels, positions, workplaces, base cities, and WeCom fields.
- **Projects and delivery.** Clients, projects, technology stacks, project levels, staff allocation, and allocation change logs.
- **Recruitment.**
  - Candidates, jobs, recruitment stages, and resume upload and parsing.
  - Project teams, interviews, interview feedback links, and offers.
  - Talent pool and resume archive library.
  - Recruitment dashboard and reports, with an AI insight.
  - AI written exam. A candidate opens the exam from a public link and does not sign in.
- **Business tools.** Asset management and invoice PDF generation.
- **Data and governance.** Reports, audit log, data import and export, and soft delete.
- **WeCom.** Organization sync, OAuth and QR code sign-in, message and event callbacks, approvals, and notifications.
- **Languages.** Chinese and English user interface (i18next).

## Technology

| Layer | Technology |
| --- | --- |
| Frontend | React 18, TypeScript, Vite, MUI, MUI X Data Grid, TanStack Query, Zustand |
| Backend | Go 1.24, Gin, modular monolith, pgx |
| Database | PostgreSQL 15 |
| Cache and sessions | Redis 7 |
| AI | OpenAI-compatible Chat API for text generation. TypeSafe System One for judgments (client in `backend/internal/infra/typesafe`) |
| Tests | Go test, Vitest with React Testing Library, Playwright |
| Infrastructure | Docker Compose, golang-migrate |

## Project structure

```text
.
├── backend/
│   ├── cmd/server/              # Backend entry point
│   ├── internal/
│   │   ├── app/                 # Startup, routes, and dependency injection
│   │   ├── infra/               # Configuration, database, Redis, AI clients
│   │   ├── modules/             # Business modules
│   │   └── pkg/                 # Shared responses, middleware, audit
│   └── migrations/              # PostgreSQL migration files
├── frontend/
│   ├── src/app/                 # Routes and application providers
│   ├── src/components/          # Shared components and layout
│   ├── src/modules/             # Pages, components, and API code for each module
│   ├── src/api/                 # Axios API client and shared types
│   └── e2e/                     # Playwright end-to-end tests
├── scripts/                     # Test database and test backend scripts
├── docs/                        # Integration and operations documents
├── doc/                         # Development rules and deployment notes
├── docker-compose.yml           # Local Docker environment
└── Makefile                     # Development, migration, and test commands
```

## Local development

### Requirements

- Docker and Docker Compose
- Go 1.24 or later
- Node.js 20 or later
- npm
- golang-migrate

### Option 1: one command (recommended)

```bash
cp .env.example .env
make start
```

`make start` starts PostgreSQL and Redis. It then starts the backend and the frontend on your machine and tries to open the browser.

- Frontend: http://localhost:35173
- Backend API: http://localhost:38010
- Health check: http://localhost:38010/health

### Option 2: separate terminals

Prepare the environment variables and the infrastructure:

```bash
cp .env.example .env
make infra
```

Then start the backend and the frontend:

```bash
# Terminal 1
make backend

# Terminal 2
make frontend
```

Local development uses the values in `.env.example`. Run the migrations on first use. Run them again after each database schema change:

```bash
make migrate-up
```

### Full Docker mode

In Docker mode, the frontend and the backend use the container ports:

```bash
cp .env.example .env
make dev
```

- Frontend: http://localhost:5173
- Backend API: http://localhost:8080
- Health check: http://localhost:8080/health

To stop the services:

```bash
make down
```

> `make start` and `make dev` use different ports. Do not run them at the same time. A port conflict occurs.

## Commands

```bash
# Environment and services
make check             # Check Docker, Go, Node, Python, and migrate
make infra             # Start PostgreSQL and Redis
make start             # Start the full local development stack
make backend           # Start the Go backend on your machine
make frontend          # Start the Vite frontend on your machine
make dev               # Start all services in Docker
make down              # Stop the Docker services

# Database
make migrate-up        # Run all migrations
make migrate-down      # Roll back the last migration
make migrate-create NAME=add_example_table  # Create a migration file

# Quality checks
make test              # Go unit tests
make test-web          # Frontend Vitest unit and component tests
make test-api          # Backend API integration tests
make test-e2e          # Playwright end-to-end tests
make test-all          # Full test gate before a release
make lint              # Go lint
make lint-frontend     # Frontend ESLint
make clean             # Delete containers, build output, and test output
```

## Tests

The test environment is separate from the development environment. It uses its own database, `dgt_saas_test`. Before you run the API integration tests or the E2E tests, make sure that PostgreSQL (`:5433`) and Redis (`:6379`) are available.

```bash
# Create the test database, run the migrations, and load the fixed fixtures
make test-db

# Start the test backend (:38110)
make test-backend-up

# Run one layer at a time
make test
make test-web
make test-api
make test-e2e

# Full release gate: unit tests, API tests, E2E tests, and tool tests
make test-all
```

To stop the test backend or to delete the test environment:

```bash
make test-backend-down
make test-env-down
```

### Test slots

You can run more than one test environment on the same machine. Give each environment its own slot number. Set `TEST_ENV_SLOT` to a value from 0 to 5. The default is 0.

Each slot has its own database, ports, and Redis database. Run `make test-slot` to print the values of the current slot.

```bash
TEST_ENV_SLOT=1 make test-all
```

A release needs a passing `make test-all`. For the rules, read [`.claude/rules/testing.md`](.claude/rules/testing.md).

## Configuration

Copy `.env.example` to `.env`. Then change the values for your environment. The main settings are:

- `DATABASE_URL`, `REDIS_URL`: connections to the database and Redis.
- `JWT_SECRET_KEY`, `SESSION_IDLE_TIMEOUT_MINUTES`: sign-in sessions.
- `CORS_ALLOWED_ORIGINS`, `TRUSTED_PROXIES`: cross-origin requests and reverse proxies.
- `WECOM_*`: WeCom application, OAuth, and callback settings.
- `AI_API_KEY`, `AI_BASE_URL`, `AI_MODEL`, `AI_TIMEOUT`: AI text generation. `AI_TIMEOUT` is a whole number of seconds. The default is 180.
- `TYPESAFE_API_KEY`, `TYPESAFE_BASE_URL`, `TYPESAFE_MODEL`, `TYPESAFE_TIMEOUT_SECONDS`, `TYPESAFE_MAX_RETRIES`: TypeSafe judgments. The default timeout is 20 seconds. The default number of retries is 2.
- `AUDIT_ENABLED`, `AUDIT_LOG_READS`: audit log.

In development, you can sign in as an administrator with the token `mock-dev-token`. This token works only when `APP_ENV=development`. The platform turns it off in production.

For WeCom details, read [`backend/docs/WECOM_CONFIG.md`](backend/docs/WECOM_CONFIG.md).

### Deployment notes

- The backend runs new migrations at startup.
- The recruitment reports keep a cache in the memory of the backend process. Run only one backend instance.
- Public links (interview feedback, offer, and exam) need the real client IP address. The reverse proxy must pass the `X-Forwarded-For` header without change.

## API

The backend provides the `/health` endpoint and the `/api` business endpoints. These endpoints need a Bearer token. The exceptions are public authentication, the health check, WeCom callbacks, and public token links. The platform checks the role, the permissions, and the data scope for each request.

Success response:

```json
{
  "success": true,
  "data": {},
  "error": null
}
```

Error response:

```json
{
  "success": false,
  "data": null,
  "error": {
    "code": "NOT_FOUND",
    "message": "resource not found",
    "details": null
  }
}
```

## Related documents

- [`backend/docs/WECOM_CONFIG.md`](backend/docs/WECOM_CONFIG.md): WeCom configuration.
- [`doc/frontend-guidelines.md`](doc/frontend-guidelines.md): frontend rules.
- [`doc/deployment-plan.md`](doc/deployment-plan.md): deployment plan.
- [`employee_import_template_README.md`](employee_import_template_README.md): employee import template.

## License

Private. For DGT internal use only.
