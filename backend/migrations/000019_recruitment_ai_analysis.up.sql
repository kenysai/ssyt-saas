-- Phase 1 of rims-bodao AI recruitment migration: candidate resume AI analysis fields.
-- See doc/ai/... migration plan (rims-bodao-migration memory) for context.

ALTER TABLE candidates ADD COLUMN ai_parsed_info JSONB;
ALTER TABLE candidates ADD COLUMN ai_match_score INTEGER;
ALTER TABLE candidates ADD COLUMN work_experience JSONB;
ALTER TABLE candidates ADD COLUMN project_experience JSONB;
ALTER TABLE candidates ADD COLUMN ai_education JSONB;
ALTER TABLE candidates ADD COLUMN skill_assessment JSONB;
ALTER TABLE candidates ADD COLUMN ai_mandatory_check JSONB;
ALTER TABLE candidates ADD COLUMN analysis_status VARCHAR(20) NOT NULL DEFAULT 'none';
-- none = never analyzed | analyzing = background analysis in progress
-- | done = analysis complete | failed = analysis errored, can retry

CREATE INDEX idx_candidates_analysis_status ON candidates(analysis_status);

COMMENT ON COLUMN candidates.ai_parsed_info IS 'AI 简历评分结果：{total_score, dimensions:{tech_match,background_match,stability_match}, core_advantages, risk_warnings, interview_suggestions}';
COMMENT ON COLUMN candidates.ai_match_score IS 'AI 综合匹配度 0-100，冗余自 ai_parsed_info.total_score 便于列表排序/筛选';
COMMENT ON COLUMN candidates.work_experience IS 'AI 结构化解析的工作经历：[{company,title,start_date,end_date,description}]';
COMMENT ON COLUMN candidates.project_experience IS 'AI 结构化解析的项目经历：[{name,role,description}]';
COMMENT ON COLUMN candidates.ai_education IS 'AI 结构化解析的学历信息：{highest_degree,fulltime_degree,bachelor_path,raw}';
COMMENT ON COLUMN candidates.skill_assessment IS 'AI 技能等级评估：[{skill,level}]';
COMMENT ON COLUMN candidates.ai_mandatory_check IS 'AI 岗位必备条件判定：{passed,items:[{requirement,met,evidence}],summary}';
COMMENT ON COLUMN candidates.analysis_status IS '简历 AI 分析状态：none/analyzing/done/failed';

-- Candidate attachments: file_url currently holds a placeholder path; add a
-- storage_key column that maps to the real internal/infra/storage key. Keep
-- file_url for backward compatibility with any existing callers, but new
-- writes should populate storage_key.
ALTER TABLE candidate_attachments ADD COLUMN storage_key VARCHAR(500);
COMMENT ON COLUMN candidate_attachments.storage_key IS '文件在 internal/infra/storage 中的存储 key，用于真实下载/删除；file_url 为对外展示路径';
