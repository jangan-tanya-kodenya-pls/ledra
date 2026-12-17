import type { NextConfig } from "next";

// Base URL of the Go REST API gateway (blockchain/cmd/api). The gateway has no CORS
// middleware, so the browser talks to this Next.js server and it proxies /api/v1/* there.
const API_URL = (process.env.API_URL ?? "http://localhost:8080").replace(/\/+$/, "");

const nextConfig: NextConfig = {
  cacheComponents: true,
  partialPrefetching: true,
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
  // The gateway's QR code encodes PUBLIC_BASE_URL + /api/v1/public/projects/:id. When
  // PUBLIC_BASE_URL points at this frontend, a phone scanning it (Accept: text/html) lands on
  // the citizen page instead of raw JSON; API calls (Accept: application/json) still pass through.
  async redirects() {
    return [
      {
        source: "/api/v1/public/projects/:id",
        has: [{ type: "header", key: "accept", value: ".*text/html.*" }],
        destination: "/p/:id",
        permanent: false,
      },
    ];
  },
  async rewrites() {
    return [
      { source: "/api/v1/:path*", destination: `${API_URL}/api/v1/:path*` },
      { source: "/backend/healthz", destination: `${API_URL}/healthz` },
      { source: "/backend/readyz", destination: `${API_URL}/readyz` },
    ];
  },
};

export default nextConfig;
