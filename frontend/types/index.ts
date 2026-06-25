// types/index.ts

// Category represents a product category, allowing grouping in catalog trees.
export interface Category {
    id: string;         // Unique category identifier UUID.
    name: string;       // Human-readable name of the category.
    parent_id?: string; // Optional parent category UUID. Null for root-level categories.
}

// ProductImage represents metadata and URLs for images displaying catalog items.
export interface ProductImage {
    id: string;      // Unique image identifier UUID.
    url: string;     // HTTP URL link pointing to the hosted image asset.
    is_main: boolean; // Boolean indicating if this is the primary search preview image.
}

// Product represents the client-side model of a store item.
export interface Product {
    id: string;           // Unique product identifier UUID.
    name: string;         // Product name.
    description: string;  // Detailed product description.
    price: string;        // Numeric price string to prevent float-rounding precision issues.
    stock_qty: number;    // Available inventory quantity.
    category_id?: string; // Optional reference category UUID.
    brand: string;        // Product brand/manufacturer.
    attributes: Record<string, unknown>; // Key-value object storing flexible JSONB specification details.
    
    // Weight and dimensions in metric units (kilograms and centimeters)
    weight_metric?: number; // Weight in kilograms.
    width_metric?: number;  // Width in centimeters.
    height_metric?: number; // Height in centimeters.
    depth_metric?: number;  // Depth in centimeters.

    // Weight and dimensions in imperial units (pounds and inches)
    weight_imperial?: number; // Weight in pounds.
    width_imperial?: number;  // Width in inches.
    height_imperial?: number; // Height in inches.
    depth_imperial?: number;  // Depth in inches.

    avg_rating: number; // Average review score from 1.0 to 5.0.

    images: ProductImage[]; // Associated list of product image entries.
    created_at: string;     // Date string when the product was created.
    updated_at: string;     // Date string when the product was last updated.
}

// User represents the logged-in user profile attributes.
export interface User {
    id: string;             // Unique user identifier UUID.
    email: string;          // User email address.
    role: string;           // Authorization role (e.g. "user", "admin").
    totp_enabled?: boolean; // Flag indicating if Two-Factor Authentication (MFA) is active.
    first_name?: string;    // User first name.
    last_name?: string;     // User last name.
}

// Address represents delivery or billing addresses book entries.
export interface Address {
    id?: string;
    user_id?: string;
    full_name: string;
    line1: string;
    line2?: string;
    city: string;
    region?: string;
    postal_code: string;
    country: string;
    phone?: string;
    created_at?: string;
}

// ShippingMethod represents options for delivery rates.
export interface ShippingMethod {
    id: string;
    name: string;
    price: string;
    estimated_days: number;
    active: boolean;
}

// CartItem is a single product item added inside the shopping cart.
export interface CartItem {
    id: string;
    cart_id: string;
    product_id: string;
    qty: number;
    unit_price: string;
    product_name?: string;
    product_price?: string;
    thumbnail_url?: string;
    subtotal: string;
}

// Cart holds a collection of items and computed prices.
export interface Cart {
    id: string;
    user_id?: string;
    cart_token?: string;
    items: CartItem[];
    total_price: string;
    recommended_products?: Product[];
}