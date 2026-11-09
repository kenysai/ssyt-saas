-- A project member can be marked as its TL: one per 岗位, which is why it is a flag on the assignment and
-- not a role string. The member list sorts the TL of a 岗位 to the top of that 岗位.
ALTER TABLE project_assignments ADD COLUMN IF NOT EXISTS is_tl BOOLEAN NOT NULL DEFAULT FALSE;
