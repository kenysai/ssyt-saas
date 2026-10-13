-- 000044: the recruitment tables of the rims-bodao port. The earlier partial recruitment (jobs / candidates /
-- applications / interviews ...) was never used in production and is dropped, not migrated.
--
-- Conventions: states are stored as the Chinese values the product shows (the funnel compares them as strings);
-- every "user reference" column is VARCHAR(64) without a foreign key (the development mock administrator
-- `dev_user` has no users row; the precedent is invoices.created_by); times are TIMESTAMPTZ (UTC).

-- No CASCADE: if anything else still depends on these tables the migration must fail.
DROP TABLE onboarding_records, offer_email_logs, offers, interviewers, interviews,
           written_exams, candidate_attachments, candidate_track_logs, applications, candidates, jobs;

-- ---------------------------------------------------------------- project teams and vacancies

CREATE TABLE recruit_project_teams (
    id SERIAL PRIMARY KEY,
    name VARCHAR(64) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    stability_template JSONB NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(stability_template) = 'array'),
    project_id INTEGER REFERENCES projects(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_recruit_project_teams_name UNIQUE (name),
    CONSTRAINT chk_recruit_project_teams_name CHECK (btrim(name) <> '')
);
CREATE INDEX idx_recruit_project_teams_project ON recruit_project_teams(project_id) WHERE project_id IS NOT NULL;

CREATE TABLE job_vacancies (
    id SERIAL PRIMARY KEY,
    title VARCHAR(128) NOT NULL CHECK (btrim(title) <> ''),
    department VARCHAR(64) NOT NULL DEFAULT '',
    project_team_id INTEGER NOT NULL REFERENCES recruit_project_teams(id) ON DELETE RESTRICT,
    base_location VARCHAR(64) NOT NULL DEFAULT '',
    job_description TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT '招聘中' CHECK (status IN ('招聘中', '已结束')),
    headcount INTEGER NOT NULL DEFAULT 1 CHECK (headcount >= 1),
    salary_min INTEGER CHECK (salary_min >= 0),   -- K per month
    salary_max INTEGER CHECK (salary_max >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_job_vacancies_salary CHECK (salary_min IS NULL OR salary_max IS NULL OR salary_min <= salary_max)
);
CREATE INDEX idx_job_vacancies_team ON job_vacancies(project_team_id);
CREATE INDEX idx_job_vacancies_status ON job_vacancies(status);

-- ---------------------------------------------------------------- candidates

CREATE TABLE candidates (
    id SERIAL PRIMARY KEY,
    name VARCHAR(64) NOT NULL CHECK (btrim(name) <> ''),
    phone VARCHAR(32) NOT NULL CHECK (btrim(phone) <> ''),          -- '未识别' is the placeholder
    email VARCHAR(128),
    current_status TEXT NOT NULL DEFAULT '待审'
        CHECK (current_status IN ('待审', '待约面', '面试中', '待录用', '待入职', '已入职', '淘汰')),
    base_city VARCHAR(64) NOT NULL DEFAULT '未知',
    job_id INTEGER REFERENCES job_vacancies(id) ON DELETE RESTRICT,
    resume_file_key VARCHAR(255),
    resume_text TEXT NOT NULL DEFAULT '',
    ai_parsed_info JSONB NOT NULL DEFAULT '{}',
    ai_match_score INTEGER NOT NULL DEFAULT 0 CHECK (ai_match_score BETWEEN 0 AND 100),
    work_experience JSONB NOT NULL DEFAULT '[]',
    project_experience JSONB NOT NULL DEFAULT '[]',
    analysis_status VARCHAR(16) NOT NULL DEFAULT 'none'
        CHECK (analysis_status IN ('none', 'analyzing', 'done', 'failed')),
    education JSONB NOT NULL DEFAULT '{}',
    skill_assessment JSONB NOT NULL DEFAULT '[]',
    interview_question_bank JSONB NOT NULL DEFAULT '[]',
    ai_mandatory_check JSONB NOT NULL DEFAULT '{}',
    age INTEGER CHECK (age >= 0),
    expected_salary VARCHAR(64) NOT NULL DEFAULT '',
    years_of_experience INTEGER CHECK (years_of_experience >= 0),
    source VARCHAR(32) NOT NULL DEFAULT '',
    stability_assessment TEXT NOT NULL DEFAULT '',
    stability_qa JSONB NOT NULL DEFAULT '[]',
    rejection_reason VARCHAR(64),
    rejection_note TEXT,
    rejected_at TIMESTAMPTZ,
    rejected_by_user_id VARCHAR(64),
    candidate_scope VARCHAR(16) NOT NULL DEFAULT 'pipeline' CHECK (candidate_scope IN ('pipeline', 'pool')),
    reserve_reason VARCHAR(64),
    reserve_direction VARCHAR(32),
    reserve_tags JSONB NOT NULL DEFAULT '[]',
    reserve_note TEXT,
    reserved_at TIMESTAMPTZ,
    reserved_by_user_id VARCHAR(64),
    created_by_user_id VARCHAR(64),                                 -- owner for the "own" data scope; never changes
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at TIMESTAMPTZ,
    -- rejected <=> has a rejection reason
    CONSTRAINT chk_candidates_rejection CHECK ((current_status = '淘汰') = (rejection_reason IS NOT NULL)),
    -- in the talent pool <=> has reserved_at; pool people hang on no vacancy
    CONSTRAINT chk_candidates_pool CHECK ((candidate_scope = 'pool') = (reserved_at IS NOT NULL)),
    CONSTRAINT chk_candidates_pool_no_job CHECK (candidate_scope = 'pipeline' OR job_id IS NULL)
);
-- one live candidate per real phone number (pool included)
CREATE UNIQUE INDEX uq_candidates_active_phone ON candidates (phone) WHERE deleted_at IS NULL AND phone <> '未识别';
CREATE INDEX idx_candidates_status_pipeline ON candidates (current_status) WHERE deleted_at IS NULL AND candidate_scope = 'pipeline';
CREATE INDEX idx_candidates_job ON candidates (job_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_candidates_creator ON candidates (created_by_user_id, created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_candidates_created_at ON candidates (created_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_candidates_pool_reserved ON candidates (reserved_at DESC) WHERE deleted_at IS NULL AND candidate_scope = 'pool';
CREATE INDEX idx_candidates_trash ON candidates (deleted_at DESC) WHERE deleted_at IS NOT NULL;
CREATE INDEX idx_candidates_analyzing ON candidates (created_at) WHERE analysis_status = 'analyzing';
CREATE INDEX idx_candidates_reserve_tags ON candidates USING GIN (reserve_tags jsonb_path_ops);

-- ---------------------------------------------------------------- interviews, offers, exams

CREATE TABLE interviews (
    id SERIAL PRIMARY KEY,
    candidate_id INTEGER NOT NULL REFERENCES candidates(id) ON DELETE CASCADE,
    round_number INTEGER NOT NULL DEFAULT 1 CHECK (round_number >= 1),
    appointment_time TIMESTAMPTZ NOT NULL,
    interviewer_name VARCHAR(64) NOT NULL,
    interviewer_user_id VARCHAR(64),
    result TEXT NOT NULL DEFAULT '待面试' CHECK (result IN ('待面试', '通过', '未通过', '爽约', '待定')),
    job_id INTEGER REFERENCES job_vacancies(id) ON DELETE RESTRICT,
    meeting_link VARCHAR(512),
    meeting_platform VARCHAR(32),
    technical_feedback TEXT NOT NULL DEFAULT '',
    feedback_token VARCHAR(64) UNIQUE,
    feedback_token_expiry TIMESTAMPTZ,
    feedback_submitted_at TIMESTAMPTZ,
    recorded_by_user_id VARCHAR(64) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_interviews_candidate ON interviews (candidate_id, round_number);
CREATE INDEX idx_interviews_time ON interviews (appointment_time);
CREATE INDEX idx_interviews_pending ON interviews (appointment_time) WHERE result = '待面试';

CREATE TABLE offers (
    id SERIAL PRIMARY KEY,
    candidate_id INTEGER NOT NULL REFERENCES candidates(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT '草稿' CHECK (status IN ('草稿', '已发出', '已接受', '已拒绝', '已过期', '已撤回')),
    position VARCHAR(128) NOT NULL DEFAULT '',
    base VARCHAR(64) NOT NULL DEFAULT '',
    company_name VARCHAR(128) NOT NULL DEFAULT '',
    company_id INTEGER REFERENCES companies(id) ON DELETE RESTRICT,
    company_snapshot JSONB,
    work_hours VARCHAR(256) NOT NULL DEFAULT '',
    salary_text VARCHAR(128) NOT NULL DEFAULT '',
    salary_value INTEGER CHECK (salary_value >= 0),                  -- yuan per month
    salary_structure TEXT NOT NULL DEFAULT '',
    probation_months INTEGER NOT NULL DEFAULT 3 CHECK (probation_months BETWEEN 0 AND 12),
    probation_salary_rate INTEGER NOT NULL DEFAULT 80 CHECK (probation_salary_rate BETWEEN 1 AND 100),
    social_insurance_note TEXT NOT NULL DEFAULT '',
    benefits TEXT NOT NULL DEFAULT '',
    onboard_date DATE,
    work_location VARCHAR(512) NOT NULL DEFAULT '',
    notes TEXT,
    contract_years INTEGER NOT NULL DEFAULT 3 CHECK (contract_years BETWEEN 1 AND 10),
    onboard_time VARCHAR(64) NOT NULL DEFAULT '9:00-9:30',
    rejection_reason VARCHAR(64),
    rejection_note TEXT,
    offer_token VARCHAR(64) UNIQUE,
    offer_token_expiry TIMESTAMPTZ,
    phone_verify_attempts INTEGER NOT NULL DEFAULT 0 CHECK (phone_verify_attempts >= 0),
    candidate_decided_at TIMESTAMPTZ,
    candidate_ip VARCHAR(64),
    signature_data TEXT CHECK (signature_data IS NULL OR octet_length(signature_data) <= 524288),
    candidate_note TEXT,
    created_by_user_id VARCHAR(64) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_offers_snapshot CHECK (status NOT IN ('已发出', '已接受', '已拒绝', '已过期') OR company_snapshot IS NOT NULL)
);
CREATE INDEX idx_offers_candidate ON offers (candidate_id);
CREATE INDEX idx_offers_status ON offers (status);
CREATE INDEX idx_offers_company ON offers (company_id);

CREATE TABLE candidate_timeline_events (
    id SERIAL PRIMARY KEY,
    candidate_id INTEGER NOT NULL REFERENCES candidates(id) ON DELETE CASCADE,
    event_type TEXT NOT NULL CHECK (event_type IN (
        '候选人入库', '沟通备注', '状态变更', '面试已安排', '面试结果录入', '重新推荐到其他岗位', '稳定性评估更新',
        '目标职位变更', '移入回收站', '从回收站还原', '基础信息修改', 'Offer已发出', 'Offer已接受', 'Offer已拒绝',
        'Offer已撤回', '面试官反馈已提交', '笔试链接已发送', '笔试已交卷', '笔试已判卷', '加入储备人才库', '从储备库激活到岗位')),
    content TEXT,
    from_value VARCHAR(64),
    to_value VARCHAR(64),
    operator_user_id VARCHAR(64),                    -- NULL = the system or a public link
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_timeline_candidate ON candidate_timeline_events (candidate_id, created_at DESC, id DESC);
CREATE INDEX idx_timeline_type_to ON candidate_timeline_events (event_type, to_value, created_at);

CREATE TABLE written_exams (
    id SERIAL PRIMARY KEY,
    candidate_id INTEGER NOT NULL REFERENCES candidates(id) ON DELETE CASCADE,
    job_id INTEGER REFERENCES job_vacancies(id) ON DELETE RESTRICT,
    status VARCHAR(16) NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'sent', 'submitted', 'graded')),
    difficulty TEXT NOT NULL DEFAULT '中级' CHECK (difficulty IN ('初级', '中级', '高级')),
    questions JSONB NOT NULL,
    answers JSONB NOT NULL DEFAULT '{}',
    access_token VARCHAR(64) UNIQUE,
    token_expiry TIMESTAMPTZ,
    time_limit_seconds INTEGER NOT NULL DEFAULT 0 CHECK (time_limit_seconds >= 0),
    started_at TIMESTAMPTZ,
    time_used_seconds INTEGER,
    auto_submitted BOOLEAN NOT NULL DEFAULT FALSE,
    switch_count INTEGER NOT NULL DEFAULT 0,
    paste_count INTEGER NOT NULL DEFAULT 0,
    fullscreen_exits INTEGER NOT NULL DEFAULT 0,
    integrity JSONB NOT NULL DEFAULT '{}',
    total_score INTEGER,
    ai_recommendation VARCHAR(32) CHECK (ai_recommendation IN ('推荐进面', '谨慎', '不建议')),
    grade_result JSONB,
    sent_at TIMESTAMPTZ,
    submitted_at TIMESTAMPTZ,
    graded_at TIMESTAMPTZ,
    created_by_user_id VARCHAR(64) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_written_exams_candidate ON written_exams (candidate_id);
CREATE INDEX idx_written_exams_status ON written_exams (status);

-- ---------------------------------------------------------------- the rest (used by later milestones)

CREATE TABLE resume_import_tasks (
    task_id VARCHAR(32) PRIMARY KEY,
    status VARCHAR(16) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'running', 'done', 'error')),
    total INTEGER NOT NULL DEFAULT 0,
    done INTEGER NOT NULL DEFAULT 0,
    success_count INTEGER NOT NULL DEFAULT 0,
    dup_count INTEGER NOT NULL DEFAULT 0,
    fail_count INTEGER NOT NULL DEFAULT 0,
    current_file VARCHAR(255),
    logs JSONB NOT NULL DEFAULT '[]',
    results JSONB NOT NULL DEFAULT '[]',
    operator_user_id VARCHAR(64) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_resume_import_tasks_created ON resume_import_tasks (created_at);

CREATE TABLE resume_archive (
    id SERIAL PRIMARY KEY,
    phone_norm VARCHAR(32) NOT NULL,
    phone_raw VARCHAR(64),
    name VARCHAR(64),
    source_sheet VARCHAR(32),
    data JSONB NOT NULL,
    import_batch VARCHAR(32) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_resume_archive_phone ON resume_archive (phone_norm);
CREATE INDEX idx_resume_archive_name ON resume_archive (name);
CREATE INDEX idx_resume_archive_batch ON resume_archive (import_batch);

CREATE TABLE recruit_report_insights (
    id SERIAL PRIMARY KEY,
    period VARCHAR(16) NOT NULL CHECK (period IN ('weekly', 'monthly')),
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    version INTEGER NOT NULL,
    summary TEXT NOT NULL,
    used_ai BOOLEAN NOT NULL,
    source_kind VARCHAR(24) NOT NULL CHECK (source_kind IN ('ai', 'local_fallback')),
    model_name VARCHAR(128),
    context_snapshot JSONB NOT NULL,
    context_hash VARCHAR(64) NOT NULL,
    config_hash VARCHAR(64) NOT NULL,
    generated_by_user_id VARCHAR(64),
    generated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    current_slot INTEGER CHECK (current_slot = 1),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (period, start_date, end_date, version),
    UNIQUE (period, start_date, end_date, current_slot)      -- NULLs never clash: at most one current row
);
CREATE INDEX idx_recruit_report_insights_lookup
    ON recruit_report_insights (period, start_date, end_date, context_hash, config_hash);

CREATE TABLE recruit_report_insight_locks (
    period VARCHAR(16) NOT NULL,
    start_date DATE NOT NULL,
    end_date DATE NOT NULL,
    owner_token VARCHAR(36) NOT NULL,
    reason VARCHAR(16) NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (period, start_date, end_date)
);

CREATE TABLE recruit_settings (
    key VARCHAR(64) PRIMARY KEY,
    value TEXT NOT NULL,
    updated_by_user_id VARCHAR(64),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
