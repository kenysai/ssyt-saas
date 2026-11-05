-- 000224: 招聘是团队工作，候选人池对外共享。
--
-- 000045 把种子角色 hr 设成 recruit_data_scope='own'：每个 HR 只看自己录入的候选人。落到日常就是同一批同事
-- 互相看不见对方的候选人——看板少人、面试日历少场次，录到重复手机号时 409 也只能说"已被占用"，说不出是谁。
-- 候选人由谁录入是记录，不是可见范围：持有 recruit:* 权限的人看同一个池子、同一块看板、同一份日历。
--
-- recruit_data_scope 这个开关保留：将来若某个角色确实要与别人隔离，管理员在「角色管理」里把它设回
-- department / own 即可，不需要再改代码。
UPDATE roles SET recruit_data_scope = 'all' WHERE recruit_data_scope <> 'all';
