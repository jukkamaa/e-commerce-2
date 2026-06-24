/**
 * Product Detail Page (PDP).
 * Uses dynamic routing to fetch and display a specific product.
 */
import { apiFetch } from '@/lib/api';
import { notFound } from 'next/navigation';
import { Product } from '@/types';

export default async function ProductPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  // Fetch specific product by ID
  const res = await apiFetch(`/products/${id}`, { cache: 'no-store' });

  // If the backend returns 404 (via our Sentinel error), trigger Next.js 404 page
  if (res.status === 404) {
    notFound();
  }

  if (!res.ok) {
    throw new Error('Failed to fetch product');
  }

  const product: Product = await res.json();

  // Price formatting
  const formattedPrice = new Intl.NumberFormat('fi-FI', {
    style: 'currency',
    currency: 'EUR',
  }).format(parseFloat(product.price));

  return (
    <div className="max-w-7xl mx-auto px-4 py-10">
      <div className="lg:grid lg:grid-cols-2 lg:gap-x-8">
        {/* Product Images */}
        <div className="aspect-square rounded-lg bg-gray-100 overflow-hidden">
          <img
            src={product.images?.[0]?.url || '/mockups/placeholder-product.webp'}
            alt={product.name}
            className="h-full w-full object-cover object-center"
          />
        </div>

        {/* Product Info */}
        <div className="mt-10 px-4 sm:px-0 sm:mt-16 lg:mt-0">
          <h1 className="text-3xl font-bold tracking-tight text-gray-900">{product.name}</h1>
          <p className="text-xl text-gray-500">{product.brand}</p>
          
          <div className="mt-3">
            <h2 className="sr-only">Product information</h2>
            <p className="text-3xl tracking-tight text-gray-900">{formattedPrice}</p>
          </div>

          <div className="mt-6">
            <h3 className="sr-only">Description</h3>
            <p className="text-base text-gray-700">{product.description}</p>
          </div>

          {/* Render dynamic JSONB attributes */}
          <section className="mt-10">
            <h3 className="text-sm font-medium text-gray-900">Specifications</h3>
            <div className="mt-4 border-t border-gray-200 pt-4">
              <dl className="grid grid-cols-1 gap-y-4 sm:grid-cols-2">
                {Object.entries(product.attributes).map(([key, value]) => (
                  <div key={key}>
                    <dt className="text-sm text-gray-500 capitalize">{key.replace('_', ' ')}</dt>
                    <dd className="text-sm font-medium text-gray-900">{String(value)}</dd>
                  </div>
                ))}
              </dl>
            </div>
          </section>

          {/* Render package weights and dimensions in both metric and imperial units if present */}
          {(product.weight_metric || product.width_metric) && (
            <section className="mt-6 border-t border-gray-200 pt-6">
              <h3 className="text-sm font-medium text-gray-900">Shipping & Dimensions</h3>
              <div className="mt-4">
                <dl className="grid grid-cols-1 gap-y-4 sm:grid-cols-2">
                  {product.weight_metric && (
                    <div>
                      <dt className="text-sm text-gray-500">Weight</dt>
                      <dd className="text-sm font-medium text-gray-900">
                        {product.weight_metric.toFixed(2)} kg / {product.weight_imperial?.toFixed(2)} lbs
                      </dd>
                    </div>
                  )}
                  {product.width_metric && (
                    <div>
                      <dt className="text-sm text-gray-500">Dimensions (W x H x D)</dt>
                      <dd className="text-sm font-medium text-gray-900">
                        {product.width_metric.toFixed(1)} x {product.height_metric?.toFixed(1)} x {product.depth_metric?.toFixed(1)} cm
                        <span className="text-gray-400 block sm:inline sm:ml-2">
                          ({product.width_imperial?.toFixed(1)} x {product.height_imperial?.toFixed(1)} x {product.depth_imperial?.toFixed(1)} in)
                        </span>
                      </dd>
                    </div>
                  )}
                </dl>
              </div>
            </section>
          )}

          <button className="mt-10 flex w-full items-center justify-center rounded-md border border-transparent bg-blue-600 px-8 py-3 text-base font-medium text-white hover:bg-blue-700">
            Add to Cart (Coming in Milestone 2)
          </button>
        </div>
      </div>
    </div>
  );
}

/**
 * Dynamic Metadata for SEO.
 * Ensures search engines see the correct title and description for each product.
 */
export async function generateMetadata({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const res = await apiFetch(`/products/${id}`);
  if (!res.ok) return { title: 'Product Not Found' };
  
  const product: Product = await res.json();
  
  return {
    title: `${product.name} | MyStore`,
    description: product.description,
    openGraph: {
      images: [product.images?.[0]?.url || '/mockups/placeholder-product.webp'],
    },
  };
}