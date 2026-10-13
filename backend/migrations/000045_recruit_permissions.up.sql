-- 000045: recruitment permissions and the "own" data scope.
--
-- hr:view / hr:edit are replaced by finer recruit:* codes. A role that held the old codes keeps the same reach:
--   hr:view -> recruit:view + recruit:report
--   hr:edit -> recruit:edit + recruit:offer + recruit:manage-jobs
-- Export, permanent delete, resume archive, settings and HR efficiency are new and must be granted by hand
-- (administrators hold everything).
--
-- Which candidates a role sees is roles.recruit_data_scope, separate from roles.data_scope (which employee,
-- project, allocation and asset code reads with `== "department"`; adding a value there would silently mean
-- "everything" in those modules):
--   all         every candidate
--   department  candidates entered by me or by someone in my departments (and their sub-departments)
--   own         only candidates entered by me
ALTER TABLE roles ADD COLUMN recruit_data_scope VARCHAR(20) NOT NULL DEFAULT 'all'
    CHECK (recruit_data_scope IN ('all', 'department', 'own'));

INSERT INTO permissions (code, name, resource, action, parent_code) VALUES
    ('recruit:view',        '查看招聘',         'recruit', 'view',        NULL),
    ('recruit:edit',        '编辑招聘数据',     'recruit', 'edit',        'recruit:view'),
    ('recruit:offer',       '管理 Offer',       'recruit', 'offer',       'recruit:view'),
    ('recruit:manage-jobs', '管理职位与项目组', 'recruit', 'manage-jobs', 'recruit:view'),
    ('recruit:export',      '导出候选人',       'recruit', 'export',      'recruit:view'),
    ('recruit:purge',       '永久删除候选人',   'recruit', 'purge',       'recruit:view'),
    ('recruit:archive',     '管理历史简历库',   'recruit', 'archive',     'recruit:view'),
    ('recruit:settings',    '招聘系统设置',     'recruit', 'settings',    'recruit:view'),
    ('recruit:report',      '查看招聘报表',     'recruit', 'report',      'recruit:view'),
    ('recruit:report-hr',   '查看 HR 人效',     'recruit', 'report-hr',   'recruit:view');

INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, np.id
FROM role_permissions rp
JOIN permissions op ON op.id = rp.permission_id AND op.code = 'hr:view'
JOIN permissions np ON np.code IN ('recruit:view', 'recruit:report')
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, np.id
FROM role_permissions rp
JOIN permissions op ON op.id = rp.permission_id AND op.code = 'hr:edit'
JOIN permissions np ON np.code IN ('recruit:edit', 'recruit:offer', 'recruit:manage-jobs')
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code = 'admin' AND p.resource = 'recruit'
ON CONFLICT DO NOTHING;

-- role_permissions rows go with the permission (ON DELETE CASCADE)
DELETE FROM permissions WHERE code IN ('hr:view', 'hr:edit');

-- HR staff see what they entered; the HR director sees everything and the efficiency report.
UPDATE roles SET recruit_data_scope = 'own' WHERE code = 'hr';

INSERT INTO roles (code, name, description, menu_codes, is_system, data_scope, recruit_data_scope)
SELECT 'hr_director', 'HR总监', 'HR director: all candidates, HR efficiency report', r.menu_codes, true, r.data_scope, 'all'
FROM roles r WHERE r.code = 'hr'
ON CONFLICT (code) DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT d.id, rp.permission_id
FROM roles d JOIN roles h ON h.code = 'hr' JOIN role_permissions rp ON rp.role_id = h.id
WHERE d.code = 'hr_director'
ON CONFLICT DO NOTHING;

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p
WHERE r.code = 'hr_director' AND p.code = 'recruit:report-hr'
ON CONFLICT DO NOTHING;
