-- Stores the TypeSafe (System One) job-hopping risk judgment computed from a
-- candidate's stability_qa phone-assessment answers (see 000023). This is a
-- calibrated Score answer, distinct from the free-text stability_qa input.

ALTER TABLE candidates ADD COLUMN stability_risk_score DOUBLE PRECISION;
ALTER TABLE candidates ADD COLUMN stability_risk_confidence DOUBLE PRECISION;
ALTER TABLE candidates ADD COLUMN stability_risk_label TEXT;
ALTER TABLE candidates ADD COLUMN stability_risk_assessed_at TIMESTAMPTZ;

COMMENT ON COLUMN candidates.stability_risk_score IS 'TypeSafe Score 判断结果：候选人跳槽风险在有序等级上的位置（可介于两级之间），基于 stability_qa 计算';
COMMENT ON COLUMN candidates.stability_risk_confidence IS 'TypeSafe 返回的置信度（0-1），基于各等级概率分布的集中程度';
COMMENT ON COLUMN candidates.stability_risk_label IS '离 stability_risk_score 最近的风险等级描述，供列表/详情页直接展示';
COMMENT ON COLUMN candidates.stability_risk_assessed_at IS '最近一次稳定性风险评估时间';
