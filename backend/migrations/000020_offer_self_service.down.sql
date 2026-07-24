DROP INDEX IF EXISTS idx_offers_offer_token;

ALTER TABLE offers DROP COLUMN IF EXISTS decline_reason;
ALTER TABLE offers DROP COLUMN IF EXISTS candidate_note;
ALTER TABLE offers DROP COLUMN IF EXISTS signature_data;
ALTER TABLE offers DROP COLUMN IF EXISTS candidate_ip;
ALTER TABLE offers DROP COLUMN IF EXISTS candidate_decided_at;
ALTER TABLE offers DROP COLUMN IF EXISTS phone_verify_attempts;
ALTER TABLE offers DROP COLUMN IF EXISTS offer_token_expiry;
ALTER TABLE offers DROP COLUMN IF EXISTS offer_token;
