-- 000140: import batches of the historical resume library, and who may read what of it.
--
-- Until now resume_archive was a bare table (rows written by nobody, readable through the duplicate check by every
-- recruiter). A batch row now says where the rows came from (file, hash, who, when), how long they may be kept
-- (expires_at) and which of their columns are shown to every recruiter in a duplicate hint (public_fields).
-- The columns of the old system's file are free text, so the default is to show none of them: batches that exist
-- already are migrated as "no public columns" and an administrator opens the ones that should be shown.
CREATE TABLE resume_archive_batches (
    id VARCHAR(32) PRIMARY KEY,                         -- the same value as resume_archive.import_batch
    filename VARCHAR(255) NOT NULL DEFAULT '',
    file_sha256 CHAR(64),                               -- the same file imported twice would double every hint
    source_kind VARCHAR(8) NOT NULL DEFAULT 'xlsx' CHECK (source_kind IN ('xlsx', 'csv')),
    row_count INTEGER NOT NULL DEFAULT 0 CHECK (row_count >= 0),
    skipped_no_phone INTEGER NOT NULL DEFAULT 0 CHECK (skipped_no_phone >= 0),
    headers TEXT[] NOT NULL DEFAULT '{}',               -- every header seen in the file (the union over its sheets)
    public_fields TEXT[] NOT NULL DEFAULT '{}',         -- the columns every recruiter may see in a hint; none by default
    imported_by_user_id VARCHAR(64),                    -- no foreign key, like candidates (the mock administrator has no users row)
    imported_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ,                             -- NULL = kept for good
    CONSTRAINT chk_archive_batches_public_in_headers CHECK (public_fields <@ headers),
    CONSTRAINT chk_archive_batches_sizes CHECK (cardinality(headers) <= 60),
    CONSTRAINT chk_archive_batches_expiry CHECK (expires_at IS NULL OR expires_at > imported_at)
);
CREATE UNIQUE INDEX uq_archive_batches_sha ON resume_archive_batches (file_sha256) WHERE file_sha256 IS NOT NULL;
CREATE INDEX idx_archive_batches_expires ON resume_archive_batches (expires_at) WHERE expires_at IS NOT NULL;

-- Rows that exist: make sure data is an object, then give each batch id a batch row (no public columns, importer unknown).
UPDATE resume_archive SET data = '{}'::jsonb WHERE jsonb_typeof(data) <> 'object';
INSERT INTO resume_archive_batches (id, row_count, headers, imported_at)
SELECT a.import_batch, count(*),
       COALESCE((SELECT (array_agg(DISTINCT k))[1:60] FROM resume_archive x, jsonb_object_keys(x.data) k WHERE x.import_batch = a.import_batch), '{}'),
       min(a.created_at)
FROM resume_archive a GROUP BY a.import_batch;

ALTER TABLE resume_archive
    ADD CONSTRAINT chk_resume_archive_data CHECK (jsonb_typeof(data) = 'object'),
    ADD CONSTRAINT fk_resume_archive_batch FOREIGN KEY (import_batch) REFERENCES resume_archive_batches (id) ON DELETE CASCADE;

-- Reading the whole library is its own permission: whoever manages it (recruit:archive) keeps reading it, the
-- others (HR, HR director) are granted it by an administrator by hand, like the other recruit:* codes of 000045.
INSERT INTO permissions (code, name, resource, action, parent_code) VALUES
    ('recruit:archive-view', '查看历史简历库', 'recruit', 'archive-view', 'recruit:view');
INSERT INTO role_permissions (role_id, permission_id)
SELECT rp.role_id, np.id FROM role_permissions rp
JOIN permissions op ON op.id = rp.permission_id AND op.code = 'recruit:archive'
JOIN permissions np ON np.code = 'recruit:archive-view'
ON CONFLICT DO NOTHING;
INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r, permissions p WHERE r.code = 'admin' AND p.code = 'recruit:archive-view'
ON CONFLICT DO NOTHING;
