# Shipyard design system (dark)

**Theme: precise, unhurried, drydock.** Shipyard is where software gets built and launched, so the UI borrows from naval drawings: hairline rules, blueprint figures, and one working colour. The product surfaces follow Linear's calm: hue-neutral greys, 13px UI type, nothing louder than it needs to be.

## The mark

`components/BrandMark.tsx` draws a ship's bow as two hull strakes split at the waterline. `tone="mono"` is for chrome; `tone="brand"` paints the hull below the waterline blue for brand moments (nav, favicon). `<Wordmark />` pairs it with the name. The favicon and app icon sources are in `public/brand/`.

## Colour

Tokens live in `app/globals.css`. Use tokens, never raw hex, in new UI.

| Token | Value | Use |
| --- | --- | --- |
| `--sy-bg` | `#08090a` | Page canvas |
| `--sy-chrome` | `#0b0b0c` | App sidebar, top bars, chat pane |
| `--sy-panel` | `#111112` | Inset content panel |
| `--sy-raised` | `#161618` | Inputs, composer, list cards |
| `--sy-hover` / `--sy-selected` | `#1c1c1f` / `#232326` | Row states |
| `--sy-line` / `-2` / `-3` | `#1f2023` / `#2a2b30` / `#3a3b42` | Hairlines, control borders, hover borders |
| `--sy-ink` … `--sy-ink-4` | `#f7f8f8` → `#64656b` | Text: primary, secondary, muted (5.6:1 on panel), placeholder |
| `--brand` | `#7186f3` | Blueprint blue |
| `--ok` / `--warn` / `--danger` | `#4cb782` / `#f2c94c` / `#eb5757` | Status (each has a `-wash` background) |

Neutrals are sampled from Linear's dark UI. **Brand blue is a signal, not decoration.** It marks focus, selection, the agent working, the element picker, and the send/create action. Primary buttons are light (`.sy-btn--primary`); blue buttons (`.sy-btn--brand`) are only for starting agent work. No gradients except where they model light (the keycap), no glow, no glass.

## Type

- **Inter Variable** with optical sizing (`@fontsource-variable/inter`) for everything. Product UI is 13px; marketing body is 16–18px; display headings run 600–620 weight at −0.035em to −0.042em.
- **Geist Mono** only for code, file paths, ports, branch names, ids and figure labels.
- Headlines can use the two-tone pattern: a statement in ink, then a continuation in `--sy-ink-4`.
- Sentence case everywhere. Buttons say what happens ("Create project", "Publish 4 files").

## Shape, depth, motion

- Radii: `--r-1` 4px (chips, keycaps) · `--r-2` 6px (buttons, inputs) · `--r-3` 8px · `--r-4` 12px (dialogs, panels) · `--r-5` 16px (hero prompt).
- Depth is tonal: surfaces step up in lightness with a hairline. Shadows (`--shadow-pop`, `--shadow-dialog`) are for floating layers only.
- Motion is 120–180ms and causal (`--t-fast`, `--t`, `--ease`). The landing's scroll story is the one orchestrated sequence. `prefers-reduced-motion` turns animation off globally.

## Shared primitives (`app/globals.css`)

`.sy-btn` (`--primary`, `--brand`, `--secondary`, `--ghost`, `--danger`; `--sm`, `--lg`, `--icon`), `.sy-input`, `.sy-field`, `.sy-kbd`, `.sy-dot[data-tone]`, `.sy-chip[data-tone]`, `.sy-mono`. Reach for these before writing a new control.

## Where things live

All CSS is global, so each surface owns a class prefix.

| Surface | Files | Prefix |
| --- | --- | --- |
| Landing | `components/Landing.tsx`, `components/landing/*`, `app/landing.css` | `lp-`, `sf-` (studio replica), `fig-` (blueprint figures) |
| App shell, dashboard | `components/AppShell.tsx`, `components/app-shell.css`, `app/dashboard/*`, `components/PromptComposer.tsx`, `components/CommandFinder.tsx` (⌘K) | `shell-`, `dash-` |
| Create flow, dialogs | `components/CreateProjectModal.tsx`, `SettingsPanel.tsx`, `GitHubRepositoryDialog.tsx`, `components/dialog.css` | `create-`, `dlg-` |
| Sign-in | `components/LoginForm.tsx`, `components/login.css` | `auth-` |
| Studio (project workspace) | `app/projects/[id]/page.tsx`, `app/workspace.css`, chat/agent/preview/code components and their CSS | `studio-`, `agent-`, `workbench-` |

## Prompt handoff

`lib/prompt-handoff.ts` carries a prompt through the create-to-preview flow: landing hero → sign-in (shows the saved prompt) → dashboard create dialog (name and starter suggested from the prompt) → the studio, which sends it as the first agent message once the workspace is ready. Everything is in `sessionStorage` for the current tab and degrades gracefully without it.
