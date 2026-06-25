"use client";

import { useCart } from "@/context/CartContext";
import Link from "next/link";
import { Product } from "@/types";

export default function CartPage() {
    const { cart, isLoading, updateItem, removeItem, addItem } = useCart();

    const items = cart?.items || [];
    const totalPrice = parseFloat(cart?.total_price || "0.00");
    const recommended = cart?.recommended_products || [];

    const handleQuantityChange = async (itemId: string, currentQty: number, change: number, stockQty: number = 999) => {
        const newQty = currentQty + change;
        if (newQty <= 0) {
            await removeItem(itemId);
        } else {
            try {
                await updateItem(itemId, newQty);
            } catch (err: any) {
                alert(err.response?.data?.error || "Cannot update quantity. Check stock availability.");
            }
        }
    };

    const handleAddRecommended = async (product: Product) => {
        try {
            await addItem(product.id, 1);
        } catch (err: any) {
            alert(err.response?.data?.error || "Cannot add product. Check stock availability.");
        }
    };

    if (isLoading && !cart) {
        return (
            <div className="flex min-h-[60vh] items-center justify-center">
                <div className="text-center">
                    <div className="h-10 w-10 animate-spin rounded-full border-4 border-blue-600 border-t-transparent mx-auto"></div>
                    <p className="mt-4 text-gray-500 font-semibold">Loading your cart...</p>
                </div>
            </div>
        );
    }

    return (
        <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-12 min-h-[80vh]">
            <h1 className="text-3xl font-extrabold text-gray-900 tracking-tight mb-8">Your Shopping Cart</h1>

            {items.length === 0 ? (
                <div className="bg-white rounded-xl shadow-sm border border-gray-150 p-12 text-center">
                    <span className="text-5xl block mb-4">🛒</span>
                    <h2 className="text-xl font-bold text-gray-900 mb-2">Your cart is empty</h2>
                    <p className="text-gray-500 mb-6 max-w-sm mx-auto">Add some items from our catalog to get started with your shopping experience.</p>
                    <Link
                        href="/products"
                        className="inline-flex items-center px-6 py-3 border border-transparent text-sm font-semibold rounded-lg text-white bg-blue-600 hover:bg-blue-700 shadow-sm transition"
                    >
                        Browse Products
                    </Link>
                </div>
            ) : (
                <div className="lg:grid lg:grid-cols-12 lg:gap-x-8">
                    {/* Cart Items List */}
                    <div className="lg:col-span-8 space-y-4">
                        <div className="bg-white rounded-xl shadow-sm border border-gray-150 overflow-hidden divide-y divide-gray-100">
                            {items.map((item) => {
                                const formattedUnitPrice = new Intl.NumberFormat('fi-FI', {
                                    style: 'currency',
                                    currency: 'EUR'
                                }).format(parseFloat(item.unit_price));

                                const formattedSubtotal = new Intl.NumberFormat('fi-FI', {
                                    style: 'currency',
                                    currency: 'EUR'
                                }).format(parseFloat(item.subtotal));

                                return (
                                    <div key={item.id} className="p-6 flex items-start sm:items-center justify-between flex-col sm:flex-row gap-4">
                                        <div className="flex items-center space-x-4">
                                            <div className="w-20 h-20 bg-gray-100 rounded-lg overflow-hidden flex-shrink-0">
                                                <img
                                                    src={item.thumbnail_url || "/mockups/placeholder-product.webp"}
                                                    alt={item.product_name || "Product image"}
                                                    className="w-full h-full object-cover"
                                                />
                                            </div>
                                            <div>
                                                <h3 className="font-bold text-gray-900 text-base">{item.product_name || "Product Item"}</h3>
                                                <p className="text-sm text-gray-500 font-medium mt-0.5">{formattedUnitPrice} each</p>
                                            </div>
                                        </div>

                                        <div className="flex items-center justify-between sm:justify-end w-full sm:w-auto gap-8 border-t sm:border-t-0 pt-4 sm:pt-0">
                                            {/* Quantity Selector controls */}
                                            <div className="flex items-center border border-gray-200 rounded-lg bg-gray-50 overflow-hidden">
                                                <button
                                                    onClick={() => handleQuantityChange(item.id, item.qty, -1)}
                                                    className="px-3 py-1 text-gray-600 hover:bg-gray-150 transition-colors font-bold"
                                                >
                                                    -
                                                </button>
                                                <span className="px-4 py-1 text-sm font-semibold text-gray-800 bg-white border-x border-gray-200">
                                                    {item.qty}
                                                </span>
                                                <button
                                                    onClick={() => handleQuantityChange(item.id, item.qty, 1)}
                                                    className="px-3 py-1 text-gray-600 hover:bg-gray-150 transition-colors font-bold"
                                                >
                                                    +
                                                </button>
                                            </div>

                                            <div className="flex items-center gap-6">
                                                <span className="font-bold text-gray-900 min-w-[70px] text-right">
                                                    {formattedSubtotal}
                                                </span>
                                                <button
                                                    onClick={() => removeItem(item.id)}
                                                    className="text-red-500 hover:text-red-700 font-medium text-sm transition-colors"
                                                    title="Remove item"
                                                >
                                                    ✕
                                                </button>
                                            </div>
                                        </div>
                                    </div>
                                );
                            })}
                        </div>

                        {/* Recommended Products Carousel/Grid inside Cart */}
                        {recommended.length > 0 && (
                            <div className="mt-12 bg-gray-55/30 border border-gray-150 rounded-xl p-6">
                                <h3 className="text-lg font-bold text-gray-900 mb-4">Recommended for You</h3>
                                <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                                    {recommended.slice(0, 4).map((product) => {
                                        const formattedRecPrice = new Intl.NumberFormat('fi-FI', {
                                            style: 'currency',
                                            currency: 'EUR'
                                        }).format(parseFloat(product.price));

                                        return (
                                            <div key={product.id} className="bg-white rounded-lg p-4 border border-gray-150 flex items-center justify-between gap-4">
                                                <div className="flex items-center space-x-3">
                                                    <div className="w-12 h-12 bg-gray-100 rounded overflow-hidden flex-shrink-0">
                                                        <img
                                                            src={product.images?.[0]?.url || "/mockups/placeholder-product.webp"}
                                                            alt={product.name}
                                                            className="w-full h-full object-cover"
                                                        />
                                                    </div>
                                                    <div>
                                                        <h4 className="font-semibold text-gray-900 text-sm line-clamp-1">{product.name}</h4>
                                                        <p className="text-xs text-gray-500">{formattedRecPrice}</p>
                                                    </div>
                                                </div>
                                                <button
                                                    onClick={() => handleAddRecommended(product)}
                                                    className="bg-blue-50 text-blue-600 hover:bg-blue-100 font-bold text-xs py-2 px-3 rounded-md transition"
                                                >
                                                    + Add
                                                </button>
                                            </div>
                                        );
                                    })}
                                </div>
                            </div>
                        )}
                    </div>

                    {/* Order Summary Card */}
                    <div className="lg:col-span-4 mt-8 lg:mt-0">
                        <div className="bg-white rounded-xl shadow-sm border border-gray-150 p-6 sticky top-24">
                            <h2 className="text-lg font-bold text-gray-900 border-b border-gray-100 pb-3 mb-4">Order Summary</h2>

                            <div className="space-y-3 text-sm font-medium text-gray-600 mb-6">
                                <div className="flex justify-between">
                                    <span>Subtotal</span>
                                    <span className="text-gray-900 font-bold">
                                        {new Intl.NumberFormat('fi-FI', {
                                            style: 'currency',
                                            currency: 'EUR'
                                        }).format(totalPrice)}
                                    </span>
                                </div>
                                <p className="text-xs text-gray-400">Shipping and taxes calculated during checkout.</p>
                            </div>

                            <Link
                                href="/checkout"
                                className="block w-full text-center bg-blue-600 hover:bg-blue-700 text-white font-semibold py-3 px-4 rounded-lg shadow-sm transition"
                            >
                                Proceed to Checkout
                            </Link>

                            <div className="mt-4 text-center">
                                <Link href="/products" className="text-sm font-semibold text-blue-600 hover:text-blue-500">
                                    &larr; Continue Shopping
                                </Link>
                            </div>
                        </div>
                    </div>
                </div>
            )}
        </div>
    );
}
