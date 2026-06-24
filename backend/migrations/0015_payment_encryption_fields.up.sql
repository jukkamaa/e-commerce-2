-- 0015_payment_encryption_fields.up.sql

ALTER TABLE payments ADD COLUMN IF NOT EXISTS customer_email text;
ALTER TABLE payments ADD COLUMN IF NOT EXISTS card_network_metadata text;
