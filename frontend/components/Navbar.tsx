"use client";

import { useEffect, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import api from '@/lib/api'; // Axios instance configured with token interceptors.
import { Category } from '@/types';
import { useAuth } from '@/context/AuthContext';
import SearchBar from './SearchBar';

import { useCart } from '@/context/CartContext';

/**
 * Navbar component renders the main header navigation bar.
 * It manages:
 * - Dynamic product categories fetched from the backend.
 * - Authenticated user account greeting and navigation.
 * - Logout trigger mapping.
 * - Search bar input integration.
 */
export default function Navbar() {
    const { user, logout, isLoading } = useAuth(); // Retrieve global auth state.
    const { cart } = useCart(); // Retrieve global cart state.
    const [categories, setCategories] = useState<Category[]>([]); // Categories array state.
    const router = useRouter();

    const cartCount = cart?.items ? cart.items.reduce((sum, item) => sum + item.qty, 0) : 0;

    // Fetch navigation categories on mount
    useEffect(() => {
        const fetchCategories = async () => {
            try {
                // Fetch categories using Axios instance (uses base URL and logs tracing spans).
                const res = await api.get('/categories');
                // The API wraps items inside a JSON object: { items: [...] }.
                setCategories(res.data.items || []);
            } catch (error) {
                console.error("Failed to fetch categories:", error);
            }
        };
        fetchCategories();
    }, []);

    /**
     * handleLogout calls the AuthContext logout handler to clear tokens and cookies,
     * and redirects the browser back to the landing page.
     */
    const handleLogout = async () => {
        await logout();
        router.push('/');
    };

    return (
        <nav className="bg-white border-b border-gray-200 sticky top-0 z-50">
            <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8">
                <div className="flex justify-between h-16 items-center">

                    {/* Logo / Link back to home page */}
                    <div className="flex-shrink-0 flex items-center">
                        <Link href="/" className="text-2xl font-bold text-blue-600">
                            E-SHOP
                        </Link>
                    </div>

                    {/* Autocomplete Search Bar in the middle (visible on screens larger than mobile) */}
                    <div className="flex-1 max-w-md mx-8 hidden md:block">
                        <SearchBar />
                    </div>

                    {/* Horizontal Category Navigation Links */}
                    <div className="hidden sm:ml-6 sm:flex sm:space-x-8">
                        <Link
                            href="/products"
                            className="text-gray-900 inline-flex items-center px-1 pt-1 border-b-2 border-transparent hover:border-blue-500 text-sm font-medium"
                        >
                            All Products
                        </Link>
                        {categories.map((category) => (
                            <Link
                                key={category.id}
                                href={`/products?category_id=${category.id}`}
                                className="text-gray-500 hover:text-gray-900 inline-flex items-center px-1 pt-1 border-b-2 border-transparent hover:border-blue-500 text-sm font-medium"
                            >
                                {category.name}
                            </Link>
                        ))}
                    </div>

                    {/* User profile controls & session indicators */}
                    <div className="flex items-center space-x-4">
                        {isLoading ? (
                            // Render placeholder indicator while auth checks execute in the background.
                            <span className="text-sm text-gray-400">...</span>
                        ) : user ? (
                            // Render greetings and account actions if authenticated.
                            <div className="flex items-center space-x-3">
                                <Link href="/account" className="text-sm font-medium text-gray-755 hover:text-blue-650 transition-colors">
                                    Hi, {user.email ? user.email.split('@')[0] : 'User'}
                                </Link>
                                <span className="text-gray-300 text-xs">|</span>
                                <Link href="/account" className="text-sm font-medium text-gray-500 hover:text-blue-600 transition-colors">
                                    Account
                                </Link>
                                <span className="text-gray-300 text-xs">|</span>
                                <button
                                    onClick={handleLogout}
                                    className="text-sm font-medium text-red-600 hover:text-red-500 cursor-pointer"
                                >
                                    Logout
                                </button>
                            </div>
                        ) : (
                            // Render login action link if unauthenticated.
                            <Link href="/login" className="text-sm font-medium text-gray-700 hover:text-blue-600">
                                Sign in
                            </Link>
                        )}

                        <div className="relative">
                            <Link href="/cart" className="p-2 text-gray-400 hover:text-gray-600 cursor-pointer flex items-center relative">
                                <span className="text-xl">🛒</span>
                                {cartCount > 0 && (
                                    <span className="absolute -top-1 -right-1 bg-blue-600 text-white rounded-full text-[10px] font-bold w-5 h-5 flex items-center justify-center shadow-sm">
                                        {cartCount}
                                    </span>
                                )}
                            </Link>
                        </div>
                    </div>

                </div>
            </div>
        </nav>
    );
}