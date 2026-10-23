DELETE FROM candidate_timeline_events WHERE event_type = '员工档案变更'; -- the old CHECK would refuse them
ALTER TABLE candidate_timeline_events DROP CONSTRAINT candidate_timeline_events_event_type_check;
ALTER TABLE candidate_timeline_events ADD CONSTRAINT candidate_timeline_events_event_type_check
    CHECK (event_type IN (
        '候选人入库', '沟通备注', '状态变更', '面试已安排', '面试结果录入', '重新推荐到其他岗位', '稳定性评估更新',
        '目标职位变更', '移入回收站', '从回收站还原', '基础信息修改', 'Offer已发出', 'Offer已接受', 'Offer已拒绝',
        'Offer已撤回', '面试官反馈已提交', '笔试链接已发送', '笔试已交卷', '笔试已判卷', '加入储备人才库', '从储备库激活到岗位'));
DROP INDEX uq_candidates_employee;
ALTER TABLE candidates DROP COLUMN employee_id;
