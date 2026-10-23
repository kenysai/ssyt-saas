-- 000200: a candidate that was turned into an employee points at that employee record.
-- No ON DELETE CASCADE: an employee is soft-deleted in this system; a hard delete (a purge script) must not
-- remove a candidate, so the link is dropped instead.
ALTER TABLE candidates
    ADD COLUMN employee_id INTEGER REFERENCES employees(id) ON DELETE SET NULL;

-- one candidate per employee, trashed candidates included (restoring one must not create a second claim)
CREATE UNIQUE INDEX uq_candidates_employee ON candidates (employee_id) WHERE employee_id IS NOT NULL;

-- the timeline may record the link: the event type is a closed list in a CHECK. The constraint is found by its
-- definition, not its (default) name; whoever adds an event type later must carry this list over.
DO $$
DECLARE
    c TEXT;
BEGIN
    FOR c IN SELECT conname FROM pg_constraint
             WHERE conrelid = 'candidate_timeline_events'::regclass AND contype = 'c'
               AND pg_get_constraintdef(oid) LIKE '%event_type%'
    LOOP
        EXECUTE format('ALTER TABLE candidate_timeline_events DROP CONSTRAINT %I', c);
    END LOOP;
END $$;

ALTER TABLE candidate_timeline_events ADD CONSTRAINT candidate_timeline_events_event_type_check
    CHECK (event_type IN (
        '候选人入库', '沟通备注', '状态变更', '面试已安排', '面试结果录入', '重新推荐到其他岗位', '稳定性评估更新',
        '目标职位变更', '移入回收站', '从回收站还原', '基础信息修改', 'Offer已发出', 'Offer已接受', 'Offer已拒绝',
        'Offer已撤回', '面试官反馈已提交', '笔试链接已发送', '笔试已交卷', '笔试已判卷', '加入储备人才库', '从储备库激活到岗位',
        '员工档案变更'));
