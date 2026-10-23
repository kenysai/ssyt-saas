-- Going down loses who imported each batch, its public columns and its retention (the rows stay).
DELETE FROM permissions WHERE code = 'recruit:archive-view';   -- role_permissions go with it (ON DELETE CASCADE)
ALTER TABLE resume_archive DROP CONSTRAINT fk_resume_archive_batch, DROP CONSTRAINT chk_resume_archive_data;
DROP TABLE resume_archive_batches;
