/** @type {import('next').NextConfig} */
const nextConfig = {
  basePath: process.env.SHIPYARD_PREVIEW_BASE_PATH || '',
  env: { NEXT_PUBLIC_SHIPYARD_BASE_PATH: process.env.SHIPYARD_PREVIEW_BASE_PATH || '' },
  allowedDevOrigins: (process.env.SHIPYARD_PREVIEW_ALLOWED_ORIGINS || 'localhost,127.0.0.1').split(',').map((origin) => origin.trim()).filter(Boolean),
  // LocatorJS injects data-locatorjs attrs in development only (env: "development").
  // Turbopack equivalent of the webpack rule documented at locatorjs.com/install/react.
  turbopack: {
    rules: {
      '**/*.{tsx,jsx}': {
        loaders: [
          {
            loader: '@locator/webpack-loader',
            options: { env: 'development' },
          },
        ],
      },
    },
  },

  // Webpack fallback (e.g. `next dev --webpack` / `next build --webpack`):
  // webpack: (config, { isServer }) => {
  //   if (!isServer) {
  //     config.module.rules.push({
  //       test: /\.(tsx|ts|jsx|js)$/,
  //       exclude: /node_modules/,
  //       use: [{ loader: '@locator/webpack-loader', options: { env: 'development' } }],
  //     });
  //   }
  //   return config;
  // },
};

module.exports = nextConfig;
