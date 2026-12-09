# Pixel Companions & Autonomous Companion Chatter (Design)

## Intent & Why
Add a playful, zero-dependency, low-CPU **Pixel Companions** layer perched directly above Antigravity Desktop's main composer: 5 draggable/stackable pixel-art companions (stackable up to 5 high), each with a signature conditional pixel effect (including the purple cat's rainbow aurora cape), beside 11 day/night pixel habitat props. Companions autonomously doze off when idle, can chat with each other via pixel speech bubbles (powered by a user-configured OpenAI-compatible or Gemini LLM, with an offline fallback bank), and can be turned off cleanly in settings.

## Goals, Non-Goals & Anti-Goals
- **Goals:**
  - 5 distinct pixel-art companions rendered crisply (`imageSmoothingEnabled = false`) on an overlay `<canvas>` mounted flush above the **main composer** (not crowding Side Chat `/btw` panes):
    1. **Mochi (Purple Cat)** — 🌈 *Rainbow Aurora Cape* + rainbow sparkles when perched at top of a 5-high stack, during active generation, or perched at stack depth ≥ 3 at night.
    2. **Yuzu (Shiba)** — 🔥 *Cheer Scarf* + warm sparks when actively generating or near the Campfire at night.
    3. **Kero (Mint Frog)** — 🪷 *Lotus Leaf Hat* + rising water bubbles when near the Mini Pond or during Day (awake).
    4. **Poko (Sky Owl)** — 🌙 *Starlight Wizard Hat* + orbiting pixel star during Night (awake), near the Telescope, or at stack depth ≥ 3.
    5. **Mimi (Peach Bunny)** — 🌸 *Blossom Crown* + falling petals during Day, near the Tree/Sprout, or during active generation; ☁️ *Dream Cloud Pillow* when dozing.
  - Smooth pointer drag & drop along the composer ledge and stacking up to **5 high**, with harmonic stack sway, squash-and-stretch landing, click-to-pet hop + pixel hearts (without breaking stacks on click), and graceful drop when removing a lower companion from a stack.
  - **11 Day/Night pixel habitat props** along the composer top edge that visibly transform between Day and Night: (1) Sun / Crescent Moon, (2) Fluffy Cloud / Star Cluster, (3) Cozy Cottage / Lit Cottage, (4) Oak Tree / Firefly Tree, (5) Lamp Post / Glowing Lantern, (6) Potted Sprout / Glow-Shroom, (7) Park Bench / Moonlit Bench, (8) Camp Logs / Crackling Fire, (9) Coffee Mug / Chamomile Tea, (10) Telescope / Stargazer Scope, (11) Sunlit Pond / Moon Pond.
  - Day/Night defaults to **real local clock** (`06:00–17:59` Day, `18:00–05:59` Night), overridable via config (`companions.dayNightMode`: `auto | day | night`).
  - **Idle dozing**: After `companions.idleMinutes` (default `2` min) with no typing, drag/click, or active generation, companions curl up and emit pixel `z Z z`, dropping animation cadence to low-FPS (~6 FPS) and pausing all LLM chatter (0 requests, ~0% CPU). Any interaction or generation wakes them immediately.
  - **Autonomous companion chatter**: Pixel speech bubbles rendered above companions, driven by Go daemon `internal/companions` calling either an **OpenAI-compatible** endpoint (Ollama, LM Studio, Groq, OpenRouter, OpenAI, etc.) or **Gemini API** (`generateContent`), with automatic fallback to a curated offline dialogue bank when no LLM is configured or on network/API errors.
  - **Settings UI & CLI**: Toggleable and fully configurable via an in-IDE **Pixel Companions Settings Popover** (opened via a discreet `🐾` icon on the composer footer bar or the hover `⚙` button on the habitat, so users can turn companions back ON or configure LLM without touching a terminal) **and** via `agy-composer config ...` CLI commands (hot-reloaded).
- **Non-Goals:**
  - Direct user-to-pet chat input box (companions talk among themselves based on composer/habitat events; interactive chat box is out of scope for v1).
  - Mounting companions on Side Chat (`/btw`) composers.
  - Sending user chat messages, source code, or transcript text to any LLM.
  - Using Antigravity's internal Language Server RPC for companion chatter (must never consume main IDE quota).
- **Anti-Goals:**
  - Blocking pointer events to chat messages above the composer: the overlay `<canvas>` must pass clicks through to the underlying chat transcript everywhere except on actual companions/controls (implemented via `pointer-events: none` on the wrapper and dynamic pointer hit-testing or compact hit regions).
  - Leaking `companions.llm.apiKey` into the browser DOM or `updatePayload`.
  - Breaking `agy-composer`'s zero-external-Go-dependencies / ~10 MB RSS profile or adding CPU drain when hidden/backgrounded/dozing.

## Constraints
- Pure Go standard library (`net/http`, `encoding/json`, `embed`) — zero external Go dependencies.
- Injected UI is bundled via `//go:embed` in `internal/injected/bundle.go` and evaluated over CDP into Antigravity Desktop's Electron renderer.
- `composerBox` in Antigravity may clip children if `overflow: hidden` is set on `composerBox`; therefore the companion stage must check `composerBox` overflow or mount as a sibling/wrapper positioned directly above `composerBox` (or via a `position: fixed` / parent-anchored layer tracked with `ResizeObserver` + `getBoundingClientRect`) so tall 5-high stacks and speech bubbles are never clipped!
- Must clean up all DOM nodes, listeners, timers, `ResizeObserver`, and `requestAnimationFrame` cleanly in `window.__agyComposer.destroy()`.
- Must pause animation when `document.hidden === true` or `features.pixelCompanions === false`.

## Approaches Considered
1. **Approach A (Selected): Separate Embedded JS Module + Go Sidecar Chatter Engine over existing `__agyNotify` CDP Binding**
   - Put the pixel-companions renderer/physics/bubbles in a dedicated `internal/injected/pixel-companions.js` (embedded in `bundle.go` alongside `composer-ui.js`), coordinated from `composer-ui.js` via a small lifecycle interface (`mount`, `update`, `pushChat`, `destroy`).
   - Put the LLM client + offline fallback + cooldown/rate-limiter in a dedicated Go package `internal/companions`.
   - Extend the existing `Runtime.addBinding` (`__agyNotify`) payload routing in `internal/daemon/daemon.go` so UI sends lightweight JSON event triggers (`companions:chat:<json>`) and disable requests (`companions:disable`) without opening any extra local HTTP port or fighting CORS/CSP inside Electron!
   - **Trade-offs:** Slightly more Go/CDP plumbing than calling `fetch()` from the browser, but completely avoids Electron CSP/CORS issues, keeps `apiKey` strictly out of the DOM, and preserves the exact architecture of `agy-composer`.
2. **Approach B (Rejected): Browser-side `fetch()` directly from `composer-ui.js`**
   - Calling Ollama/Gemini/OpenAI from inside Antigravity's Electron renderer hits Content-Security-Policy (`connect-src`) restrictions and would force sending `apiKey` into the browser DOM.
3. **Approach C (Rejected): Monolithic addition inside `composer-ui.js`**
   - `composer-ui.js` is already ~4,934 lines; adding ~750 lines of pixel-art rendering, drag physics, and speech bubbles inline would hurt readability and maintainability.

## Architecture & Concrete Design

### 1. Configuration (`internal/config/config.go`)
Add `PixelCompanions bool` (`json:"pixelCompanions"`, default `true`) to `Features`, and add `Companions CompanionConfig` (`json:"companions"`) to `Config`:
```go
type CompanionLLMConfig struct {
    Provider string `json:"provider"` // "" (offline only) | "openai" | "gemini"
    BaseURL  string `json:"baseUrl"`  // e.g. "http://127.0.0.1:11434/v1" or "https://api.openai.com/v1"
    Model    string `json:"model"`    // e.g. "qwen2.5:1.5b", "gemini-2.5-flash-lite"
    APIKey   string `json:"apiKey"`   // optional; falls back to env vars
}

type CompanionConfig struct {
    DayNightMode    string             `json:"dayNightMode"`    // "auto" | "day" | "night" (default "auto")
    IdleMinutes     float64            `json:"idleMinutes"`     // default 2.0
    ChatEnabled     bool               `json:"chatEnabled"`     // default true
    ChatIntervalSec int                `json:"chatIntervalSec"` // default 90 (min 15)
    Language        string             `json:"language"`        // "vi" | "en" (default "vi")
    LLM             CompanionLLMConfig `json:"llm"`
}
```
- `SetKey` supports `features.pixelCompanions`, `companions.dayNightMode`, `companions.idleMinutes`, `companions.chatEnabled`, `companions.chatIntervalSec`, `companions.language`, `companions.llm.provider`, `companions.llm.baseUrl`, `companions.llm.model`, `companions.llm.apiKey`.
- `Load()` preserves defaults for any omitted fields so existing `~/.config/agy-composer/config.json` files upgrade seamlessly.

### 2. Companion Chatter Engine (`internal/companions/`)
New pure-Go package `internal/companions`:
- **Input (`ChatRequest`)**:
  ```go
  type ChatRequest struct {
      Event          string   `json:"event"`          // "periodic" | "stack5" | "cape" | "generating" | "done" | "high_context" | "day_night" | "pet"
      StackHeight    int      `json:"stackHeight"`
      TimeOfDay      string   `json:"timeOfDay"`      // "day" | "night"
      IsGenerating   bool     `json:"isGenerating"`
      ActiveEffects  []string `json:"activeEffects"`  // e.g. ["cat:cape", "owl:wizard"]
      ContextPct     float64  `json:"contextPct"`
      SpeedTokPerSec float64  `json:"speedTokPerSec"`
  }
  ```
- **Output (`ChatLine`)**:
  ```go
  type ChatLine struct {
      Pet        string `json:"pet"`        // "cat" | "shiba" | "frog" | "owl" | "bunny"
      Text       string `json:"text"`       // sanitized, <= 80 runes
      DurationMs int    `json:"durationMs"` // 2800..4500
  }
  ```
- **Provider Resolution & Execution**:
  - Single-flight guard + cooldown (`ChatIntervalSec` for `periodic`, shorter `15s` minimum cooldown for interactive events like `stack5`/`cape`, hard cap so rapid dragging never spams API calls).
  - `provider == "openai"` (or inferred if `baseUrl` is set without `provider`): `POST {trimmedBaseURL}/chat/completions` with `Authorization: Bearer <key>` (omitted if key empty, e.g., local Ollama), `response_format` optional / JSON-array instruction, `max_tokens: 180`, `temperature: 0.9`, `8s` HTTP timeout.
  - `provider == "gemini"`: `POST {baseURL or https://generativelanguage.googleapis.com/v1beta}/models/{model}:generateContent` with `x-goog-api-key: <key>`, `generationConfig: { responseMimeType: "application/json", maxOutputTokens: 200, temperature: 0.9 }`, `8s` HTTP timeout.
  - API key lookup order: `cfg.LLM.APIKey` → `AGY_COMPANION_API_KEY` → (`GEMINI_API_KEY` for gemini, `OPENAI_API_KEY` for openai).
  - Strict parser: extracts JSON array of `{pet, text}` (handling accidental markdown code fences), validates `pet` ∈ `{cat, shiba, frog, owl, bunny}`, strips control chars, truncates to 80 runes, max 3 turns.
  - **Fallback**: Whenever LLM is unconfigured (`provider == ""` and `baseUrl == ""`), times out, or returns invalid output, seamlessly return a context-aware dialogue from an embedded offline bank (both `vi` and `en`, keyed by event/timeOfDay/effects, avoiding repeating the last 5 dialogues).

### 3. Daemon Bridge (`internal/daemon/daemon.go`)
- Add `chatter *companions.Engine` field to `Daemon`.
- Extend `uiConfigPayload` with sanitized `Companions uiCompanionConfig` (omitting raw `apiKey`, exposing `HasAPIKey bool` and `LLMConfigured bool`, plus `Provider`, `BaseURL`, `Model`, `DayNightMode`, `IdleMinutes`, `ChatEnabled`, `ChatIntervalSec`, `Language`).
- Update `Runtime.bindingCalled` handler to read `payload`:
  - `payload == "" || payload == "sync"` → existing `go d.syncTarget(entry)`.
  - `strings.HasPrefix(payload, "companions:chat:")` → unmarshal `companions.ChatRequest`, run `d.handleCompanionChat(entry, req)` in a goroutine; when lines return, evaluate `window.__agyComposer?.pushCompanionChat(<json>)` on that target's CDP session.
  - `strings.HasPrefix(payload, "companions:save:")` → unmarshal settings patch (`pixelCompanions`, `dayNightMode`, `idleMinutes`, `chatEnabled`, `chatIntervalSec`, `language`, `llm: {provider, baseUrl, model, apiKey, clearApiKey}`), preserve existing `apiKey` when `apiKey == "" && !clearApiKey`, save atomically via `config.Save()`, and immediately push updated config to all targets.
  - `payload == "companions:test"` → bypass cooldown, run a live LLM test call in a goroutine, play the resulting dialogue on the companions if successful, and report `{ok, source, error}` back to the Settings Popover via `window.__agyComposer?.onCompanionTestResult(<json>)`.

### 4. Injected UI (`internal/injected/pixel-companions.js`, `composer-ui.js`, `composer-ui.css`, `bundle.go`)
- **Non-clipping, click-through mounting**:
  - Anchor to the main composer (`slotKey === 'main'`). Mount a `position: fixed` container (`#agy-pixel-companions-host`, `pointer-events: none`, `z-index` just below modal popups/menus so model picker & native context popovers always stay on top!) synchronized to `mainSlot.composerBox.getBoundingClientRect()` via `ResizeObserver` + scroll/layout tick.
  - Inside it:
    - `<canvas class="agy-companions-canvas">` spanning the composer's width × `168px` height positioned flush on `rect.top` (`bottom` aligned to `composerBox` top border).
    - Because Electron/DOM `<canvas>` cannot natively pass clicks through transparent pixels while capturing clicks on pets, use **lightweight invisible hit-box `<div>`s** (one `32×30px` `pointer-events: auto` element per companion, positioned over each pet's current coordinates, plus a tiny `18×18px` hide button in the top-right corner revealed when hovering any pet!). That guarantees **100% native click/scroll pass-through** to chat messages everywhere else above the composer!
    - HTML pixel-styled speech bubble container (`.agy-companion-bubble`, `pointer-events: none`) positioned cleanly above the speaking companion's head so Vietnamese/Unicode text renders razor-sharp with theme-aware contrast and never gets cropped by canvas bounds.
    - **In-IDE Settings Popover (`.agy-companions-settings-popover`)**:
      - Opened via a discreet `🐾` pill button in the main composer telemetry bar (always accessible even when companions are turned OFF so users can turn them back ON without CLI) or a hover-revealed `⚙` button on the habitat strip.
      - Contains:
        - **Pixel Companions** ON/OFF switch (`features.pixelCompanions`)
        - **Day / Night**: `Auto (Clock)` | `Day` | `Night`
        - **Idle Doze**: `1m` | `2m` | `5m` | `10m`
        - **Auto Chat**: ON/OFF + Language (`Tiếng Việt` / `English`) + Interval (`30s` / `60s` / `90s` / `180s`)
        - **LLM Provider**: `Offline only` | `OpenAI-compatible` | `Gemini API`, with quick one-click presets for `Ollama local` (`http://127.0.0.1:11434/v1`, `qwen2.5:1.5b`), `Groq`, `OpenRouter`, and `Gemini 2.5 Flash-Lite`.
        - **Base URL**, **Model**, and **API Key** (`type="password"`, placeholder shows `•••••• (saved)` when `hasApiKey === true`; leaving blank keeps the saved key, `Clear` wipes it; raw key never sent back from Go daemon).
        - **`Test Chat`** button (calls `companions:test`, shows inline status `✓ Connected` / error, and plays live test speech bubbles on the companions) + **`Save`** button (calls `companions:save:<json>`).
      - Closes on `Escape` or outside click; theme-matched to Antigravity light/dark tokens.
- **Movement & State persistence (Builder/Author call):**
  - Unstacked companions (and short stacks of height `<= 3`) gently wander along the composer ledge with walk-cycle frames and occasional playful hops while awake; tall stacks (`>= 4`) stay balanced in place with subtle harmonic sway.
  - After a user manually drops a companion, it stays perched at that spot for a ~25s grace period before resuming gentle wandering (so placing a pet next to a favorite prop like Campfire/Pond/Telescope feels intentional and rewarding).
  - Persist companion X positions (as fractional ratios `0..1` of composer width) and stack topology in `localStorage` (`agy_pixel_companions_v1`) on drag-end, stack-change, and page unload (never thrashing `localStorage` every frame), clamping to composer width on restore.
- **Performance & lifecycle**:
  - Normal awake animation: 30 FPS (crisp pixel feel, half the CPU of 60 FPS).
  - Dozing: 6 FPS (`z Z z` + breathing).
  - Hidden (`document.hidden`, `composerBox` off-screen/zero-width, or `features.pixelCompanions === false`): 0 FPS (rAF stopped completely).
  - Full teardown in `destroy()`.

### 5. What's Left to the Builder
- Exact pixel-art bitmap tweaks and color contrast adjustments for light/dark IDE themes.
- Exact offline dialogue lines (Vietnamese & English) across events (`stack5`, `cape`, `generating`, `done`, `high_context`, `day_night`, `pet`, `periodic`).
- Exact z-index value matching Antigravity's existing popups (`composer-ui.css`) so model picker and context popover always appear above companions.
- Unit tests in `internal/config/config_test.go`, `internal/companions/chatter_test.go` (using `httptest.NewServer` for OpenAI & Gemini & fallback), `internal/daemon/daemon_test.go`, and `internal/injected/bundle_test.go` (including Node VM smoke tests for stacking, effects, day/night clock logic, and speech bubble queue).
