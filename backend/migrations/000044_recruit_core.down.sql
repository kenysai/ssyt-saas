-- Drops the rims-bodao recruitment tables and recreates the EMPTY tables of the earlier partial recruitment
-- (000005, 000019-000023, 000028, 000030). Data is not restored.

DROP TABLE recruit_settings, recruit_report_insight_locks, recruit_report_insights, resume_archive, resume_import_tasks,
           written_exams, candidate_timeline_events, offers, interviews, candidates, job_vacancies, recruit_project_teams;

CREATE TABLE jobs (
    id SERIAL PRIMARY KEY,
    title VARCHAR(255) NOT NULL,
    code VARCHAR(50) UNIQUE,
    department_id INTEGER REFERENCES departments(id) ON DELETE SET NULL,
    location VARCHAR(255),
    employment_type VARCHAR(20) NOT NULL,
    status VARCHAR(20) DEFAULT 'draft',
    headcount INTEGER DEFAULT 1,
    filled_count INTEGER DEFAULT 0,
    min_salary DECIMAL(12, 2),
    max_salary DECIMAL(12, 2),
    currency VARCHAR(10) DEFAULT 'CNY',
    min_experience INTEGER,
    max_experience INTEGER,
    min_education VARCHAR(50),
    responsibilities TEXT,
    requirements TEXT,
    benefits TEXT,
    posted_at TIMESTAMP,
    closed_at TIMESTAMP,
    created_by INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP NULL,
    stability_template JSONB
);
CREATE INDEX idx_jobs_title ON jobs(title);
CREATE INDEX idx_jobs_code ON jobs(code);
CREATE INDEX idx_jobs_department_id ON jobs(department_id);
CREATE INDEX idx_jobs_status ON jobs(status);
CREATE INDEX idx_jobs_deleted_at ON jobs(deleted_at);
CREATE INDEX idx_jobs_created_at ON jobs(created_at DESC) WHERE deleted_at IS NULL;

CREATE TABLE candidates (
    id SERIAL PRIMARY KEY,
    name VARCHAR(255) NOT NULL,
    email VARCHAR(255),
    phone VARCHAR(50) NOT NULL,
    source VARCHAR(50) NOT NULL,
    source_detail TEXT,
    status VARCHAR(30) DEFAULT 'resume_uploaded',
    current_company VARCHAR(255),
    current_title VARCHAR(255),
    experience INTEGER,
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
    deleted_at TIMESTAMP NULL,
    ai_parsed_info JSONB,
    ai_match_score INTEGER,
    work_experience JSONB,
    project_experience JSONB,
    ai_education JSONB,
    skill_assessment JSONB,
    ai_mandatory_check JSONB,
    analysis_status VARCHAR(20) NOT NULL DEFAULT 'none',
    stability_qa JSONB,
    stability_risk_score DOUBLE PRECISION,
    stability_risk_confidence DOUBLE PRECISION,
    stability_risk_label TEXT,
    stability_risk_assessed_at TIMESTAMPTZ
);
CREATE INDEX idx_candidates_name ON candidates(name);
CREATE INDEX idx_candidates_email ON candidates(email);
CREATE INDEX idx_candidates_phone ON candidates(phone);
CREATE INDEX idx_candidates_status ON candidates(status);
CREATE INDEX idx_candidates_source ON candidates(source);
CREATE INDEX idx_candidates_deleted_at ON candidates(deleted_at);
CREATE INDEX idx_candidates_analysis_status ON candidates(analysis_status);
CREATE INDEX idx_candidates_created_at ON candidates(created_at DESC) WHERE deleted_at IS NULL;

CREATE TABLE candidate_track_logs (
    id SERIAL PRIMARY KEY,
    candidate_id INTEGER NOT NULL REFERENCES candidates(id) ON DELETE CASCADE,
    action VARCHAR(50) NOT NULL,
    from_stage VARCHAR(30),
    to_stage VARCHAR(30),
    note TEXT,
    operator_id INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_candidate_track_logs_candidate_id ON candidate_track_logs(candidate_id);
CREATE INDEX idx_candidate_track_logs_action ON candidate_track_logs(action);
CREATE INDEX idx_candidate_track_logs_created_at ON candidate_track_logs(created_at);

CREATE TABLE candidate_attachments (
    id SERIAL PRIMARY KEY,
    candidate_id INTEGER NOT NULL REFERENCES candidates(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    file_type VARCHAR(50),
    file_url VARCHAR(500),
    file_size INTEGER,
    uploaded_by INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    uploaded_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP NULL,
    storage_key VARCHAR(500)
);
CREATE INDEX idx_candidate_attachments_candidate_id ON candidate_attachments(candidate_id);
CREATE INDEX idx_candidate_attachments_deleted_at ON candidate_attachments(deleted_at);

CREATE TABLE applications (
    id SERIAL PRIMARY KEY,
    candidate_id INTEGER NOT NULL REFERENCES candidates(id) ON DELETE RESTRICT,
    job_id INTEGER NOT NULL REFERENCES jobs(id) ON DELETE RESTRICT,
    status VARCHAR(30) DEFAULT 'resume_uploaded',
    applied_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP NULL,
    UNIQUE(candidate_id, job_id)
);
CREATE INDEX idx_applications_candidate_id ON applications(candidate_id);
CREATE INDEX idx_applications_job_id ON applications(job_id);
CREATE INDEX idx_applications_status ON applications(status);
CREATE INDEX idx_applications_deleted_at ON applications(deleted_at);

CREATE TABLE interviews (
    id SERIAL PRIMARY KEY,
    application_id INTEGER NOT NULL REFERENCES applications(id) ON DELETE CASCADE,
    type VARCHAR(30) NOT NULL,
    round INTEGER DEFAULT 1,
    status VARCHAR(20) DEFAULT 'scheduled',
    scheduled_at TIMESTAMP,
    duration INTEGER,
    location VARCHAR(255),
    notes TEXT,
    feedback TEXT,
    rating INTEGER,
    recommendation VARCHAR(20),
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

CREATE TABLE interviewers (
    id SERIAL PRIMARY KEY,
    interview_id INTEGER NOT NULL REFERENCES interviews(id) ON DELETE CASCADE,
    employee_id INTEGER NOT NULL REFERENCES employees(id) ON DELETE RESTRICT,
    is_primary BOOLEAN DEFAULT false,
    feedback TEXT,
    rating INTEGER,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    feedback_token VARCHAR(64) UNIQUE,
    feedback_token_expiry TIMESTAMP,
    feedback_submitted_at TIMESTAMP,
    CONSTRAINT chk_interviewer_rating CHECK (rating IS NULL OR (rating >= 1 AND rating <= 5)),
    UNIQUE(interview_id, employee_id)
);
CREATE INDEX idx_interviewers_interview_id ON interviewers(interview_id);
CREATE INDEX idx_interviewers_employee_id ON interviewers(employee_id);
CREATE INDEX idx_interviewers_feedback_token ON interviewers(feedback_token);

CREATE TABLE offers (
    id SERIAL PRIMARY KEY,
    application_id INTEGER NOT NULL REFERENCES applications(id) ON DELETE RESTRICT,
    status VARCHAR(20) DEFAULT 'draft',
    position_title VARCHAR(255) NOT NULL,
    department_id INTEGER REFERENCES departments(id) ON DELETE SET NULL,
    salary DECIMAL(12, 2) NOT NULL,
    currency VARCHAR(10) DEFAULT 'CNY',
    salary_frequency VARCHAR(20) DEFAULT 'monthly',
    bonus DECIMAL(12, 2),
    start_date DATE,
    probation_months INTEGER DEFAULT 3,
    work_location VARCHAR(255),
    benefits TEXT,
    notes TEXT,
    wecom_approval_instance_id VARCHAR(100),
    sent_at TIMESTAMP,
    expires_at TIMESTAMP,
    responded_at TIMESTAMP,
    created_by INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP NULL,
    offer_token VARCHAR(64) UNIQUE,
    offer_token_expiry TIMESTAMP,
    phone_verify_attempts INTEGER NOT NULL DEFAULT 0,
    candidate_decided_at TIMESTAMP,
    candidate_ip VARCHAR(64),
    signature_data TEXT,
    candidate_note TEXT,
    decline_reason VARCHAR(255)
);
CREATE INDEX idx_offers_application_id ON offers(application_id);
CREATE INDEX idx_offers_status ON offers(status);
CREATE INDEX idx_offers_department_id ON offers(department_id);
CREATE INDEX idx_offers_wecom_approval ON offers(wecom_approval_instance_id);
CREATE INDEX idx_offers_deleted_at ON offers(deleted_at);
CREATE INDEX idx_offers_offer_token ON offers(offer_token);
CREATE INDEX idx_offers_created_at ON offers(created_at DESC) WHERE deleted_at IS NULL;

CREATE TABLE offer_email_logs (
    id SERIAL PRIMARY KEY,
    offer_id INTEGER NOT NULL REFERENCES offers(id) ON DELETE CASCADE,
    sent_to VARCHAR(255) NOT NULL,
    subject VARCHAR(255) NOT NULL,
    body_snapshot TEXT,
    sent_by INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    sent_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    send_status VARCHAR(20) DEFAULT 'pending',
    error_message TEXT
);
CREATE INDEX idx_offer_email_logs_offer_id ON offer_email_logs(offer_id);
CREATE INDEX idx_offer_email_logs_sent_at ON offer_email_logs(sent_at);

CREATE TABLE onboarding_records (
    id SERIAL PRIMARY KEY,
    candidate_id INTEGER NOT NULL REFERENCES candidates(id) ON DELETE RESTRICT,
    offer_id INTEGER NOT NULL REFERENCES offers(id) ON DELETE RESTRICT,
    status VARCHAR(20) DEFAULT 'pending',
    confirmed_by INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    confirmed_at TIMESTAMP,
    onboard_date DATE,
    employee_id INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    notes TEXT,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_onboarding_records_candidate_id ON onboarding_records(candidate_id);
CREATE INDEX idx_onboarding_records_offer_id ON onboarding_records(offer_id);
CREATE INDEX idx_onboarding_records_employee_id ON onboarding_records(employee_id);
CREATE INDEX idx_onboarding_records_status ON onboarding_records(status);

CREATE TABLE written_exams (
    id SERIAL PRIMARY KEY,
    candidate_id INTEGER NOT NULL REFERENCES candidates(id) ON DELETE CASCADE,
    job_id INTEGER REFERENCES jobs(id) ON DELETE SET NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'draft',
    difficulty VARCHAR(16) NOT NULL DEFAULT 'intermediate',
    questions JSONB,
    answers JSONB,
    access_token VARCHAR(64) UNIQUE,
    token_expiry TIMESTAMP,
    time_limit_seconds INTEGER NOT NULL DEFAULT 0,
    started_at TIMESTAMP,
    time_used_seconds INTEGER,
    auto_submitted BOOLEAN NOT NULL DEFAULT FALSE,
    switch_count INTEGER NOT NULL DEFAULT 0,
    paste_count INTEGER NOT NULL DEFAULT 0,
    fullscreen_exits INTEGER NOT NULL DEFAULT 0,
    integrity JSONB,
    total_score INTEGER,
    ai_recommendation VARCHAR(32),
    grade_result JSONB,
    sent_at TIMESTAMP,
    submitted_at TIMESTAMP,
    graded_at TIMESTAMP,
    created_by INTEGER REFERENCES employees(id) ON DELETE SET NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP NULL
);
CREATE INDEX idx_written_exams_candidate_id ON written_exams(candidate_id);
CREATE INDEX idx_written_exams_job_id ON written_exams(job_id);
CREATE INDEX idx_written_exams_status ON written_exams(status);
CREATE INDEX idx_written_exams_access_token ON written_exams(access_token);
CREATE INDEX idx_written_exams_deleted_at ON written_exams(deleted_at);
