-- Phase 6 of rims-bodao AI recruitment migration: candidate stability
-- (job-hopping risk) phone assessment. Template is per-job (jobs table) since
-- DGT has no equivalent of rims-bodao's ProjectTeam grouping entity; answers
-- are per-candidate, filled in by HR after a phone call.

ALTER TABLE jobs ADD COLUMN stability_template JSONB;
ALTER TABLE candidates ADD COLUMN stability_qa JSONB;

COMMENT ON COLUMN jobs.stability_template IS '稳定性评估问题模板，HR 电话沟通候选人时逐条提问：["问题1","问题2",...]';
COMMENT ON COLUMN candidates.stability_qa IS '稳定性评估问答记录，模板来自候选人当前投递岗位的 jobs.stability_template：[{"question":"...","answer":"..."}]';
