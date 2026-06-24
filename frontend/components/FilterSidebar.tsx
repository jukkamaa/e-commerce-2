'use client';

/**
 * FilterSidebar allows users to refine product results.
 * It uses Next.js navigation hooks to update URL search parameters.
 */
import { useRouter, useSearchParams, usePathname } from 'next/navigation';
import { useEffect, useState, Suspense } from 'react';
import { Category } from '@/types';

interface FilterSidebarProps {
  categories: Category[];
  brands: string[];
}

function FilterSidebarContent({ categories, brands }: FilterSidebarProps) {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();

  // Local state for price inputs to avoid unnecessary URL updates while typing
  const [minPrice, setMinPrice] = useState(searchParams.get('min_price') || '');
  const [maxPrice, setMaxPrice] = useState(searchParams.get('max_price') || '');

  // Keep local price input state in sync with URL changes (e.g. on reset or back navigation)
  useEffect(() => {
    setMinPrice(searchParams.get('min_price') || '');
    setMaxPrice(searchParams.get('max_price') || '');
  }, [searchParams]);

  // Helper to update the URL search params
  const updateFilters = (key: string, value: string) => {
    const params = new URLSearchParams(searchParams.toString());
    if (value) {
      params.set(key, value);
    } else {
      params.delete(key);
    }
    // Pushing the new URL triggers the Server Component page to re-fetch data
    router.push(`${pathname}?${params.toString()}`);
  };

  return (
    <div className="w-64 flex-shrink-0 hidden lg:block space-y-8 bg-white p-6 rounded-lg border border-gray-200">
      {/* Categories Filter */}
      <div>
        <h3 className="text-sm font-bold text-gray-900 uppercase tracking-wider">Categories</h3>
        <ul className="mt-4 space-y-2">
          <li>
            <button
              onClick={() => updateFilters('category_id', '')}
              className={`text-sm ${!searchParams.get('category_id') ? 'text-blue-600 font-bold' : 'text-gray-600 hover:text-gray-900'}`}
            >
              All Categories
            </button>
          </li>
          {categories.map((cat) => (
            <li key={cat.id}>
              <button
                onClick={() => updateFilters('category_id', cat.id)}
                className={`text-sm ${searchParams.get('category_id') === cat.id ? 'text-blue-600 font-bold' : 'text-gray-600 hover:text-gray-900'}`}
              >
                {cat.name}
              </button>
            </li>
          ))}
        </ul>
      </div>

      {/* Price Range Filter */}
      <div>
        <h3 className="text-sm font-bold text-gray-900 uppercase tracking-wider">Price Range</h3>
        <div className="mt-4 flex items-center space-x-2">
          <input
            type="number"
            placeholder="Min"
            value={minPrice}
            onChange={(e) => setMinPrice(e.target.value)}
            onBlur={() => updateFilters('min_price', minPrice)}
            className="w-full border p-2 text-sm rounded focus:ring-blue-500 focus:border-blue-500"
          />
          <span className="text-gray-500">-</span>
          <input
            type="number"
            placeholder="Max"
            value={maxPrice}
            onChange={(e) => setMaxPrice(e.target.value)}
            onBlur={() => updateFilters('max_price', maxPrice)}
            className="w-full border p-2 text-sm rounded focus:ring-blue-500 focus:border-blue-500"
          />
        </div>
      </div>

      {/* Brands Filter */}
      {brands.length > 0 && (
        <div>
          <h3 className="text-sm font-bold text-gray-900 uppercase tracking-wider">Brands</h3>
          <ul className="mt-4 space-y-2">
            <li>
              <button
                onClick={() => updateFilters('brand', '')}
                className={`text-sm ${!searchParams.get('brand') ? 'text-blue-600 font-bold' : 'text-gray-600 hover:text-gray-900'}`}
              >
                All Brands
              </button>
            </li>
            {brands.map((brand) => (
              <li key={brand} className="flex items-center">
                <input
                  type="checkbox"
                  id={`brand-${brand}`}
                  checked={searchParams.get('brand') === brand}
                  onChange={() => updateFilters('brand', searchParams.get('brand') === brand ? '' : brand)}
                  className="h-4 w-4 rounded border-gray-300 text-blue-600 focus:ring-blue-500 cursor-pointer"
                />
                <label htmlFor={`brand-${brand}`} className="ml-2 text-sm text-gray-600 hover:text-gray-900 cursor-pointer select-none">
                  {brand}
                </label>
              </li>
            ))}
          </ul>
        </div>
      )}

      {/* Customer Rating Filter */}
      <div>
        <h3 className="text-sm font-bold text-gray-900 uppercase tracking-wider">Customer Rating</h3>
        <ul className="mt-4 space-y-2">
          <li>
            <button
              onClick={() => updateFilters('min_rating', '')}
              className={`text-sm ${!searchParams.get('min_rating') ? 'text-blue-600 font-bold' : 'text-gray-600 hover:text-gray-900'}`}
            >
              Any Rating
            </button>
          </li>
          {[4, 3, 2].map((stars) => (
            <li key={stars} className="flex items-center">
              <button
                onClick={() => updateFilters('min_rating', searchParams.get('min_rating') === String(stars) ? '' : String(stars))}
                className={`text-sm flex items-center ${searchParams.get('min_rating') === String(stars) ? 'text-blue-600 font-bold' : 'text-gray-600 hover:text-gray-900'}`}
              >
                <span className="text-yellow-400 mr-1">{'★'.repeat(stars)}{'☆'.repeat(5 - stars)}</span>
                <span>& Up</span>
              </button>
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}

export default function FilterSidebar(props: FilterSidebarProps) {
  return (
    <Suspense fallback={<div className="w-64 animate-pulse bg-gray-100 h-96" />}>
      <FilterSidebarContent {...props} />
    </Suspense>
  );
}