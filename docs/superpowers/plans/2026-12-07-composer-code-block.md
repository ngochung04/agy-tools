# Composer Fenced Code Block Input Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add Claude-like fenced code block input (```` ``` ```` / ```` ```lang ```` + `Enter` or `Shift+Enter` to open, `Enter` for inner newline, `Tab`/`Shift+Tab` for indent, `Shift+Enter` to exit) with dark/light monospace visual framing to Antigravity's Lexical composers (main + Side Chat).

**Architecture:** Hook Lexical's `KEY_ENTER_COMMAND` and `KEY_TAB_COMMAND` at priority `2` (above Antigravity's priority `1` submit handler) and `registerUpdateListener` directly on each `[data-lexical-editor="true"]` element's `__lexicalEditor` inside `internal/injected/composer-ui.js`. Keep each code block in a single native Lexical `ParagraphNode` (`<p>`) using `LineBreakNode` (`<br>`) for inner lines so submit serializes exact single-newline markdown and draft sync/undo remain native, while styling the `<p>` via `data-agy-code-block*` attributes in `internal/injected/composer-ui.css` gated by `features.codeBlock`.

**Tech Stack:** Go (config, embedded bundle, tests), vanilla injected JavaScript & CSS targeting Lexical DOM/commands.

**Spec:** `docs/superpowers/specs/2026-12-07-composer-code-block-design.md`

## Global Constraints
- Zero external Go dependencies (`go test -race -count=1 ./...` must pass cleanly).
- Do not patch Antigravity's `main.js` bundle or register custom Lexical node types.
- Preserve native `Enter`-to-send and `Shift+Enter`-newline outside code blocks, `Ctrl/Cmd+Enter` submit inside code blocks, IME composition, autocomplete popups, undo/redo, and draft sync.
- Clean teardown in `window.__agyComposer.destroy()` and hot-toggle via `features.codeBlock` (default `true`).

## Review Focus
1. **Fence typed on line 2+ of an existing `<p>`** (after `Shift+Enter` normal prose): pressing `Enter` or `Shift+Enter` must split preceding prose into its own `<p>` above so only the fenced block gets styled and separated by `\n\n`.
2. **IME composition or autocomplete open** (`ev.isComposing`, `editor._compositionKey !== null`, or `el.getAttribute('aria-expanded') === 'true'`): `Enter` and `Tab` handlers must return `false` (`passthrough`) without preventing default.
3. **Exiting an unclosed code block with `Shift+Enter`** (user deleted the closing ```` ``` ````): must append `\n``` ` before moving caret to a normal `<p>` below.
4. **Pasted fenced code block or restored draft**: `registerUpdateListener` must detect and tag fenced `<p>` nodes on any update without modifying Lexical text content.
5. **Toggle off (`features.codeBlock: false`) or `destroy()`**: must unregister all Lexical listeners/commands and strip `data-agy-code-block`, `data-agy-code-lang`, `data-agy-code-active` from `<p>` nodes and `data-agy-code-block` from `<html>`.

---

### Task 1: Add `features.codeBlock` configuration flag

**Files:**
- Modify: `internal/config/config.go:11-22,40-50,94-125,225-298`
- Modify: `internal/config/config_test.go:9-46`
- Modify: `README.md:50-65`

**Interfaces:**
- Produces: `config.Features.CodeBlock` (`bool`, JSON key `"codeBlock"`, default `true`), `config.SetKey(&cfg, "features.codeBlock", "true"|"false")`. (Automatically serialized into `uiConfigPayload.Features` by `internal/daemon/daemon.go`.)

- [ ] **Step 1: Write the failing test in `internal/config/config_test.go`**

Extend `TestLoadSaveAndSetKey` to assert `def.Features.CodeBlock == true`, `SetKey(&merged, "features.codeBlock", "false")` succeeds, and `reloaded.Features.CodeBlock == false`.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -race -count=1 ./internal/config/...`
Expected: FAIL (`def.Features.CodeBlock undefined`).

- [ ] **Step 3: Implement `CodeBlock` in `internal/config/config.go` and document in `README.md`**

Add `CodeBlock bool` (`json:"codeBlock"`) to `Features`, set `CodeBlock: true` in `DefaultConfig()`, load `fm["codeBlock"]` in `Load()`, handle `case "features.codeBlock":` in `SetKey()`, and add `agy-composer config features.codeBlock false` to `README.md`.

- [ ] **Step 4: Run test to verify it passes**

Run: `go test -race -count=1 ./internal/config/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/config/config.go internal/config/config_test.go README.md
git commit -m "feat(config): add features.codeBlock toggle"
```

---

### Task 2: Implement fenced code block logic and Lexical hooks in `composer-ui.js`

**Files:**
- Modify: `internal/injected/composer-ui.js:138-153,738-805,1039-1057,1349-1399,2800-2920`
- Modify: `internal/injected/bundle_test.go:8-40`

**Interfaces:**
- Consumes: `payload.config.features.codeBlock` (defaults to `true` when omitted), `syncRootAttributes(...)`, `mountIfNeeded()`, `render()`, `startObserver()`, `destroy()`.
- Produces:
  - Pure decision helpers exposed on `window.__agyComposer._debugCodeBlock`:
    - `parseFenceOpen(line)` -> `{ lang: string } | null`
    - `isFenceClose(line)` -> `boolean`
    - `classifyCodeBlockParagraph(text)` -> `{ isCodeBlock: boolean, lang: string, isClosed: boolean, lines: string[] }`
    - `computeCodeBlockAction(text, offset, opts)` -> `{ action: 'open'|'newline'|'exit'|'indent'|'outdent'|'passthrough', lang?: string, lineIndex?: number, splitBefore?: boolean, needsClose?: boolean }`
  - DOM attributes synced on `<p>` inside `[data-lexical-editor="true"]`:
    - `data-agy-code-block="1"`
    - `data-agy-code-lang="<lang>"` (set when non-empty, removed otherwise)
    - `data-agy-code-active="1"` (set on the focused code block `<p>`, removed otherwise)
  - Root attribute on `<html>`: `data-agy-code-block="on"|"off"`.

- [ ] **Step 1: Write the failing test in `internal/injected/bundle_test.go`**

Add assertions in `TestBuildInjectionScriptIncludesCodeBlock` checking that `BuildInjectionScript()` contains `parseFenceOpen`, `classifyCodeBlockParagraph`, `computeCodeBlockAction`, `attachCodeBlockEditors`, `syncEditorCodeBlocks`, `data-agy-code-block`, `data-agy-code-lang`, `data-agy-code-active`, and `_debugCodeBlock`.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -race -count=1 ./internal/injected/...`
Expected: FAIL (missing expected code-block identifiers).

- [ ] **Step 3: Implement pure fence helpers + Lexical command/update hooks in `internal/injected/composer-ui.js`**

Implement in a cohesive section in `internal/injected/composer-ui.js`:
1. State: `codeBlockEnabled = true`, `boundCodeEditors = new Map()` (`el -> { editor, unsubs: Function[] }`).
2. Pure helpers:
   - `parseFenceOpen(line)`: matches ```` /^```([a-zA-Z0-9_+#.-]*)\s*$/ ````.
   - `isFenceClose(line)`: matches ```` /^```\s*$/ ````.
   - `classifyCodeBlockParagraph(text)`: splits by `\n`, checks `parseFenceOpen(lines[0])`, marks `isClosed` if `lines.length >= 2 && isFenceClose(lines[lines.length - 1])`.
   - `computeCodeBlockAction(text, offset, { key, shiftKey, ctrlKey, metaKey, altKey, isComposing, menuOpen })`:
     - Returns `passthrough` when `isComposing || menuOpen || ctrlKey || metaKey || altKey`.
     - Computes `lineIndex` and `currentLine` from `offset` in `text`.
     - If `classifyCodeBlockParagraph(text).isCodeBlock`:
       - `key === 'Enter' && shiftKey` -> `{ action: 'exit', needsClose: !info.isClosed }`
       - `key === 'Enter' && !shiftKey`: if `!info.isClosed && lineIndex > 0 && isFenceClose(currentLine)` -> `{ action: 'exit', needsClose: false }`; else -> `{ action: 'newline' }`
       - `key === 'Tab'` -> `{ action: shiftKey ? 'outdent' : 'indent', lineIndex }`
     - Else (not yet a code block):
       - `key === 'Enter'`: if `parseFenceOpen(currentLine)` matches -> `{ action: 'open', lang, lineIndex, splitBefore: lineIndex > 0 }`.
     - Otherwise `passthrough`.
3. Lexical helpers (defensive, zero external imports):
   - `findLexicalCommand(editor, typeName)`: scans `editor._commands.keys()` for `cmd?.type === typeName`.
   - `getActiveState(editor)`: returns `editor._pendingEditorState || editor.getEditorState()`.
   - `getActiveParagraphAndOffset(editor)`: reads `_selection` (collapsed or range anchor), walks up to top-level child of `root` (`getType() === 'paragraph'`), computes exact character offset within the paragraph by walking its children (`text`, `linebreak`, `tab`, etc.).
   - `createLexicalNode(editor, type, json)`: calls `editor._nodes.get(type).klass.importJSON(json)`.
   - `execOpenCodeBlock(editor, pNode, lang, splitBefore, lineIndex)`:
     - If `splitBefore`: extract lines before `lineIndex` into a new `ParagraphNode` inserted before `pNode`, and rebuild `pNode` with ```` ```<lang> ```` + `<br>` + `<br>` + ```` ``` ````.
     - Otherwise: rebuild `pNode` with ```` ```<lang> ```` + `<br>` + `<br>` + ```` ``` ````.
     - Select the empty inner line (element selection on `pNode` at child index 2 — right after the first `<br>` and before the second `<br>`).
   - `execNewlineInCodeBlock(editor)`: dispatches `INSERT_LINE_BREAK_COMMAND` (`false`) so Lexical inserts a single `<br>` and keeps caret/undo native.
   - `execExitCodeBlock(editor, pNode, needsClose)`:
     - If `needsClose`, appends `<br>` + `TextNode('```')` to `pNode`.
     - Checks `pNode.getNextSibling()`: if it is an empty `paragraph` (`getType() === 'paragraph' && getTextContent() === ''`), calls `next.selectStart()`; otherwise creates a new `ParagraphNode`, calls `pNode.insertAfter(newP)`, and `newP.selectStart()`.
   - `execIndentCodeBlock(editor, pNode, offset, outdent)`: inserts `"  "` via `selection.insertRawText('  ')` when `!outdent`; when `outdent`, removes up to 2 leading spaces on the current line inside `pNode` and restores caret offset.
4. Binding & DOM sync:
   - `syncEditorCodeBlocks(el, editor)`: reads `root.getChildren()` and active selection paragraph key; for each child `<p>`, gets DOM element via `editor._keyToDOMMap?.get(child.getKey())` (fallback to matching index in `el.children`); applies/removes `data-agy-code-block`, `data-agy-code-lang`, `data-agy-code-active`. When `!codeBlockEnabled`, clears all attributes.
   - `attachCodeBlockEditors()`: finds all `[data-lexical-editor="true"]` editors outside Settings (`!isHelperOrHiddenEditor(el) && !isInsideSettings(el)`), prunes disconnected entries, registers `KEY_ENTER_COMMAND` (priority `2`), `KEY_TAB_COMMAND` (priority `2`), and `registerUpdateListener` once per editor, and calls `syncEditorCodeBlocks`.
   - `detachAllCodeBlockEditors()`: calls all unsubscribe callbacks, clears `data-agy-code-block*` attributes from `<p>` elements, clears `boundCodeEditors`.
5. Wire `codeBlockEnabled = features.codeBlock !== false` in `render()`, pass to `syncRootAttributes(...)`, call `attachCodeBlockEditors()` in `mountIfNeeded()`, `MutationObserver`, and bootstrap, and call `detachAllCodeBlockEditors()` + remove `data-agy-code-block` from `<html>` in `destroy()`.

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test -race -count=1 ./...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/injected/composer-ui.js internal/injected/bundle_test.go
git commit -m "feat(ui): add Lexical fenced code block input handlers"
```

---

### Task 3: Add code block visual styling in `composer-ui.css` and verify live on Antigravity Desktop

**Files:**
- Modify: `internal/injected/composer-ui.css:1130-1143`
- Modify: `internal/injected/bundle_test.go:8-40`

**Interfaces:**
- Consumes: `html[data-agy-theme="dark"|"light"]`, `html[data-agy-code-block="on"]`, `p[data-agy-code-block="1"]`, `[data-agy-code-lang]`, `[data-agy-code-active="1"]`.

- [ ] **Step 1: Add CSS selector check to `internal/injected/bundle_test.go`**

Assert `BuildInjectionScript()` includes `data-agy-code-block="on"` and `Shift+Enter` hint styling selector.

- [ ] **Step 2: Add dark/light code block styles to `internal/injected/composer-ui.css`**

Style `html[data-agy-code-block="on"] [data-lexical-editor="true"] p[data-agy-code-block="1"]`:
- `position: relative`, `font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace`, `font-size: 12.5px`, `line-height: 1.55`, `padding: 8px 10px`, `margin: 4px 0`, `border-radius: 8px`, subtle dark/light background & border (stronger border accent when `[data-agy-code-active="1"]`).
- Optional top-right language pill via `::before` when `[data-agy-code-lang]:not([data-agy-code-lang=""])` (`content: attr(data-agy-code-lang)`, `pointer-events: none`, `user-select: none`).
- Subtle bottom-right exit hint (`content: "Shift+Enter to exit"`) via `::after` when `[data-agy-code-active="1"]` (`pointer-events: none`, `user-select: none`).

- [ ] **Step 3: Run full Go test suite and build binary**

Run: `go test -race -count=1 ./... && go build -trimpath -ldflags="-s -w" -o bin/agy-composer ./cmd/agy-composer`
Expected: All tests PASS, binary builds cleanly.

- [ ] **Step 4: Live verification on Antigravity Desktop via CDP**

Inject/reload the updated script or run `./install.sh` (if appropriate) and verify via CDP on the live composer (restoring empty editor afterward):
1. Pure unit tests on `window.__agyComposer._debugCodeBlock` covering all 5 Review Focus cases.
2. Live editor simulation: typing ```` ```ts ```` + `Enter` opens block without submitting; inner `Enter` inserts `\n`; `Tab` indents; `Shift+Enter` exits to normal `<p>` below; `getTextContent()` equals exact markdown ```` ```ts\n...\n``` ````; typing text + `Shift+Enter` + ```` ``` ```` + `Enter` splits prose cleanly; cleanup leaves composer empty.

- [ ] **Step 5: Commit**

```bash
git add internal/injected/composer-ui.css internal/injected/bundle_test.go
git commit -m "feat(ui): style composer fenced code blocks"
```
