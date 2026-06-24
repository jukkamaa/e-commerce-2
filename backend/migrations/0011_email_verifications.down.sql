ALTER TABLE users DROP COLUMN IF EXISTS is_verified;
DROP TABLE IF EXISTS email_verifications;
