-- 000229: how wide a role sees *projects*, separate from how wide it sees *people*.
--
-- roles.data_scope answers "whose people": all | department | own. It is also, today, the only answer to
-- "which projects" — every project query derives its reach from the employee set. That is wrong on both
-- sides: a delivery department manager sits under a BU but not in one, so `p.bu_id = ANY(dept ids)` is
-- always false for them, and a project manager who is not a manager sees nothing but the projects they
-- own. This column answers the project question on its own terms:
--
--   bu  -- the BUs the person answers for (their main department's first kind='bu' ancestor, plus the BUs
--          they lead), the projects they own, and the projects they manage
--   own -- only the projects they own or manage
--
-- Widest wins across a user's roles (every role counts: the column has no "all", so a role can only widen
-- the reach to what an admin ticked on it). Nothing changes today: every account with a narrow data_scope
-- holds `manager`, which is backfilled to 'bu'. The switch is here so that a role can narrow
-- projects to its own without also narrowing people, and so that widening it later is a form edit rather
-- than a code change. It is not the department/project decoupling itself — that would move projects.bu_id
-- off departments and change where "which BU am I" comes from.
--
-- Default 'own' is the fail-closed default for a hand-made role; the two system roles that mean "my
-- department and its projects" are widened below.
ALTER TABLE roles ADD COLUMN project_data_scope VARCHAR(16) NOT NULL DEFAULT 'own'
    CHECK (project_data_scope IN ('bu', 'own'));

UPDATE roles SET project_data_scope = 'bu' WHERE code IN ('manager', 'bu_leader');
