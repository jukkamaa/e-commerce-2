"use client";

import React, { createContext, useContext, useState, useEffect, useCallback } from 'react';
import api from '@/lib/api';
import { useAuth } from './AuthContext';
import { Cart } from '@/types';

interface CartContextType {
    cart: Cart | null;
    isLoading: boolean;
    fetchCart: () => Promise<void>;
    addItem: (productId: string, qty: number) => Promise<void>;
    updateItem: (itemId: string, qty: number) => Promise<void>;
    removeItem: (itemId: string) => Promise<void>;
    clearCartLocal: () => void;
}

const CartContext = createContext<CartContextType | undefined>(undefined);

export function CartProvider({ children }: { children: React.ReactNode }) {
    const { user } = useAuth();
    const [cart, setCart] = useState<Cart | null>(null);
    const [isLoading, setIsLoading] = useState(true);

    const fetchCart = useCallback(async () => {
        try {
            const { data } = await api.get('/cart');
            setCart(data);
        } catch (error) {
            console.error("Failed to fetch cart:", error);
        } finally {
            setIsLoading(false);
        }
    }, []);

    // Refresh cart when user context shifts (login/logout/refresh)
    useEffect(() => {
        fetchCart();
    }, [user, fetchCart]);

    const addItem = async (productId: string, qty: number) => {
        setIsLoading(true);
        try {
            const { data } = await api.post('/cart/items', { product_id: productId, qty });
            setCart(data);
        } finally {
            setIsLoading(false);
        }
    };

    const updateItem = async (itemId: string, qty: number) => {
        setIsLoading(true);
        try {
            const { data } = await api.patch(`/cart/items/${itemId}`, { qty });
            setCart(data);
        } finally {
            setIsLoading(false);
        }
    };

    const removeItem = async (itemId: string) => {
        setIsLoading(true);
        try {
            const { data } = await api.delete(`/cart/items/${itemId}`);
            setCart(data);
        } finally {
            setIsLoading(false);
        }
    };

    const clearCartLocal = () => {
        setCart(null);
    };

    return (
        <CartContext.Provider value={{ cart, isLoading, fetchCart, addItem, updateItem, removeItem, clearCartLocal }}>
            {children}
        </CartContext.Provider>
    );
}

export function useCart() {
    const context = useContext(CartContext);
    if (!context) {
        throw new Error("useCart must be used within a CartProvider");
    }
    return context;
}
