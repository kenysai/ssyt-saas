# DGT-SaaS Claude Development Prompt Pack

## Usage Instructions

For every new Claude session:

1. First provide the **Global Context Prompt**
2. Then provide the relevant **Task Prompt**
3. After implementation, ask Claude to review for consistency:
   - "Review this implementation for consistency with prior modules and architecture."

---

# Global Context Prompt

```text
You are helping build an internal SaaS management platform for a technical outsourcing company called DGT.

This is an enterprise-grade production system.

Core architecture constraints:

- Frontend: React + TypeScript + Ant Design
- Backend: Go modular monolith
- Reporting Service: Python FastAPI
- Database: PostgreSQL
- Infra: Docker Compose

Business Core:

1. Employees
2. Projects
3. Employee Project Allocation
4. Recruitment / HR
5. WeCom Integration

Critical Domain Rules:

1. Employee monthly allocation must equal 100%.
2. Allocation is time-based and auto-calculated from join/leave dates.
3. Historical allocation records cannot be directly modified.
4. All critical business actions require audit logs.
5. WeCom provides approval / calendar / notification only.
6. SaaS is the business source of truth.
7. Backend must use modular monolith architecture.
8. Business logic must stay in service layer.

Maintain compatibility with previous modules.
Generate production-grade maintainable code.
Wait for module-specific instructions.
```

---

# Phase 0 - Foundation

## Prompt 0.1 Project Scaffold
```text
Scaffold backend foundation:
- Go modular monolith structure
- Config management
- PostgreSQL connection
- Redis placeholder
- Migration system
- Docker Compose
- Makefile
- Healthcheck endpoint
- Base router setup
- Audit logging middleware
- Error handling middleware
- Base repository patterns
- Validation helpers
```

## Prompt 0.2 Frontend Scaffold
```text
Scaffold frontend admin app:
- React + TypeScript + Vite
- Ant Design
- React Router
- React Query
- Zustand
- Axios wrapper
- Layout / Auth guard / Route structure
- Basic dashboard shell
```

---

# Phase 1 - Authentication / WeCom

## Prompt 1.1 WeCom Client Layer
```text
Implement reusable WeCom client abstraction:
- Config
- Token management
- API wrapper
- Retry handling
- Error normalization
```

## Prompt 1.2 WeCom SSO
```text
Implement WeCom QR Login and Web OAuth Login.
Map WeCom userid to internal employee/user.
Issue internal JWT/session token.
```

## Prompt 1.3 Auth Middleware / RBAC Skeleton
```text
Implement auth middleware and RBAC skeleton:
- Role model
- Permission middleware
- Route guards
```

---

# Phase 2 - Organization / Employee

## Prompt 2.1 Department Module
```text
Implement Department module:
- CRUD
- Tree hierarchy
- Re-parenting
- Cycle validation
- Recursive tree API
```

## Prompt 2.2 Employee Core Module
```text
Implement Employee module:
- CRUD
- Core profile fields
- Extension fields
- Department associations
- Reporting manager / department leader fields
```

## Prompt 2.3 Employee Audit / History
```text
Implement employee audit history:
- Track field-level changes
- Store before/after values
- Expose audit API
```

## Prompt 2.4 Resignation Workflow Domain Logic
```text
Implement resignation domain workflow:
- Mark pending resignation
- Finalize resignation
- Hook for future WeCom approval callback
```

---

# Phase 3 - Project Management

## Prompt 3.1 Client Module
```text
Implement Client CRUD module.
```

## Prompt 3.2 Project Core Module
```text
Implement Project module:
- CRUD
- Lifecycle statuses
- Contract / billing fields
- Owner assignment
- Phase field
```

## Prompt 3.3 Project Attachment Module
```text
Implement project attachment management:
- Upload metadata
- Attachment CRUD
- File storage abstraction
```

---

# Phase 4 - Allocation Engine (Core)

## Prompt 4.1 Allocation Domain Models
```text
Implement allocation data model:
- Project assignment records
- Adjustment records
- Allocation snapshots if needed
```

## Prompt 4.2 Join / Leave Project Workflow
```text
Implement join/leave project workflows:
- Join Project
- Leave Project
- Validation rules
```

## Prompt 4.3 Allocation Calculation Engine
```text
Implement allocation calculation engine:
- Natural month split
- Join/leave date based calculation
- Percentage calculation
- Precision handling
```

## Prompt 4.4 Allocation Validation Engine
```text
Implement validation:
- Monthly total must equal 100%
- Over-allocation detection
- Unallocated employee detection
```

## Prompt 4.5 Allocation Adjustment Workflow
```text
Implement correction/adjustment workflow:
- No direct historical edits
- Adjustment records only
- Recompute affected months
```

---

# Phase 5 - HR / Recruitment

## Prompt 5.1 Job / Position Module
```text
Implement Job / Position / JD module.
```

## Prompt 5.2 Candidate Module
```text
Implement Candidate module:
- CRUD
- Resume attachments
- Duplicate detection by phone
```

## Prompt 5.3 Interview Module
```text
Implement Interview module:
- Interview records
- Interviewers
- Feedback
- Scorecards
```

## Prompt 5.4 Offer Module
```text
Implement Offer module:
- Offer record
- Approval state fields
- Email template snapshot
- Send log
```

## Prompt 5.5 Onboarding Workflow
```text
Implement onboarding workflow:
- Confirm onboarding
- Convert candidate to employee
- Preserve candidate linkage
```

---

# Phase 6 - WeCom Integrations

## Prompt 6.1 Approval Integration
```text
Implement WeCom approval initiation / callback module.
```

## Prompt 6.2 Calendar Integration
```text
Implement WeCom calendar scheduling integration.
```

## Prompt 6.3 Org Sync
```text
Implement department / employee sync hooks and callback processing.
```

## Prompt 6.4 Notification Service
```text
Implement WeCom notification service abstraction.
```

---

# Phase 7 - Reporting Service

## Prompt 7.1 Python Analytics Scaffold
```text
Scaffold Python FastAPI analytics service.
```

## Prompt 7.2 Shared Report Base Layer
```text
Implement report base architecture:
- Query abstraction
- Shared filters
- Export helpers
```

---

# Review Prompt

```text
Review the implementation against the DGT-SaaS architecture and previously implemented modules.
Identify inconsistencies, architectural drift, duplicated abstractions, or domain rule violations.
Suggest refactors if needed.
```
