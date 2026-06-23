# DGT-SaaS Detailed Repo Blueprint & AI Engineering Context

This document is intended to be imported into Claude / Cursor / VSCode AI Agent as a **source-of-truth engineering context**.

It defines:

- What the product is
- What business problems it solves
- The required technical architecture
- The domain modules
- Core business rules
- Data model direction
- API design direction
- State machines
- Cross-module dependencies
- Edge cases Claude must not ignore

Claude must use this document together with:

- `global-context.md`
- `backend-prompts.md`
- `frontend-prompts.md`

---

# 1. Product Mission

DGT-SaaS is an internal SaaS management platform for DGT, a technical outsourcing company.

DGT currently uses:

- Enterprise WeChat / WeCom for employee management, approvals, organization structure
- Excel for employee-project relationship tracking
- Manual work for project staffing, HR tracking, project cost visibility

The system must replace Excel-based management and become the structured source of truth for:

1. Employees
2. Projects
3. Employee-project allocation
4. HR recruitment
5. WeCom integration
6. Future financial reporting

---

# 2. Confirmed Technology Stack

## Frontend

Use:

- React
- TypeScript
- Ant Design
- React Router
- React Query
- Zustand
- Axios or equivalent HTTP client

Frontend style:

- Enterprise admin dashboard
- Form-heavy
- Table-heavy
- Permission-aware
- Detail pages / drawers / modals
- Clear status display

## Backend

Use:

- Go
- Modular monolith architecture
- REST API
- PostgreSQL
- Redis optional
- Docker Compose for local development

Backend principles:

- Business logic belongs in service layer
- Handlers must stay thin
- Repositories only persist/query data
- All business-critical changes must be audited
- All schema changes must use migrations
- Module boundaries must be respected

## Reporting Service

Use:

- Python
- FastAPI
- Pandas
- SQLAlchemy or direct SQL

Reporting service should be separate from Go backend.

Go backend handles business operations.  
Python service handles heavy aggregation, analytics, report export.

---

# 3. Repository Structure

```text
dgt-saas/
  README.md
  docker-compose.yml
  Makefile
  .env.example

  docs/
    ai/
      global-context.md
      backend-prompts.md
      frontend-prompts.md
      repo-blueprint.md
    product/
      prd.md
    architecture/
      data-model.md
      api-design.md
      business-rules.md

  backend/
    cmd/
      server/
        main.go

    configs/
      config.yaml

    migrations/

    internal/
      app/
        bootstrap.go
        router.go

      infra/
        config/
        db/
        redis/
        logger/
        transaction/

      pkg/
        response/
        errors/
        validation/
        pagination/
        audit/
        auth/
        timeutil/

      modules/
        auth/
        wecom/
        organization/
        employee/
        project/
        allocation/
        hr/
          job/
          candidate/
          interview/
          offer/
          onboarding/

  frontend/
    src/
      app/
      layouts/
      api/
      store/
      components/
      modules/
        auth/
        employee/
        organization/
        project/
        allocation/
        hr/
        wecom/
        reports/

  reporting/
    app/
      main.py
      db.py
      routers/
      services/
      schemas/

  infra/
    docker/
    nginx/
```

---

# 4. Global Domain Rules

## 4.1 SaaS and WeCom Relationship

WeCom provides:

- Login
- Organization / employee sync
- Approval execution
- Calendar
- Notifications

SaaS provides:

- Business data ownership
- Employee lifecycle logic
- Project lifecycle logic
- Allocation calculation
- HR workflow records
- Audit history
- Reporting foundation

Important:

> WeCom is an integration layer, not the business rules engine.

## 4.2 Auditability

Every critical state change must generate audit records.

Must audit:

- Employee create/update/resignation
- Department changes
- Project create/update/status change
- Project join/leave
- Allocation recalculation
- HR candidate stage movement
- Offer approval state change
- WeCom sync/callback events

## 4.3 Historical Integrity

Historical allocation records must not be overwritten.

If a historical record is wrong:

- Create an adjustment/correction record
- Link it to the original record
- Mark the original as corrected
- Recalculate affected monthly results

## 4.4 Time-Based Business Logic

The most important business dimension is time.

The system must preserve:

- Employee join date
- Employee resignation date
- Project start/end date
- Project join/leave date
- Candidate stage timestamps
- Offer approval/send timestamps
- WeCom callback timestamps

---

# 5. Backend Module Boundaries

## auth Module

Responsible for:

- Internal login session
- WeCom SSO callback handling
- JWT or session token issuing
- Auth middleware
- User role mapping

Not responsible for:

- Employee business rules
- WeCom sync logic
- Approval processing

## wecom Module

Responsible for:

- WeCom API client
- Access token management
- User API wrapper
- Department API wrapper
- Approval API wrapper
- Calendar API wrapper
- Message API wrapper
- Callback event receiver
- Callback event dispatcher

Important rule:

> The WeCom module must not directly mutate domain tables unless going through the corresponding domain service.

Examples:

- Approval callback for resignation -> call employee service
- Approval callback for offer -> call HR offer service
- Department sync callback -> call organization service
- User sync callback -> call employee service

## organization Module

Responsible for:

- Department tree
- Department hierarchy
- Department leader
- Employee department membership
- Primary department / secondary departments

Not responsible for:

- Employee profile details
- WeCom API calls directly
- Project allocation

## employee Module

Responsible for:

- Employee profile
- Employee lifecycle
- Employee extended fields
- Resignation domain workflow
- Employee audit logs
- Link to candidate history after onboarding

Not responsible for:

- Allocation percentage calculation
- Candidate interview records
- WeCom API implementation

## project Module

Responsible for:

- Client management
- Project CRUD
- Project lifecycle status
- Project owner
- Project attachments
- Project contract/billing fields

Not responsible for:

- Allocation percentage calculation
- HR candidate pipeline
- Revenue recognition

## allocation Module

Responsible for:

- Employee entering project
- Employee leaving project
- Monthly allocation calculation
- Allocation validation
- Allocation adjustment
- Over-allocation detection
- Unallocated employee detection

This is the most important business module.

## HR Module

Submodules:

- job
- candidate
- interview
- offer
- onboarding

Responsible for:

- Job / JD management
- Candidate lifecycle
- Resume attachments
- Interview records
- Offer approval state
- Offer email sending log
- Onboarding confirmation
- Candidate-to-employee conversion

---

# 6. Core Data Model Direction

This is not final SQL, but Claude must design migrations consistent with this direction.

## Department

Fields:

- id
- wecom_department_id
- name
- parent_id
- leader_employee_id
- order_no
- status
- created_at
- updated_at
- deleted_at

Rules:

- Department tree cannot contain cycles
- Department can be synced from WeCom or created in SaaS
- Department changes must be audited

## Employee

Fields:

- id
- wecom_userid
- employee_no
- name
- mobile
- email
- avatar_url
- primary_department_id
- position
- employment_status
- employment_type
- level
- cost_level
- skills_json
- dispatch_note
- reporting_manager_id
- join_date
- resignation_date
- source_candidate_id
- created_at
- updated_at
- deleted_at

Notes:

- `wecom_userid` is unique when present
- Employee can be created from SaaS or synced from WeCom
- Candidate-to-employee conversion must preserve candidate history

## Employee Department Membership

Fields:

- id
- employee_id
- department_id
- is_primary
- created_at
- updated_at

Rules:

- One employee can belong to multiple departments
- One primary department is required for active employees

## Employee Audit Log

Fields:

- id
- employee_id
- action
- field_name
- old_value
- new_value
- operator_id
- source
- created_at

Source examples:

- SaaS
- WeCom
- ApprovalCallback
- SystemJob

## Client

Fields:

- id
- name
- contact_person
- contact_phone
- contact_email
- remark
- created_at
- updated_at
- deleted_at

## Project

Fields:

- id
- code
- name
- client_id
- owner_employee_id
- status
- phase
- project_type
- start_date
- end_date
- contract_amount
- billing_type
- billing_cycle
- tax_rate
- invoice_entity
- payment_terms
- tags_json
- created_at
- updated_at
- deleted_at

Project statuses:

- PLANNED
- ACTIVE
- IN_ACCEPTANCE
- DELIVERED
- COMPLETED
- ON_HOLD
- CANCELLED

## Project Status Log

Fields:

- id
- project_id
- from_status
- to_status
- reason
- operator_id
- created_at

## Project Attachment

Fields:

- id
- project_id
- file_name
- file_type
- file_url
- uploaded_by
- uploaded_at

## Project Assignment

Represents employee joining/leaving a project.

Fields:

- id
- employee_id
- project_id
- role_id
- join_date
- leave_date
- remark
- status
- created_by
- created_at
- updated_at

Rules:

- One employee can have multiple historical assignments to the same project
- At any given time, an employee should not have duplicate active assignment for the same project
- Assignment itself does not store final monthly percentage as source of truth
- Monthly percentage is calculated from date periods

## Monthly Allocation Snapshot

Stores calculated monthly allocation results.

Fields:

- id
- employee_id
- project_id
- year
- month
- allocation_percent
- calculation_version
- calculated_at
- source_assignment_ids
- is_current

Rules:

- Snapshot can be regenerated
- Latest current version is used by reports
- Previous versions can be kept for audit

## Allocation Adjustment

Fields:

- id
- original_assignment_id
- employee_id
- project_id
- adjustment_type
- reason
- effective_month
- created_by
- created_at

Rules:

- Historical records are not edited directly
- Adjustments explain correction intent
- Affected months must be recalculated

## Job / Position

Fields:

- id
- title
- department_id
- level_range
- headcount
- jd_text
- status
- created_at
- updated_at

## Candidate

Fields:

- id
- name
- mobile
- email
- source
- job_id
- current_stage
- status
- expected_salary
- expected_onboard_date
- remark
- created_at
- updated_at

Candidate stages:

- RESUME_UPLOADED
- SCREENING
- HR_INTERVIEW
- INTERNAL_INTERVIEW
- PROJECT_INTERVIEW
- OFFER
- ONBOARDING_CONFIRMED
- HIRED
- REJECTED

## Candidate Track Log

Fields:

- id
- candidate_id
- action
- from_stage
- to_stage
- note
- operator_id
- created_at

Rule:

- Candidate track is append-only

## Candidate Attachment

Fields:

- id
- candidate_id
- file_name
- file_url
- file_type
- uploaded_by
- uploaded_at

## Interview

Fields:

- id
- candidate_id
- interview_type
- interviewer_employee_id
- external_interviewer_name
- scheduled_start
- scheduled_end
- location
- meeting_link
- wecom_calendar_id
- result
- feedback_text
- score_json
- created_at
- updated_at

Interview types:

- HR
- INTERNAL
- PROJECT_1
- PROJECT_2
- PROJECT_3

## Offer

Fields:

- id
- candidate_id
- job_id
- salary_monthly
- salary_total
- level
- probation_period
- planned_onboard_date
- work_location
- extra_terms
- status
- wecom_approval_instance_id
- created_by
- created_at
- updated_at

Offer statuses:

- DRAFT
- PENDING_APPROVAL
- APPROVED
- REJECTED
- SENT
- ACCEPTED
- DECLINED
- EXPIRED

## Offer Email Log

Fields:

- id
- offer_id
- sent_to
- subject
- body_snapshot
- sent_by
- sent_at
- send_status
- error_message

## Onboarding Record

Fields:

- id
- candidate_id
- offer_id
- confirmed_by
- confirmed_at
- onboard_date
- employee_id
- status
- created_at
- updated_at

## WeCom Callback Event

Fields:

- id
- event_type
- event_key
- raw_payload
- process_status
- error_message
- received_at
- processed_at

Rule:

- Callback handling must be idempotent

## Approval Instance

Fields:

- id
- business_type
- business_id
- wecom_instance_id
- approval_status
- started_by
- started_at
- completed_at
- raw_payload

Business types:

- OFFER
- RESIGNATION
- TRANSFER

---

# 7. API Design Direction

## Standard API Response

Success:

```json
{
  "success": true,
  "data": {},
  "error": null
}
```

Error:

```json
{
  "success": false,
  "data": null,
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "Invalid request",
    "details": {}
  }
}
```

## Pagination Format

Request:

```text
?page=1&page_size=20
```

Response data:

```json
{
  "items": [],
  "page": 1,
  "page_size": 20,
  "total": 100
}
```

## Employee APIs

```text
GET    /api/employees
POST   /api/employees
GET    /api/employees/:id
PUT    /api/employees/:id
GET    /api/employees/:id/audit-logs
POST   /api/employees/:id/resignation/start
POST   /api/employees/:id/resignation/finalize
```

## Department APIs

```text
GET    /api/departments/tree
GET    /api/departments
POST   /api/departments
PUT    /api/departments/:id
DELETE /api/departments/:id
POST   /api/departments/:id/reparent
```

## Project APIs

```text
GET    /api/projects
POST   /api/projects
GET    /api/projects/:id
PUT    /api/projects/:id
POST   /api/projects/:id/status
GET    /api/projects/:id/status-logs
GET    /api/projects/:id/attachments
POST   /api/projects/:id/attachments
```

## Allocation APIs

```text
POST /api/allocations/join-project
POST /api/allocations/leave-project
POST /api/allocations/recalculate
GET  /api/allocations/employees/:employee_id/monthly
GET  /api/allocations/projects/:project_id/monthly
GET  /api/allocations/unallocated
GET  /api/allocations/anomalies
POST /api/allocations/adjustments
```

## HR APIs

```text
GET    /api/jobs
POST   /api/jobs
PUT    /api/jobs/:id

GET    /api/candidates
POST   /api/candidates
GET    /api/candidates/:id
PUT    /api/candidates/:id
POST   /api/candidates/:id/attachments
GET    /api/candidates/:id/track-logs

POST   /api/interviews
PUT    /api/interviews/:id
POST   /api/interviews/:id/feedback

POST   /api/offers
POST   /api/offers/:id/submit-approval
POST   /api/offers/:id/send-email
POST   /api/offers/:id/mark-accepted
POST   /api/offers/:id/mark-declined

POST   /api/onboarding/:candidate_id/confirm
POST   /api/onboarding/:candidate_id/complete
```

## WeCom APIs

```text
GET  /api/auth/wecom/qr
GET  /api/auth/wecom/callback
GET  /api/auth/wecom/oauth/callback

POST /api/wecom/callback
POST /api/wecom/sync/departments
POST /api/wecom/sync/employees
POST /api/wecom/approvals/:business_type/:business_id/start
POST /api/wecom/messages/send
```

---

# 8. State Machines

## Project Status State Machine

Allowed transitions:

- PLANNED -> ACTIVE
- PLANNED -> CANCELLED
- ACTIVE -> IN_ACCEPTANCE
- ACTIVE -> ON_HOLD
- ACTIVE -> CANCELLED
- IN_ACCEPTANCE -> DELIVERED
- IN_ACCEPTANCE -> ACTIVE
- IN_ACCEPTANCE -> CANCELLED
- DELIVERED -> COMPLETED
- DELIVERED -> ON_HOLD
- ON_HOLD -> ACTIVE
- ON_HOLD -> CANCELLED

Terminal statuses:

- COMPLETED
- CANCELLED

Every status change must generate a project status log.

## Candidate Pipeline State Machine

Default path:

- RESUME_UPLOADED
- SCREENING
- HR_INTERVIEW
- INTERNAL_INTERVIEW
- PROJECT_INTERVIEW
- OFFER
- ONBOARDING_CONFIRMED
- HIRED

Candidate can move to REJECTED from most stages.

Candidate track log must record every state transition.

## Offer State Machine

Allowed path:

- DRAFT
- PENDING_APPROVAL
- APPROVED
- SENT
- ACCEPTED
- ONBOARDING_CONFIRMED

Alternative paths:

- PENDING_APPROVAL -> REJECTED
- SENT -> DECLINED
- SENT -> EXPIRED

Offer approval is executed in WeCom.  
SaaS only stores approval instance and updates status from callbacks.

## Employee Resignation Flow

High-level flow:

1. Resignation request is created in SaaS
2. SaaS starts WeCom approval
3. WeCom handles approval
4. SaaS receives approval callback
5. If approved:
   - Employee status becomes resigned or pending resigned according to effective date
   - Allocation service closes active assignments
   - Audit logs are written
   - WeCom user status is updated if required

Important:

- Resignation must not directly delete employee records
- Historical project allocation must remain visible

---

# 9. Allocation Engine Detailed Rules

## Concepts

Project Assignment:

- Records that an employee joined a project from a specific date
- May have a leave date
- Does not manually store allocation percentage as source of truth

Monthly Allocation Snapshot:

- Calculated result for employee/project/month
- Used by reports and UI
- Can be regenerated

Adjustment:

- Explains correction to historical assignment
- Does not overwrite original history

## Calculation Rule

For each employee and month:

1. Load all active project assignment periods overlapping the month
2. Split the month by assignment date ranges
3. Calculate each project's effective days in that month
4. Convert days into percentage
5. Ensure total equals 100%
6. Store or update current monthly allocation snapshot

Example:

Month: January, 31 days

- Project A: Jan 1 to Jan 20
- Project B: Jan 21 to Jan 31

Result:

- Project A = 20 / 31
- Project B = 11 / 31

## Precision

Backend should calculate using high precision decimal.

Recommended:

- Store as DECIMAL(9,4)
- Display as 2 decimal places
- Ensure final displayed values sum to 100.00 where possible

## Edge Cases

Claude must handle:

- Assignment starts before month and ends during month
- Assignment starts during month and ends after month
- Assignment spans entire month
- Multiple projects in same month
- Employee has no project during a month
- Employee resigns mid-month
- Project is cancelled mid-month
- Historical correction affects prior month
- Multiple correction records exist

## Important Unresolved Business Decision

The original business discussion leaned toward natural month calculation.

If a later PRD introduces workday calendar calculation, Claude must ask for confirmation before changing the calculation engine.

Do not silently switch from natural day to workday logic.

---

# 10. WeCom Integration Rules

## WeCom Login

Support:

- QR login
- Web OAuth login inside WeCom

Login flow:

1. Get WeCom userid
2. Match employee by wecom_userid
3. If matched, issue internal token
4. If not matched, reject login and instruct user to contact HR/admin

## WeCom Approval

Approval templates are defined in WeCom backend, not SaaS.

SaaS stores:

- business type
- business id
- WeCom approval instance id
- approval status
- raw callback payload

Supported MVP approval types:

- Offer
- Resignation
- Transfer

## Callback Idempotency

Every WeCom callback must be idempotent.

Use event id / instance id / event key to avoid duplicate processing.

## Sync Conflicts

If SaaS and WeCom update the same field differently:

- Record conflict
- Do not silently overwrite without rule
- Expose conflict for admin handling

---

# 11. Frontend Detailed Structure

## Frontend Module Rules

Each module should own:

- pages
- components
- api.ts
- types.ts

Shared UI goes to:

```text
src/components/
```

Shared API client goes to:

```text
src/api/client.ts
```

## Required Pages

### Auth

- Login page
- WeCom callback handling page
- Unauthorized page

### Employee

- Employee list
- Employee detail
- Employee edit form
- Audit log view
- Resignation action UI

### Organization

- Department tree
- Department detail
- Department edit modal

### Project

- Project list
- Project detail
- Project create/edit form
- Project status history
- Project attachment list

### Allocation

- Employee monthly allocation view
- Project monthly allocation view
- Join project modal
- Leave project modal
- Adjustment modal
- Unallocated employee list

### HR

- Job list
- Candidate list
- Candidate detail
- Candidate pipeline view
- Interview list/detail
- Offer detail
- Onboarding action UI

### WeCom

- Sync status dashboard
- Callback logs
- Approval status view
- Notification logs

---

# 12. Frontend UX Rules

Use Ant Design patterns:

- Tables for lists
- Drawers for details
- Modals for actions
- Forms for create/edit
- Tags for statuses
- Timeline for logs/history
- Descriptions for readonly detail
- Steps for pipeline/flow

Frontend must clearly show:

- Sync status
- Approval status
- Audit history
- Current allocation
- Historical corrections
- Business errors from backend

Frontend must not be the only place enforcing business rules.

---

# 13. Reporting Service Direction

Reporting is future phase, but scaffold should support:

- Project cost report
- Project profit report
- Employee utilization report
- HR recruitment funnel report

The reporting service should read from PostgreSQL and perform aggregation in Python.

Initial endpoints can be placeholders:

```text
GET /reports/health
GET /reports/allocation/monthly
GET /reports/projects/profit
GET /reports/hr/funnel
```

---

# 14. Build Order for Claude

Claude should implement in this order:

1. Backend foundation
2. Frontend foundation
3. WeCom client foundation
4. Auth module
5. Organization module
6. Employee module
7. Project module
8. Allocation module
9. HR module
10. WeCom approval/callback integration
11. Frontend pages
12. Reporting service scaffold
13. Integration tests

Do not start with frontend business pages before backend API contracts are stable.

---

# 15. Claude Review Prompt

After every sprint, run:

```text
Review this implementation against the DGT-SaaS detailed repo blueprint.

Check:
1. Does it respect module boundaries?
2. Are business rules enforced in backend service layer?
3. Are migrations consistent with data model direction?
4. Are audit logs written for critical changes?
5. Are APIs using standard response format?
6. Is WeCom integration decoupled from domain logic?
7. Does the implementation preserve historical integrity?
8. Are naming conventions consistent with prior modules?
9. Are there hidden assumptions that should be surfaced?
10. What should be refactored before continuing?
```

---

# 16. Anti-Patterns Claude Must Avoid

Do not:

1. Put allocation calculation only in frontend
2. Directly update historical allocation records
3. Mix WeCom API calls inside employee/project repositories
4. Create generic CRUD without domain service rules
5. Skip audit logging
6. Create inconsistent status strings
7. Add financial reporting logic into Go backend prematurely
8. Collapse HR candidate and employee into one table
9. Treat WeCom approval success as guaranteed business success
10. Ignore callback retry/idempotency

---

# 17. First Recommended Claude Task

The first Claude task should be:

```text
Read all uploaded project context files:
- global-context.md
- backend-prompts.md
- frontend-prompts.md
- repo-blueprint.md

Do not write code yet.

First summarize:
1. Product goal
2. Tech architecture
3. Backend module boundaries
4. Frontend structure
5. Critical business rules
6. Suggested build order
7. Any unclear business decisions that need confirmation
```

Only after Claude correctly summarizes the project should coding begin.
