# Antigravity Composer Telemetry & Glow Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build and auto-install `agy-composer`, a zero-invasive local CDP UI plugin for Antigravity Desktop 2.0 (Linux) that renders inline context window usage (`◯ 51.9% · 519k / 1M` + exact hover popover), generation speed (`⏱ 28.7 tok/s`), and a clipped inner top aurora glow border inside the chat composer.

**Architecture:** A resident Node.js 22 ESM daemon discovers all local Antigravity workbench windows over loopback CDP (`127.0.0.1:9229`), injects an idempotent DOM/CSS overlay into each composer toolbar, and tails the active conversation's `transcript.jsonl` incrementally to push live context and throughput metrics. A CLI installer (`agy-composer install|uninstall|start|stop|status|config`) patches launcher flags with `.bak` backups and manages a `systemd --user` service without touching `app.asar`.

**Tech Stack:** Node.js `>=22` ESM (native `WebSocket`, `fetch`, `node:fs`, `node:test`, `node:sqlite` or `sqlite3` CLI fallback), vanilla JS/CSS injected bundle, `systemd --user` + Linux `.desktop` / `~/.local/bin` wrapper. **Zero third-party runtime npm dependencies.**

**Spec:** `docs/superpowers/specs/2026-12-04-composer-telemetry-design.md` (CDP probe verified on local `Antigravity/2.38.0` / `Electron/44.9.1`: `--remote-debugging-port` + `--remote-debugging-address=127.0.0.1` confirmed working).

## Global Constraints

- Node.js `>=22` ESM only; **zero** third-party runtime npm dependencies (`dependencies` omitted or empty in `package.json`).
- **Zero** modifications to `app.asar` or any file under `~/Applications/Antigravity/`.
- CDP strictly bound to loopback (`127.0.0.1`); default port `9229`.
- User config lives at `~/.config/agy-composer/config.json`; backups live alongside or in `~/.config/agy-composer/backups/`.
- Thresholds: `< 70%` neutral, `70%–84.9%` amber (`#d97706` light / `#f59e0b` dark), `>= 85%` red (`#dc2626` light / `#ef4444` dark).
- Compact token formatting: `< 1,000` exact (`842`), `1,000–99,999` 1 decimal (`15.8k`), `100,000–999,999` rounded k (`519k`), `>= 1,000,000` as `1M` / `1.2M` (trailing `.0` stripped); exact numbers comma-formatted in popover (or bar when `showExactOnBar: true`).
- `tok/s` valid only when `outputTokens >= 5` and `0.2 <= elapsedSec <= 120`; otherwise `null` (rendered `-- tok/s`).
- Initialize git repository in `~/WORK/agy-tools` in Task 1 so every task commits cleanly.

## Review Focus

1. **Partial JSONL write or file truncation/compaction in `transcript.jsonl`** — reader must buffer incomplete trailing lines without throwing and reset byte offset to `0` when file size shrinks or inode changes (pinned in Task 2).
2. **Concurrent subagent transcript writes hijacking fallback conversation tracking** — recency fallback must skip child conversations (`parent_conversation_id != ''`) via read-only `conversation_summaries.db` lookup and still work gracefully if the DB is missing or busy (pinned in Task 2).
3. **Repeated `install` calls clobbering `.bak` originals or duplicating `--remote-debugging-port` flags** — `install` must be idempotent, preserve original backups, and `uninstall` must restore exact original `.desktop` file and `~/.local/bin/antigravity` symlink (pinned in Task 6).
4. **Bogus `tok/s` from idle pauses, zero-second timestamps, or tiny outputs (`<5` tokens)** — metrics engine must reject `elapsedSec < 0.2 || elapsedSec > 120` and `outputTokens < 5`, yielding `null` (`-- tok/s`) or retaining the last valid conversation rate (pinned in Task 2).
5. **Non-workbench CDP targets (DevTools, sidecar iframes) & React re-renders wiping injected DOM** — target filter must ignore `devtools://` and non-workbench pages, and `composer-ui.js` must re-mount cleanly via `MutationObserver` without duplicating `#agy-composer-telemetry` or intercepting keyboard events (pinned in Tasks 3 & 4).

---

### Task 1: Project Scaffolding, Config Store & Model Limits / Formatters

**Files:**
- Create: `package.json`
- Create: `src/config.mjs`
- Create: `src/models.mjs`
- Test: `test/models.test.mjs`

**Interfaces:**
- Consumes: Node built-ins (`node:fs`, `node:os`, `node:path`).
- Produces:
  - `src/config.mjs`:
    - `DEFAULT_CONFIG`: `{ cdpPort: 9229, features: { context: true, speed: true, glow: true }, glowMode: 'always', showExactOnBar: false, thresholds: { warn: 70, critical: 85 }, modelLimits: {} }`
    - `getConfigPath(configDir?) -> string`
    - `loadConfig(configDir?) -> Config` (deep-merges user JSON with `DEFAULT_CONFIG`)
    - `saveConfig(config, configDir?) -> Config` (atomic write via temp file + rename)
  - `src/models.mjs`:
    - `resolveModelLimit(modelOrLabel, userOverrides?) -> { limit: number, isEstimated: boolean, matchedPattern: string | null }`
    - `formatCompactTokens(n) -> string`
    - `formatExactTokens(n) -> string`
    - `formatPercent(pct) -> string`
    - `formatSpeed(tokPerSec) -> string`
    - `getThresholdLevel(pct, thresholds?) -> 'normal' | 'warn' | 'critical'`

- [ ] **Step 1: Initialize git repo and `package.json`**

Create `package.json` with `"name": "agy-composer"`, `"version": "0.1.0"`, `"type": "module"`, `"engines": { "node": ">=22.0.0" }`, `"bin": { "agy-composer": "./bin/agy-composer.mjs" }`, `"scripts": { "test": "node --test test/*.test.mjs" }`, and no runtime `dependencies`. Run `git init` in `~/WORK/agy-tools`.

- [ ] **Step 2: Write failing tests in `test/models.test.mjs`**

Test cases using `node:test` + `node:assert/strict`:
- `resolveModelLimit`:
  - `'gemini-4-neon-high'` → `{ limit: 1_000_000, isEstimated: false }`
  - `'Gemini 4 Neon Extra High'` (UI label) → `{ limit: 1_000_000, isEstimated: false }`
  - `'claude-sonnet-4-5'` and `'Claude Sonnet 4.5'` → `{ limit: 200_000, isEstimated: false }`
  - `'claude-sonnet-4-1m'` and `'Claude Opus (1M)'` → `{ limit: 1_000_000, isEstimated: false }`
  - `'gpt-5-codex'` → `{ limit: 200_000, isEstimated: false }`
  - `'unknown-custom-model'` → `{ limit: 1_000_000, isEstimated: true }`
  - User override `{ 'gemini-4-neon-*': 2_000_000 }` beats built-ins → `{ limit: 2_000_000, isEstimated: false }`
- `formatCompactTokens`: `0 -> '0'`, `842 -> '842'`, `15820 -> '15.8k'`, `10000 -> '10k'`, `519120 -> '519k'`, `1000000 -> '1M'`, `1250000 -> '1.3M'` (or `1.2M` via `toFixed(1)` stripping `.0`).
- `formatExactTokens`: `519120 -> '519,120'`.
- `formatPercent`: `51.94 -> '51.9%'`, `0 -> '0.0%'`.
- `formatSpeed`: `28.74 -> '28.7 tok/s'`, `null -> '-- tok/s'`, `NaN -> '-- tok/s'`.
- `getThresholdLevel`: `69.9 -> 'normal'`, `70 -> 'warn'`, `84.9 -> 'warn'`, `85 -> 'critical'`.
- `loadConfig` / `saveConfig` against a temp dir: missing file returns defaults; partial user JSON preserves nested default keys (`features`, `thresholds`); saving and reloading round-trips cleanly.

- [ ] **Step 3: Run tests to verify failure**

Run: `node --test test/models.test.mjs`
Expected: FAIL (`ERR_MODULE_NOT_FOUND`).

- [ ] **Step 4: Implement `src/config.mjs` and `src/models.mjs`**

Implement glob/wildcard pattern matching (case-insensitive `*` → `.*`) checking `userOverrides` before built-in patterns in exact spec order (§6.3). Ensure `loadConfig` deep-merges `features`, `thresholds`, and `modelLimits` without mutating `DEFAULT_CONFIG`.

- [ ] **Step 5: Run tests to verify pass and commit**

Run: `node --test test/models.test.mjs`
Expected: All tests PASS.
Commit: `feat: scaffold package, config store, and model limit/formatters`

---

### Task 2: Incremental Transcript Watcher & Telemetry Calculator

**Files:**
- Create: `src/transcript-watcher.mjs`
- Test: `test/transcript-watcher.test.mjs`

**Interfaces:**
- Consumes: `resolveModelLimit`, `getThresholdLevel` from `src/models.mjs`.
- Produces:
  - `parseTranscriptState(prevState, chunkText, nowMs?) -> TranscriptState` (pure incremental parser for deterministic unit testing)
  - `computeTelemetry(state, { uiModelLabel?, config? }) -> TelemetrySnapshot`:
    ```js
    {
      conversationId, model, limit, isEstimated,
      inputTokens, cacheReadTokens, cacheCreationTokens, outputTokens,
      currentContext, remaining, percent, cacheHitRate,
      tokPerSec, lastElapsedSec, level, hasData, updatedAt
    }
    ```
  - `findLatestTopLevelConversation(brainDir, summariesDbPath?) -> string | null`
  - `class TranscriptWatcher`:
    - `constructor({ brainDir?, summariesDbPath?, config?, onUpdate })`
    - `setConversation(conversationId, uiModelLabel?) -> TelemetrySnapshot`
    - `setUiModelLabel(uiModelLabel) -> TelemetrySnapshot | null`
    - `markGeneratingStart(nowMs?) -> void`
    - `refresh() -> TelemetrySnapshot | null`
    - `close() -> void`

- [ ] **Step 1: Write failing tests in `test/transcript-watcher.test.mjs`**

Include tests covering:
- Basic `PLANNER_RESPONSE` parsing: `input_tokens: 2282`, `cache_read_tokens: 155893`, `output_tokens: 173`, `model: 'gemini-4-neon-high'` → `currentContext === 158175`, `remaining === 841825`, `percent` ≈ `15.8175`, `cacheHitRate` ≈ `98.557`.
- Defensive `cache_creation_tokens` inclusion when present.
- Incremental chunking with **partial JSONL line split across two writes** (Review Focus #1): incomplete line buffered until newline arrives; no JSON parse crash.
- File **truncation / compaction reset** (Review Focus #1): when file shrinks below tracked byte offset, re-reads from byte `0` and replaces stale totals.
- `tok/s` calculation & sanitization (Review Focus #4):
  - Valid historical step (`USER_INPUT` at `t=0s`, `PLANNER_RESPONSE` at `t=6s`, `output_tokens: 180`) → `tokPerSec === 30`.
  - Idle gap (`>120s`), zero delta (`0s`), or tiny output (`output_tokens: 3`) → `tokPerSec === null` (or keeps prior valid rate within same conversation).
  - Live `markGeneratingStart(t0)` timing overrides coarse 1s `created_at` timestamps when a `PLANNER_RESPONSE` lands.
- New conversation (empty/missing transcript) + `uiModelLabel: 'Claude Sonnet 4.5'` → `currentContext: 0`, `limit: 200_000`, `percent: 0`, `tokPerSec: null`.
- Mid-conversation model family switch via `uiModelLabel` updates `limit` and recomputes `percent`/`remaining`.
- **Subagent exclusion in `findLatestTopLevelConversation`** (Review Focus #2): temp SQLite `conversation_summaries.db` (created via `node:sqlite` or `sqlite3`) with newer child (`parent_conversation_id = 'parent-1'`) and slightly older top-level (`parent_conversation_id = ''`) returns the top-level ID; missing DB gracefully falls back to newest `transcript.jsonl`.

- [ ] **Step 2: Run tests to verify failure**

Run: `node --test test/transcript-watcher.test.mjs`
Expected: FAIL (`ERR_MODULE_NOT_FOUND`).

- [ ] **Step 3: Implement `src/transcript-watcher.mjs`**

Read files incrementally via `fs.openSync` / `fs.readSync` from `state.offset`, storing `remainder` string for incomplete trailing lines and resetting when `stat.size < state.offset || stat.ino !== state.ino`. Use `fs.watch` (with debounced fallback timer) on the active transcript directory. For `conversation_summaries.db`, open read-only with URI `?immutable=1` (via `node:sqlite` `DatabaseSync` with fallback to `sqlite3 -readonly` or no-op if unavailable) so it never blocks Antigravity's WAL writes.

- [ ] **Step 4: Run tests to verify pass and commit**

Run: `node --test test/transcript-watcher.test.mjs`
Expected: All tests PASS.
Commit: `feat: add incremental transcript watcher and telemetry calculator`

---

### Task 3: Loopback CDP Client & Multi-Target Session Manager

**Files:**
- Create: `src/cdp-client.mjs`
- Test: `test/cdp-client.test.mjs`

**Interfaces:**
- Consumes: Node 22 native `fetch` and `WebSocket`.
- Produces:
  - `isWorkbenchTarget(target) -> boolean` (accepts `type === 'page'` with `webSocketDebuggerUrl`, excludes `devtools://`, `chrome-extension://`, `about:blank`, and sidecar/aux iframe URLs)
  - `discoverTargets({ host?, port? }) -> Promise<CdpTarget[]>` (strictly defaults `host = '127.0.0.1'`, rejects non-loopback host)
  - `class CdpSession`:
    - `connect(wsUrl) -> Promise<void>`
    - `send(method, params?) -> Promise<any>`
    - `evaluate(expression, { returnByValue? }) -> Promise<any>`
    - `onEvent(method, handler) -> () => void`
    - `close() -> void`
    - `isOpen -> boolean`

- [ ] **Step 1: Write failing tests in `test/cdp-client.test.mjs`**

Test cases (using local `node:http` mock server for `/json` and verifying `isWorkbenchTarget` + `CdpSession` JSON-RPC framing with a mock WebSocket / local test server):
- `isWorkbenchTarget` filters out `devtools://devtools/...`, `about:blank`, `type: 'iframe'`, `type: 'service_worker'`, and accepts main Antigravity workbench `page` targets (Review Focus #5).
- `discoverTargets` rejects non-loopback hosts (e.g., `'0.0.0.0'`, `'192.168.1.5'`) to enforce the loopback security constraint.
- `CdpSession` matches request `id` to response `id`, resolves `result`, rejects on CDP `error`, and dispatches `method` events to `onEvent` subscribers.

- [ ] **Step 2: Run tests to verify failure**

Run: `node --test test/cdp-client.test.mjs`
Expected: FAIL (`ERR_MODULE_NOT_FOUND`).

- [ ] **Step 3: Implement `src/cdp-client.mjs`**

Enforce loopback-only validation (`host === '127.0.0.1' || host === 'localhost'`). Implement `CdpSession` over Node 22 global `WebSocket` with request ID correlation, per-call timeout (default 5s), and clean close/pending-rejection handling.

- [ ] **Step 4: Run tests to verify pass and commit**

Run: `node --test test/cdp-client.test.mjs`
Expected: All tests PASS.
Commit: `feat: add loopback CDP client and workbench target filter`

---

### Task 4: Injected Composer UI (Context Ring, Exact Popover, Speed Pill, Top Aurora Glow)

**Files:**
- Create: `src/injected/composer-ui.css`
- Create: `src/injected/composer-ui.js`
- Test: `test/composer-ui.test.mjs`

**Interfaces:**
- Consumes: Telemetry payload matching `TelemetrySnapshot` + `config.features` + `config.glowMode` + `config.showExactOnBar`.
- Produces:
  - Browser global `window.__agyComposer`:
    - `version: string`
    - `update(payload: { telemetry, config }) -> void`
    - `getHostState() -> { conversationId: string | null, modelLabel: string | null, isGenerating: boolean, mounted: boolean }`
    - `destroy() -> void`
  - Exportable helper/loader in `src/injected/bundle.mjs` (or directly read by `daemon.mjs`): builds the self-contained injection IIFE string combining CSS + JS so `Runtime.evaluate` injects atomically and idempotently (calling previous `window.__agyComposer?.destroy()` if version changed).

- [ ] **Step 1: Write failing tests in `test/composer-ui.test.mjs`**

Test via Node `vm` sandbox with a minimal mock DOM (or pure helper exports tested in Node):
- Calling injection twice with same/newer version cleans up prior instance and never creates duplicate `#agy-composer-telemetry` nodes (Review Focus #5).
- Context bar text renders `51.9% · 519k / 1M` when `showExactOnBar: false` and `51.9% · 519,120 / 1,000,000` when `showExactOnBar: true`.
- Popover contains exact formatted `519,120 / 1,000,000 tokens`, remaining `480,880`, cache read + hit %, last output, and model name.
- Speed pill renders `28.7 tok/s` when valid and `-- tok/s` when `null`; respects `features.speed === false` (hidden).
- Glow bar applies `always` / `active` (visible only when `isGenerating`) / `off` classes and is `pointer-events: none`.
- `destroy()` removes `#agy-composer-telemetry`, `#agy-composer-glow`, `#agy-composer-popover`, and `<style id="agy-composer-style">`.

- [ ] **Step 2: Run tests to verify failure**

Run: `node --test test/composer-ui.test.mjs`
Expected: FAIL.

- [ ] **Step 3: Implement `src/injected/composer-ui.css` and `src/injected/composer-ui.js`**

Key UI & DOM details:
- **Resilient composer anchor discovery:** Find the chat composer container by locating the primary message input (`[contenteditable="true"]` or `textarea` inside a rounded composer box) and its sibling bottom toolbar row containing the model dropdown button (matching model text like `Gemini` / `Claude` / `GPT` or first dropdown button after `+`). Insert `#agy-composer-telemetry` right after the model selector button; attach `#agy-composer-glow` as the first child of the composer rounded wrapper with `position: absolute; top: 0; left: 0; right: 0; height: 14px; border-radius: inherit; overflow: hidden; pointer-events: none;` so the rainbow glow sits cleanly inside the top inner rim (transparent 0–30%, then purple → magenta → red → orange → yellow → green across 30–100% with soft downward gradient fade, matching the screenshot).
- **Theme adaptation:** Auto-detect light vs. dark by sampling computed background luminance of `document.body` / composer container; set `data-agy-theme="light"|"dark"` on our root elements.
- **Zero interference:** All injected elements sit outside the text editor; pills use `tabindex="-1"` and `user-select: none`; popover is `position: fixed` above the context pill with `pointer-events: none` (or hover-safe) and clamped inside viewport bounds.
- **Re-mount resilience:** Debounced `MutationObserver` re-attaches cleanly whenever React swaps views/conversations.
- **`getHostState()`:** Extracts active conversation UUID from `location.href` / DOM links/attributes if available, reads current model selector button text, and detects active generation state (stop button / spinner in composer).

- [ ] **Step 4: Run tests to verify pass and commit**

Run: `node --test test/composer-ui.test.mjs`
Expected: All tests PASS.
Commit: `feat: add injected composer telemetry UI, exact popover, and top aurora glow`

---

### Task 5: Daemon Orchestrator (Multi-Target Attach, Active Conv Sync, Push Loop)

**Files:**
- Create: `src/daemon.mjs`
- Test: `test/daemon.test.mjs`

**Interfaces:**
- Consumes: `loadConfig`, `discoverTargets`, `CdpSession`, `TranscriptWatcher`, injected CSS+JS assets.
- Produces:
  - `class AgyComposerDaemon`:
    - `constructor({ configDir?, brainDir?, summariesDbPath?, pollIntervalMs? })`
    - `start() -> Promise<void>` (enters passive discovery/reconnect loop; attaches to all workbench targets; registers `Page.loadEventFired` re-injection)
    - `stop() -> Promise<void>` (invokes `window.__agyComposer?.destroy()` on all attached sessions, closes watchers and sockets)
    - `getStatus() -> { running, cdpPort, attachedTargets, activeConversations }`

- [ ] **Step 1: Write failing tests in `test/daemon.test.mjs`**

Test using injected mocks/stubs for `discoverTargets`, `CdpSession`, and temp `brainDir`:
- Attaches to **two** workbench targets simultaneously, pushes distinct conversation telemetry to each when their `getHostState().conversationId` differs.
- When `getHostState().conversationId` is `null`, falls back to `findLatestTopLevelConversation`.
- When `getHostState().isGenerating` transitions `false -> true`, calls `watcher.markGeneratingStart()`.
- On `stop()`, calls `window.__agyComposer?.destroy()` on every attached session and closes cleanly.
- When CDP port is offline (Antigravity closed), stays resident without crashing and attaches automatically once targets appear on a later poll cycle.

- [ ] **Step 2: Run tests to verify failure**

Run: `node --test test/daemon.test.mjs`
Expected: FAIL.

- [ ] **Step 3: Implement `src/daemon.mjs`**

Poll `/json` every `pollIntervalMs` (default 2000ms) for new/closed workbench targets; poll `getHostState()` lightly (every 1000ms) per attached target to catch conversation switches, model dropdown changes, and generation start/stop; push `window.__agyComposer.update(...)` only when payload JSON actually changes (diff check to avoid needless DOM work). Handle `SIGINT`/`SIGTERM` cleanly.

- [ ] **Step 4: Run tests to verify pass and commit**

Run: `node --test test/daemon.test.mjs`
Expected: All tests PASS.
Commit: `feat: add multi-target CDP daemon orchestrator`

---

### Task 6: Auto-Installer, Uninstaller & CLI Entrypoint (`agy-composer`)

**Files:**
- Create: `src/installer.mjs`
- Create: `bin/agy-composer.mjs`
- Test: `test/installer.test.mjs`

**Interfaces:**
- Consumes: `loadConfig`, `saveConfig`, `getConfigPath`, `AgyComposerDaemon`.
- Produces:
  - `src/installer.mjs`:
    - `patchDesktopEntry(desktopPath, backupDir, port) -> { changed: boolean, backupPath: string }`
    - `restoreDesktopEntry(desktopPath, backupDir) -> { restored: boolean }`
    - `installBinWrapper(binPath, targetBinary, backupDir, port) -> { changed: boolean, backupPath: string }`
    - `restoreBinWrapper(binPath, backupDir) -> { restored: boolean }`
    - `renderSystemdUnit({ nodePath, cliPath }) -> string`
    - `installAll(options?) -> InstallReport` (symlinks `~/.local/bin/agy-composer`, patches `.desktop` + wraps `~/.local/bin/antigravity`, installs & starts `systemd --user` unit or PID fallback, initializes config)
    - `uninstallAll(options?) -> UninstallReport` (stops service/daemon, restores `.desktop` & `~/.local/bin/antigravity` from backups, removes `agy-composer` symlink & service file)
  - `bin/agy-composer.mjs` (executable `chmod +x`):
    - Commands: `install`, `uninstall`, `start`, `stop`, `run` (foreground daemon for systemd), `status`, `config [key] [value]`

- [ ] **Step 1: Write failing tests in `test/installer.test.mjs`**

Test against isolated temp directories (never touching real `$HOME` in tests):
- `patchDesktopEntry` adds `--remote-debugging-port=9229 --remote-debugging-address=127.0.0.1` to both main `Exec=` and `[Desktop Action ...]` `Exec=` lines, saves original to backup.
- Calling `patchDesktopEntry` **twice** is idempotent: flags are NOT duplicated and original backup is NOT overwritten (Review Focus #3).
- `restoreDesktopEntry` restores byte-for-byte original `.desktop` content (Review Focus #3).
- `installBinWrapper` saves original symlink target, replaces with executable wrapper script passing `--remote-debugging-port=9229 --remote-debugging-address=127.0.0.1 "$@"`, is idempotent on second run, and `restoreBinWrapper` restores exact original symlink (Review Focus #3).
- `renderSystemdUnit` produces valid `[Unit]`, `[Service]`, `[Install]` unit running `node <cliPath> run` with `Restart=on-failure`.

- [ ] **Step 2: Run tests to verify failure**

Run: `node --test test/installer.test.mjs`
Expected: FAIL.

- [ ] **Step 3: Implement `src/installer.mjs` and `bin/agy-composer.mjs`**

Make `bin/agy-composer.mjs` executable (`chmod +x`). Support `--port <n>` on `install`, `--no-systemd` for PID-file mode, and clear human-readable `status` output showing:
- Launcher patched? (`.desktop` + `~/.local/bin/antigravity`)
- Daemon running? (`systemd --user` or PID)
- CDP reachable on `127.0.0.1:<port>`? (if Antigravity was launched before `install`, clearly print: "Restart Antigravity Desktop once to activate composer telemetry.")

- [ ] **Step 4: Run full test suite and commit**

Run: `npm test`
Expected: All unit tests across `test/*.test.mjs` PASS.
Commit: `feat: add auto-installer, systemd service, and agy-composer CLI`

- [ ] **Step 5: Live smoke verification on local Antigravity Desktop (post-install)**

Run `./bin/agy-composer.mjs install` and `./bin/agy-composer.mjs status` (and if Antigravity Desktop is restarted with the CDP flag, verify live DOM anchor matching and visual rendering inside the real Antigravity 2.38.0 renderer, tuning DOM selectors/CSS if needed so it matches the screenshot cleanly).
