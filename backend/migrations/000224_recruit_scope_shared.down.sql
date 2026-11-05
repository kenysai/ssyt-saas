-- 000224 down: 恢复 000045 的种子状态（hr 只看自己录入的候选人）。
-- 000224 up 把各角色的 recruit_data_scope 统一改成了 all；其他角色原本就是 all，回滚只需要把 hr 改回 own。
UPDATE roles SET recruit_data_scope = 'own' WHERE code = 'hr';
