-- 0013_product_dimensions.up.sql

-- Add metric columns
ALTER TABLE products ADD COLUMN IF NOT EXISTS weight_metric numeric(12,4);
ALTER TABLE products ADD COLUMN IF NOT EXISTS width_metric numeric(12,4);
ALTER TABLE products ADD COLUMN IF NOT EXISTS height_metric numeric(12,4);
ALTER TABLE products ADD COLUMN IF NOT EXISTS depth_metric numeric(12,4);

-- Add imperial columns
ALTER TABLE products ADD COLUMN IF NOT EXISTS weight_imperial numeric(12,4);
ALTER TABLE products ADD COLUMN IF NOT EXISTS width_imperial numeric(12,4);
ALTER TABLE products ADD COLUMN IF NOT EXISTS height_imperial numeric(12,4);
ALTER TABLE products ADD COLUMN IF NOT EXISTS depth_imperial numeric(12,4);

-- Seed existing products with realistic metric and imperial weights & dimensions
-- Smartphone X Pro
UPDATE products SET
    weight_metric = 0.2040, -- 204g in kg
    weight_imperial = 0.4500, -- 0.45 lbs
    width_metric = 7.6700, -- 7.67 cm
    height_metric = 15.9900, -- 15.99 cm
    depth_metric = 0.8300, -- 0.83 cm
    width_imperial = 3.0200, -- 3.02 in
    height_imperial = 6.3000, -- 6.30 in
    depth_imperial = 0.3300 -- 0.33 in
WHERE name = 'Smartphone X Pro';

-- Laptop UltraBook
UPDATE products SET
    weight_metric = 1.3000, -- 1.30 kg
    weight_imperial = 2.8700, -- 2.87 lbs
    width_metric = 31.0000, -- 31.00 cm
    height_metric = 22.0000, -- 22.00 cm
    depth_metric = 1.5000, -- 1.50 cm
    width_imperial = 12.2000, -- 12.20 in
    height_imperial = 8.6600, -- 8.66 in
    depth_imperial = 0.5900 -- 0.59 in
WHERE name = 'Laptop UltraBook';

-- Wireless Noise Cancelling Headphones
UPDATE products SET
    weight_metric = 0.2500, -- 250g in kg
    weight_imperial = 0.5500, -- 0.55 lbs
    width_metric = 18.0000,
    height_metric = 20.0000,
    depth_metric = 8.0000,
    width_imperial = 7.0900,
    height_imperial = 7.8700,
    depth_imperial = 3.1500
WHERE name = 'Wireless Noise Cancelling Headphones';

-- Smartwatch Series 5
UPDATE products SET
    weight_metric = 0.0480, -- 48g in kg
    weight_imperial = 0.1100, -- 0.11 lbs
    width_metric = 3.8000,
    height_metric = 4.4000,
    depth_metric = 1.0700,
    width_imperial = 1.5000,
    height_imperial = 1.7300,
    depth_imperial = 0.4200
WHERE name = 'Smartwatch Series 5';

-- Default fallback values for any other existing products
UPDATE products SET
    weight_metric = COALESCE(weight_metric, 0.5000),
    weight_imperial = COALESCE(weight_imperial, 1.1000),
    width_metric = COALESCE(width_metric, 10.0000),
    height_metric = COALESCE(height_metric, 10.0000),
    depth_metric = COALESCE(depth_metric, 10.0000),
    width_imperial = COALESCE(width_imperial, 3.9400),
    height_imperial = COALESCE(height_imperial, 3.9400),
    depth_imperial = COALESCE(depth_imperial, 3.9400)
WHERE weight_metric IS NULL;
