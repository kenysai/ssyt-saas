UPDATE resume_archive_batches SET public_fields = array_remove(public_fields, '来源表') WHERE NOT (public_fields <@ headers);
ALTER TABLE resume_archive_batches DROP CONSTRAINT chk_archive_batches_public_in_headers;
ALTER TABLE resume_archive_batches ADD CONSTRAINT chk_archive_batches_public_in_headers CHECK (public_fields <@ headers);
