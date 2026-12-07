# Antigravity Composer Telemetry & Glow — Design Document

**Date:** 2026-12-04  
**Workspace:** `~/WORK/agy-tools`  
**Target Surface:** Antigravity Desktop 2.0 (Electron, Linux)

---

## 1. Intent & Why

When working in long Antigravity Desktop sessions, users lack immediate, at-a-glance visibility inside the chat composer into:
1. How full the current conversation's context window is — both as a **percentage** and as **exact current tokens vs. model limit** (so they know when to `/compact` or branch before hitting quality degradation or auto-compaction).
2. How fast the active model/reasoning tier is generating tokens (**`tok/s`**).
3. A subtle **top aurora/rainbow glow accent** along the upper border of the composer box matching the user's reference UI mockup.

This tool delivers all three directly inside Antigravity Desktop's chat composer bar without modifying application binaries (`app.asar`) or breaking auto-updates.

---

## 2. Goals, Non-Goals, and Anti-Goals

### Goals
- **Context Window Widget (inline in composer toolbar):**
  - Circular progress ring + percentage + compact `current / limit` directly next to the model selector (e.g., `◯ 51.9% · 519k / 1M`).
  - Hover popover displaying exact comma-formatted counts (`519,120 / 1,000,000 tokens`), remaining tokens, breakdown of `cache_read_tokens` (with cache hit %) vs. new `input_tokens`, latest `output_tokens`, and detected model ID.
  - Visual threshold states: neutral (`< 70%`), warning amber (`70%–84.9%`), critical red (`>= 85%`).
- **Token Throughput Meter (inline in composer toolbar):**
  - Speedometer icon + `XX.X tok/s` showing post-step generation speed for the latest completed response (with subtle active/streaming indicator while a response is in flight), plus tooltip details (output tokens & elapsed duration).
- **Top Aurora / Rainbow Glow Border:**
  - Smooth multi-color gradient glow (purple → magenta → red → orange → yellow → green) **clipped inside the top inner rim** of the rounded composer container (starting around ~32% from the left and fading softly downward ~8–12px inside the top edge, keeping the crisp outer pill border intact as in the reference screenshot).
  - Adapts cleanly to both Light and Dark themes.
  - Configurable mode (`always`, `active-only` when agent is generating, or `off`).
- **Zero-Invasive Local Attachment (Approach B via Local CDP):**
  - Attaches to all matching Antigravity Electron workbench renderer targets over loopback-only Chrome DevTools Protocol (`127.0.0.1`).
  - Zero edits to `app.asar` or files under `~/Applications/Antigravity/`.
- **Clean Lifecycle CLI & Auto-Start:**
  - `install` / `uninstall` / `start` / `stop` / `status` commands.
  - `install` patches `~/.local/share/applications/antigravity-2.0.desktop` and wraps `~/.local/bin/antigravity` (backing up both originals) to pass `--remote-debugging-port=<port> --remote-debugging-address=127.0.0.1`, and sets up a resident `systemd --user` service (`agy-composer.service`, with PID-file fallback if systemd user session is unavailable) that passively reconnects whenever Antigravity is running.
  - `uninstall` stops the service, tears down injected DOM, and restores both launcher files from backup.
- **Configurable Model Limits & Toggles:**
  - Built-in model context limit table + user-editable JSON config (`~/.config/agy-composer/config.json`) to override limits or toggle individual features (`context`, `speed`, `glow`).

### Non-Goals
- No official Antigravity Aux Pane / Sidecar dashboard UI (explicitly excluded when user selected Approach B).
- No API proxying, network MITM, OAuth/credential handling, quota/rate-limit manipulation, or multi-account switching.
- No `app.asar` unpacking/repacking.
- No macOS/Windows installer packaging in v1 (architecture stays portable Node.js, but launcher integration targets Linux `.desktop` / shell wrapper first).

### Anti-Goals (failure even if technically working)
- Breaking Antigravity Desktop launch or auto-updates.
- Interfering with composer typing, `@` mentions, `/` commands, focus, or Enter-to-send.
- Binding CDP to any non-loopback network interface (`0.0.0.0`).
- High CPU/memory overhead from re-reading entire multi-MB `transcript.jsonl` files repeatedly.
- Showing fabricated or nonsensical `tok/s` values (e.g., `Infinity`, `NaN`, or `0.01 tok/s` from idle gaps).

---

## 3. Approaches Considered

| Approach | Summary | Trade-offs | Decision |
| :--- | :--- | :--- | :--- |
| **A. Official Plugin + Sidecar (`AUX_PANE`)** | Native `plugin.json` + `sidecar.json` using `sidecar_sdk`, rendering in Aux Pane + tab title. | 100% official API, zero app coupling, but **cannot** render inside the chat composer bar or add the rainbow top border. | Rejected (doesn't match target UI placement). |
| **B. Composer UI Injector for Antigravity Desktop** | Lightweight Node.js daemon attaches to local Electron renderer via loopback CDP (`--remote-debugging-port`) and injects CSS + DOM telemetry widgets fed by local `transcript.jsonl`. | Matches reference UI 100%, zero modification to `app.asar`, survives app updates; requires launching Antigravity with `--remote-debugging-port` and resilient DOM anchoring. | **Selected** by user (with zero-invasive CDP chosen over brittle `app.asar` patching). |
| **C. Hybrid (Sidecar + Composer Injector)** | Official Sidecar backend + Aux Pane dashboard plus optional composer injector. | Extra fallback surface, but adds unnecessary Aux Pane UI scope not requested by user. | Rejected (YAGNI). |

---

## 4. Constraints & Verified Local Environment

- **Runtime:** Linux, Node.js `v22.21.1` (native `WebSocket`, `fetch`, `node:test`, `node:fs`, `node:http` — **zero third-party runtime npm dependencies**).
- **Antigravity Desktop:** `~/Applications/Antigravity/antigravity` (Electron 44.x), desktop entry at `~/.local/share/applications/antigravity-2.0.desktop`, CLI symlink/wrapper at `~/.local/bin/antigravity`.
- **Transcript Data Source:** `~/.gemini/antigravity/brain/<conversationId>/.system_generated/logs/transcript.jsonl`.
  - Verified `PLANNER_RESPONSE` JSONL records contain:
    - `model` (e.g., `"gemini-4-neon-high"`)
    - `input_tokens` (uncached prompt tokens)
    - `cache_read_tokens` (cached prompt tokens)
    - `output_tokens` (completion tokens)
    - `created_at` (ISO-8601 UTC timestamp, 1s resolution)
    - `step_index`, `status` (`"DONE"`, etc.)
- **Pre-Implementation Verification Gate (First Task):** Verify on this machine that launching Antigravity Desktop with `--remote-debugging-port=<port> --remote-debugging-address=127.0.0.1` exposes `http://127.0.0.1:<port>/json` and accepts `Runtime.evaluate`. If Electron fuses block `--remote-debugging-port`, stop immediately and report to the user before writing launcher scripts.

---

## 5. Functional & Visual Specification

### 5.1 Composer Bar Layout (Inline)

```text
╭────────────────────── 🌈 (top aurora glow border) ──────────────────────────╮
│ Input message, @ mention, / command...                                      │
│                                                                             │
│ +  Gemini 4 Neon Extra High ⌄   ◯ 51.9% · 519k / 1M   ⏱ 28.7 tok/s  🛡 ... │
╰─────────────────────────────────────────────────────────────────────────────╯
```

- **Insertion point:** Immediately to the right of the model selector control inside the composer's bottom-left action group, styled to match host typography, spacing, and muted foreground color.
- **Compact formatting rules (composer bar):**
  - Percentage: 1 decimal place (`0.0%` – `100.0%`, clamped visually on the ring at `100%`, text may show `>100%` if limit config is undersized).
  - Token numbers: `< 1,000` exact (`842`); `1,000–99,999` with 1 decimal (`15.8k`); `100,000–999,999` rounded k (`519k`); `>= 1,000,000` as `1M` or `1.2M` (trailing `.0` stripped).
  - Example: `◯ 51.9% · 519k / 1M` (if unknown model limit, prefix limit with `~`, e.g. `~1M`).
  - Speed: 1 decimal place (`28.7 tok/s`), or `-- tok/s` when no valid completed turn exists yet.
- **Hover Popover (on Context pill):**
  - Floats cleanly above the composer bar without clipping (`position: fixed` anchored to pill rect).
  - Shows:
    - **Context:** `519,120 / 1,000,000 tokens (51.9%)`
    - **Remaining:** `480,880 tokens`
    - **Breakdown:** `Cache read: 498,200 (96.0% hit)` · `New input: 20,920`
    - **Last output:** `412 tokens` (`28.7 tok/s`)
    - **Model:** `<model-id>` (plus `(estimated limit)` note if matched by fallback)
- **Threshold Colors (progress ring & percentage accent):**
  - `< 70%`: inherits host subtle muted/primary color (clean, low visual noise)
  - `70% – 84.9%`: amber (`#d97706` light / `#f59e0b` dark)
  - `>= 85%`: red (`#dc2626` light / `#ef4444` dark)
- **Top Aurora / Rainbow Glow Border:**
  - Rendered as a non-interactive (`pointer-events: none`) inner child element positioned along the top inner rim of the rounded composer container (`overflow: hidden` / matching `border-radius`, crisp outer border preserved).
  - Visual geometry (matching the uploaded reference screenshot): transparent across the left ~30% of the top edge, smoothly transitioning through purple → magenta → red → orange → yellow → green to the right edge, with a soft downward inner bloom (~8–12px height).
  - Modes via config:
    - `"always"` (default — matches static screenshot look)
    - `"active"` (fades in / subtly animates only while the agent is actively responding)
    - `"off"`

---

## 6. Data Calculation & Conversation Tracking

### 6.1 Active Conversation & Multi-Window Tracking
The daemon tracks **all** active Antigravity workbench renderer targets returned by `GET http://127.0.0.1:<port>/json` (e.g., Hub + one or more workspace windows), maintaining per-target attachment and conversation state:
1. **Primary (Renderer signal):** The injected script inspects the window's URL/pathname/query/DOM attributes for a conversation UUID (`[0-9a-f]{8}-...`) and reports it back to the daemon on route/DOM change.
2. **Fallback (Filtered filesystem recency):** If a window does not expose a UUID directly, the daemon selects the most recently modified **top-level** conversation's `transcript.jsonl` under `~/.gemini/antigravity/brain/*/.system_generated/logs/transcript.jsonl`, excluding child/subagent conversations by consulting `~/.gemini/antigravity/conversation_summaries.db` read-only (`parent_conversation_id = ''`) when available.

### 6.2 Token & Context Calculation
- Read `transcript.jsonl` **incrementally** by tracking file byte offset + inode/size (re-read from byte 0 only on file truncation/rotation).
- Verified keys across local Antigravity transcripts: `input_tokens`, `cache_read_tokens`, `output_tokens` (also defensively adds `cache_creation_tokens ?? 0` if ever emitted by non-Gemini providers).
- Scan for the latest `PLANNER_RESPONSE` entry containing numeric token fields:
  - `inputTokens = entry.input_tokens ?? 0`
  - `cacheReadTokens = entry.cache_read_tokens ?? 0`
  - `cacheCreationTokens = entry.cache_creation_tokens ?? 0`
  - `outputTokens = entry.output_tokens ?? 0`
  - `currentContext = inputTokens + cacheReadTokens + cacheCreationTokens`
  - `cacheHitRate = currentContext > 0 ? (cacheReadTokens / currentContext) * 100 : 0`
  - `remaining = Math.max(0, limit - currentContext)`
  - `percent = limit > 0 ? (currentContext / limit) * 100 : 0`
- **Model limit source of truth:**
  - When a `PLANNER_RESPONSE` exists and matches the active dropdown family, use `entry.model`.
  - On a brand-new conversation (no `PLANNER_RESPONSE` yet) or when the user switches model family in the composer dropdown before sending, use the visible model selector label from the composer UI mapped to the model limit table so the displayed limit (`200k` vs `1M`) updates immediately; show `0.0% · 0 / <limit>` on empty chats.

### 6.3 Model Context Limit Table
Matched in order (user overrides in `config.json` checked first, then built-in patterns covering both API IDs and UI display labels):
- `gemini-4-*`, `gemini-3-*`, `gemini-2.5-*`, `gemini-2.0-*`, `*Gemini 4*`, `*Gemini 3*`, `*Gemini 2.5*` → `1_000_000`
- `claude-*1m*`, `*Claude*1M*` → `1_000_000`
- `claude-*`, `*Claude*` → `200_000`
- `gpt-5*`, `o3*`, `o4*`, `*GPT-5*` → `200_000`
- Fallback → `1_000_000` (`isEstimated: true`)

### 6.4 Token Speed (`tok/s`) Calculation
- **Semantics:** Post-step effective throughput (`outputTokens / elapsedSec`) for the latest completed `PLANNER_RESPONSE` step. While a response is actively streaming (detected from composer stop/busy state in the DOM), keep the previous valid `tok/s` with a subtle pulsing/active dial state and refresh as soon as the step completes.
- **Live watch timing (preferred):** Record `tStart = Date.now()` when the composer enters active/generating state (or when the step immediately preceding the model call lands) and `tEnd = Date.now()` when `PLANNER_RESPONSE` is written to `transcript.jsonl`.
- **Historical fallback (on initial attach to existing conversation):** Compute `elapsedSec = ts(plannerEntry) - ts(previousStep)` **only** when the immediately preceding step is an automatic turn boundary (user message or completed tool result, not a long idle gap) and `0.2 <= elapsedSec <= 120` with `outputTokens >= 5`. Otherwise display `-- tok/s` (never fabricate or display stale/absurd rates).

---

## 7. Architecture & Module Layout

```text
~/WORK/agy-tools/
├── package.json                       # ESM package, bin: agy-composer, zero runtime deps
├── bin/
│   └── agy-composer.mjs               # CLI entry (install|uninstall|start|stop|status|config)
├── src/
│   ├── config.mjs                     # Load/save ~/.config/agy-composer/config.json + defaults
│   ├── models.mjs                     # Model context limit resolver + formatters
│   ├── transcript-watcher.mjs         # Incremental transcript.jsonl tailer + metrics engine
│   ├── cdp-client.mjs                 # Loopback CDP discovery & WebSocket client (Node 22 native)
│   ├── daemon.mjs                     # Orchestrates CDP attach, active conv tracking, metric push
│   ├── installer.mjs                  # Safe .desktop flag patching + backup/restore + PID management
│   └── injected/
│       ├── composer-ui.js             # Self-contained browser injection script (MutationObserver + DOM)
│       └── composer-ui.css            # Scoped styles, SVG ring/dial, popover, top aurora glow
└── test/
    ├── models.test.mjs
    ├── transcript-watcher.test.mjs
    └── installer.test.mjs
```

### Daemon ↔ Renderer Communication
- Daemon discovers Antigravity renderer page targets via `GET http://127.0.0.1:<port>/json`, filtering to the main Antigravity workbench window (excluding DevTools / background / sidecar iframes).
- On attach (and on navigation/reload via `Page.loadEventFired`), daemon injects `composer-ui.css` + `composer-ui.js` idempotently (guarded by versioned `window.__agyComposerVersion` so hot-reloads replace older instances cleanly).
- Whenever metrics or config change, daemon pushes JSON payload via `Runtime.evaluate('window.__agyComposer?.update(...)')`.
- On daemon shutdown (`SIGINT`/`SIGTERM`), daemon runs `window.__agyComposer?.destroy()` before closing the WebSocket so the host UI returns to stock immediately.

### Configuration Schema (`~/.config/agy-composer/config.json`)
```json
{
  "cdpPort": 9229,
  "features": {
    "context": true,
    "speed": true,
    "glow": true
  },
  "glowMode": "always",
  "showExactOnBar": false,
  "thresholds": {
    "warn": 70,
    "critical": 85
  },
  "modelLimits": {}
}
```

---

## 8. Decisions Made vs. Left to the Builder

### Decided by User
- **Approach B** (direct Composer UI injection into Antigravity Desktop).
- Show **context percentage AND exact current usage + model limit**.

### Proposed Defaults (my engineering calls — override any of these before we implement)
- **Zero-invasive CDP** instead of `app.asar` patching (safer, survives updates).
- **Daemon lifecycle:** `systemd --user` service (with PID-file fallback) that stays resident and passively reconnects whenever Antigravity opens, plus `install` patching both `antigravity-2.0.desktop` and `~/.local/bin/antigravity` (with `.bak` backups).
- **Multi-window & subagent filtering:** Attach to all Antigravity workbench windows simultaneously; exclude subagent transcripts in recency fallback via read-only `conversation_summaries.db` lookup.
- **Include all 3 features from the screenshot** (`context`, `tok/s`, `top rainbow glow` clipped inside the top inner rim), each toggleable in `config.json`.
- **Context bar format:** Compact on the composer bar (`51.9% · 519k / 1M`) with exact comma-formatted numbers (`519,120 / 1,000,000`) in the hover popover (plus `"showExactOnBar": true` option in config). Also reads the composer's model selector label so new/switched chats show the right limit right away.
- **`tok/s` calculation:** Post-step effective throughput (`output_tokens / elapsedSec`) updated as each `PLANNER_RESPONSE` finishes (with pulsing dial while streaming, and `-- tok/s` fallback rather than showing noisy historical idle gaps).
- **Runtime:** Pure Node.js >=22 ESM with zero runtime dependencies, default CDP port `9229` on `127.0.0.1`.

### Left to the Builder
- Exact DOM anchor heuristic (inspecting live Antigravity renderer DOM during the initial CDP verification step to pick the cleanest structural selector for the composer container and toolbar).
- Exact SVG path geometry and blur/opacity values for the rainbow glow so it visually matches the reference screenshot in both light and dark modes.
- Debounce/throttle intervals for `MutationObserver` and `fs.watch`.
