-- 0014_product_sorting.up.sql

-- Seed test reviews to test sorting by average rating (user_id is set to NULL)
INSERT INTO reviews (product_id, rating, title, body)
VALUES 
    ((SELECT id FROM products WHERE name = 'Smartphone X Pro' LIMIT 1), 5, 'Loistava', 'Erittäin hyvä puhelin, loistava kamera!'),
    ((SELECT id FROM products WHERE name = 'Smartphone X Pro' LIMIT 1), 4, 'Hyvä ostos', 'Toimii suorituskykyisesti ja akku kestää.'),
    ((SELECT id FROM products WHERE name = 'Laptop UltraBook' LIMIT 1), 3, 'Keskinkertainen', 'Hieman hidas raskaassa käytössä, mutta kevyt kuljettaa.');
