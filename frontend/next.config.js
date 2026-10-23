/** @type {import('next').NextConfig} */
const nextConfig = {
  experimental: { proxyTimeout: 190_000 },
  async rewrites() {
    const backend =
      process.env.SHIPYARD_API_INTERNAL_URL || "http://127.0.0.1:8088";
    return {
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
