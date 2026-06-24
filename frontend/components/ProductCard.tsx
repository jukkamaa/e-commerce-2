'use client';

/**
 * ProductCard displays a summary of a single product.
 * It formats the price string and provides a link to the details page.
 */
import Link from 'next/link';
import { Product } from '@/types'; // Ensure you have shared types

export default function ProductCard({ product }: { product: Product }) {
  // Price formatting logic: converting the string from Go back to a localized currency format.
  const formattedPrice = new Intl.NumberFormat('fi-FI', {
    style: 'currency',
    currency: 'EUR',
  }).format(parseFloat(product.price));

  // Determine the image source. Fallback to placeholder if not provided.
  const imageUrl = product.images?.[0]?.url;
  
  const imageSrc = imageUrl 
    ? (imageUrl.startsWith('http') || imageUrl.startsWith('/') ? imageUrl : `/mockups/${imageUrl}`)
    : '/mockups/placeholder-product.webp';

  return (
    <div className="group relative border p-4 rounded-lg hover:shadow-lg transition-shadow bg-white">
      {/* Product Image placeholder */}
      <div className="aspect-square w-full overflow-hidden rounded-md bg-gray-200 group-hover:opacity-75">
        <img
          src={imageSrc}
          alt={product.name}
          className="h-full w-full object-cover object-center"
          onError={(e) => { e.currentTarget.src = '/mockups/placeholder-product.webp'; }}
        />
      </div>

      <div className="mt-4 flex justify-between">
        <div>
          <h3 className="text-sm text-gray-700 font-bold">
            <Link href={`/products/${product.id}`}>
              <span aria-hidden="true" className="absolute inset-0" />
              {product.name}
            </Link>
          </h3>
          <p className="mt-1 text-sm text-gray-500">{product.brand}</p>
          {/* Render average customer rating score if reviews are present */}
          {product.avg_rating > 0 && (
            <div className="mt-1 flex items-center text-sm text-amber-500 font-medium">
              <span>★ {product.avg_rating.toFixed(1)}</span>
            </div>
          )}
        </div>
        <p className="text-sm font-medium text-gray-900">{formattedPrice}</p>
      </div>
    </div>
  );
}