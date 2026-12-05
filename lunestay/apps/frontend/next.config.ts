import type { NextConfig } from "next";

/**
 * API_INTERNAL_URL is where the Go service listens. The rewrite below is what
 * makes the browser see a single origin: /api/* is proxied through to Go, so
 * the session cookie stays first-party and CORS never enters the picture.
 */
const apiInternalURL = process.env.API_INTERNAL_URL ?? "http://localhost:8080";

const nextConfig: NextConfig = {
  reactCompiler: true,
  async rewrites() {
    return [
      {
        source: "/api/:path*",
        destination: `${apiInternalURL}/api/:path*`,
      },
    ];
  },
};

export default nextConfig;
