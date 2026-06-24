DELETE FROM products WHERE name IN (
    'Smartphone X Pro', 'Laptop UltraBook', 'Wireless Noise Cancelling Headphones', 
    'Smartwatch Series 5', '4K Gaming Monitor', 'Mechanical Keyboard', 
    'Wireless Mouse', 'Tablet Pro 11', 'Bluetooth Speaker', 
    'External SSD 1TB', 'Smart TV 55-inch', 'Action Camera', 
    'Drone V2', 'Gaming Console Next', 'Virtual Reality Headset', 
    'E-Reader', 'Smart Home Hub', 'Security Camera', 
    'Robot Vacuum', 'Power Bank 20000mAh'
);

-- We omit deleting the 'Electronics' category since it could be in use by other products not created by this seed.

DELETE FROM shipping_methods WHERE name IN ('Standard Shipping', 'Express Shipping', 'Free Shipping (Over $100)');

