# Agent guide — Next.js + Postgres template

Shipyard stack template: **Next.js 16.2.12**, **React 19**, **Tailwind CSS 4**, **Drizzle ORM**, **Postgres** via `DATABASE_URL`.

## Shipyard workspace

When a project is created in Shipyard, the control plane seeds `templates/nextjs-postgres` into the project workspace and writes `.env` with `DATABASE_URL` and `NEXT_PUBLIC_PROJECT_ROOT`. Do not manually copy this template for Shipyard projects.

For standalone local dev, work in this directory and set env vars yourself (see below).

## Stack

| Layer | Choice |
| --- | --- |
| Framework | Next.js 16 App Router, Turbopack default (`next dev`) |
| UI | React 19, Tailwind CSS 4 |
| CSS | `app/globals.css`: `@import "tailwindcss"`; `postcss.config.mjs`: `@tailwindcss/postcss` — no `tailwind.config` |
| Database | Postgres via `pg` + Drizzle ORM |
| Element picker | `@locator/webpack-loader` 0.5.1 (dev) + `ElementClickBridge` |

## Environment

Shipyard sets `DATABASE_URL` and `NEXT_PUBLIC_PROJECT_ROOT` in workspace `.env` at seed time. Locally, copy `.env.example`:

```bash
DATABASE_URL=postgresql://user:pass@host:5432/dbname
```

Optional — normalize Locator absolute paths to project-relative:

```bash
NEXT_PUBLIC_PROJECT_ROOT=/absolute/path/to/workspace
```

## Agent credentials (MicroVM)

Shipyard runs coding agents (`claude`, `codex`, `opencode`) inside the project MicroVM. Credentials are **not** part of the Next.js app `.env` — inject them via the daemon process env and/or `workDir/.shipyard/secrets.env` (loaded by `LoadSecretsEnv` / merged with `MergeRunEnv` before each agent run). Do not commit secrets or `secrets.env`.

### Mock mode

Set `SHIPYARD_MOCK_AGENTS=1` on the daemon to emit deterministic mock agent events (no CLI/binary required). A missing provider binary is an error, never an implicit mock run.

### Secrets injection

Control plane writes `KEY=value` lines to `.shipyard/secrets.env` (mode `0600`). Blank lines and `#` comments are ignored. Caller-provided env wins on key conflicts when using `MergeRunEnv`.

Typical keys Shipyard may inject from user settings:

| Key | Role |
| --- | --- |
| `ANTHROPIC_API_KEY` | Claude API key |
| `CLAUDE_CODE_OAUTH_TOKEN` | Claude Pro/Max OAuth token |
| `OPENAI_API_KEY` | OpenAI / OpenCode provider key |
| `DATABASE_URL` | Project Postgres URL |

You may also place `CODEX_API_KEY` and OpenCode server auth vars in the same file for automation.

### Claude

Prefer subscription OAuth; fall back to API key. The Claude provider fills from the process env if neither is already in the secrets map (OAuth first).

```bash
# One-time on a machine with Claude Code CLI logged in:
claude setup-token
# Paste/store the token as CLAUDE_CODE_OAUTH_TOKEN (settings → secrets.env)

# Or API key:
ANTHROPIC_API_KEY=sk-ant-…
```

Do not sync `~/.claude/.credentials.json` into project storage; use the env token.

### Codex

For headless `codex exec` automation, set:

```bash
CODEX_API_KEY=…
```

### OpenCode

- Provider auth: run `opencode auth login` in the MicroVM (or supply provider keys such as `OPENAI_API_KEY` in `secrets.env`).
- Default path: daemon starts a private `opencode serve` on an available loopback port and reuses the native session through its HTTP APIs. The server stops after the turn, but the session data remains. Startup/health failures can fall back to `opencode run --format json --continue`.
- Attach to an existing serve: `OPENCODE_SERVE_URL=http://127.0.0.1:4096` → `opencode run --attach …`
- Optional serve port override: `OPENCODE_SERVE_PORT`
- Shipyard isolates XDG data/config/state/cache under the workspace `.opencode/` directory, saves the native session ID, and reuses it on subsequent turns. Keep that state with workspace checkpoints; do not publish it to GitHub.
- Protect serve with basic auth: `OPENCODE_SERVER_PASSWORD` (optional `OPENCODE_SERVER_USERNAME`, default `opencode`)

### Quick reference

| Variable | Required? | Used by |
| --- | --- | --- |
| `SHIPYARD_MOCK_AGENTS` | Optional (`1` = mock) | Daemon |
| `CLAUDE_CODE_OAUTH_TOKEN` | One of OAuth/API for Claude | `claude` |
| `ANTHROPIC_API_KEY` | One of OAuth/API for Claude | `claude` |
| `CODEX_API_KEY` | For real Codex runs | `codex exec` |
| `OPENAI_API_KEY` | Often for OpenCode/OpenAI | OpenCode / settings |
| `OPENCODE_SERVE_URL` | Optional (attach to existing serve) | OpenCode provider |
| `OPENCODE_SERVE_PORT` | Optional (default: available port) | OpenCode serve |
| `OPENCODE_SERVER_PASSWORD` | Recommended if serve is exposed | OpenCode HTTP |
| `OPENCODE_SERVER_USERNAME` | Optional (default `opencode`) | OpenCode HTTP |

## Development

```bash
npm install
npm run dev
```

Home page calls `queryNow()` (`SELECT now()`); shows a timestamp when Postgres is reachable, otherwise an offline message.

## Element picker (Shipyard preview)

In development, Locator is configured in `next.config.js` under `turbopack.rules['**/*.{tsx,jsx}']` with `env: 'development'`. It injects `data-locatorjs="/abs/path:line:col"` on JSX elements.

`components/element-click-bridge.tsx` listens for clicks, finds the nearest `[data-locatorjs]`, and posts to the parent iframe:

Click capture is enabled only after the dashboard sends `shipyard:picker` from the validated parent window and origin. Selection mode highlights elements and prevents navigation for the selected click. Normal clicks are not intercepted.

```json
{
  "type": "shipyard:element_click",
  "file": "app/page.tsx",
  "line": 12,
  "col": 5,
  "tag": "button"
}
```

**`parentOrigin` is required.** The preview URL must include `?parentOrigin=<dashboard origin>` (used as `postMessage` targetOrigin). Without a valid http(s) origin, clicks are silently ignored. Shipyard's dashboard adds this param automatically. For local non-iframe testing, set `NEXT_PUBLIC_PARENT_ORIGIN` to the dashboard origin (e.g. `http://localhost:3100`), not the preview app port.

`NEXT_PUBLIC_PROJECT_ROOT` should match the MicroVM workspace root when absolute paths need stripping.

A commented webpack fallback exists in `next.config.js` for `next dev --webpack`.

## Database / Drizzle

- `lib/db.ts` — `pg` Pool, nullable `db`, `queryNow()`, re-export `sql`
- `lib/schema.ts` — add tables here (currently empty)
- `drizzle.config.ts` — schema `./lib/schema.ts`, migrations `./drizzle/`

```bash
npm run db:generate   # after schema changes
npm run db:migrate
npm run db:studio     # optional Drizzle Studio
```

## Conventions

- App Router (`app/`). Prefer Server Components; mark client components with `'use client'`.
- Import shared code via `@/` path alias.
- Keep `ElementClickBridge` mounted only in development (already wired in `app/layout.tsx`).
- Embedded preview uses a `/p/<projectID>` base path. For client-side API requests and raw asset URLs use `appPath('/api/...')` from `@/lib/app-path`, e.g. `fetch(appPath('/api/health'))`. Do not hard-code preview IDs. Next.js `Link` handles its own base path; do not prefix it twice. Production builds have an empty prefix.
- Do not commit `.env` or secrets.

## File map

```
app/                    Routes, layouts, globals.css (@import "tailwindcss")
components/             element-click-bridge.tsx
lib/db.ts               Pool + Drizzle + queryNow()
lib/schema.ts           Drizzle table definitions
drizzle.config.ts       Drizzle Kit config
postcss.config.mjs      @tailwindcss/postcss plugin
next.config.js          turbopack.rules for Locator (**/*.{tsx,jsx})
package.json            Next ≥16.2.11 + @locator/webpack-loader (dev)
tsconfig.json           @/* path alias
.env.example            DATABASE_URL + optional picker origins
.gitignore
AGENTS.md / CLAUDE.md   Agent guide (@AGENTS.md)
README.md
drizzle/                Generated migrations (after db:generate)
```
