-- the pseudo column 来源表 (the sheet a record came from) can be made public like a header
ALTER TABLE resume_archive_batches DROP CONSTRAINT chk_archive_batches_public_in_headers;
ALTER TABLE resume_archive_batches ADD CONSTRAINT chk_archive_batches_public_in_headers CHECK (public_fields <@ (headers || ARRAY['来源表']::text[]));
