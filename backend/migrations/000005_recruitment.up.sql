-- Phase 5: Recruitment (HR) Module

-- Jobs/Positions
CREATE TABLE jobs (
    id SERIAL PRIMARY KEY,
    title VARCHAR(255) NOT NULL,
    code VARCHAR(50) UNIQUE,
    department_id INTEGER REFERENCES departments(id) ON DELETE SET NULL,
    location VARCHAR(255),
    employment_type VARCHAR(20) NOT NULL, -- full_time, part_time, contract, internship
    status VARCHAR(20) DEFAULT 'draft', -- draft, open, closed, on_hold, filled
    headcount INTEGER DEFAULT 1,
    filled_count INTEGER DEFAULT 0,
    min_salary DECIMAL(12, 2),
    max_salary DECIMAL(12, 2),
    currency VARCHAR(10) DEFAULT 'CNY',
    min_experience INTEGER, -- years
    max_experience INTEGER,
    min_education VARCHAR(50), -- high_school, bachelor, master, doctor
    responsibilities TEXT,
    requirements TEXT,
    benefits TEXT,
    posted_at TIMESTAMP,
    closed_at TIMESTAMP,
    created_by INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP NULL
);

CREATE INDEX idx_jobs_title ON jobs(title);
CREATE INDEX idx_jobs_code ON jobs(code);
CREATE INDEX idx_jobs_department_id ON jobs(department_id);
CREATE INDEX idx_jobs_status ON jobs(status);
CREATE INDEX idx_jobs_deleted_at ON jobs(deleted_at);

-- Candidates
CREATE TABLE candidates (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    email VARCHAR(255),
    phone VARCHAR(50) NOT NULL,
    source VARCHAR(50) NOT NULL, -- referral, website, recruiter, linkedin, other
    source_detail TEXT, -- Additional source info
    status VARCHAR(30) DEFAULT 'resume_uploaded', -- resume_uploaded, screening, hr_intview, internal_intview, project_intview, offer, onboarding_confirmed, hired, rejected, withdrawn
    current_company VARCHAR(255),
    current_title VARCHAR(255),
    experience INTEGER, -- years
    education VARCHAR(100),
    location VARCHAR(255),
    expected_salary DECIMAL(12, 2),
    currency VARCHAR(10) DEFAULT 'CNY',
    available_date DATE,
    resume_url VARCHAR(500),
    linkedin_url VARCHAR(500),
    notes TEXT,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP NULL
);

CREATE INDEX idx_candidates_name ON candidates(name);
CREATE INDEX idx_candidates_email ON candidates(email);
CREATE INDEX idx_candidates_phone ON candidates(phone);
CREATE INDEX idx_candidates_status ON candidates(status);
CREATE INDEX idx_candidates_source ON candidates(source);
CREATE INDEX idx_candidates_deleted_at ON candidates(deleted_at);

-- Candidate track log (append-only history)
CREATE TABLE candidate_track_logs (
    id SERIAL PRIMARY KEY,
    candidate_id INTEGER NOT NULL REFERENCES candidates(id) ON DELETE CASCADE,
    action VARCHAR(50) NOT NULL, -- create, update, stage_change, interview_scheduled, offer_sent, hired, rejected, withdrawn
    from_stage VARCHAR(30),
    to_stage VARCHAR(30),
    note TEXT,
    operator_id INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_candidate_track_logs_candidate_id ON candidate_track_logs(candidate_id);
CREATE INDEX idx_candidate_track_logs_action ON candidate_track_logs(action);
CREATE INDEX idx_candidate_track_logs_created_at ON candidate_track_logs(created_at);

-- Candidate attachments (resumes, portfolios, etc.)
CREATE TABLE candidate_attachments (
    id SERIAL PRIMARY KEY,
    candidate_id INTEGER NOT NULL REFERENCES candidates(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    file_type VARCHAR(50), -- resume, portfolio, certificate, other
    file_url VARCHAR(500),
    file_size INTEGER,
    uploaded_by INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    uploaded_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP NULL
);

CREATE INDEX idx_candidate_attachments_candidate_id ON candidate_attachments(candidate_id);
CREATE INDEX idx_candidate_attachments_deleted_at ON candidate_attachments(deleted_at);

-- Applications (candidate applying to a job)
CREATE TABLE applications (
    id SERIAL PRIMARY KEY,
    candidate_id INTEGER NOT NULL REFERENCES candidates(id) ON DELETE RESTRICT,
    job_id INTEGER NOT NULL REFERENCES jobs(id) ON DELETE RESTRICT,
    status VARCHAR(30) DEFAULT 'resume_uploaded', -- Same as candidate stages
    applied_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP NULL,

    UNIQUE(candidate_id, job_id)
);

CREATE INDEX idx_applications_candidate_id ON applications(candidate_id);
CREATE INDEX idx_applications_job_id ON applications(job_id);
CREATE INDEX idx_applications_status ON applications(status);
CREATE INDEX idx_applications_deleted_at ON applications(deleted_at);

-- Interviews
CREATE TABLE interviews (
    id SERIAL PRIMARY KEY,
    application_id INTEGER NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    type VARCHAR(30) NOT NULL, -- hr, internal, project_1, project_2, project_3
    round INTEGER DEFAULT 1,
    status VARCHAR(20) DEFAULT 'scheduled', -- scheduled, completed, cancelled, no_show
    scheduled_at TIMESTAMP,
    duration INTEGER, -- minutes
    location VARCHAR(255), -- physical location or meeting URL
    notes TEXT,
    feedback TEXT,
    rating INTEGER, -- 1-5
    recommendation VARCHAR(20), -- strong_yes, yes, neutral, no, strong_no
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP NULL,

    CONSTRAINT chk_interview_rating CHECK (rating IS NULL OR (rating >= 1 AND rating <= 5))
);

CREATE INDEX idx_interviews_application_id ON interviews(application_id);
CREATE INDEX idx_interviews_type ON interviews(type);
CREATE INDEX idx_interviews_status ON interviews(status);
CREATE INDEX idx_interviews_scheduled_at ON interviews(scheduled_at);
CREATE INDEX idx_interviews_deleted_at ON interviews(deleted_at);

-- Interviewers (employees conducting interviews)
CREATE TABLE interviewers (
    id SERIAL PRIMARY KEY,
    interview_id INTEGER NOT NULL REFERENCES interviews(id) ON DELETE CASCADE,
    employee_id INTEGER NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    is_primary BOOLEAN DEFAULT false,
    feedback TEXT,
    rating INTEGER,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

    CONSTRAINT chk_interviewer_rating CHECK (rating IS NULL OR (rating >= 1 AND rating <= 5)),
    UNIQUE(interview_id, employee_id)
);

CREATE INDEX idx_interviewers_interview_id ON interviewers(interview_id);
CREATE INDEX idx_interviewers_employee_id ON interviewers(employee_id);

-- Offers
CREATE TABLE offers (
    id SERIAL PRIMARY KEY,
    application_id INTEGER NOT NULL REFERENCES applications(id) ON DELETE RESTRICT,
    status VARCHAR(20) DEFAULT 'draft', -- draft, pending_approval, approved, rejected, sent, accepted, declined, expired
    position_title VARCHAR(255) NOT NULL,
    department_id INTEGER REFERENCES departments(id) ON DELETE SET NULL,
    salary DECIMAL(12, 2) NOT NULL,
    currency VARCHAR(10) DEFAULT 'CNY',
    salary_frequency VARCHAR(20) DEFAULT 'monthly', -- monthly, annual
    bonus DECIMAL(12, 2),
    start_date DATE,
    probation_months INTEGER DEFAULT 3,
    work_location VARCHAR(255),
    benefits TEXT,
    notes TEXT,
    wecom_approval_instance_id VARCHAR(100), -- WeCom approval instance ID
    sent_at TIMESTAMP,
    expires_at TIMESTAMP,
    responded_at TIMESTAMP,
    created_by INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP NULL
);

CREATE INDEX idx_offers_application_id ON offers(application_id);
CREATE INDEX idx_offers_status ON offers(status);
CREATE INDEX idx_offers_department_id ON offers(department_id);
CREATE INDEX idx_offers_wecom_approval ON offers(wecom_approval_instance_id);
CREATE INDEX idx_offers_deleted_at ON offers(deleted_at);

-- Offer email logs
CREATE TABLE offer_email_logs (
    id SERIAL PRIMARY KEY,
    offer_id INTEGER NOT NULL REFERENCES offers(id) ON DELETE CASCADE,
    sent_to VARCHAR(255) NOT NULL,
    subject VARCHAR(255) NOT NULL,
    body_snapshot TEXT,
    sent_by INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    sent_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    send_status VARCHAR(20) DEFAULT 'pending', -- pending, sent, failed
    error_message TEXT
);

CREATE INDEX idx_offer_email_logs_offer_id ON offer_email_logs(offer_id);
CREATE INDEX idx_offer_email_logs_sent_at ON offer_email_logs(sent_at);

-- Onboarding records
CREATE TABLE onboarding_records (
    id SERIAL PRIMARY KEY,
    candidate_id INTEGER NOT NULL REFERENCES candidates(id) ON DELETE RESTRICT,
    offer_id INTEGER NOT NULL REFERENCES offers(id) ON DELETE RESTRICT,
    status VARCHAR(20) DEFAULT 'pending', -- pending, confirmed, completed, cancelled
    confirmed_by INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    confirmed_at TIMESTAMP,
    onboard_date DATE,
    employee_id INTEGER REFERENCES employees(id) ON DELETE SET NULL, -- Created employee
    notes TEXT,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_onboarding_records_candidate_id ON onboarding_records(candidate_id);
CREATE INDEX idx_onboarding_records_offer_id ON onboarding_records(offer_id);
CREATE INDEX idx_onboarding_records_employee_id ON onboarding_records(employee_id);
CREATE INDEX idx_onboarding_records_status ON onboarding_records(status);
