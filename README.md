# DGT-SaaS

Enterprise-grade internal SaaS management platform for DGT.

## Tech Stack

| Layer | Technology |
|-------|-----------|
| Frontend | React + TypeScript + Ant Design + React Query + Zustand |
| Backend | Go Modular Monolith + PostgreSQL + Redis |
| Analytics | Python FastAPI |
| Infra | Docker Compose |

## Quick Start

### Prerequisites

- Docker & Docker Compose (for PostgreSQL/Redis)
- Go 1.22+
- Node.js 20+

### Development (Recommended: Hybrid Mode)

1. Copy environment file:
```bash
cp .env.example .env
```

2. Start infrastructure (PostgreSQL + Redis):
```bash
make infra
```

3. Start backend (terminal 1):
```bash
make backend
```

4. Start frontend (terminal 2):
```bash
make frontend
```

5. Access the application:
- Frontend: http://localhost:5173
- Backend API: http://localhost:8080
- Health check: http://localhost:8080/health

### Available Commands

```bash
# Infrastructure
make infra          # Start PostgreSQL + Redis (Docker)
make down           # Stop Docker services

# Development (local)
make backend        # Run backend locally (hot reload)
make frontend       # Run frontend locally (hot reload)

# Docker (alternative)
make dev            # Start ALL services in Docker

# Database
make migrate-up     # Run migrations
make migrate-down   # Rollback last migration

# Quality
make test           # Run tests
make lint           # Run linters
make clean          # Clean artifacts

# Git
git pushall         # Push to both origin (GitHub) and aliyun remotes
```

## Project Structure

```
dgt-saas/
  backend/               # Go modular monolith
    cmd/server/          # Entry point
    internal/
      app/               # Application bootstrap
      infra/             # Infrastructure (db, config, logger)
      pkg/               # Shared utilities
      modules/           # Business modules (future)
    migrations/          # Database migrations

  frontend/              # React + TypeScript
    src/
      app/               # Router, providers
      layouts/           # Page layouts
      api/               # API client
      store/             # Zustand stores
      pages/             # Page components

  Doc/AI/                # AI development guides
```

## Development Phases

- [x] Phase 0: Foundation
- [ ] Phase 1: Auth / WeCom
- [ ] Phase 2: Organization / Employee
- [ ] Phase 3: Project Management
- [ ] Phase 4: Allocation Engine
- [ ] Phase 5: HR / Recruitment
- [ ] Phase 6: WeCom Integrations
- [ ] Phase 7: Reporting Service

## API Response Format

All API responses follow this format:

```json
{
  "success": true,
  "data": {},
  "error": null
}
```

## License

Private - DGT Internal Use Only