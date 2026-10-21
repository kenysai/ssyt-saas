-- 000120: the offers table as the public offer link needs it.
--   * the link token is stored as its SHA-256 only (a leaked database or backup cannot open links); the plaintext
--     column offer_token is dropped
--   * every offer has an issuing company, and its workplace (if any) belongs to that company
--   * states that make no sense are refused by the database: a token on a draft, a half-set token, more than 5 wrong
--     phone guesses, a decision time on an offer nobody decided, a signature on an offer that was not accepted
-- The table has no rows with a token or without a company yet (no endpoint wrote offers before this milestone); the
-- guard makes the migration fail clearly instead of losing links if that ever turns out to be wrong.

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM offers WHERE company_id IS NULL OR offer_token IS NOT NULL) THEN
        RAISE EXCEPTION '000120: offers has rows with a plaintext link token or without a company; resolve them first';
    END IF;
END $$;

ALTER TABLE offers DROP COLUMN offer_token;                                  -- its UNIQUE constraint goes with it
ALTER TABLE offers DROP CONSTRAINT offers_signature_data_check;

ALTER TABLE offers
    ALTER COLUMN company_id SET NOT NULL,
    ALTER COLUMN onboard_time SET DEFAULT '',                                -- no company's schedule is a default
    ADD COLUMN offer_token_hash BYTEA,                                       -- sha256(token); the token itself is never stored
    ADD COLUMN workplace_id INTEGER,
    ADD CONSTRAINT uq_offers_token_hash UNIQUE (offer_token_hash),
    ADD CONSTRAINT chk_offers_token_hash_len CHECK (offer_token_hash IS NULL OR octet_length(offer_token_hash) = 32),
    ADD CONSTRAINT fk_offers_workplace_company FOREIGN KEY (workplace_id, company_id) REFERENCES workplaces (id, company_id),
    ADD CONSTRAINT chk_offers_token_pair CHECK ((offer_token_hash IS NULL) = (offer_token_expiry IS NULL)),
    ADD CONSTRAINT chk_offers_token_sent CHECK (offer_token_hash IS NULL OR status <> '草稿'),
    ADD CONSTRAINT chk_offers_attempts_cap CHECK (phone_verify_attempts <= 5),
    ADD CONSTRAINT chk_offers_decided CHECK (candidate_decided_at IS NULL OR status IN ('已接受', '已拒绝')),
    -- the re-encoded PNG is at most 200 KB; as a base64 data URL that is about 273 KB
    ADD CONSTRAINT chk_offers_signature CHECK (signature_data IS NULL OR (status = '已接受'
        AND octet_length(signature_data) <= 300000 AND signature_data LIKE 'data:image/png;base64,%'));

-- the latest accepted offer of a candidate (the onboarding overview)
CREATE INDEX idx_offers_accepted_latest ON offers (candidate_id, id DESC) WHERE status = '已接受';
