# Task: specify Shipyard's thin OpenCode adapter — research only

## What we are building

OpenCode will be installed in the project sandbox/Firecracker microVM and run as a private headless server. Shipyard provides its own shadcn frontend.

The integration is:

`Shipyard UI ↔ authenticated Shipyard adapter ↔ private OpenCode server in the project microVM`

OpenCode owns the agent loop, model-provider calls, tool execution and code edits. We are not rebuilding any of those things. We consume its public APIs and structured events, not a video or text rendering of its terminal interface.

**Your task is to document this adapter's exact input/output contract against the latest official OpenCode. Do not implement it and do not conduct a broad reverse-engineering project.**

## Boundaries

- Treat `D:/Projects/Shipyard` as read-only. Do not edit source, protobufs, dependencies, lockfiles, configuration, credentials or running services. No commits, pushes, PRs, deployments or cloud mutations.
- Write all findings and example payloads under `D:/Projects/shipyard-docs/opencode-upstream-audit/<research-date>/`. Preserve earlier work.
- Do not install or upgrade OpenCode in Shipyard. The user's installed CLI is not proof of the latest upstream API.
- No paid inference calls, provider sign-ins, secret retrieval or public exposure of a runtime. Optional probes must use a disposable loopback-only instance, without model calls or real-project mutations.
- A reference checkout, if necessary, may live under `D:/Projects/shipyard-docs/.research-cache/`. Do not run unreviewed lifecycle scripts. Prefer official docs, published OpenAPI/types and official client code; inspect server handlers only where necessary to resolve an unclear public contract.
- Distinguish verified facts, proposed adapter decisions, constructed fixtures and unknowns. A mock event does not prove live provider behavior.
- Stop after delivering documentation. **No app-code changes.**

## Establish the target version

Find the official docs and currently linked upstream repository. Starting references:

- https://opencode.ai/docs/
- https://github.com/anomalyco/opencode

Record the research date, latest stable tag and exact commit SHA. Use that stable version as the primary target. Check current default-branch changes only when a relevant public API differs; label unreleased behavior separately. Pin source citations to the inspected commit.

Do not assume endpoint names or event shapes from an older major version. The point is to discover the latest supported client/server contract, not to force the existing Shipyard bridge to be correct.

## Shipyard context

The UI is a black/neutral shadcn workspace with:

- Agent chat, Markdown/code blocks, exposed reasoning, tool activity, diffs, plans and usage.
- Composer controls for model, model-specific effort/variant, agent mode, slash commands, selected project files, uploaded text/images and stop/cancel.
- Approval and question/form cards.
- File explorer and editable source tabs.
- An independent app preview with viewport controls and select-element → source context → next prompt.

OpenCode remains the engine. It handles provider-specific requests. Do not design a second model-provider integration in Shipyard.

Some provisional bridge code already exists. Audit it against upstream rather than assuming there is no implementation or that its routes are verified. The local UI currently uses clearly labelled simulated events; live generation and provider-specific controls still require verification.

Read only enough of these existing files and tests to understand the adapter boundary:

| Area | Paths relative to Shipyard |
| --- | --- |
| UI and rendering | `frontend/components/ChatPanel.tsx`, `AgentTurn.tsx`, `AgentActivity.tsx`, `AgentRequests.tsx` |
| Browser-side contracts | `frontend/lib/agent-state.ts`, `agent-api.ts`, `agent-question.ts`, `types.ts`, `ws.ts` |
| Project page | `frontend/app/projects/[id]/page.tsx` |
| Trusted API | `src/handler/http/agent.go`, `server.go`, `history_writer.go` |
| Adapter/orchestration | `src/service/orch/agent_control.go`, `daemon.go`, `prompt.go`, relevant parts of `orchestrator.go` |
| VM-side OpenCode client | `src/service/daemon/agents/opencode.go`, `src/service/daemon/opencode/` |
| Internal transport | `proto/shipyard/v1/daemon.proto`, relevant gRPC handlers |
| Existing notes | `docs/ai-component-map.md`, `docs/ux-verification.md` |

Do not review unrelated infrastructure or redesign the application.

## Questions the research must answer

### 1. Connect to the server and the correct session

Identify the current package/start command, private binding, authentication, health/discovery API and API/schema version identification.

Explain the minimum sequence for creating or resuming a session associated with a project directory, submitting work, observing completion and cancelling it. Specify the IDs and scope needed on each request.

The browser must talk to Shipyard, not possess a VM's OpenCode password or select an arbitrary upstream URL. Explain only the project/user/session checks necessary to route the adapter safely.

### 2. Translate frontend actions into native requests

Produce an exact mapping table:

`UI action → Shipyard adapter input → native OpenCode method/path/body → response/acknowledgment → UI update`

Cover:

- Submit a normal prompt.
- Select a provider/model from the runtime's actual available-model metadata.
- Select a model-supported reasoning effort/variant; reset an incompatible choice when the model changes.
- Select an agent/build/plan mode when the runtime supports it.
- Discover and autocomplete slash commands; execute them with arguments and **with no arguments**.
- Attach a project file or uploaded text/image in the native supported format.
- Attach selected-element source context to an ordinary prompt.
- Cancel/stop an active turn.
- Reply once/always/reject to a permission request.
- Answer or reject questions/forms with the exact native field IDs and values.
- Load existing messages and reconnect to the active stream.

Distinguish a native executable command from a client-only UI slash shortcut. Do not proxy credential management, server administration or arbitrary shell commands just because a slash menu exists.

One known issue to inspect: a bare slash command can currently produce whitespace prompt text while Shipyard validates non-empty text. Document the correct native contract and the later fix location; do not make the fix.

### 3. Translate native output into shadcn UI state

For each relevant native event/part, show:

`exact event name + JSON → stable IDs/lifecycle → normalized state → UI component`

Cover text/Markdown, exposed reasoning, tool arguments/progress/output/errors, file read/edit/write/patch, code diffs, bash output, todos/plans, model/usage metadata, pending approvals/questions, retries, idle/completion and cancellation.

Specify:

- Which events are snapshots and which are deltas.
- How text or reasoning streams incrementally.
- Stable session/message/part/tool-call IDs.
- Replacement/removal, duplicate frames, ordering and reconnect/history reconciliation.
- Whether command output is streamed or only delivered on completion.
- How a model error or tool error reaches the UI without leaving it stuck working.
- Whether a subagent exposes parent summaries, child-session events or both; do not assume nested activity is automatically available.
- Which shadcn patterns have no structured native data. Mark these unsupported instead of inventing reasoning, citations, test results or checkpoint functionality.

Use the existing `docs/ai-component-map.md` as a UI checklist, not as an upstream source of truth. Assess whether the provisional `agent_event` / `shipyard.opencode.v1` envelope should be retained or corrected.

### 4. Model and effort popup: discover, forward, display

This is a metadata and request-mapping task, not a new provider gateway:

- Identify the runtime endpoints/fields for providers, available models, variants, supported modalities, defaults and context limits.
- Explain the exact native model/variant selection payload and whether it applies per request or persists in the session.
- Keep reasoning effort, context-window capacity, maximum output and agent mode distinct. Do not hard-code low/medium/high/max across all providers.
- Show where provider-specific translation is already handled by OpenCode. Only inspect that translation if the public contract is ambiguous.
- Determine whether “available” means listed, configured, connected or actually invocable. Do not promise that a model is free based on its name or presence in a registry. Report any explicit native pricing/free/availability metadata and its limits; verify a free offering with a current primary source only if recommending it.
- The user sometimes says OpenAI while meaning OpenCode. Keep OpenCode (engine) separate from OpenAI (one provider). Do not bypass OpenCode by calling OpenAI directly from our browser/backend.

### 5. Minimum adapter reliability/security

Keep this focused on the boundary:

- Authenticated project/session routing; upstream address and credentials controlled by the server.
- Preserve native identifiers and event semantics rather than flattening all output into log strings.
- Bounded attachments/tool output; safe Markdown; credentials excluded from browser output.
- Reconnect, cancellation, timeouts and stale permission/question replies.
- Native session state versus our displayed/persisted history: what IDs/state must be retained to resume correctly. Do not redesign all storage/sandbox infrastructure.
- Compatibility/version pinning so an OpenCode upgrade cannot silently break the UI.

## Reference implementation

Inspect the community React frontend only for the same I/O boundary:

https://github.com/AbdelftahZowail/opencode-webui

Record its commit and actual freshness. Look at how it sends prompts/controls and reduces native events into messages/tools. It is a secondary reference, not authority over the official protocol. Check licensing before recommending code reuse.

## What NOT to research

Do not reverse-engineer the full agent loop, prompt design, model intelligence, provider SDK internals, retrieval system or tool implementations. Do not redesign Firecracker hosting, billing, authentication, preview networking, deployment or databases.

A narrow look at source is justified only to establish an otherwise unclear public endpoint, event or client behavior. Stay focused on the thin adapter.

## Deliverables

Keep the output concise and implementation-ready:

1. `README.md` — pinned upstream version/SHA, short findings, supported/unknown items and index.
2. `api-contract.md` — server/session setup, action→endpoint table, exact payloads and acknowledgment/error semantics.
3. `event-ui-map.md` — native event catalog, snapshot/delta lifecycle and event→shadcn mapping with replay rules.
4. `adapter-handoff.md` — gaps in the existing Shipyard adapter, proposed minimal contracts, later edit locations and acceptance tests. **Do not implement.**
5. `fixtures/` — representative source-backed JSON/NDJSON, labelled captured versus constructed. Include citations and a brief evidence log in the Markdown files.

For each contract include official docs/OpenAPI/type/source references, preferably commit-pinned. Explicitly flag stable-versus-unreleased differences.

The handoff should let a later coding agent implement a small adapter, not build a new agent platform.

## Done when

A later developer can wire every supported UI control and render every supported streamed state using your documented native requests/events, without guessing. Unsupported behavior is clearly marked. The existing bridge has a targeted gap list. All output is in the requested documentation folder, Shipyard's code is unchanged, and you stop.
