# Titlebar Model Quota Indicator Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Display the active model's remaining quota (`%` + reset countdown) in the Antigravity top titlebar (left of `⋮`) with a hover popover showing all models' quotas.

**Architecture:** The Go daemon polls Antigravity Language Server's `GetUserStatus` RPC via `postLSRPC` (~30s interval) and includes `modelQuotas` in `updatePayload`. The injected UI (`composer-ui.js` / `composer-ui.css`) mounts a compact `.agy-titlebar-quota` pill in the titlebar right-controls area, matches the active composer's model label, formats `5h <pct>% · <countdown>`, and shows a hover popover with all models.

**Tech Stack:** Go (`internal/config`, `internal/daemon`), Vanilla JS + CSS (`internal/injected`).

**Spec:** `docs/superpowers/specs/2026-12-07-titlebar-quota-design.md`

## Global Constraints
- Compact text pill format: `5h <pct>% · <countdown>` (no progress bar on the pill).
- Match active composer's selected model label; hover popover shows all models from `GetUserStatus`.
- Empty `quotaInfo: {}` (e.g. Claude models) must render gracefully (`—` / omit countdown) without throwing or hiding the pill.
- Titlebar pill must use `-webkit-app-region: no-drag` so hover/click works without breaking window drag or native buttons (`⋮`, panel toggles).
- Config toggle `features.titlebarQuota` defaults to `true`.

## Review Focus
- `GetUserStatus` returns `quotaInfo: {}` for some models (e.g., Claude Opus 5.5): formatter must show `5h —` or `—` instead of `NaN%` or `0%`.
- `resetTime` is in the past (just rolled over, before next LS refresh): countdown must clamp to `0m` / `now`, never negative like `-5m`.
- Titlebar DOM varies or re-renders on window resize/navigation: mount helper must be idempotent, never duplicate `.agy-titlebar-quota`, and clean up when `features.titlebarQuota === false`.
- Hovering between pill and popover: small close-grace timer so moving cursor from pill to popover does not flicker-close it.
- Missing `ANTIGRAVITY_LS_ADDRESS` or LS error: daemon keeps last known `modelQuotas` or sends empty slice without crashing `pushUpdate`.

---

### Task 1: Add `features.titlebarQuota` Config Flag

**Files:**
- Modify: `internal/config/config.go`
- Modify: `internal/config/config_test.go`

**Interfaces:**
- Produces: `Features.TitlebarQuota bool` (`json:"titlebarQuota"`), default `true` in `DefaultConfig()`, supported in `Load()` and `SetFeature("titlebarQuota", val)`.

- [ ] **Step 1: Inspect `SetFeature` in `internal/config/config.go` and existing tests in `internal/config/config_test.go`**
- [ ] **Step 2: Add failing test in `internal/config/config_test.go`** verifying `DefaultConfig().Features.TitlebarQuota == true` and `SetFeature("titlebarQuota", false)` toggles it.
- [ ] **Step 3: Implement `TitlebarQuota bool` in `internal/config/config.go`** (`Features` struct, `DefaultConfig`, `Load` map, `SetFeature` switch).
- [ ] **Step 4: Run tests** (`go test ./internal/config` if Go is available; otherwise verify syntax/refs).

---

### Task 2: Query `GetUserStatus` & Push `modelQuotas` from Daemon

**Files:**
- Modify: `internal/daemon/lsclient.go`
- Modify: `internal/daemon/daemon.go`
- Modify: `internal/daemon/daemon_test.go`

**Interfaces:**
- Produces:
  - `type ModelQuota struct { Label string `json:"label"`; RemainingFraction *float64 `json:"remainingFraction,omitempty"`; ResetTime string `json:"resetTime,omitempty"` }`
  - `func parseModelQuotas(raw []byte) []ModelQuota`
  - `func QueryModelQuotas(lsAddr, csrfToken string) []ModelQuota`
  - `updatePayload.ModelQuotas []ModelQuota` (`json:"modelQuotas,omitempty"`)

- [ ] **Step 1: Add `parseModelQuotas` unit tests in `internal/daemon/daemon_test.go`** covering normal `quotaInfo`, empty `quotaInfo: {}` (Claude), and malformed JSON.
- [ ] **Step 2: Implement `ModelQuota`, `parseModelQuotas`, and `QueryModelQuotas` in `internal/daemon/lsclient.go`** calling `/exa.language_server_pb.LanguageServerService/GetUserStatus`.
- [ ] **Step 3: Wire quota polling (30s interval) into `Daemon` in `internal/daemon/daemon.go`** (`lastModelQuotas`, `quotaPollAt`, `pollModelQuotas()`, and `updatePayload.ModelQuotas` in `pushUpdate`).
- [ ] **Step 4: Run tests** (`go test ./internal/daemon` if Go is available).

---

### Task 3: Titlebar Quota Pill & Hover Popover UI

**Files:**
- Modify: `internal/injected/composer-ui.js`
- Modify: `internal/injected/composer-ui.css`
- Modify: `internal/injected/bundle_test.go`

**Interfaces:**
- Consumes: `payload.modelQuotas` (`[{ label, remainingFraction, resetTime }]`), `payload.config.features.titlebarQuota`, and active composer's model label (`getComposerModelLabel(mainSlot)` / `[data-testid="model-selector-trigger"]`).
- Produces: Pure helpers `formatQuotaCountdown(resetTimeIso, nowMs)`, `formatTitlebarQuotaText(quota, nowMs)`, `findMatchingModelQuota(quotas, modelLabel)`, and `renderTitlebarQuota(payload)`.

- [ ] **Step 1: Add pure helper functions in `internal/injected/composer-ui.js`**:
  - `formatQuotaCountdown(resetTimeIso, nowMs)`: returns `2h18m`, `45m`, `3d`, or `0m` (clamped `>= 0`).
  - `findMatchingModelQuota(quotas, modelLabel)`: exact match first, then case-insensitive / stripped-effort fallback.
  - `formatTitlebarQuotaText(quota, nowMs)`: returns `{ text: '5h 83% · 2h18m', level: 'normal'|'warn'|'critical'|'unknown' }` (or `'5h —'` when `remainingFraction` is null/undefined).
- [ ] **Step 2: Add DOM mount & hover popover in `internal/injected/composer-ui.js`**:
  - Locate the titlebar right-side controls container (parent of `⋮` / right-sidebar toggle in `.monaco-workbench .part.titlebar`) and mount `.agy-titlebar-quota` before the `⋮` button.
  - Render `.agy-titlebar-quota-popover` on hover (with 180ms grace timer between pill and popover) listing all models from `payload.modelQuotas` with `%` + countdown, highlighting the active model.
  - Call `renderTitlebarQuota(payload)` from `render(payload)`.
- [ ] **Step 3: Style `.agy-titlebar-quota` and `.agy-titlebar-quota-popover` in `internal/injected/composer-ui.css`** with `-webkit-app-region: no-drag`, light/dark theme support, and normal/warn/critical colors.
- [ ] **Step 4: Update `internal/injected/bundle_test.go`** to assert the new symbols (`agy-titlebar-quota`, `formatTitlebarQuotaText`, `renderTitlebarQuota`) are present in `BuildInjectionScript()`.
- [ ] **Step 5: Verify JS syntax and helper logic with `node --check` and a quick Node assertion run**.
