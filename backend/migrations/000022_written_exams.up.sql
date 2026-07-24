-- Phase 5 of rims-bodao AI recruitment migration: AI written exam module.
-- New top-level table (own migration, own module `internal/modules/exam`)
-- referencing candidates/jobs/employees owned by other modules, same
-- cross-module FK convention as candidate_attachments.uploaded_by -> employees.

CREATE TABLE written_exams (
    id SERIAL PRIMARY KEY,
    candidate_id INTEGER NOT NULL REFERENCES candidates(id) ON DELETE CASCADE,
    job_id INTEGER REFERENCES jobs(id) ON DELETE SET NULL,

    status VARCHAR(16) NOT NULL DEFAULT 'draft', -- draft, sent, submitted, graded, expired, void
    difficulty VARCHAR(16) NOT NULL DEFAULT 'intermediate', -- junior, intermediate, senior

    -- {duration_minutes, total_score, questions:[{id,type,dimension,question,options?,answer?,scoring_points?,language?,score}]}
    questions JSONB,
    -- candidate answers keyed by question id: {"1":"A","2":["A","C"],"3":"text...","4":"code..."}
    answers JSONB,

    access_token VARCHAR(64) UNIQUE,
    token_expiry TIMESTAMP,

    time_limit_seconds INTEGER NOT NULL DEFAULT 0, -- 0 = unlimited
    started_at TIMESTAMP, -- set on first candidate view; client-reported timer anchor, not server-enforced
    time_used_seconds INTEGER,
    auto_submitted BOOLEAN NOT NULL DEFAULT FALSE,

    -- anti-cheat signals: client-reported only, no server-side cross-check
    -- against started_at/time_limit_seconds (known limitation, ported as-is
    -- from rims-bodao rather than hardened - see migration plan memory)
    switch_count INTEGER NOT NULL DEFAULT 0,
    paste_count INTEGER NOT NULL DEFAULT 0,
    fullscreen_exits INTEGER NOT NULL DEFAULT 0,
    integrity JSONB, -- {"pastes":[{q,len}], "switch_seconds":N}

    total_score INTEGER,
    ai_recommendation VARCHAR(32), -- 推荐进面/谨慎/不建议
    -- {total_score, dimension_scores:{dim:{got,full}}, per_question:[{id,got,full,comment}],
    --  overall_comment, strengths, weaknesses, recommendation, interview_followups}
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

COMMENT ON COLUMN written_exams.status IS '笔试状态：draft(已出题待发送)/sent(已发送待作答)/submitted(已交卷待判卷)/graded(已判卷)/expired(已过期)/void(已作废)';
COMMENT ON COLUMN written_exams.started_at IS '候选人首次打开作答页时间，作为计时起点；超时自动交卷由前端触发，服务端不做强制校验';
COMMENT ON COLUMN written_exams.switch_count IS '切屏次数，候选人端 JS 上报，服务端不做交叉验证';
