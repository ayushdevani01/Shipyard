# Aster & Thread

A clothing storefront starter supplied in `Clothing-main.zip`, adapted for Shipyard.

## Run

```sh
npm ci
npm run dev -- --host 0.0.0.0
npm run build
```

React 19, TypeScript, Vite, Tailwind CSS, and Motion. Includes shop/category filters, product pages, a lookbook, about/contact pages, wishlist, and a shopping bag. Product images are bundled in `public`.

Edit `src/data/products.ts` for products and ordering links, `src/pages` for content, and `src/index.css` / `tailwind.config.js` for styling. Public assets use Vite's base URL so gallery previews work under `/starters/react-clothing/`.

Bag and wishlist are in-memory demo state. Replace sample contact/social details and connect forms, persistence, and checkout before using this as a real store. Production hosts need SPA routing fallback for browser routes.
