-- The fields WeCom no longer returns (phone, email, gender, telephone) cannot be read back, so the outbound preview
-- could never tell whether it had already written them: every linked employee stayed "to update" forever, and a real
-- change to one of them was buried in that noise. The fingerprint is a hash of those local values as of the last push;
-- while the local values still hash to it, the preview does not propose them again. A changed value hashes differently
-- and is proposed as before.
ALTER TABLE employees ADD COLUMN IF NOT EXISTS wecom_pushed_fingerprint VARCHAR(64);
