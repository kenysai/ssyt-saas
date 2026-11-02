-- Internal staff (admin/HR/finance, management, self-developed R&D) do not take part in
-- client project input evaluation. The flag is explicit so reports never have to guess from
-- department or position strings.
ALTER TABLE employees ADD COLUMN IF NOT EXISTS is_project_resource BOOLEAN NOT NULL DEFAULT TRUE;

UPDATE employees
SET is_project_resource = FALSE
WHERE employee_no IN (
    'SS10562', -- 何欢
    'SS10252', -- 刘龙婷
    'SS10563', -- 朱小艳
    'JJ10114', -- 殷佳媛
    'JJ10053', -- 王瑶
    'JJ10001', -- 穆晶晶
    'SS10350', -- 胡永蝶
    'SS10500', -- 魏姝妹
    'SS10265', -- 朱鸿卿
    'SS10555', -- 胥保军
    'SS10556', -- 董惠文
    'SS10557'  -- 侯宇光
);
