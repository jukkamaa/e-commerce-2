-- 0017_add_delivered_to_order_status.up.sql
-- Add 'DELIVERED' to the order_status enum type to represent the final carrier delivery state.
-- Postgres 16 supports ALTER TYPE ADD VALUE IF NOT EXISTS.
ALTER TYPE order_status ADD VALUE IF NOT EXISTS 'DELIVERED';
