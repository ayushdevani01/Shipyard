# Local OpenCode testing

## Start

On Windows, from the repository root:

```powershell
.\scripts\dev-local.ps1
```

The launcher installs the pinned `@opencode/cli@2.1.4` into `scripts/opencode/`, builds the Go services and starts them with the dashboard at `http://127.0.0.1:3100`. It refuses to start if the normal service ports are already occupied. Install the dashboard dependencies once with `npm install` in `frontend/` before first use.

No GitHub or provider login is needed in this **loopback-only development mode**. `SHIPYARD_LOCAL_DEMO=1` is the existing app sign-in bypass; `SHIPYARD_MOCK_AGENTS=0` means the agent is real, not simulated. Do not expose this stack through a public tunnel while login is bypassed.

The launcher uses local compute, not Firecracker or AWS. Project code runs on this computer with the developer's OS permissions. This is for trusted local testing, not multi-tenant isolation. LaunchPad integration is not included.

## Free-only policy

`SHIPYARD_FREE_MODELS_ONLY=1` applies to both services. The picker and daemon admit only enabled OpenCode-provider coding models whose explicit input, output and cache prices are all zero. Unknown prices, paid models, subscription-backed zero-cost models from other providers, unavailable variants and other agent backends are rejected. A blank model resolves to an allowed free model, not an unchecked native default. There is no paid-provider or CLI fallback in this mode.

This uses OpenCode's own public provider path. It does not allocate credits or promise a token allowance. Free offers, limits, availability and data policies belong to the provider and can change. Never put private material into a free-model test without checking its data policy. Provider refusal is shown as an error, not hidden behind paid retries.

## State

- `.shipyard/local-state.json`: project metadata, canonical submitted chat, normalized event history, checkpoints and encrypted settings. Single-process development store with atomic replacement; production still uses MongoDB.
- `workspace/<project>/.opencode/`: isolated native OpenCode data/config/cache and the native session/version checkpoints. Preserve this with project code to preserve agent context.
- `.shipyard/logs/`: service output when started by the launcher. The launcher prints service PIDs. Existing manually managed services may instead write into their terminal sessions.

Reloading a project replays Shipyard history and reconciles the native REST transcript plus pending forms/permissions. Text endings replace streamed deltas. The daemon reconnects a dropped native event stream and reconciles final state; a dropped gRPC session can reopen for a later turn without automatically resubmitting an interrupted prompt.

The default starter shows “Database offline” when no local Postgres is configured. This does not prevent agent editing, file saves or the Next.js preview. The launcher does not provision a real database.

Preview access uses a short-lived, one-use ticket exchanged for a project-scoped cookie. If an old or resumed embed says “Open this preview from Shipyard” or reports an expired session, use **Reload preview** in the workspace toolbar to obtain a fresh grant. An intermittent resumed-embed failure was observed during verification; recovery and a subsequent fresh page load worked, but its cause remains unconfirmed.

The **Select elements** icon sits beside desktop/tablet/mobile in the preview header. It is a single toggle: on selects up to ten elements; off uses the app normally. It uses the requested Cursors-4U arrow URL with hotspot `28 24`, scoped only to the picker surface. There is no floating Interact/Select toolbar. Numbered, removable chips attach source locations and bounded text snippets to one prompt. Duplicate selections are ignored. Toggling off or Escape ends selection without clearing chips; Clear all removes draft selections. Accepted prompts clear submitted chips; failed requests retain them. Submitted selections remain visible in persisted history.

## Chats, child activity, plans and voice

The Agent header lists project chats and has a **New project chat** button. All chats share project files/preview but have independent Shipyard event logs and native OpenCode sessions. The original Main chat retains `.opencode/shipyard-session`; additional chats bind through `.opencode/shipyard-sessions/<Shipyard chat ID>`. Preserve the entire `.opencode` directory. The selected chat is remembered locally; provider secrets are not stored in the browser. One agent run per project is allowed to avoid concurrent file-edit races. A sibling chat cannot interrupt the active chat.

Click a subagent card header to open its read-only conversation beside the main chat. It shows the delegated prompt, reasoning, tools and responses with the same shadcn components and no composer. While running, native REST snapshots refresh every 1.5 seconds; this is polling, not a second model run. Refresh is also available manually. Backend controls validate the selected Shipyard chat and traverse native parent IDs (bounded to 16) before reading a child. No child prompt, approval, edit or cancellation actions are exposed.

OpenCode 2.1.4 gates `todowrite` behind `experimental.todo`; the private runtime explicitly enables it while preserving other config. Native tool updates drive the Plan panel. Prose lists are not silently treated as real todo updates. An authoritative native snapshot clears stale simulated plans and restores real todos. File names/types from canonical attachment metadata render above submitted user messages, including on reload; uploaded data URLs are not copied into canonical history metadata.

Voice input records locally with MediaRecorder (up to 60 seconds). Tap the microphone again to stop, transcribe and append editable text. A lazy Web Worker runs quantized `Xenova/whisper-tiny` using Transformers.js 4.3.1/WASM; Hugging Face model weights and the pinned runtime are downloaded on first use and cached by the library. Audio is decoded to 16 kHz mono and stays on device, with no hosted transcription API or key. Microphone permission still belongs to the user/browser. Cancel, silence detection, permission/errors and unmount cleanup are handled. **Add context → Transcribe audio locally** uses the same worker for an audio file, without attaching or sending that audio to OpenCode. Inference is on-device; only the resulting text is sent if the user submits it.

The dashboard sends coordinates only to the validated preview origin/window, and the bridge checks mode and viewport bounds before resolving a source location. The API validates and bounds the structured `elements` array; gRPC carries every element to the daemon, which composes their source context for OpenCode. The legacy single `element` field remains supported, but cannot be mixed with `elements`. Older bridges without the point-selection capability retain their native click path. The Shipyard Studio QA project includes a small counter to distinguish app interaction from source selection; this fixture is not part of new project templates.

## Module boundaries

| Layer | Ownership |
| --- | --- |
| shadcn components | Presentation, drafts, selections and explicit user actions; no provider credentials or native endpoint construction. |
| `frontend/lib/agent-state.ts` | Typed UI projection, snapshots/deltas, tool activity and patch rendering data. |
| Shipyard HTTP/orchestrator/gRPC | Local/production identity boundary, project ownership, persistence and event replay. |
| `opencode/catalog.go`, `control.go` | Discovery, free-model/variant policy and project-scoped controls. |
| `opencode/api.go`, `http_error.go` | Native JSON calls, bounded attachments and typed errors. |
| `opencode/run.go`, `turn.go` | Private process/session lifecycle, stream subscription, cancellation and reconciliation. |
| `opencode/events.go`, `history.go` | Native events and REST transcript into the stable Shipyard envelope. |
| OpenCode | Agent loop, model calls, tools and file edits. Official SolidJS UI is a reference, not a dependency of our React UI. |

## Verification

```powershell
go test ./src/...
go vet ./src/...
cd frontend
npm run lint
npm test
npm run build
```

Optional metadata/checkpoint checks do not invoke a model:

```powershell
$env:SHIPYARD_OPENCODE_BIN = "$PWD\scripts\opencode\node_modules\@opencode\cli\bin\opencode.exe"
$env:SHIPYARD_FREE_MODELS_ONLY = '1'
$env:SHIPYARD_TEST_OPENCODE_OPTIONS = '1'
go test ./src/service/daemon/opencode -run TestInstalledOpenCode -v -count=1
```

Opt-in real inference uses an anonymous free model and a disposable temporary workspace:

```powershell
$env:SHIPYARD_TEST_OPENCODE_LIVE = '1'
go test ./src/service/daemon/opencode -run TestInstalledOpenCodeFreeTurn -v -count=1
```

Tests cover zero/unknown/nonzero prices, paid/invalid-variant rejection before native POST, bare slash commands, structured history/form restoration, HTML fallback rejection, attachment containment, replay projection and local-state restart persistence. Live inference is separately opt-in, never part of the ordinary test suite.
