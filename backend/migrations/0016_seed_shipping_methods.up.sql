-- 0016_seed_shipping_methods.up.sql

INSERT INTO shipping_methods (name, price, estimated_days, active) VALUES
('Standard Shipping', 4.90, 5, true),
('Express Delivery', 12.90, 2, true),
('Next-Day Air', 24.90, 1, true)
ON CONFLICT DO NOTHING;
