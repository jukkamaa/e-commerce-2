"use client";

import { useState } from 'react';
import { useCart } from '@/context/CartContext';
import Link from 'next/link';

interface AddToCartButtonProps {
    productId: string;
    stockQty: number;
}

export default function AddToCartButton({ productId, stockQty }: AddToCartButtonProps) {
    const { addItem } = useCart();
    const [quantity, setQuantity] = useState(1);
    const [isAdding, setIsAdding] = useState(false);
    const [errorMsg, setErrorMsg] = useState("");
    const [successMsg, setSuccessMsg] = useState("");

    const handleAddToCart = async () => {
        setIsAdding(true);
        setErrorMsg("");
        setSuccessMsg("");
        try {
            await addItem(productId, quantity);
            setSuccessMsg("Item added to cart successfully!");
            setTimeout(() => setSuccessMsg(""), 5000);
        } catch (err: any) {
            const errData = err.response?.data?.error;
            setErrorMsg(typeof errData === 'string' ? errData : "Failed to add item. Check stock limits.");
        } finally {
            setIsAdding(false);
        }
    };

    if (stockQty <= 0) {
        return (
            <button
                disabled
                className="mt-8 flex w-full items-center justify-center rounded-lg border border-transparent bg-gray-300 py-3 text-base font-semibold text-gray-500 cursor-not-allowed"
            >
                Out of Stock
            </button>
        );
    }

    return (
        <div className="mt-8 space-y-4">
            <div className="flex items-center space-x-4">
                <label htmlFor="quantity" className="text-sm font-medium text-gray-700">
                    Quantity:
                </label>
                <select
                    id="quantity"
                    value={quantity}
                    onChange={(e) => setQuantity(Number(e.target.value))}
                    className="rounded-lg border-gray-300 py-1.5 px-3 text-base focus:border-blue-500 focus:ring-blue-500"
                >
                    {Array.from({ length: Math.min(10, stockQty) }, (_, i) => i + 1).map((val) => (
                        <option key={val} value={val}>
                            {val}
                        </option>
                    ))}
                </select>
                <span className="text-xs text-gray-500">({stockQty} available)</span>
            </div>

            {errorMsg && (
                <div className="p-3 bg-red-50 text-red-700 border border-red-200 rounded-lg text-xs font-semibold">
                    ⚠ {errorMsg}
                </div>
            )}

            {successMsg && (
                <div className="p-3 bg-green-50 text-green-700 border border-green-200 rounded-lg text-xs font-semibold flex justify-between items-center">
                    <span>✓ {successMsg}</span>
                    <Link href="/cart" className="underline hover:text-green-800 font-bold ml-2">
                        View Cart &rarr;
                    </Link>
                </div>
            )}

            <button
                onClick={handleAddToCart}
                disabled={isAdding}
                className="flex w-full items-center justify-center rounded-lg border border-transparent bg-blue-600 px-8 py-3 text-base font-semibold text-white hover:bg-blue-700 shadow-sm transition-colors duration-150"
            >
                {isAdding ? "Adding to Cart..." : "Add to Cart"}
            </button>
        </div>
    );
}
