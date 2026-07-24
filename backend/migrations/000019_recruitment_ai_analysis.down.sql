ALTER TABLE candidate_attachments DROP COLUMN IF EXISTS storage_key;

DROP INDEX IF EXISTS idx_candidates_analysis_status;
ALTER TABLE candidates DROP COLUMN IF EXISTS analysis_status;
ALTER TABLE candidates DROP COLUMN IF EXISTS ai_mandatory_check;
ALTER TABLE candidates DROP COLUMN IF EXISTS skill_assessment;
ALTER TABLE candidates DROP COLUMN IF EXISTS ai_education;
ALTER TABLE candidates DROP COLUMN IF EXISTS project_experience;
ALTER TABLE candidates DROP COLUMN IF EXISTS work_experience;
ALTER TABLE candidates DROP COLUMN IF EXISTS ai_match_score;
ALTER TABLE candidates DROP COLUMN IF EXISTS ai_parsed_info;
