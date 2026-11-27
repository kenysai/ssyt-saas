-- Back to the six statuses. A voided offer goes back to 已接受: it is the only status the narrowed constraints
-- allow a signature and a decision time on, and the voiding had no effect on the offer itself.
UPDATE offers SET status = '已接受' WHERE status = '已作废';
UPDATE candidate_timeline_events SET event_type = 'Offer已撤回' WHERE event_type = 'Offer已作废';

ALTER TABLE offers DROP CONSTRAINT offers_status_check;
ALTER TABLE offers ADD CONSTRAINT offers_status_check
    CHECK (status IN ('草稿', '已发出', '已接受', '已拒绝', '已过期', '已撤回'));

ALTER TABLE offers DROP CONSTRAINT chk_offers_decided;
ALTER TABLE offers ADD CONSTRAINT chk_offers_decided
    CHECK (candidate_decided_at IS NULL OR status IN ('已接受', '已拒绝'));

ALTER TABLE offers DROP CONSTRAINT chk_offers_signature;
ALTER TABLE offers ADD CONSTRAINT chk_offers_signature
    CHECK (signature_data IS NULL OR
           (status = '已接受' AND octet_length(signature_data) <= 300000
            AND signature_data LIKE 'data:image/png;base64,%'));

ALTER TABLE candidate_timeline_events DROP CONSTRAINT candidate_timeline_events_event_type_check;
ALTER TABLE candidate_timeline_events ADD CONSTRAINT candidate_timeline_events_event_type_check
    CHECK (event_type IN (
        '候选人入库', '沟通备注', '状态变更', '面试已安排', '面试结果录入', '重新推荐到其他岗位',
        '稳定性评估更新', '目标职位变更', '移入回收站', '从回收站还原', '基础信息修改',
        'Offer已发出', 'Offer已接受', 'Offer已拒绝', 'Offer已撤回',
        '面试官反馈已提交', '笔试链接已发送', '笔试已交卷', '笔试已判卷',
        '加入储备人才库', '从储备库激活到岗位', '员工档案变更'
    ));
