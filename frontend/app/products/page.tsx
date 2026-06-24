import { apiFetch } from '@/lib/api';
import ProductGrid from '@/components/ProductGrid';
import FilterSidebar from '@/components/FilterSidebar';
import ProductSort from '@/components/ProductSort';
import { Product, Category } from '@/types';

export default async function ProductsPage(props: {
  searchParams: Promise<{ q?: string; category_id?: string; min_price?: string; max_price?: string; sort?: string; brand?: string; min_rating?: string }>;
}) {
  const searchParams = await props.searchParams;
  const validParams = Object.entries(searchParams)
    .filter(([, v]) => v != null)
    .reduce((acc, [k, v]) => ({ ...acc, [k]: v }), {});
  const query = new URLSearchParams(validParams as Record<string, string>).toString();

  // Concurrent fetching: Fetch products, categories, and brands simultaneously for better performance
  const [productsRes, categoriesRes, brandsRes] = await Promise.all([
    apiFetch(`/products?${query}`, { cache: 'no-store' }),
    apiFetch(`/categories`, { next: { revalidate: 3600 } }), // Cache categories for 1 hour
    apiFetch(`/products/brands`, { next: { revalidate: 600 } }) // Cache brands for 10 minutes
  ]);

  const productsData: { items: Product[] } = await productsRes.json();
  const categoriesData: { items: Category[] } = await categoriesRes.json();
  const brandsData: { items: string[] } = await brandsRes.json();

  return (
    <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-10">
      <div className="flex flex-col lg:flex-row gap-x-8">
        {/* Pass categories and brands from Server to Client Component */}
        <FilterSidebar categories={categoriesData.items || []} brands={brandsData.items || []} />

        <div className="flex-1">
          <div className="flex justify-between items-center mb-6">
            <h1 className="text-3xl font-bold text-gray-900">
              {searchParams.q ? `Results for "${searchParams.q}"` : 'Catalog'}
            </h1>
            <ProductSort />
          </div>

          <ProductGrid products={productsData.items || []} />
        </div>
      </div>
    </div>
  );
}