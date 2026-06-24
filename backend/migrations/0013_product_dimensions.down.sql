-- 0013_product_dimensions.down.sql

ALTER TABLE products DROP COLUMN IF EXISTS weight_metric;
ALTER TABLE products DROP COLUMN IF EXISTS width_metric;
ALTER TABLE products DROP COLUMN IF EXISTS height_metric;
ALTER TABLE products DROP COLUMN IF EXISTS depth_metric;

ALTER TABLE products DROP COLUMN IF EXISTS weight_imperial;
ALTER TABLE products DROP COLUMN IF EXISTS width_imperial;
ALTER TABLE products DROP COLUMN IF EXISTS height_imperial;
ALTER TABLE products DROP COLUMN IF EXISTS depth_imperial;
