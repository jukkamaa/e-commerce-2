DO $$
DECLARE
    cat_id uuid;
BEGIN
    -- Try to find or create the category 'Electronics'
    SELECT id INTO cat_id FROM categories WHERE name = 'Electronics' LIMIT 1;
    IF cat_id IS NULL THEN
        cat_id := uuid_generate_v4();
        INSERT INTO categories (id, name, parent_id) VALUES (cat_id, 'Electronics', NULL);
    END IF;

    -- Insert 20 electronic products and their corresponding mock images
    WITH new_products AS (
        INSERT INTO products (name, description, price, stock_qty, category_id, brand, attributes) VALUES
        ('Smartphone X Pro', 'Latest flagship smartphone with amazing camera.', 999.99, 50, cat_id, 'TechBrand', '{"color": "black", "storage": "256GB"}'::jsonb),
        ('Laptop UltraBook', 'Thin and light laptop for productivity.', 1299.99, 30, cat_id, 'ComputeCorp', '{"ram": "16GB", "storage": "512GB SSD"}'::jsonb),
        ('Wireless Noise Cancelling Headphones', 'Over-ear headphones with active noise cancellation.', 299.99, 100, cat_id, 'SoundMax', '{"color": "silver", "type": "over-ear"}'::jsonb),
        ('Smartwatch Series 5', 'Track your fitness and stay connected.', 199.99, 75, cat_id, 'TechBrand', '{"size": "44mm"}'::jsonb),
        ('4K Gaming Monitor', '27-inch 144Hz IPS display.', 499.99, 40, cat_id, 'VisionPlus', '{"resolution": "4K", "refreshRate": "144Hz"}'::jsonb),
        ('Mechanical Keyboard', 'RGB backlit keyboard with tactile switches.', 129.99, 60, cat_id, 'KeyClick', '{"switches": "brown"}'::jsonb),
        ('Wireless Mouse', 'Ergonomic wireless mouse with precision tracking.', 49.99, 150, cat_id, 'PointPro', '{"dpi": 4000}'::jsonb),
        ('Tablet Pro 11', 'Powerful tablet for creative work.', 799.99, 45, cat_id, 'ComputeCorp', '{"storage": "128GB"}'::jsonb),
        ('Bluetooth Speaker', 'Portable waterproof speaker with deep bass.', 89.99, 120, cat_id, 'SoundMax', '{"waterproof": true}'::jsonb),
        ('External SSD 1TB', 'High-speed portable NVMe SSD.', 149.99, 80, cat_id, 'DriveFast', '{"capacity": "1TB"}'::jsonb),
        ('Smart TV 55-inch', 'OLED 4K Smart TV with HDR.', 1199.99, 25, cat_id, 'VisionPlus', '{"size": "55 inch", "type": "OLED"}'::jsonb),
        ('Action Camera', '4K action camera with stabilization.', 249.99, 55, cat_id, 'CamPro', '{"resolution": "4K"}'::jsonb),
        ('Drone V2', 'Compact drone with 4K camera.', 599.99, 20, cat_id, 'FlyHigh', '{"range": "5km"}'::jsonb),
        ('Gaming Console Next', 'Next-generation gaming console.', 499.99, 60, cat_id, 'GameSystem', '{"storage": "1TB"}'::jsonb),
        ('Virtual Reality Headset', 'Standalone VR headset.', 399.99, 35, cat_id, 'VRExperience', '{"resolution": "1832x1920 per eye"}'::jsonb),
        ('E Reader', 'Glare-free e-ink display.', 129.99, 90, cat_id, 'ReadMore', '{"storage": "8GB"}'::jsonb),
        ('Smart Home Hub', 'Control all your smart devices.', 99.99, 110, cat_id, 'SmartLife', '{"compatibility": "Matter"}'::jsonb),
        ('Security Camera', '1080p indoor/outdoor security camera.', 79.99, 130, cat_id, 'SecureHome', '{"resolution": "1080p"}'::jsonb),
        ('Robot Vacuum', 'Smart robot vacuum with mapping.', 349.99, 40, cat_id, 'CleanBot', '{"suction": "3000Pa"}'::jsonb),
        ('Power Bank 20000mAh', 'Fast charging portable charger.', 49.99, 200, cat_id, 'ChargeUp', '{"capacity": "20000mAh"}'::jsonb)
        RETURNING id, name
    )
    INSERT INTO product_images (product_id, url)
    SELECT id, '/mockups/' || replace(lower(name), ' ', '-') || '.webp' FROM new_products;
END $$;

INSERT INTO shipping_methods (id, name, price, estimated_days, active) VALUES
(uuid_generate_v4(), 'Standard Shipping', 4.99, 5, true),
(uuid_generate_v4(), 'Express Shipping', 14.99, 2, true),
(uuid_generate_v4(), 'Free Shipping (Over $100)', 0.00, 7, true)
ON CONFLICT DO NOTHING;

