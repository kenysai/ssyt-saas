-- Phase 3 of rims-bodao AI recruitment migration: candidate self-service
-- offer accept/decline via a public token link (no login required).

ALTER TABLE offers ADD COLUMN offer_token VARCHAR(64) UNIQUE;
ALTER TABLE offers ADD COLUMN offer_token_expiry TIMESTAMP;
ALTER TABLE offers ADD COLUMN phone_verify_attempts INTEGER NOT NULL DEFAULT 0;
ALTER TABLE offers ADD COLUMN candidate_decided_at TIMESTAMP;
ALTER TABLE offers ADD COLUMN candidate_ip VARCHAR(64);
ALTER TABLE offers ADD COLUMN signature_data TEXT;
ALTER TABLE offers ADD COLUMN candidate_note TEXT;
ALTER TABLE offers ADD COLUMN decline_reason VARCHAR(255);

CREATE INDEX idx_offers_offer_token ON offers(offer_token);

COMMENT ON COLUMN offers.offer_token IS '候选人自助确认链接 token（免登录访问 /api/public/offer-link/:token/*）';
COMMENT ON COLUMN offers.offer_token_expiry IS 'token 过期时间，生成时设为 7 天后';
COMMENT ON COLUMN offers.phone_verify_attempts IS '手机号中间4位验证失败次数，达到 5 次后拒绝继续验证，需 HR 重新生成链接';
COMMENT ON COLUMN offers.candidate_decided_at IS '候选人自助接受/拒绝的时间';
COMMENT ON COLUMN offers.candidate_ip IS '候选人自助操作时的来源 IP，用于审计';
COMMENT ON COLUMN offers.signature_data IS '候选人接受 Offer 时提交的电子签名（base64 PNG data URL）';
COMMENT ON COLUMN offers.candidate_note IS '候选人拒绝 Offer 时填写的备注';
COMMENT ON COLUMN offers.decline_reason IS '候选人拒绝 Offer 时选择的原因';
