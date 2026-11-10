.PHONY: start check infra up down backend frontend migrate-up migrate-down migrate-create test lint clean help

# The backend builds on go1.24.1 (backend/go.mod) and ships as golang:1.24 (backend/Dockerfile). A newer local Go
# changes how encoding/json names struct fields, which fails three recruit API tests that the deployed binary passes,
# so every Go command in this file runs on the pinned toolchain whatever the machine has installed (Go fetches it once).
export GOTOOLCHAIN := go1.24.1

# Default target
help:
	@echo "DGT-SaaS Development Commands:"
	@echo ""
	@echo "  Quick Start:"
	@echo "    make start        Start everything + open browser (recommended)"
	@echo "    make check        Check prerequisites"
	@echo "    make infra        Start PostgreSQL + Redis (Docker)"
	@echo "    make backend      Start backend locally"
	@echo "    make frontend     Start frontend locally"
	@echo ""
	@echo "  Docker:"
	@echo "    make down         Stop PostgreSQL + Redis"
	@echo ""
	@echo "  Database:"
	@echo "    make migrate-up   Run migrations"
	@echo "    make migrate-down Rollback last migration"
	@echo "    make migrate-create NAME=<name> Create new migration"
	@echo ""
	@echo "  Quality:"
	@echo "    make test         Run tests"
	@echo "    make lint         Run linters"
	@echo "    make clean        Clean artifacts"

# ============================================
# Environment Check
# ============================================

check:
	@echo "Checking prerequisites..."
	@echo ""
	@missing=0; \
	if command -v docker >/dev/null 2>&1; then \
		echo "  ✓ Docker: $$(docker --version | cut -d' ' -f3 | tr -d ',')"; \
	else \
		echo "  ✗ Docker: not found"; \
		missing=1; \
	fi; \
	if command -v docker-compose >/dev/null 2>&1 || docker compose version >/dev/null 2>&1; then \
		echo "  ✓ Docker Compose: installed"; \
	else \
		echo "  ✗ Docker Compose: not found"; \
		missing=1; \
	fi; \
	if command -v go >/dev/null 2>&1; then \
		echo "  ✓ Go: $$(go version | cut -d' ' -f3)"; \
	else \
		echo "  ✗ Go: not found (brew install go)"; \
		missing=1; \
	fi; \
	if command -v node >/dev/null 2>&1; then \
		echo "  ✓ Node.js: $$(node --version)"; \
	else \
		echo "  ✗ Node.js: not found (brew install node)"; \
		missing=1; \
	fi; \
	if command -v python3 >/dev/null 2>&1; then \
		echo "  ✓ Python3: $$(python3 --version)"; \
	else \
		echo "  ✗ Python3: not found (brew install python3)"; \
		missing=1; \
	fi; \
	if command -v migrate >/dev/null 2>&1; then \
		echo "  ✓ golang-migrate: installed"; \
	else \
		echo "  ✗ golang-migrate: not found (brew install golang-migrate)"; \
		missing=1; \
	fi; \
	echo ""; \
	if [ $$missing -eq 1 ]; then \
		echo "Missing dependencies. Install with:"; \
		echo "  brew install go node python3 golang-migrate"; \
		echo ""; \
		exit 1; \
	else \
		echo "All prerequisites satisfied!"; \
	fi

# ============================================
# Infrastructure (Docker)
# ============================================

infra:
	@echo "Starting PostgreSQL and Redis..."
	docker compose up -d postgres redis
	@echo "Waiting for services to be ready..."
	@sleep 2
	@echo "Infrastructure ready!"
	@echo "  PostgreSQL: localhost:5432"
	@echo "  Redis:      localhost:6379"

up: infra

down:
	docker compose down

# ============================================
# Development (Local)
# ============================================

start:
	@echo "Starting DGT-SaaS..."
	@docker compose up -d postgres redis 2>/dev/null || true
	@echo "  ✓ Postgres, Redis ready"
	@lsof -ti:38010 | xargs kill -9 2>/dev/null || true
	@lsof -ti:35173 | xargs kill -9 2>/dev/null || true
	@sleep 1
	@(cd backend && go run ./cmd/server >> /tmp/dgt-backend.log 2>&1) &
	@echo "  Waiting for backend..."
	@for i in $$(seq 1 40); do \
		if lsof -i:38010 | grep -q LISTEN 2>/dev/null; then \
			echo "  ✓ Backend ready at http://localhost:38010"; \
			break; \
		fi; \
		if [ $$i -eq 40 ]; then \
			echo "  ✗ Backend timeout — check /tmp/dgt-backend.log"; \
		else \
			sleep 1; \
		fi; \
	done
	@(cd frontend && npm run dev >> /tmp/dgt-frontend.log 2>&1) &
	@echo "  Waiting for frontend..."
	@for i in $$(seq 1 40); do \
		if lsof -i:35173 | grep -q LISTEN 2>/dev/null; then \
			echo "  ✓ Frontend ready at http://localhost:35173"; \
			break; \
		fi; \
		if [ $$i -eq 40 ]; then \
			echo "  ✗ Frontend timeout — check /tmp/dgt-frontend.log"; \
		else \
			sleep 1; \
		fi; \
	done
	@open http://localhost:35173/ 2>/dev/null || true
	@echo ""
	@echo "All services running. Logs: /tmp/dgt-backend.log, /tmp/dgt-frontend.log"

backend:
	@echo "Starting backend..."
	@echo "  - Backend API: http://localhost:38010"
	@echo ""
	@lsof -ti:38010 | xargs kill -9 2>/dev/null || true
	@sleep 1
	@cd backend && go mod tidy && go run ./cmd/server

frontend:
	@echo "Starting frontend..."
	cd frontend && npm install && npm run dev

# ============================================
# Database Migrations
# ============================================

migrate-up:
	@echo "Running migrations..."
	migrate -path backend/migrations -database "postgres://dgt:dgt123@localhost:5433/dgt_saas?sslmode=disable" up

migrate-down:
	@echo "Rolling back migration..."
	migrate -path backend/migrations -database "postgres://dgt:dgt123@localhost:5433/dgt_saas?sslmode=disable" down 1

migrate-create:
	@if [ -z "$(NAME)" ]; then echo "Error: NAME is required"; exit 1; fi
	cd backend/migrations && migrate create -ext sql -seq $(NAME)

# ============================================
# Testing & Quality
# ============================================

test:
	cd backend && go test -v -race -count=1 ./...

test-coverage:
	cd backend && go test -v -race -coverprofile=coverage.out ./...
	cd backend && go tool cover -html=coverage.out -o coverage.html

# --- Test slots ---
# TEST_ENV_SLOT=0..5 (default 0) gives every test target below its own database, ports, Redis DB and output folders,
# so several checkouts (git worktrees) can run them at the same time, e.g.  TEST_ENV_SLOT=1 make test-all
# test-slot: print (and validate) the current slot's values; see scripts/test-slot.sh
.PHONY: test-slot
test-slot:
	@./scripts/test-slot.sh
# --- end Test slots ---

# --- API tests ---
# test-db: create + migrate + seed the separate dgt_saas_test database (never touches dgt_saas)
# test-api: Go integration tests (build tag `integration`) against it; needs Postgres :5433 + Redis :6379 (DB 14)
#           (slot N: dgt_saas_test_N, Redis DB 14-N). Covers the HTTP-level apitest suite and the module-level ones
#           (posting) that talk to the same test database; -p 1 keeps the packages one at a time because each resets it.
.PHONY: test-db test-api test-backend-up test-backend-down
test-db:
	./scripts/test-db.sh create
	./scripts/test-db.sh migrate
	./scripts/test-db.sh seed

test-api: test-slot
	cd backend && TEST_DATABASE_URL=$${TEST_DATABASE_URL:-$$(../scripts/test-db.sh url | sed -n 's/^TEST_DATABASE_URL=//p')} \
		TEST_REDIS_URL=$$(../scripts/test-slot.sh | sed -n 's/^TEST_REDIS_URL=//p') \
		go test -tags integration -p 1 -count=1 -run "$(TEST_RUN)" ./internal/apitest/... ./internal/modules/posting/...

test-backend-up:
	./scripts/test-backend.sh up

test-backend-down:
	./scripts/test-backend.sh down
# --- end API tests ---

# --- Converter tests ---
# test-tools: the Go tests that need the real resume converters (pdftotext, pdftoppm, antiword) run in an Alpine
# image built like the backend image (needs Docker; no database, no port). Without the tools they skip on a dev machine.
.PHONY: test-tools
test-tools:
	./scripts/test-tools.sh
# --- end Converter tests ---

# --- Frontend tests ---
# test-web: Vitest unit/component tests (no backend needed)
# test-e2e: Playwright against the test backend :38110 (+ Vite on :35273; slot N: :38110+N / :35273+N); run `make test-env-up` first
.PHONY: test-web test-e2e test-env-up test-env-down
test-web:
	cd frontend && npm run test

test-env-up: test-db test-backend-up

test-env-down: test-backend-down

test-e2e:
	cd frontend && npm run test:e2e
# --- end Frontend tests ---

# --- Release gate ---
# test-all: everything that must be green before a release (see .claude/rules/testing.md):
#   backend unit -> frontend unit -> API integration -> E2E on a freshly reset test DB.
# The test backend is always stopped afterwards, and the E2E exit code is preserved.
.PHONY: test-all
test-all: test-slot test test-web test-tools test-db test-api
	./scripts/test-db.sh reset
	$(MAKE) test-backend-up
	cd frontend && npm run test:e2e; status=$$?; cd .. && $(MAKE) test-backend-down; exit $$status
# --- end Release gate ---

lint:
	cd backend && golangci-lint run ./...

lint-frontend:
	cd frontend && npm run lint

# ============================================
# Cleanup
# ============================================

clean:
	docker compose down -v
	rm -rf backend/tmp backend/coverage.out backend/coverage.html
	rm -rf frontend/dist frontend/.vite frontend/node_modules
