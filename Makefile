.PHONY: start check infra up down backend frontend reporting migrate-up migrate-down migrate-create test lint clean help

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
	@echo "    make reporting    Start reporting service (Docker)"
	@echo ""
	@echo "  Docker (all services):"
	@echo "    make dev          Start all services in Docker"
	@echo "    make down         Stop all Docker services"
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
	@docker compose up -d postgres redis reporting 2>/dev/null || true
	@echo "  ✓ Postgres, Redis, Reporting ready"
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

reporting:
	@echo "Starting reporting service..."
	cd reporting && pip3 install -r requirements.txt && uvicorn app.main:app --reload --port 38020

# ============================================
# Docker Development (All in Docker)
# ============================================

dev:
	docker compose up -d

dev-logs:
	docker compose logs -f

dev-backend:
	docker compose up -d postgres redis
	docker compose up backend

dev-frontend:
	docker compose up -d
	docker compose up frontend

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
	cd backend && go test -v -race ./...

test-coverage:
	cd backend && go test -v -race -coverprofile=coverage.out ./...
	cd backend && go tool cover -html=coverage.out -o coverage.html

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