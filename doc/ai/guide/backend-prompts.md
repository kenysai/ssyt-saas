# Backend Atomic Sprint Prompt Pack

## Phase 0 - Foundation
### 0.1 Project Structure
Initialize modular monolith folder structure and bootstrap server.

### 0.2 Config System
Implement typed environment-based config management.

### 0.3 Database Bootstrap
Implement PostgreSQL connection and pooling.

### 0.4 Migration System
Setup migration tooling and baseline migration.

### 0.5 Error Handling
Implement centralized API error handling.

### 0.6 Audit Logging
Implement audit logging middleware and persistence.

### 0.7 Docker Compose
Create local development infra.

### 0.8 Dev Tooling
Create Makefile and scripts.

## Phase 1 - Auth / WeCom
### 1.1 WeCom Token Manager
### 1.2 WeCom HTTP Client
### 1.3 WeCom User API Wrapper
### 1.4 WeCom Department API Wrapper
### 1.5 WeCom Approval API Wrapper
### 1.6 WeCom Calendar API Wrapper
### 1.7 QR Login
### 1.8 OAuth Login
### 1.9 JWT Session Layer
### 1.10 Auth Middleware
### 1.11 RBAC Skeleton

## Phase 2 - Org / Employee
### 2.1 Department Schema + Migration
### 2.2 Department CRUD
### 2.3 Department Tree API
### 2.4 Re-parent Validation
### 2.5 Employee Schema + Migration
### 2.6 Employee CRUD
### 2.7 Employee Search / Filter
### 2.8 Department Membership
### 2.9 Reporting Manager / Leader Relations
### 2.10 Employee Audit History
### 2.11 Resignation Workflow

## Phase 3 - Project
### 3.1 Client Schema + CRUD
### 3.2 Project Schema + CRUD
### 3.3 Project Status Workflow
### 3.4 Project Attachment Module
### 3.5 Project Search / Filter

## Phase 4 - Allocation Engine
### 4.1 Assignment Schema
### 4.2 Join Project Workflow
### 4.3 Leave Project Workflow
### 4.4 Monthly Allocation Calculator
### 4.5 Allocation Precision Engine
### 4.6 Over-allocation Validator
### 4.7 Unallocated Detector
### 4.8 Adjustment Workflow
### 4.9 Allocation Query API

## Phase 5 - HR
### 5.1 Job / Position Module
### 5.2 Candidate Schema
### 5.3 Candidate CRUD
### 5.4 Resume Attachment Module
### 5.5 Duplicate Detection
### 5.6 Interview Module
### 5.7 Scorecard / Feedback
### 5.8 Offer Module
### 5.9 Offer Email Logging
### 5.10 Onboarding Workflow
### 5.11 Candidate to Employee Conversion

## Phase 6 - WeCom Integration
### 6.1 Approval Initiation
### 6.2 Approval Callback Handler
### 6.3 Calendar Event Creation
### 6.4 Org Sync Handler
### 6.5 Employee Sync Handler
### 6.6 Notification Service

## Phase 7 - Reporting
### 7.1 Analytics Service Scaffold
### 7.2 Shared Query Layer
### 7.3 Export Helpers
