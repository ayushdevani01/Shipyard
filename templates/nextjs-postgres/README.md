# Next.js + Postgres (Shipyard template)

Starter template for Shipyard projects: **Next.js 16.2.12**, **React 19**, **Tailwind CSS 4**, **Drizzle ORM**, and **Postgres**.

## Quick start

Copy `.env.example` to `.env` and set `DATABASE_URL`:

```bash
DATABASE_URL=postgresql://postgres:postgres@localhost:5432/shipyard
```

Then install and run:

```bash
npm install
npm run dev
```

Open [http://localhost:3000](http://localhost:3000). The home page runs `SELECT now()` and shows the timestamp when Postgres is reachable, otherwise an offline message.

## Stack

- **Next.js 16.2.12** — App Router, Turbopack default
- **React 19**
- **Tailwind CSS 4** — `@tailwindcss/postcss`
- **Drizzle ORM** + **node-postgres** (`pg`)
- **LocatorJS** — `@locator/webpack-loader` (dev only) for source mapping

## Scripts

| Script | Description |
| --- | --- |
| `npm run dev` | Start dev server (Turbopack) |
| `npm run build` | Production build |
| `npm run start` | Serve production build |
| `npm run db:generate` | Generate Drizzle migrations after schema changes |
| `npm run db:migrate` | Apply migrations |
| `npm run db:studio` | Open Drizzle Studio |

## Environment variables

| Variable | Required | Description |
| --- | --- | --- |
| `DATABASE_URL` | Yes (for DB) | Postgres connection string |
| `NEXT_PUBLIC_PROJECT_ROOT` | No* | Absolute project root for element-picker path normalization (*seeded by Shipyard into workspace `.env`) |
| `NEXT_PUBLIC_PARENT_ORIGIN` | No | Dashboard origin fallback for local iframe testing (when `parentOrigin` query param is omitted); use frontend `:3100`, not preview `:3000` |

See `.env.example`.

## Element picker (Shipyard preview)

When embedded in the Shipyard dashboard iframe, append the parent origin to the preview URL:

```
https://preview.example.com/?parentOrigin=https://dashboard.example.com
```

`ElementClickBridge` uses `parentOrigin` as the `postMessage` `targetOrigin`. For local testing without the query param, set `NEXT_PUBLIC_PARENT_ORIGIN` to the dashboard origin (e.g. `http://localhost:3100`).

In development:

1. `@locator/webpack-loader` (via `turbopack.rules` in `next.config.js`) injects `data-locatorjs` attributes on JSX elements.
2. `ElementClickBridge` listens for clicks and sends `postMessage` to the parent:

```json
{
  "type": "shipyard:element_click",
  "file": "app/page.tsx",
  "line": 12,
  "col": 5,
  "tag": "button"
}
```

`ElementClickBridge` is mounted only in development (see `app/layout.tsx`).

### Turbopack config

```js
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
```

A commented webpack fallback is included in `next.config.js` for `next dev --webpack` / `next build --webpack`.

## Database

- **Client:** `lib/db.ts` — shared `pg` pool and Drizzle instance
- **Schema:** `lib/schema.ts`
- **Migrations:** Drizzle Kit (`drizzle.config.ts`), output in `./drizzle/`

```bash
npm run db:generate
npm run db:migrate
npm run db:studio
```

## Agent instructions

See [AGENTS.md](./AGENTS.md) (referenced from [CLAUDE.md](./CLAUDE.md)).

## Project layout

```
app/
  globals.css       Tailwind 4 entry
  layout.tsx        Root layout + dev ElementClickBridge
  page.tsx          Home — DB health check
components/
  element-click-bridge.tsx   Click → postMessage bridge
lib/
  db.ts             Pool, Drizzle, queryNow()
  schema.ts         Drizzle schema
drizzle/            Generated migrations (after db:generate)
drizzle.config.ts
next.config.js      Locator turbopack.rules
postcss.config.mjs
```
