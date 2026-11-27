-- 已作废: an offer the candidate had accepted, voided because the candidate was rejected (they never joined).
-- A status of its own rather than 已撤回 (HR pulling an offer nobody accepted yet), so the offer figures can still
-- tell a withdrawn offer from one that was accepted and then voided.
ALTER TABLE offers DROP CONSTRAINT offers_status_check;
ALTER TABLE offers ADD CONSTRAINT offers_status_check
    CHECK (status IN ('草稿', '已发出', '已接受', '已拒绝', '已过期', '已撤回', '已作废'));

-- A voided offer keeps what happened: the candidate's decision time and the signature stay on it.
ALTER TABLE offers DROP CONSTRAINT chk_offers_decided;
ALTER TABLE offers ADD CONSTRAINT chk_offers_decided
    CHECK (candidate_decided_at IS NULL OR status IN ('已接受', '已拒绝', '已作废'));

ALTER TABLE offers DROP CONSTRAINT chk_offers_signature;
ALTER TABLE offers ADD CONSTRAINT chk_offers_signature
    CHECK (signature_data IS NULL OR
           (status IN ('已接受', '已作废') AND octet_length(signature_data) <= 300000
            AND signature_data LIKE 'data:image/png;base64,%'));

-- The timeline event that records the voiding (written in the same transaction as the rejection).
ALTER TABLE candidate_timeline_events DROP CONSTRAINT candidate_timeline_events_event_type_check;
ALTER TABLE candidate_timeline_events ADD CONSTRAINT candidate_timeline_events_event_type_check
    CHECK (event_type IN (
        '候选人入库', '沟通备注', '状态变更', '面试已安排', '面试结果录入', '重新推荐到其他岗位',
        '稳定性评估更新', '目标职位变更', '移入回收站', '从回收站还原', '基础信息修改',
        'Offer已发出', 'Offer已接受', 'Offer已拒绝', 'Offer已撤回', 'Offer已作废',
        '面试官反馈已提交', '笔试链接已发送', '笔试已交卷', '笔试已判卷',
        '加入储备人才库', '从储备库激活到岗位', '员工档案变更'
    ));
