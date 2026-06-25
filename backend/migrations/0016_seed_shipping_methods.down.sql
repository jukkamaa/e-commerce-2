-- 0016_seed_shipping_methods.down.sql

DELETE FROM shipping_methods WHERE name IN ('Standard Shipping', 'Express Delivery', 'Next-Day Air');
