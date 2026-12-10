# Side Chat Unread Badge & Hybrid Overview/Floating List (Design)

## Intent & Why
Antigravity Desktop notifies for main conversations and lists Side Questions inside its native Overview panel, but provides no unread indicator when a Side Chat (`/btw`) finishes running while the Side Panel is closed or while the user is in another conversation. Combining a sidebar unread badge, native Overview `Side Questions` row highlights, and a compact floating unread list when Overview is closed gives immediate visibility and 1-click access without duplicating UI.

## Goals & Non-Goals
- **Goals:**
  - **Sidebar badge:** Show an unread completed side-chat count badge (`N`) on `.agy-sidebar-side-dot` in each sidebar conversation row (`data-agy-side-unread="1"`), coexisting cleanly with running pulse/aurora and Swarm badges.
  - **Hybrid right-margin UX (Cách 1):**
    - **Overview OPEN & Side Panel CLOSED:** Do **not** render a duplicate floating card. Highlight unread rows directly inside Antigravity's native Overview `Side Questions` section (`[data-testid="side-question-row"][data-cascade-id="<id>"]`) with a cyan unread dot/tint and highlight badge; clicking the native row opens the side chat and marks it read.
    - **Overview CLOSED & Side Panel CLOSED:** Render a compact floating `.agy-sidechat-unread-card` at the top-right margin below the titlebar listing unread finished side chats of the **currently active conversation**, with 1-click open, per-item hover dismiss (`×`), and `Clear`.
    - **Side Panel OPEN** (`[data-testid="toggle-aux-sidebar"][aria-expanded="true"]` or aux pane width `> 0`) **or 0 unread side chats for active conversation:** Hide the floating card completely.
  - **Clicking an unread item in the floating card:** Dispatches `sidePanelV2/setContent` (`type: "sideQuestionView"`, `{ cascadeId, parentCascadeId }`) and expands the Side Panel if collapsed, marking the side chat read immediately.
  - **Auto-read:** Automatically mark a side chat read whenever it is actively viewed (`activeTabId === "side_question__" + sideId` while the Side Panel is open) or when its native `side-question-row` is clicked.
  - **Accurate completion detection:** Establish a baseline on the first snapshot (no false unread badges for historical side chats); thereafter catch both `running → idle` transitions and fast (`<2s`) completions via `stepCount`/`lastModifiedTime` deltas or newly appearing finished side chats.
- **Non-Goals:**
  - Duplicating a second side-chat list underneath an open Overview panel.
  - Showing unread side chats from other conversations inside the active conversation's right-margin floating card (other conversations are surfaced by their sidebar badge count).
  - Adding OS desktop notifications, audio chimes, or daemon-side unread persistence files.

## Constraints
- Side-question trajectories (`CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION`) are returned by Language Server RPC `GetAllCascadeTrajectories` (already queried by `internal/daemon/lsclient.go`), not Redux `trajectorySummaries`.
- Native Overview `Side Questions` rows expose `[data-testid="side-question-row"][data-cascade-id="<sideId>"]`.
- Opening a specific side chat tab uses Redux `sidePanelV2/setContent` with `panelScope: { kind: "cascadeId", cascadeId: parentId }` and `content: { type: "sideQuestionView", sideQuestionView: { cascadeId: sideId, parentCascadeId: parentId } }`, plus clicking `[data-testid="toggle-aux-sidebar"]` if `aria-expanded !== "true"`.
- Controlled by existing `features.sidebar` toggle.

## Approaches Considered
1. **Approach A — Hybrid (Selected):** Daemon pushes per-parent `sideQuestionsByParent` metadata; `composer-ui.js` tracks transitions + persists unread map in `localStorage`, highlights native Overview `Side Questions` rows when Overview is open, shows floating card only when both Overview and Side Panel are closed, and shows unread count badge on every sidebar conversation icon.
2. **Approach B (Rejected):** Always render a floating card stacked beneath Overview — duplicates the native `Side Questions` list already inside Overview.
3. **Approach C (Rejected):** Pure Overview-only (no floating card when Overview is closed) — forces an extra click to open Overview just to see newly finished side chats.

## Architecture & Changes
1. **`internal/daemon/lsclient.go` & `internal/daemon/daemon.go`**:
   - Add `SideQuestionSummary { ID, Summary, Running, StepCount, LastModifiedTime }` and `SideQuestionsByParent map[string][]SideQuestionSummary` to `SidebarActivity` and `updatePayload`.
   - Decode `summary`, `stepCount`, `lastModifiedTime` in `lsTrajectoriesResp` for `CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION` entries (sorted newest-first by `lastModifiedTime`, tie-broken by `id`).
   - Update `sidebarActivityEqual` and `pushUpdate` to include `SideQuestionsByParent`.
2. **`internal/injected/composer-ui.js` & `internal/injected/composer-ui.css`**:
   - Unread tracker with `localStorage` persistence (`agy_unread_sidechats_v1`), first-snapshot baseline initialization, completion transition/delta detection, and auto-read when active in open Side Panel or clicked in Overview.
   - Sidebar icon `.agy-sidebar-side-dot` extended with `.agy-sidebar-side-count` + `data-agy-side-unread="1"` cyan pill styling.
   - Native Overview enhancement: tag unread `[data-testid="side-question-row"]` with `data-agy-side-unread="1"` (and running ones with `data-agy-side-running="1"`), plus a small unread count pill on the `Side Questions` section header when unread > 0.
   - Floating `.agy-sidechat-unread-card` mounted on `doc.body`, shown only when `features.sidebar !== false`, active conversation has unread side chats, Side Panel is closed, and Overview panel is closed. Clicking an item opens that side chat in the Side Panel and marks it read.
3. **Tests**:
   - `internal/daemon/daemon_test.go`: Test `SideQuestionsByParent` parsing, sorting, and `sidebarActivityEqual` diff detection.
   - `internal/injected/bundle_test.go`: Test unread tracker baseline/transitions/auto-read, sidebar unread badge, native Overview row highlighting, and floating card visibility/open behavior.
