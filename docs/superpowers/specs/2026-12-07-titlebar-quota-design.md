# Titlebar Model Quota Indicator (Design)

## Intent & Why
Display the currently selected model's remaining quota (`%` + reset countdown) directly in the Antigravity IDE top titlebar (to the left of the `⋮` menu), so the user can see rate-limit headroom at a glance without opening Settings.

## Goals & Non-Goals
- **Goals:**
  - Compact text pill in the top-right titlebar: `5h 83% · 2h18m` (for the active model).
  - Color-coded state (normal / warn / critical) based on remaining quota percentage.
  - Hover popover listing all models from `GetUserStatus` with their remaining `%` and reset countdown.
  - Config flag `features.titlebarQuota` (default `true`).
- **Non-Goals:**
  - Fabricating or locally estimating a separate `Weekly` quota counter (Language Server `GetUserStatus` only exposes one `quotaInfo` per model).

## Constraints
- `exa.language_server_pb.LanguageServerService/GetUserStatus` returns `userStatus.cascadeModelConfigData.clientModelConfigs[]`, where each entry has `label` and `quotaInfo: { remainingFraction, resetTime }`.
- Some models (e.g. Claude) may have an empty `quotaInfo: {}`; display `—` or hide countdown gracefully.
- Titlebar elements in Electron need `-webkit-app-region: no-drag` so hover/click works without interfering with window dragging or native buttons (`⋮`, panel toggles).

## Approaches Considered
1. **Approach A (Selected): Server-accurate LS `GetUserStatus` pill + hover breakdown** — Poll `GetUserStatus` in the Go daemon and push `modelQuotas` in `updatePayload` to `composer-ui.js`. Simple, 100% accurate to server state.
2. **Approach B (Rejected): Local weekly estimation** — Combine `5h` from LS with locally tracked or credit-derived weekly estimates. Rejected because local estimates drift across devices and restarts.

## Architecture & Changes
1. **`internal/config/config.go`**: Add `TitlebarQuota bool` (`json:"titlebarQuota"`, default `true`) to `Features`.
2. **`internal/daemon/lsclient.go` & `internal/daemon/daemon.go`**:
   - Add `QueryModelQuotas(lsAddr, csrfToken)` calling `GetUserStatus`.
   - Poll on a relaxed cadence (e.g., 30s) and include `ModelQuotas []ModelQuota` in `updatePayload`.
3. **`internal/injected/composer-ui.js` & `internal/injected/composer-ui.css`**:
   - Locate the titlebar right-side action container and insert `.agy-titlebar-quota` before the `⋮` button.
   - Match the active composer's selected model label against `modelQuotas` and render `5h <pct>% · <countdown>`.
   - Render a hover popover anchored below the pill showing all models' quotas and reset times.
