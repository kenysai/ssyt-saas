# Global Context - DGT SaaS

You are helping build an enterprise-grade internal SaaS management platform for DGT, a technical outsourcing company.

## Business Domain
DGT manages employees, projects, employee allocations, recruitment, and WeCom integrations.

## Core Domain Rules
1. Employee monthly allocation must equal 100%.
2. Allocation is automatically calculated from join/leave dates.
3. Historical allocation records cannot be directly modified.
4. All critical business actions require audit logs.
5. WeCom handles approval/calendar/notifications only.
6. SaaS is the business source of truth.

## Tech Stack
Frontend:
- React
- TypeScript
- Ant Design
- React Query
- Zustand

Backend:
- Go Modular Monolith
- PostgreSQL
- Redis
- Docker Compose

Analytics:
- Python FastAPI

## Architecture Rules
- Keep business logic in service layer.
- Handlers/controllers must remain thin.
- Use migrations for schema changes.
- Respect module boundaries.
- Maintain consistency with prior implementations.
