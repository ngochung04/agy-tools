# Pixel Companions & Autonomous Companion Chatter Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add draggable, 5-high stackable Pixel Companions (5 pixel-art pets with individual signature effects + 11 day/night pixel habitat props + idle dozing), autonomous LLM/offline companion speech-bubble chatter, and an in-IDE Settings Popover to `agy-composer`.

**Architecture:** Configuration lives in `internal/config` (hot-reloaded `~/.config/agy-composer/config.json`). A new pure-Go `internal/companions` engine handles OpenAI-compatible and Gemini text generation plus offline VI/EN fallback, wired to the renderer via `internal/daemon`'s existing `__agyNotify` CDP binding so API keys never enter the DOM. A new embedded module `internal/injected/pixel-companions.js` renders the pixel canvas, drag/stack physics, 11 props, speech bubbles, and Settings Popover, coordinated from `composer-ui.js`.

**Tech Stack:** Go 1.22+ stdlib (`net/http`, `encoding/json`, `embed`, `net/http/httptest`), vanilla ES2020 JS + HTML5 `<canvas>`, CSS, Node.js VM harness for injected script unit tests.

**Spec:** [docs/superpowers/specs/2026-12-08-pixel-companions-design.md](../specs/2026-12-08-pixel-companions-design.md)

## Global Constraints

- Zero external Go dependencies; pure standard library only.
- Never include `companions.llm.apiKey` in `updatePayload` or any browser-side object; expose only `hasApiKey: bool` and `llmConfigured: bool`.
- Never send user chat messages, source code, or transcript text to any LLM; send only surface habitat/composer telemetry (`event`, `stackHeight`, `timeOfDay`, `isGenerating`, `activeEffects`, `contextPct`, `speedTokPerSec`).
- Never use Antigravity Language Server RPC for companion chatter.
- Mount Pixel Companions only on the main composer (`slotKey === 'main'`), never on Side Chat (`/btw`).
- Pass pointer clicks/scrolls through transparent sky/habitat areas to underlying chat messages; capture pointer only on companion hitboxes and UI buttons.
- Complete cleanup on `window.__agyComposer.destroy()` (DOM nodes, timers, `ResizeObserver`, `requestAnimationFrame`, listeners).
- 0 FPS when `document.hidden`, composer hidden, or `features.pixelCompanions === false`; ~6 FPS when dozing; ~30 FPS when awake.

## Review Focus

- **Saved API key preservation on partial UI save:** Saving non-key settings from the Settings Popover with an empty API key field must keep the existing `apiKey` in `config.json`, while `clearApiKey: true` wipes it (pinned in Task 3).
- **Malformed/markdown-fenced LLM output & slow/failing endpoints:** OpenAI/Gemini responses wrapped in ```` ```json ... ``` ````, unknown pet IDs, overly long lines (>80 runes), HTTP 500, or timeout must cleanly sanitize or fall back to offline dialogue without erroring (pinned in Task 2).
- **Stack click vs drag & middle-of-stack extraction:** Clicking a stacked pet triggers a pet hop without breaking the stack; dragging a lower pet out of a stack drops upper pets cleanly onto the remaining lower pet or ledge; stack height never exceeds 5 (pinned in Task 4 & Task 5).
- **Zero-width / narrow / resized composer & corrupt `localStorage`:** Corrupt JSON in `localStorage`, hidden composer (`rect.width === 0`), or window resize must never throw or leave pets off-screen (pinned in Task 4 & Task 5).
- **Backward-compatible `__agyNotify` binding:** Empty or `"sync"` payloads continue triggering `syncTarget(entry)` while `"companions:*"` payloads dispatch without stalling syncs (pinned in Task 3).

---

### Task 1: Companion Configuration Schema & CLI SetKey

**Files:**
- Modify: `internal/config/config.go`
- Test: `internal/config/config_test.go`

**Interfaces:**
- Produces:
  - `Features.PixelCompanions bool` (`json:"pixelCompanions"`, default `true`)
  - `CompanionLLMConfig{Provider, BaseURL, Model, APIKey string}`
  - `CompanionConfig{DayNightMode string, IdleMinutes float64, ChatEnabled bool, ChatIntervalSec int, Language string, LLM CompanionLLMConfig}`
  - `Config.Companions CompanionConfig` (`json:"companions"`)
  - `SetKey` support for `features.pixelCompanions`, `companions.dayNightMode`, `companions.idleMinutes`, `companions.chatEnabled`, `companions.chatIntervalSec`, `companions.language`, `companions.llm.provider`, `companions.llm.baseUrl`, `companions.llm.model`, `companions.llm.apiKey`

- [ ] **Step 1: Write the failing test in `internal/config/config_test.go`**

Add `TestCompanionConfigLoadSaveAndSetKey(t *testing.T)` verifying:
- `DefaultConfig()` sets `Features.PixelCompanions == true`, `Companions.DayNightMode == "auto"`, `Companions.IdleMinutes == 2`, `Companions.ChatEnabled == true`, `Companions.ChatIntervalSec == 90`, `Companions.Language == "vi"`, `Companions.LLM.Provider == ""`.
- Loading a legacy `config.json` without `pixelCompanions` or `companions` preserves all companion defaults.
- `SetKey` updates `features.pixelCompanions`, `companions.dayNightMode` (`"day"`/`"night"`/`"auto"`, rejects `"midnight"`), `companions.idleMinutes` (`0.5`, rejects `<= 0`), `companions.chatEnabled`, `companions.chatIntervalSec` (`30`, rejects `< 15`), `companions.language` (`"en"`, rejects `"fr"`), `companions.llm.provider` (`"openai"`/`"gemini"`/`""`, rejects `"invalid"`), `companions.llm.baseUrl`, `companions.llm.model`, `companions.llm.apiKey`.
- `Save` + `Load` round-trips all fields intact.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -race -count=1 ./internal/config -run TestCompanionConfigLoadSaveAndSetKey`
Expected: FAIL (undefined fields/keys).

- [ ] **Step 3: Implement companion config types, defaults, `Load`, `Save` normalization, and `SetKey` in `internal/config/config.go`**

Add `PixelCompanions` to `Features`, define `CompanionLLMConfig` and `CompanionConfig`, populate defaults in `DefaultConfig()`, merge JSON fields in `Load()` with validation, clamp/normalize in `Save()`, and handle all 10 keys in `SetKey()`.

- [ ] **Step 4: Run tests to verify pass**

Run: `go test -race -count=1 ./internal/config`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/config/config.go internal/config/config_test.go
git commit -m "feat(config): add pixel companions and LLM chatter settings"
```

---

### Task 2: Pure-Go Companion Chatter Engine (`internal/companions`)

**Files:**
- Create: `internal/companions/chatter.go`
- Create: `internal/companions/fallback.go`
- Create: `internal/companions/chatter_test.go`

**Interfaces:**
- Consumes: `config.CompanionConfig`
- Produces:
  - `type ChatRequest struct { Event string; StackHeight int; TimeOfDay string; IsGenerating bool; ActiveEffects []string; ContextPct float64; SpeedTokPerSec float64 }`
  - `type ChatLine struct { Pet string; Text string; DurationMs int }`
  - `type ChatResult struct { Lines []ChatLine; Source string; Err string }` (`Source`: `"openai"` | `"gemini"` | `"offline"`)
  - `func NewEngine(httpClient *http.Client) *Engine`
  - `func (e *Engine) Generate(ctx context.Context, cfg config.CompanionConfig, req ChatRequest, bypassCooldown bool) ChatResult`
  - `func (e *Engine) TestLLM(ctx context.Context, cfg config.CompanionConfig) ChatResult`
  - `func IsLLMConfigured(cfg config.CompanionLLMConfig) bool`
  - `func ResolveAPIKey(cfg config.CompanionLLMConfig) string`

- [ ] **Step 1: Write failing tests in `internal/companions/chatter_test.go`**

Write tests covering:
- `TestGenerateOfflineFallbackAndNoImmediateRepeats`: with empty LLM config, returns 2–3 valid `ChatLine`s (`Pet` in `{cat,shiba,frog,owl,bunny}`, `Text != ""`, `DurationMs` in `2800..4500`, `Source == "offline"`) for both `"vi"` and `"en"`, for events `"stack5"`, `"cape"`, `"generating"`, `"high_context"`, `"periodic"`; consecutive calls don't repeat immediately.
- `TestGenerateOpenAICompatible`: `httptest.NewServer` returning OpenAI `choices[0].message.content` with markdown-fenced JSON array including an invalid pet ID and a 120-rune line; verifies request path `/chat/completions`, optional `Authorization: Bearer` header, sanitized output (`<= 80` runes, invalid pet dropped, max 3 lines, `Source == "openai"`).
- `TestGenerateGemini`: `httptest.NewServer` returning Gemini `candidates[0].content.parts[0].text` JSON array; verifies path `/models/<model>:generateContent`, `x-goog-api-key` header, `Source == "gemini"`.
- `TestGenerateFallsBackOnHTTPErrorOrMalformedJSON`: `httptest.NewServer` returning 500 or garbage text → `Generate` gracefully falls back to `Source == "offline"` with valid lines, while `TestLLM` returns `Err != ""` so the Settings UI surfaces the exact failure.
- `TestGenerateCooldownAndBypass`: respects `ChatIntervalSec` for `"periodic"`, `15s` floor for interactive events, and `bypassCooldown == true` always runs.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test -race -count=1 ./internal/companions`
Expected: FAIL (package does not exist yet).

- [ ] **Step 3: Implement `internal/companions/fallback.go` and `internal/companions/chatter.go`**

- `fallback.go`: Curated VI and EN dialogue bank (2–3 line mini-banter per event: `stack5`, `cape`, `generating`, `done`, `high_context`, `day_night`, `pet`, `periodic`) reflecting each pet's personality (`cat` Mochi, `shiba` Yuzu, `frog` Kero, `owl` Poko, `bunny` Mimi) with ring-buffer recent-index avoidance.
- `chatter.go`:
  - `NewEngine(client)` (default 8s timeout `http.Client`).
  - `ResolveAPIKey` checking `cfg.APIKey` → `AGY_COMPANION_API_KEY` → `GEMINI_API_KEY` (gemini) / `OPENAI_API_KEY` (openai).
  - `IsLLMConfigured`: true if `provider == "gemini"` (with model or default `gemini-2.5-flash-lite` + key) OR `provider == "openai"` / `baseUrl != ""` (with model or default `qwen2.5:1.5b`).
  - System + user prompt strictly containing only surface state from `ChatRequest` (never user messages/code), asking for compact JSON array `[{"pet":"cat","text":"..."}]` (2–3 turns, ≤12 words/line, matching `cfg.Language`).
  - Single-flight mutex (`inFlight`) + cooldown tracking (`lastChatAt`, `lastEventAt`).
  - Strict JSON extractor (strips ```` ``` ```` fences, finds `[...]`), pet allowlist check, rune truncation to 80 chars, duration scaled 2800–4500ms by length.

- [ ] **Step 4: Run tests to verify pass**

Run: `go test -race -count=1 ./internal/companions`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/companions/
git commit -m "feat(companions): add pure-Go LLM chatter engine with offline fallback"
```

---

### Task 3: Daemon CDP Bridge & Safe Settings Persistence

**Files:**
- Modify: `internal/daemon/daemon.go`
- Test: `internal/daemon/daemon_test.go`

**Interfaces:**
- Consumes: `companions.Engine`, `companions.ChatRequest`, `companions.IsLLMConfigured`, `companions.ResolveAPIKey`, `config.Load`, `config.Save`
- Produces:
  - `uiCompanionConfig` in `uiConfigPayload` (NO raw `apiKey`; includes `DayNightMode`, `IdleMinutes`, `ChatEnabled`, `ChatIntervalSec`, `Language`, `Provider`, `BaseURL`, `Model`, `HasAPIKey`, `LLMConfigured`)
  - `__agyNotify` payload routing:
    - `""` or `"sync"` → `go d.syncTarget(entry)`
    - `"companions:chat:<json>"` → `go d.handleCompanionChat(entry, rawPayload)` → pushes `window.__agyComposer?.pushCompanionChat(<json>)`
    - `"companions:save:<json>"` → `go d.handleCompanionSave(entry, rawPayload)` → merges into `config.json` (preserving `apiKey` unless new key provided or `clearApiKey: true`), updates `d.cfg`, pushes updated config to all targets
    - `"companions:test"` → `go d.handleCompanionTest(entry)` → calls `chatter.TestLLM`, pushes `window.__agyComposer?.onCompanionTestResult(<json>)` (and `pushCompanionChat` on success)

- [ ] **Step 1: Write failing tests in `internal/daemon/daemon_test.go`**

Add tests covering:
- `TestCompanionBindingRoutesSaveWithoutLeakingAPIKey`:
  - Sends `Runtime.bindingCalled` with `name: "__agyNotify"` and `payload: "companions:save:..."` setting `apiKey: "secret-123"`, `provider: "openai"`, `baseUrl: "http://127.0.0.1:11434/v1"`, `model: "qwen2.5:1.5b"`.
  - Verifies `config.json` persisted `"secret-123"`, AND the pushed `update(...)` JSON contains `"hasApiKey":true` and NEVER contains `"secret-123"`.
  - Sends a second `companions:save:` updating `dayNightMode: "night"` with empty `apiKey: ""` and `clearApiKey: false` → verifies `"secret-123"` is still preserved on disk.
  - Sends a third `companions:save:` with `clearApiKey: true` → verifies `apiKey` is cleared on disk.
- `TestCompanionBindingRoutesChatAndPreservesSync`:
  - Sends `payload: "sync"` → triggers normal sync.
  - Sends `payload: "companions:chat:{\"event\":\"stack5\",\"stackHeight\":5,\"timeOfDay\":\"night\"}"` → pushes `window.__agyComposer?.pushCompanionChat(...)` with offline lines.
- `TestCompanionBindingTestCommand`:
  - Sends `payload: "companions:test"` → evaluates `window.__agyComposer?.onCompanionTestResult(...)`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test -race -count=1 ./internal/daemon -run TestCompanionBinding`
Expected: FAIL

- [ ] **Step 3: Implement daemon chatter engine wiring and `__agyNotify` payload routing in `internal/daemon/daemon.go`**

- Add `chatter *companions.Engine` initialized in `New()`.
- Add `uiCompanionConfig` struct and populate it in `pushUpdate()` via helper `buildUICompanionConfig(cfg.Companions)` (never serializing raw `APIKey`).
- Parse `Payload string` from `Runtime.bindingCalled` params and dispatch `"companions:chat:"`, `"companions:save:"`, `"companions:test"`, or default `syncTarget(entry)`.
- Ensure `handleCompanionSave` updates `d.cfg` & `d.configMtimeNs` under lock and triggers `syncTarget` across attached targets so UI hot-updates immediately.

- [ ] **Step 4: Run tests to verify pass**

Run: `go test -race -count=1 ./internal/daemon`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/daemon/daemon.go internal/daemon/daemon_test.go
git commit -m "feat(daemon): bridge pixel companions chat, test, and settings over CDP"
```

---

### Task 4: Pixel Companions Module, Habitat, Bubbles & Settings Popover

**Files:**
- Create: `internal/injected/pixel-companions.js`
- Modify: `internal/injected/bundle.go`
- Modify: `internal/injected/composer-ui.css`
- Test: `internal/injected/bundle_test.go`

**Interfaces:**
- Consumes: `window.__agyNotify(payload)` (optional), DOM `composerBox` rect, theme (`"dark"` | `"light"`), telemetry `{ percent, tokPerSec }`
- Produces:
  - `window.__agyPixelCompanions` factory/singleton attached inside the injection bundle with:
    - `sync({ composerBox, theme, enabled, isGenerating, telemetry, config })`
    - `pushChat(lines)`
    - `onTestResult(res)`
    - `openSettings(anchorEl)` / `toggleSettings(anchorEl)`
    - `destroy()`
    - `_debug`: pure helpers (`resolveTimeOfDay`, `getPetEffect`, `computeStackDetach`, `clampSavedState`, `buildSpeechQueue`) for Node VM tests

- [ ] **Step 1: Write failing tests in `internal/injected/bundle_test.go`**

Add `TestBuildInjectionScriptIncludesPixelCompanions` verifying:
- `BuildInjectionScript()` includes `pixel-companions.js` symbols (`__agyPixelCompanions`, `agy-pixel-companions-host`, `agy-companions-settings-popover`, `agy-companion-bubble`, `resolveTimeOfDay`, `getPetEffect`).
- `composer-ui.css` includes `.agy-companions-host`, `.agy-companion-hitbox`, `.agy-companion-bubble`, `.agy-companions-settings-popover`, `.agy-companions-trigger`.
- Node VM unit test executing `BuildInjectionScript()` and calling `_debug`:
  - `resolveTimeOfDay('auto', 10) === 'day'`, `resolveTimeOfDay('auto', 20) === 'night'`, `resolveTimeOfDay('day', 23) === 'day'`, `resolveTimeOfDay('night', 9) === 'night'`.
  - `getPetEffect` returns `'cape'` for purple cat on 5-high stack or generating; `'scarf'` for shiba near campfire at night or generating; `'lotus'` for frog near pond or day; `'wizard'` for owl at night or near telescope; `'crown'` for bunny in day and `'cloud'` when dozing.
  - `computeStackDetach` removes a middle pet cleanly and drops upper pet onto lower pet without exceeding max height 5.
  - `clampSavedState` handles corrupt JSON / NaN / out-of-range ratios safely without throwing.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -race -count=1 ./internal/injected -run TestBuildInjectionScriptIncludesPixelCompanions`
Expected: FAIL

- [ ] **Step 3: Implement `internal/injected/pixel-companions.js`, embed in `internal/injected/bundle.go`, and add styles in `internal/injected/composer-ui.css`**

- **`internal/injected/pixel-companions.js`**:
  - Self-contained module attaching `window.__agyPixelCompanions`.
  - **5 pixel companions** (`cat` Mochi, `shiba` Yuzu, `frog` Kero, `owl` Poko, `bunny` Mimi) with crisp 2px pixel-art sprites, blink, walk frames, squash-and-stretch, drag dangle, click-to-pet hop + heart particles (preserving stack on click `< 5px`), harmonic stack sway (max 5 high), middle-stack detach, gentle autonomous wandering for unstacked/short stacks (`<= 3`), 25s post-drop grace period, and `localStorage` (`agy_pixel_companions_v1`) persistence saved on drag-end/stack-change/unload.
  - **5 signature conditional effects** + particles (`cape`, `scarf`, `lotus`, `wizard`, `crown`/`cloud`).
  - **11 Day/Night pixel habitat props** rendered proportionally across composer width (`sky-orb`, `sky-env`, `cottage`, `tree`, `lantern`, `sprout`, `bench`, `campfire`, `mug`, `scope`, `pond`), using `resolveTimeOfDay(dayNightMode, new Date().getHours())`.
  - **Click-through fixed host (`#agy-pixel-companions-host`)**: `position: fixed; pointer-events: none; z-index: 50`, synchronized via `ResizeObserver` + scroll/resize listener to `composerBox.getBoundingClientRect()` (hidden automatically if rect width `<= 0` or top `< 40`). 5 positioned `pointer-events: auto` hitboxes (`32×30px`) track each pet + hover-revealed `⚙` settings button (`18×18px`).
  - **Idle dozing & FPS throttling**: tracks typing in `composerBox`, drag/click, and `isGenerating`; dozes after `idleMinutes * 60_000` ms (`z Z z` + curled sprites + Mimi's dream cloud), throttling rAF to ~30 FPS awake / ~6 FPS dozing / 0 FPS when hidden or disabled.
  - **Speech bubbles (`.agy-companion-bubble`)**: sequential queue rendering crisp HTML pixel bubbles above the speaking pet's head with auto-clamping to composer horizontal bounds; triggers `window.__agyNotify('companions:chat:' + JSON.stringify(req))` on periodic interval (when awake & `chatEnabled`) and notable events (`stack5`, `cape`, `generating`, `done`, `high_context`, `day_night`).
  - **In-IDE Settings Popover (`#agy-companions-settings-popover`)**:
    - Anchored cleanly above composer (`z-index: 999998`), theme-matched (`data-agy-theme`).
    - Controls: Show Companions toggle, Day/Night (`auto`/`day`/`night`), Idle Doze (`1`/`2`/`5`/`10` min), Auto Chat toggle, Language (`vi`/`en`), Interval (`30`/`60`/`90`/`180`s), LLM Provider (`""`/`openai`/`gemini`), one-click presets (`Ollama`, `Groq`, `OpenRouter`, `Gemini Flash-Lite`), Base URL, Model, API Key (`type="password"`, placeholder `•••••• (saved)` when `hasApiKey`, plus `Clear` button), `Test Chat` button + inline status line, `Save` button.
    - Closes on `Escape` or outside click.
- **`internal/injected/bundle.go`**: `//go:embed pixel-companions.js` and prepend/include before `composer-ui.js` in `BuildInjectionScript()`.
- **`internal/injected/composer-ui.css`**: Add styles for `.agy-companions-host`, `.agy-companions-canvas`, `.agy-companion-hitbox`, `.agy-companion-bubble`, `.agy-companions-gear`, `.agy-companions-trigger`, and `.agy-companions-settings-popover` (light & dark theme variables).

- [ ] **Step 4: Run tests to verify pass**

Run: `go test -race -count=1 ./internal/injected`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/injected/pixel-companions.js internal/injected/bundle.go internal/injected/composer-ui.css internal/injected/bundle_test.go
git commit -m "feat(ui): add pixel companions renderer, habitat props, bubbles, and settings popover"
```

---

### Task 5: Wire into `composer-ui.js`, Add Footer `🐾` Trigger, CLI Help & Full Verification

**Files:**
- Modify: `internal/injected/composer-ui.js`
- Modify: `cmd/agy-composer/main.go`
- Modify: `README.md`
- Test: `internal/injected/bundle_test.go`

**Interfaces:**
- Consumes: `window.__agyPixelCompanions` (`sync`, `pushChat`, `onTestResult`, `toggleSettings`, `destroy`)
- Produces:
  - `window.__agyComposer.pushCompanionChat(lines)`
  - `window.__agyComposer.onCompanionTestResult(res)`
  - Main-slot discreet `🐾` footer button (`.agy-companions-trigger`) wired to `toggleSettings`

- [ ] **Step 1: Write failing test in `internal/injected/bundle_test.go`**

Extend `TestBuildInjectionScriptIncludesPixelCompanions` to assert:
- `window.__agyComposer.pushCompanionChat` and `window.__agyComposer.onCompanionTestResult` exist and are callable in the Node VM harness without throwing.
- `window.__agyComposer.destroy()` cleans up `#agy-pixel-companions-host` and `#agy-companions-settings-popover` without throwing.
- `composer-ui.js` contains `agy-companions-trigger` and `pushCompanionChat`.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -race -count=1 ./internal/injected -run TestBuildInjectionScriptIncludesPixelCompanions`
Expected: FAIL

- [ ] **Step 3: Wire `composer-ui.js`, update CLI help & `README.md`**

- In `internal/injected/composer-ui.js`:
  - In `buildSlotNodes(slotKey, theme)`: for `isMain`, append a subtle `.agy-companions-trigger` pill button (`🐾`, `title="Pixel Companions Settings"`) to `root` that calls `window.__agyPixelCompanions?.toggleSettings(btn)` on click.
  - In `renderSlot(slot, telemetry, cfg, isGenerating)` (when `slot.slotKey === 'main'`): call `window.__agyPixelCompanions?.sync({ composerBox: slot.composerBox, theme, enabled: features.pixelCompanions !== false, isGenerating, telemetry, config: cfg.companions || {} })`, and mark `.agy-companions-trigger` active/muted state based on `features.pixelCompanions !== false`.
  - In `removeSlotNodes(slot)` (when `slot.slotKey === 'main'`): call `window.__agyPixelCompanions?.sync({ composerBox: null, enabled: false })`.
  - In `destroy()`: call `window.__agyPixelCompanions?.destroy()` and include `#agy-pixel-companions-host`, `#agy-companions-settings-popover` in the DOM cleanup selector list.
  - Expose `pushCompanionChat(lines)` and `onCompanionTestResult(res)` on `window.__agyComposer`.
- In `cmd/agy-composer/main.go`: add `agy-composer config features.pixelCompanions false` example to `printHelp()`.
- In `README.md`: document Pixel Companions feature and config keys briefly.

- [ ] **Step 4: Run full test suite & build verification**

Run:
```bash
go test -race -count=1 ./...
go build -trimpath -ldflags="-s -w" -o bin/agy-composer ./cmd/agy-composer
```
Expected: All Go & Node VM tests PASS with `-race`, binary builds cleanly with zero errors.

- [ ] **Step 5: Commit**

```bash
git add internal/injected/composer-ui.js internal/injected/bundle_test.go cmd/agy-composer/main.go README.md
git commit -m "feat(ui): wire pixel companions into composer UI and settings trigger"
```
