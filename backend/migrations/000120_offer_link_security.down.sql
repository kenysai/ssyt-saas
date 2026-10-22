DROP INDEX IF EXISTS idx_offers_accepted_latest;

ALTER TABLE offers
    DROP CONSTRAINT chk_offers_signature,
    DROP CONSTRAINT chk_offers_decided,
    DROP CONSTRAINT chk_offers_attempts_cap,
    DROP CONSTRAINT chk_offers_token_sent,
    DROP CONSTRAINT chk_offers_token_pair,
    DROP CONSTRAINT fk_offers_workplace_company,
    DROP CONSTRAINT chk_offers_token_hash_len,
    DROP CONSTRAINT uq_offers_token_hash,
    DROP COLUMN workplace_id,
    DROP COLUMN offer_token_hash,
    ALTER COLUMN onboard_time SET DEFAULT '9:00-9:30',
    ALTER COLUMN company_id DROP NOT NULL;

ALTER TABLE offers
    ADD COLUMN offer_token VARCHAR(64) UNIQUE,
    ADD CONSTRAINT offers_signature_data_check CHECK (signature_data IS NULL OR octet_length(signature_data) <= 524288);
