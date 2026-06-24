'use client';

import { useRouter, useSearchParams } from 'next/navigation';
import { Suspense } from 'react';

function ProductSortContent() {
    const router = useRouter();
    const searchParams = useSearchParams();
    const currentSort = searchParams.get('sort') || 'newest';

    const handleSortChange = (e: React.ChangeEvent<HTMLSelectElement>) => {
        const params = new URLSearchParams(searchParams.toString());
        params.set('sort', e.target.value);
        router.push(`?${params.toString()}`);
    };

    return (
        <div className="flex items-center">
            <label htmlFor="sort" className="mr-2 text-sm text-gray-700 font-medium">Sort by:</label>
            <select
                id="sort"
                value={currentSort}
                onChange={handleSortChange}
                className="block w-full rounded-md border-gray-300 py-1.5 text-base focus:border-blue-500 focus:outline-none focus:ring-blue-500 sm:text-sm"
            >
                <option value="newest">Newest Arrivals</option>
                {/* Relevance sorting option (uses PostgreSQL Full-Text Search ts_rank) */}
                <option value="relevance">Relevance</option>
                {/* Customer Rating sorting option (uses PostgreSQL reviews average rating) */}
                <option value="rating">Customer Rating</option>
                <option value="price_asc">Price: Low to High</option>
                <option value="price_desc">Price: High to Low</option>
            </select>
        </div>
    );
}

export default function ProductSort() {
    return (
        <Suspense fallback={<div className="h-9 w-40 bg-gray-100 rounded animate-pulse" />}>
            <ProductSortContent />
        </Suspense>
    );
}
