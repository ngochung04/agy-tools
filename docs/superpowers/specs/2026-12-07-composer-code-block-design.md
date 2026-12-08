# Composer Fenced Code Block Input Design

## Intent & Why
Antigravity Desktop's composer uses Lexical without a registered `CodeNode`, and binds plain `Enter` to submit immediately. Typing ```` ``` ```` + `Enter` sends the bare backticks instead of starting a code block. This feature brings Claude-like fenced code block entry to both the main composer and Side Chat (`/btw`) composers.

## Goals / Non-Goals / Anti-Goals
- **Goals:**
  - Typing ```` ``` ```` or ```` ```<lang> ```` at the start of a line and pressing `Enter` creates a styled fenced code block instead of submitting.
  - Inside a code block: `Enter` inserts a single newline (`\n`), `Tab` / `Shift+Tab` indents/outdents by 2 spaces, `Shift+Enter` exits the block to a normal paragraph below, and `Ctrl/Cmd+Enter` still submits immediately.
  - Visual distinction: rounded monospace container with subtle surface/border matching dark & light themes, optional language badge, and subtle `Shift+Enter` exit hint.
  - Works in main composer and Side Chat; toggleable via `features.codeBlock` (default `true`).
- **Non-Goals:**
  - Syntax highlighting inside the composer input.
  - Other markdown block types (blockquotes, headings, tables).
  - Patching Antigravity's `main.js` bundle or injecting custom Lexical node types.
- **Anti-Goals:**
  - Breaking Lexical undo/redo, draft persistence (`editorState.toJSON()`), IME composition (e.g. Vietnamese Telex/VNI), slash-command / `@mention` popups, or normal `Enter`-to-send outside code blocks.
  - Double-spacing code lines (`\n\n`) on submit.

## Constraints
- Antigravity's Lexical editor registers only core nodes (`root`, `paragraph`, `text`, `linebreak`, `tab`, `list`, `listitem`, mentions, `autolink`).
- `ElementNode.getTextContent()` joins sibling `<p>` blocks with `\n\n`, while `LineBreakNode` (`<br>`) serializes as single `\n`.
- `ParagraphNode.prototype.updateDOM()` returns `false`, so data attributes added to `<p>` persist without fighting Lexical reconciliation.

## Approaches Considered
1. **Markdown-native fenced `<p>` block in `composer-ui.js` (Selected):** Keep each fenced block in a single Lexical `<p>` using `<br>` (`LineBreakNode`) for inner lines. Hook `KEY_ENTER_COMMAND` (priority `2`, above Antigravity's priority `1` submit handler) and `KEY_TAB_COMMAND` directly on `el.__lexicalEditor`, and sync `data-agy-code-block` / `data-agy-code-lang` attributes on `<p>` elements via `registerUpdateListener` + CSS styling.
   - *Why selected:* Zero `main.js` patching; 100% compatible with Lexical selection, undo/redo, copy/paste, draft sync, and exact single-newline markdown on submit (` ```lang\n...\n``` `).
2. **Hidden-fence visual overlay / custom header widget:** Hide the literal ```` ``` ```` lines and render a separate language header widget.
   - *Trade-off rejected:* High caret/selection/backspace fragility around hidden characters inside Lexical's contenteditable tree.

## Decided Behavior
- **Open block:** Line matching ```` /^```([a-zA-Z0-9_+#.-]*)\s*$/ ```` + `Enter` or `Shift+Enter` (no Ctrl/Meta/Alt modifiers, not composing, no autocomplete popup open):
  - If the fence line shares a `<p>` with preceding text, split the preceding text into its own `<p>` above so the code block occupies its own `<p>`.
  - Insert `\n\n``` ` (two `LineBreakNode`s + closing fence) and place caret on the empty inner line.
- **Inside block:** Caret is inside a `<p>` starting with an opening fence ```` ```... ```` (and before/on its closing fence):
  - `Enter` (plain): insert a single `LineBreakNode` (`\n`) inside the same `<p>` (does not submit).
  - `Shift+Enter`: ensure closing ```` ``` ```` exists if missing, then exit to a normal `<p>` below (reusing an immediately following empty `<p>` if present, otherwise inserting a new `<p>` after the block and selecting its start).
  - `Ctrl/Cmd+Enter`: pass through to Antigravity's native submit handler.
  - `Tab` / `Shift+Tab`: insert/remove 2-space indent on the current line (only when autocomplete menu is closed).
- **Manual closing fence:** If a block is unclosed and the user types ```` ``` ```` on a line and presses `Enter`, close the block and exit to a normal `<p>` below.
- **Outside block:** Native Antigravity behavior unchanged (`Enter` sends, `Shift+Enter` inserts newline).
- **Visual styling & cleanup:** `registerUpdateListener` tags fenced `<p>` elements with `data-agy-code-block="1"` and `data-agy-code-lang="<lang>"` (and removes them when no longer fenced or on `destroy()`). CSS renders monospace font, rounded tinted box, optional language pill, and subtle exit hint when active.

## Left to the Builder
- Exact Lexical internal helper lookup (command objects from `editor._commands`, node creation via `importJSON` / `dispatchCommand`, selection reading) with defensive guards for Lexical version drift.
- Exact CSS tokens (padding, border radius, dark/light contrast) aligned with existing `composer-ui.css` styles.
- Wiring `features.codeBlock` through `config.go`, `daemon.go`, and unit tests.
