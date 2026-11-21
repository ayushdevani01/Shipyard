/** @type {import('next').NextConfig} */
const nextConfig = {
  experimental: { proxyTimeout: 190_000 },
  async rewrites() {
    // Vercel external rewrites cannot reach EC2's loopback/private addresses.
    // Keep browser requests same-origin so OAuth and __Host- session cookies
    // are still issued for the frontend domain, rather than the API hostname.
    const backend = (
      process.env.VERCEL === "1"
        ? process.env.SHIPYARD_API_PUBLIC_URL || "https://api.ship-yard.page"
        : process.env.SHIPYARD_API_INTERNAL_URL || "http://127.0.0.1:8088"
    ).replace(/\/$/, "");
    return {
      // Import and Publish callbacks use /api/v1/github to retain dashboard cookies.
      beforeFiles: [
        { source: "/api/:path*", destination: `${backend}/:path*` },
        { source: "/auth/github", destination: `${backend}/auth/github` },
        {
          source: "/auth/github/callback",
          destination: `${backend}/auth/github/callback`,
        },
      ],
    };
  },
  reactStrictMode: true,
};

module.exports = nextConfig;
