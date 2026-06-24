-- 0015_payment_encryption_fields.down.sql

ALTER TABLE payments DROP COLUMN IF EXISTS customer_email;
ALTER TABLE payments DROP COLUMN IF EXISTS card_network_metadata;
