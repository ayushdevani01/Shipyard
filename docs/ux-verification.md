# Shipyard workspace UX checkpoint

Date: 2026-10-24. The original UI/demo checkpoint below is historical. Real OpenCode integration now supersedes it; see [local OpenCode testing](local-opencode.md).

## Live integration checkpoint

Latest workspace update (2026-10-25), superseding the presentation-only checkpoint below:

- Clicking a subagent header opens an adjacent read-only chat. The original Return number 2 child loaded its delegated prompt and result from native REST, not the parent tool's result string. A new Inspect preview source child displayed real glob/read activity and the generated heading/button findings. The server validates selected-chat ownership and bounded descendant lineage. Running viewers poll; they do not run another agent.
- Created Chat 2 in Shipyard Studio. It initially had no Main chat messages and a distinct native checkpoint, while the preview/files stayed shared. The Main chat's original checkpoint/history was preserved. Sibling chat controls are rejected by ownership/project checks; only one agent run may edit a project at a time.
- After restarting both backend processes and reloading, Chat 2 was still selected with its plan, attachment message and native results. Switching to Main chat restored the original four subagents but none of Chat 2's test attachment/plan. A real attempt to read Chat 2's child under Main chat was rejected with HTTP 409.
- Real GLM-5.3-Flash Free invoked `todowrite` twice: first five pending tasks, then one completed/four pending. The Plan panel showed exactly `1 of 5 done`. The adapter now enables the runtime's experimental todo tool and treats native snapshot todos as authoritative, clearing old simulated plans.
- Uploaded synthetic `chat-upload-check.txt` through the UI. The filename appeared above the submitted bubble; the actual model read its token and returned `ORBIT-527`. Existing persisted attachment names also render without copying data URLs into canonical message metadata.
- Removed repeated Shipyard assistant-step headers and the Agent-header OpenCode badge. Busy text remains `Thinking…`.
- Preview has one picker toggle alongside desktop/tablet/mobile and no floating two-button toolbar. Two element chips were attached; the counter remained zero during selection. Turning the same toggle off removed capture; keyboard activation in the preview incremented the counter to one. Computed cursor matched the supplied remote WebP, hotspot `28 24`, fallback `auto`.
- Local speech transcription ran in the Codex embedded browser with the public Hugging Face JFK WAV fixture, producing editable text beginning `And so my fellow Americans ask not...` in the composer. This exercised decoding, 16 kHz mono conversion, lazy worker/model download, WASM inference and draft insertion without uploading audio. The physical microphone/permission prompt was not exercised and still needs a user test. Model download/cache and compute are client-side; no paid speech service is configured.
- Type checking, 43 frontend tests and production build passed. Full Go tests and vet passed; scoped-chat/checkpoint/descendant and abort-isolation tests were added. See `docs/local-opencode.md` for current operation and boundaries.

Presentation update, 2026-10-25: busy labels now read `Thinking…` instead of `OpenCode is working…`. The user's existing real four-subagent run renders four separate named cards with plain results 1, 2, 3 and 4. Task details display the delegated prompt as readable text; raw input/metadata/native wrappers are collapsed under Technical details. Existing history was used for browser verification rather than rerunning the tasks. Pending/running/completed/error/cancelled and replay mappings pass the new tests; all 39 frontend tests, type checking and the production build pass. Browser evidence: `.shipyard/screenshots/readable-subagent-results.png`. The shadcn layout and existing stream transport are unchanged.

Verified in the browser: no-login workspace load; free-only model picker; real Big Pickle read/edit tools; native unified patch; heading changed from `Built in Shipyard` to `Shipyard is alive`; Next.js HMR reflected the edit. A live Beam question tool produced Dark/Light options, the pending form survived a page reload, and the answer was accepted through the native form route. Existing project/chat metadata survived the API restart after migration into the local file store.

Element selection uses a dashboard-owned capture surface. Validated pointer coordinates go to the isolated preview bridge, which resolves the actual element and its Locator source metadata; no cross-origin DOM access is used by the dashboard. Browser coordinate clicks on the heading and a real button attached two numbered source chips to the same draft. Selecting the button did not increment its counter. Multi-select stays active after each click, using a custom arrow/plus cursor; Interact and Escape remove capture without clearing the selections. Individual removal and re-selection were verified. The template and both existing projects' original bridge files were updated; application source outside the dedicated QA fixture was preserved.

The real two-element edit flow also passed: the API persisted both selections, the gRPC/daemon formatter supplied both source locations to Big Pickle, and native edit tools added `data-shipyard-selection-check="multi"` to the selected h1 and button in their separate source files. Both attributes appeared in the live preview DOM. Submitted chips moved into the canonical chat turn and the composer cleared them.

Also verified live: Stop while a native question tool was waiting → pending card removed, tool marked Stopped, composer idle; a subsequent native REST sync reported idle with zero pending requests. Native default effort is filtered against actual selectable variants (the internal `default` sentinel is not submitted as a variant). Source attachment was exercised through the editor's Add to chat action.

The attached-file turn completed with the exact heading from the source: `Shipyard is alive`. Type checking, all 34 frontend tests, the production frontend build, the full Go package tests and vet checks passed after the multi-select changes. The dedicated QA fixture's React counter incremented through keyboard activation in Interact mode; the user separately confirmed normal mouse clicks increase the count. Direct mouse dispatch into the child iframe remains unsupported by this browser automation, but parent-surface selection clicks are verified. Browser dictation/permissions were not exercised. No LaunchPad/cloud deployment was performed.

Final reload checks: the cancelled tool restored as Stopped rather than a later failure bubble, and the submitted multi-element source badges and completed two-file edit answer survived a full page reload. One earlier resumed preview displayed an access error; Reload preview obtained a fresh grant and restored the app. That intermittent access failure was not root-caused and is not recorded as fixed. Current multi-select browser evidence is `.shipyard/screenshots/multi-element-selection.png`; the earlier core-flow evidence is `.shipyard/screenshots/opencode-local-live.png`.

## Scope and evidence

The verified story is: a person opens a project → sees persisted chat and a real sandbox preview → inspects agent activity → opens/edits a source file → saves through the authenticated API and daemon → sees the changed application in the preview.

| Boundary | Result | Evidence |
| --- | --- | --- |
| Workspace composition | Checked in browser | Black/neutral shadcn workspace, chat left, code/preview right, model menus, visible connection state. |
| Chat replay | Checked in browser and tests | Opening a separate browser tab restored the existing user turn, simulated assistant text, reasoning/tools, plan and reported usage without duplicate turns. |
| Model/effort controls | Checked with demo options | Selected Simulated OpenCode and its `deep` variant from runtime-provided menus. This does not prove a real provider accepts that selection. |
| Tool/diff UI | Checked in browser | Expanded the sample edit to inspect actual fixture arguments, patch and explicitly labelled simulated result. Fixed duplicate +/- markers in diff lines. |
| File explorer/editor | Checked in browser | Source tree, source tab, syntax-highlighted editor, dirty state and Save. File attachment action added a project-file chip to the composer. |
| Save → daemon → preview | Checked in browser | In the dedicated QA project, changed the starter heading from `Next.js + Postgres` to `Built in Shipyard`, clicked Save, observed Saved status, and observed the new heading in the real preview. |
| Preview viewport | Checked in browser | Mobile 390px mode rendered a contained mobile viewport; switching interaction mode worked. |
| Element selection | Checked end to end + protocol tests | Two source chips targeted two native file edits in one real prompt. Selection persists between clicks, chips can be individually removed, and Interact/Escape release capture. Tests cover coordinate scaling/bounds, origin/window validation, deduplication, ten-selection limit, structured transport formatting and history replay. Normal keyboard interaction was verified and the user confirmed normal mouse interaction. |
| Permissions/questions | Contract/fixture tests only | Forms preserve native field keys and values; pending/error/success handling and explicit acknowledgment are tested. No live approval was submitted. |

## Issue found and fixed

Saving the QA application's source triggered a Tailwind auto-detection/PostCSS error from invalid scanned class candidates. The template stylesheet and dedicated QA workspace now use explicit source directories instead of an unrestricted scan. The preview recovered and rendered the saved heading. Existing user-created workspaces were not bulk-rewritten.

The template registers `app`, `components`, `lib`, `src` and `pages` as sources. An application using a different source directory must register it as appropriate.

## Automated checks

- `frontend`: TypeScript check passed.
- `frontend`: 27 tests passed, covering event projection/replay, malformed/duplicate frames, tool states, native user echoes, question mappings and preview bridge validation.
- `frontend`: production build passed.
- `go test ./src/...`: passed across the API, orchestration, daemon, streaming, auth, file API and supporting packages.
- Additional attachment tests verify bounded data URLs, immutable source bytes, private-path rejection and credential redaction. These are defensive source changes from the earlier bridge work, not evidence of a live provider call.

The small final diff-marker rendering change was checked in the browser and by the frontend type checker after the production build.

## Deliberately not claimed

- This is not certification of every interaction, every screen size or every accessibility assistive technology.
- Live paid-model generation, provider-specific variants, slash execution, approvals and questions still need an upstream contract audit and live integration verification. The demo does not edit files, run a build or spend model credits; manual editor saves do edit real project files.
- Bare slash commands with no arguments need particular attention: the current composer may submit whitespace arguments while the current server requires non-empty prompt text. The next integration specification must define the correct behavior; no frontend workaround should invent the native command contract.
- Microphone recording/transcription was not exercised. It depends on browser support, permission and the browser's speech service.
- Upload controls exist and validation is tested, but this checkpoint does not claim every attachment format was exercised with a real model.
- The terminal view displays agent command output; it is not a general interactive PTY.
- Checkpoint restore, structured citation/test-result adapters, nested child-session traces and source-persisted visual style editing are not completed merely by displaying their corresponding UI patterns.
- LaunchPad deployment remains deferred. Local database status correctly displays offline when Postgres is unavailable.
- Local demo API state is in memory; restarting it resets that test metadata/history. An earlier demo-state archive was saved under `.shipyard/local-demo-before-ui-restart.json`; project source files were preserved.

## Handoff

Give the next agent `docs/handoffs/opencode-upstream-research.md`. It requires a fresh official upstream version/commit audit and documentation-only output under `D:/Projects/shipyard-docs/opencode-upstream-audit/<research-date>/`. Existing bridge source is provisional and must be compared with upstream, not assumed to be complete or correct.
# Cleanup and GitHub verification — 2026-10-25

Removed unused UI/auth source and inactive artifacts from the active tree into a recoverable ignored archive. Split orchestration into project, prompt, settings and deployment domains, and moved model controls into one focused component. Existing shadcn chat/editor/preview behavior remains the reference UX.

Added separate GitHub import/publish dialogs and strict server-side repository authorization. All three GitHub Apps were registered on ayushdevani01, their exact minimal permissions and empty event lists were verified through GitHub metadata, and live identity-only OAuth reached the signed-in dashboard. The Import dialog showed separate installation and connection actions. No repositories were installed, imported, created or published on GitHub during this verification.

Final checks passed: the full Go package suite, vet, frontend type checking, all 43 frontend tests and the production frontend build. New tests cover OAuth state/PKCE/account binding, encrypted owner/purpose persistence, refresh rotation, selected-repository enforcement and revocation, explicit private creation, stale-head rejection, workspace source/filtering and child-process credential isolation. Repository operations use a mock GitHub server for these tests; live repository E2E still needs a user-selected Next.js repository.

The no-login playground was restored with the original projects and history. GitHub-enabled testing uses `./scripts/dev-local.ps1 -GitHubAuth` and a separate control-plane store. Registration evidence: `.shipyard/screenshots/github-apps-registered.png`.

