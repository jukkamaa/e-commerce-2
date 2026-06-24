'use client';

import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import { useState, useEffect, Suspense, useRef } from 'react';
import api from '@/lib/api';

function SearchInput() {
  const router = useRouter();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const [query, setQuery] = useState(searchParams.get('q') || '');
  const [suggestions, setSuggestions] = useState<string[]>([]);
  const [showSuggestions, setShowSuggestions] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);
  const isInitialMount = useRef(true);
  const searchParamsString = searchParams.toString();

  // Debounce-logiikka: Päivitetään URL vasta kun käyttäjä lopettaa kirjoittamisen
  useEffect(() => {
    if (isInitialMount.current) {
      isInitialMount.current = false;
      return;
    }

    const delayDebounceFn = setTimeout(() => {
      // Skip auto-navigation from non-catalog routes when query is empty.
      if (!query && pathname !== '/products') {
        return;
      }

      const params = new URLSearchParams(searchParamsString);
      if (query) {
        params.set('q', query);
      } else {
        params.delete('q');
      }

      // Ohjataan tuotesivulle hakutulosten kera
      const nextQuery = params.toString();
      const target = nextQuery ? `/products?${nextQuery}` : '/products';
      router.push(target);
    }, 400); // 400ms viive

    return () => clearTimeout(delayDebounceFn);
  }, [query, router, pathname, searchParamsString]);

  // Fetch search suggestions
  useEffect(() => {
    const trimmed = query.trim();
    if (trimmed.length < 2) {
      setSuggestions([]);
      return;
    }

    const fetchSuggestions = async () => {
      try {
        const res = await api.get(`/products/suggestions?q=${encodeURIComponent(trimmed)}`);
        setSuggestions(res.data?.items || []);
      } catch (err) {
        console.error('Failed to fetch suggestions:', err);
      }
    };

    const delayDebounceFn = setTimeout(fetchSuggestions, 300);
    return () => clearTimeout(delayDebounceFn);
  }, [query]);

  // Handle outside clicks to close the dropdown
  useEffect(() => {
    const handleOutsideClick = (e: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
        setShowSuggestions(false);
      }
    };
    document.addEventListener('mousedown', handleOutsideClick);
    return () => document.removeEventListener('mousedown', handleOutsideClick);
  }, []);

  const handleSuggestionClick = (suggestion: string) => {
    setQuery(suggestion);
    setShowSuggestions(false);

    const params = new URLSearchParams(searchParamsString);
    params.set('q', suggestion);
    router.push(`/products?${params.toString()}`);
  };

  return (
    <div ref={containerRef} className="relative w-full max-w-lg">
      <div className="absolute inset-y-0 left-0 flex items-center pl-3 pointer-events-none">
        <span className="text-gray-400">🔍</span>
      </div>
      <input
        type="text"
        className="block w-full p-2 pl-10 text-sm text-gray-900 border border-gray-300 rounded-lg bg-gray-50 focus:ring-blue-500 focus:border-blue-500"
        placeholder="Search products, brands..."
        value={query}
        onChange={(e) => {
          setQuery(e.target.value);
          setShowSuggestions(true);
        }}
        onFocus={() => setShowSuggestions(true)}
      />

      {/* Suggestions Dropdown */}
      {showSuggestions && suggestions.length > 0 && (
        <ul className="absolute z-50 left-0 right-0 mt-1 max-h-60 overflow-auto bg-white border border-gray-200 rounded-md shadow-lg py-1 text-sm text-gray-700">
          {suggestions.map((sug, idx) => (
            <li key={idx}>
              <button
                type="button"
                onClick={() => handleSuggestionClick(sug)}
                className="w-full text-left px-4 py-2 hover:bg-gray-100 focus:bg-gray-100 focus:outline-none"
              >
                {sug}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

export default function SearchBar() {
  return (
    <Suspense fallback={<div className="w-full max-w-lg h-10 bg-gray-100 rounded-lg animate-pulse" />}>
      <SearchInput />
    </Suspense>
  );
}