import { apiFetch } from '@/lib/api';
import ProductGrid from '@/components/ProductGrid';
import { Product, Category } from '@/types';
import Link from 'next/link';

export const dynamic = 'force-dynamic';

export const metadata = {
  title: 'Home | I Love Shopping',
  description: 'Welcome to the best place to shop online.',
};

export default async function Home() {
  // Fetch Featured Categories (limit to 4)
  let featuredCategories: Category[] = [];
  try {
    const categoriesRes = await apiFetch('/categories', { next: { revalidate: 3600 } });
    if (categoriesRes.ok) {
      const categoriesData: { items: Category[] } = await categoriesRes.json();
      featuredCategories = categoriesData.items?.slice(0, 4) || [];
    }
  } catch (error) {
    console.warn("Failed to fetch categories:", error);
  }

  // Fetch Featured Products (limit to 8)
  let featuredProducts: Product[] = [];
  try {
    const productsRes = await apiFetch('/products?limit=8', { cache: 'no-store' });
    if (productsRes.ok) {
      const productsData: { items: Product[] } = await productsRes.json();
      featuredProducts = productsData.items || [];
    }
  } catch (error) {
    console.warn("Failed to fetch products:", error);
  }

  return (
    <div className="flex flex-col min-h-screen">
      {/* Hero Section */}
      <section className="bg-blue-600 text-white py-20">
        <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 text-center">
          <h1 className="text-4xl font-extrabold tracking-tight sm:text-5xl lg:text-6xl">
            Summer Collection is Here
          </h1>
          <p className="mt-4 text-xl max-w-2xl mx-auto text-blue-100">
            Discover the latest trends in fashion, electronics, and home decor.
            Shop the new arrivals today and get free shipping on orders over €50.
          </p>
          <div className="mt-8 flex justify-center gap-4">
            <Link
              href="/products"
              className="px-8 py-3 text-base font-medium text-blue-600 bg-white rounded-md hover:bg-blue-50 md:text-lg"
            >
              Shop Now
            </Link>
          </div>
        </div>
      </section>

      {/* Featured Categories */}
      <section className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-16 w-full">
        <h2 className="text-3xl font-extrabold text-gray-900 mb-8">Shop by Category</h2>
        <div className="grid grid-cols-1 gap-y-10 sm:grid-cols-2 gap-x-6 lg:grid-cols-4 xl:gap-x-8">
          {featuredCategories.map((category) => (
            <Link key={category.id} href={`/products?category_id=${category.id}`} className="group">
              <div className="w-full aspect-w-1 aspect-h-1 bg-gray-200 rounded-lg overflow-hidden xl:aspect-w-7 xl:aspect-h-8">
                <div className="w-full h-48 bg-gray-300 flex items-center justify-center text-gray-500 group-hover:opacity-75 transition-opacity">
                  {/* Placeholder for category image */}
                  <span className="text-4xl">📦</span>
                </div>
              </div>
              <h3 className="mt-4 text-lg font-medium text-gray-900 group-hover:underline">
                {category.name}
              </h3>
            </Link>
          ))}
        </div>
      </section>

      {/* Featured Products */}
      <section className="bg-gray-50 py-16">
        <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8">
          <div className="flex justify-between items-center mb-8">
            <h2 className="text-3xl font-extrabold text-gray-900">Featured Products</h2>
            <Link href="/products" className="text-blue-600 hover:text-blue-500 font-medium">
              View all products &rarr;
            </Link>
          </div>
          <ProductGrid products={featuredProducts} />
        </div>
      </section>
    </div>
  );
}
