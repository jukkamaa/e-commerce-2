import type { Metadata } from "next";
import { Geist, Geist_Mono } from "next/font/google";
import "./globals.css";
import { AuthProvider } from "@/context/AuthContext";
import { CartProvider } from "@/context/CartContext";
import Navbar from '@/components/Navbar';

const geistSans = Geist({
  variable: "--font-geist-sans",
  subsets: ["latin"],
});

const geistMono = Geist_Mono({
  variable: "--font-geist-mono",
  subsets: ["latin"],
});

export const metadata: Metadata = {
  title: {
    template: "%s | I Love Shopping",
    default: "I Love Shopping | Best E-Commerce Deals",
  },
  description: "Discover a wide range of fashion, electronics, and home decor. Experience secure, fast, and delightful shopping.",
  metadataBase: new URL("http://localhost:3000"),
  openGraph: {
    type: "website",
    locale: "en_US",
    url: "http://localhost:3000",
    siteName: "I Love Shopping",
    title: "I Love Shopping | Premium B2C Platform",
    description: "Discover and shop for summer collections, premium devices, and daily essentials with built-in secure payments and fast delivery.",
    images: [
      {
        url: "/mockups/placeholder-product.webp",
        width: 1200,
        height: 630,
        alt: "I Love Shopping Platform Logo",
      },
    ],
  },
  twitter: {
    card: "summary_large_image",
    title: "I Love Shopping | Premium B2C Platform",
    description: "Discover and shop for summer collections with built-in secure payments and fast delivery.",
    images: ["/mockups/placeholder-product.webp"],
  },
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="en">
      {/* Lisätään fonttimuuttujat ja antialiased-luokka bodyyn */}
      <body className={`${geistSans.variable} ${geistMono.variable} antialiased bg-gray-50 min-h-screen`}>
        <AuthProvider>
          <CartProvider>
            {/* Nyt myös Navbar tietää, onko käyttäjä kirjautunut sisään! */}
            <Navbar />
            <main>
              {children}
            </main>
          </CartProvider>
        </AuthProvider>
      </body>
    </html>
  );
}