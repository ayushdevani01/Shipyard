# Shipyard React project

- Read the relevant files and preserve existing work. Keep changes scoped to the user's request.
- Use React and Vite within the current project. The app starts in `src/App.jsx`. Use `npm run build` to verify it.
- For visible UI changes, load the `shipyard-ui` skill. Read `DESIGN.md` when present and check the preview where available.
- Preserve the Vite preview base path. Use relative links or `import.meta.env.BASE_URL` for app assets.
- Keep credentials in server-side configuration and out of the frontend bundle.
- Use `.env.example` and the README to understand configuration. Leave `.env` and `.env.*` values private. UI work needs no environment-file access. If configuration is missing, report the variable name and the failing check without printing values or asking to inspect `.env`.
