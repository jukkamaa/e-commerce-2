import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  output: "standalone",
  async rewrites() {
    return [
      {
        source: "/api/v1/:path*",
        destination: "http://api:8080/api/v1/:path*", // Docker network internal URL for API
      },
    ];
  },
};

export default nextConfig;
