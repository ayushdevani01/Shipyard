# Shipyard project instructions

## Working in this project

- Read the relevant files before editing. Keep changes within the user's request and preserve unrelated behavior, work in progress, and existing conventions. For a preview element selection, start with the referenced file and component.
- Reuse the current stack, components, and dependencies. Keep auth, data, and route contracts intact unless the request changes them. Keep secrets out of commits, client bundles, and output. Ask before destructive changes to user data.
- For work that creates or changes a visible interface, load the `shipyard-ui` skill. If a root `DESIGN.md` exists, use it for project-specific design decisions. Keep targeted edits consistent with the existing interface.
- Run the smallest relevant check for your changes. For user-facing work, use the running preview when available. Report what you verified and anything you could not check.

## Next.js + Postgres starter

- Use the App Router in `app/`, Tailwind in `app/globals.css`, and `@/` for shared modules. Keep components on the server unless they need browser state or events.
- Use `npm install` to set up dependencies, `npm run dev` for the dev server, and `npm run build` for a production build. Reuse the running Shipyard preview when it is available.
- Database code lives in `lib/db.ts` and `lib/schema.ts`. Read `DATABASE_URL` on the server. Use `npm run db:generate` for schema changes and check the migration before applying it. See `README.md` for standalone setup.
- Shipyard already supplies the local database configuration in `.env`. Leave its values private. For setup and variable names, read `.env.example`, `lib/db.ts`, and the README. UI work needs no environment-file access. If configuration is missing, report the variable name and the failing check without printing values or asking to inspect `.env`.
- Keep the development-only `ElementClickBridge` and Locator setup intact. The embedded preview serves the app under `/p/<projectID>`. Use `appPath` from `@/lib/app-path` for client-side fetches and raw asset URLs. Next.js `Link` handles the prefix itself.
