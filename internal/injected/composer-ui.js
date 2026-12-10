(function agyComposerBootstrap(CSS_TEXT, VERSION) {
  if (typeof window === 'undefined' || !window.document) return;

  if (window.__agyComposer && typeof window.__agyComposer.destroy === 'function') {
    try {
      window.__agyComposer.destroy();
    } catch {
      // ignore cleanup errors from older instance
    }
  }

  const doc = window.document;
  const SVG_NS = 'http://www.w3.org/2000/svg';
  const RING_RADIUS = 5.4;
  const RING_CIRCUMFERENCE = 2 * Math.PI * RING_RADIUS;
  const PIN_ICON_PATH = 'M620-471.54L691.54-400v60H510v220L480-90l-30-30V-340H268.46v-60L340-471.54V-760H300v-60H660v60H620v288.46ZM354-400H606l-46-46V-760H400v314l-46,46Zm126,0Z';
  const UNPIN_ICON_PATH = 'M660-820v60H620v307l-60-60V-760H400v87l-64.31-64.31l-20.31-43H300V-820H660ZM480-90l-30-30V-340H268.46v-60L340-471.54v-62.92l-254.77-256l42.15-42.15L817.23-142.77l-43.38,42.15L534.46-340H510v220L480-90ZM354-400H475.23l-74-73.23L400-446l-46,46ZM480-593ZM401.23-473.23Z';
  const SIDE_CHAT_ICON_PATH = 'M130-184.23V-757.69q0-29.83 21.24-51.07T202.31-830H677.69q29.83,0 51.07,21.24T750-757.69v199.54q-7.5-1.23-15-1.54T720-560t-15,0.31t-15,1.54V-757.69q0-5.39-3.46-8.85T677.69-770H202.31q-5.39,0-8.85,3.46T190-757.69V-350H481.85q-1.23,7.5-1.54,15T480-320t0.31,15t1.54,15H235.77L130-184.23ZM282.31-610H597.69v-60H282.31v60Zm0,160H477.69v-60H282.31v60ZM690-170V-290H570v-60H690V-470h60v120H870v60H750v120H690ZM190-350V-757.69q0-5.39 0-8.85t0-3.46t0,3.46t0,8.85v199.54q0,30.77 0,86T190-350Z';
  const UUID_RE = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i;
  const MODEL_TEXT_RE = /\b(gemini|claude|gpt|o[34]|sonnet|opus|haiku|flash|pro|neon|hydrogen|carbon|model)\b/i;
  const STOP_TEXT_RE = /\b(stop|cancel|abort)\b|停止|取消/i;
  const FIBER_ID_KEY_RE = /(cascade|conv|thread|side|tab|session|id)/i;

  function fmtCompact(n) {
    const val = Number.isFinite(n) && n >= 0 ? Math.round(n) : 0;
    if (val < 1_000) return String(val);
    if (val < 100_000) return `${(val / 1_000).toFixed(1).replace(/\.0$/, '')}k`;
    if (val < 999_500) return `${Math.round(val / 1_000)}k`;
    return `${(val / 1_000_000).toFixed(1).replace(/\.0$/, '')}M`;
  }

  function fmtExact(n) {
    const val = Number.isFinite(n) && n >= 0 ? Math.round(n) : 0;
    return val.toLocaleString('en-US');
  }

  function fmtPopupTokens(n) {
    const val = Number.isFinite(n) && n >= 0 ? Math.round(n) : 0;
    if (val <= 10_000) return val.toLocaleString('en-US');
    if (val < 1_000_000) return `${(val / 1_000).toFixed(1).replace(/\.0$/, '')}K`;
    return `${(val / 1_000_000).toFixed(1).replace(/\.0$/, '')}M`;
  }

  function fmtPct(pct) {
    const val = Number.isFinite(pct) && pct >= 0 ? pct : 0;
    return `${val.toFixed(1)}%`;
  }

  function fmtSpeed(v) {
    if (typeof v !== 'number' || !Number.isFinite(v) || v <= 0) return '-- tok/s';
    return `${v.toFixed(1)} tok/s`;
  }

  function fmtCacheHit(rate, hasTokens) {
    if (!hasTokens || typeof rate !== 'number' || !Number.isFinite(rate) || rate < 0) return '--%';
    return `${rate.toFixed(2)}%`;
  }

  function getRingZone(pct, level) {
    if (level === 'critical') return 'critical';
    if (level === 'warn') return 'warn';
    return pct >= 50 ? 'mid' : 'low';
  }

  function svgEl(tag, attrs = {}) {
    const el = doc.createElementNS ? doc.createElementNS(SVG_NS, tag) : doc.createElement(tag);
    for (const [k, v] of Object.entries(attrs)) {
      el.setAttribute(k, String(v));
    }
    return el;
  }

  function parseOpaqueLuminance(bg) {
    if (typeof bg !== 'string') return null;
    const m = /rgba?\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)(?:\s*,\s*([0-9.]+))?\s*\)/.exec(bg);
    if (!m) return null;
    const alpha = m[4] !== undefined ? parseFloat(m[4]) : 1;
    if (!Number.isFinite(alpha) || alpha === 0) return null;
    return 0.299 * Number(m[1]) + 0.587 * Number(m[2]) + 0.114 * Number(m[3]);
  }

  function hasClass(el, cls) {
    if (!el || typeof el.className !== 'string') return false;
    return el.className.split(/\s+/).includes(cls);
  }

  function findAncestorByTestId(el, testId, maxDepth = 12) {
    let cur = el;
    for (let i = 0; cur && cur !== doc.body && i < maxDepth; i++) {
      if (typeof cur.getAttribute === 'function' && cur.getAttribute('data-testid') === testId) {
        return cur;
      }
      cur = cur.parentNode;
    }
    return null;
  }

  function findDescendantByTestId(root, testId) {
    if (!root || typeof root.querySelectorAll !== 'function') return null;
    try {
      const hit = root.querySelector(`[data-testid="${testId}"]`);
      if (hit) return hit;
    } catch {
      // fallback for minimal mock DOMs
    }
    const all = root.querySelectorAll('[data-testid]');
    for (const el of all) {
      if (el.getAttribute('data-testid') === testId) return el;
    }
    return null;
  }

  function queryAllByTestId(root, testId) {
    if (!root || typeof root.querySelectorAll !== 'function') return [];
    try {
      return [...root.querySelectorAll(`[data-testid="${testId}"]`)];
    } catch {
      const out = [];
      for (const el of root.querySelectorAll('[data-testid]')) {
        if (el.getAttribute('data-testid') === testId) out.push(el);
      }
      return out;
    }
  }

  let styleEl = null;
  let observer = null;
  let remountTimer = null;
  let lastPayload = null;
  let lastHostSig = '';
  let activeNativeDialogSlotKey = null;
  let activeNativeAnchorEl = null;
  let nativeCloseTimer = null;
  let nativeHoveringPill = false;
  let nativeHoveringDialog = false;
  let nativePinnedByClick = false;
  let cachedTrajCtx = null;
  let cachedReduxStore = null;
  let reduxStoreUnsub = null;
  let sidebarSyncTimer = null;
  let cachedStoreSumsRef = null;
  let cachedStoreExtRef = null;
  let cachedStoreSidebarActivity = null;
  let modelPickerEnabled = true;
  let modelPickerPopupEl = null;
  let modelPickerFlyoutEl = null;
  let modelPickerTooltipEl = null;
  let modelPickerFlyoutAnchorEl = null;
  let modelPickerFlyoutCloseTimer = null;
  let modelPickerFlyoutOpen = false;
  let modelPickerTriggerEl = null;
  let modelPickerCtx = null;
  let optimisticSelectedOption = null;
  let optimisticOrchPickModel = undefined;
  let preferredEffortRank = null;
  let preferredEffortLabel = '';
  let modelPickerListenersBound = false;
  let codeBlockEnabled = true;
  const boundCodeEditors = new Map(); // HTMLElement -> { editor, unsubs, onFocusBlur }
  const slots = new Map(); // slotKey -> SlotState

  function detectTheme(anchorBox = null) {
    const candidates = [];
    let cur = anchorBox || slots.get('main')?.composerBox || slots.values().next().value?.composerBox || null;
    for (let i = 0; cur && i < 6; i++) {
      candidates.push(cur);
      cur = cur.parentNode;
    }
    if (doc.body) candidates.push(doc.body);
    if (doc.documentElement) candidates.push(doc.documentElement);

    for (const el of candidates) {
      try {
        const bg = window.getComputedStyle(el)?.backgroundColor;
        const lum = parseOpaqueLuminance(bg);
        if (lum !== null) return lum < 128 ? 'dark' : 'light';
      } catch {
        // ignore
      }
    }
    try {
      if (typeof window.matchMedia === 'function' && window.matchMedia('(prefers-color-scheme: dark)').matches) {
        return 'dark';
      }
    } catch {
      // ignore
    }
    return 'light';
  }

  function ensureStyle() {
    styleEl = doc.getElementById('agy-composer-style');
    if (!styleEl) {
      styleEl = doc.createElement('style');
      styleEl.id = 'agy-composer-style';
      styleEl.setAttribute('data-agy-own', '1');
      doc.head.appendChild(styleEl);
    }
    if (styleEl.textContent !== CSS_TEXT) {
      styleEl.textContent = CSS_TEXT;
    }
  }

  function isHelperOrHiddenEditor(el) {
    if (!el) return true;
    if (el.id && el.id.startsWith('agy-')) return true;
    if (el.getAttribute('aria-hidden') === 'true') return true;
    const cls = String(el.className || '');
    if (/\b(inputarea|xterm-helper-textarea)\b/.test(cls)) return true;
    try {
      const rect = el.getBoundingClientRect();
      if (rect && ((rect.width > 0 && rect.width < 40) || (rect.height > 0 && rect.height < 14))) {
        return true;
      }
    } catch {
      // ignore
    }
    return false;
  }

  function findHorizontalRowAnchor(modelBtn, composerBox) {
    let child = modelBtn;
    let parent = child?.parentNode;
    for (let depth = 0; parent && parent !== doc.body && depth < 5; depth++) {
      try {
        const cs = window.getComputedStyle(parent);
        if (
          cs &&
          (cs.display === 'flex' || cs.display === 'inline-flex') &&
          (!cs.flexDirection || cs.flexDirection === 'row')
        ) {
          return { toolbar: parent, insertAfter: child };
        }
      } catch {
        // ignore
      }
      if (parent === composerBox) break;
      child = parent;
      parent = parent.parentNode;
    }
    return { toolbar: modelBtn.parentNode, insertAfter: modelBtn };
  }

  function isInsideSettings(el) {
    let cur = el;
    for (let i = 0; cur && cur !== doc.body && i < 14; i++) {
      if (typeof cur.getAttribute === 'function') {
        const tid = cur.getAttribute('data-testid') || '';
        if (tid === 'settings-screen' || tid.startsWith('settings-') || tid.startsWith('orchestrator-')) {
          return true;
        }
      }
      cur = cur.parentNode;
    }
    return false;
  }

  function findNativeContextIndicator(composerBox) {
    if (!composerBox) return null;
    const scope =
      (typeof composerBox.closest === 'function' &&
        (composerBox.closest('.surface-composer-card') ||
          composerBox.closest('[data-testid="side-question-tab-composer"]') ||
          composerBox.closest('.agy-composer-footer')?.parentElement)) ||
      composerBox;
    if (typeof scope.querySelector === 'function') {
      const hit = scope.querySelector('[data-testid="context-usage-indicator"]');
      if (hit) return hit;
    }
    return null;
  }

  function isSideComposerElement(el) {
    return Boolean(
      findAncestorByTestId(el, 'side-question-tab-composer') ||
      findAncestorByTestId(el, 'side-question-tab-content'),
    );
  }

  function findAllComposerAnchors() {
    const editors = [
      ...doc.querySelectorAll('[contenteditable="true"]'),
      ...doc.querySelectorAll('textarea'),
    ].filter((el) => !isHelperOrHiddenEditor(el) && !isInsideSettings(el));

    const seenBoxes = new Set();
    const primaryMatches = [];
    let fallbackMatch = null;

    for (let i = 0; i < editors.length; i++) {
      const editor = editors[i];
      let cur = editor.parentNode;
      for (let depth = 0; cur && cur !== doc.body && depth < 8; depth++) {
        if (isInsideSettings(cur)) break;
        const buttons = [
          ...cur.querySelectorAll('button'),
          ...cur.querySelectorAll('[role="button"]'),
        ].filter(
          (b) =>
            (!b.id || !b.id.startsWith('agy-')) &&
            b.getAttribute('data-agy-own') !== '1' &&
            !hasClass(b, 'agy-select-trigger') &&
            !isInsideSettings(b),
        );

        const isCard = hasClass(cur, 'surface-composer-card');
        const hasFooter = Boolean(
          isCard ||
          (typeof cur.querySelector === 'function' &&
            cur.querySelector('.agy-composer-footer, [data-testid="context-usage-indicator"], [data-testid="permissions-selector-trigger"], [data-testid="model-selector-trigger"]')),
        );
        if (buttons.length >= 2 || (isCard && buttons.length >= 1)) {
          const isSide = isSideComposerElement(cur);
          const modelBtn =
            buttons.find((b) => b.getAttribute('data-testid') === 'model-selector-trigger') ||
            (hasFooter ? buttons.find((b) => MODEL_TEXT_RE.test(b.textContent || '')) : null);

          if (modelBtn && modelBtn.parentNode) {
            if (!seenBoxes.has(cur)) {
              seenBoxes.add(cur);
              const { toolbar, insertAfter } = findHorizontalRowAnchor(modelBtn, cur);
              primaryMatches.push({
                composerBox: cur,
                modelBtn,
                toolbar,
                insertAfter,
                ctxIndBtn: findNativeContextIndicator(cur),
                isSide,
              });
            }
            break;
          }
          if ((isCard || isSide) && buttons[0]?.parentNode) {
            const anchorBtn = buttons[1]?.parentNode ? buttons[1] : buttons[0];
            if (!seenBoxes.has(cur)) {
              seenBoxes.add(cur);
              const { toolbar, insertAfter } = findHorizontalRowAnchor(anchorBtn, cur);
              primaryMatches.push({
                composerBox: cur,
                modelBtn: anchorBtn,
                toolbar,
                insertAfter,
                ctxIndBtn: findNativeContextIndicator(cur),
                isSide,
              });
            }
            break;
          }
          if (hasFooter && buttons[1]?.parentNode) {
            const { toolbar, insertAfter } = findHorizontalRowAnchor(buttons[1], cur);
            fallbackMatch = {
              composerBox: cur,
              modelBtn: buttons[1],
              toolbar,
              insertAfter,
              ctxIndBtn: findNativeContextIndicator(cur),
              isSide,
            };
          }
        }
        cur = cur.parentNode;
      }
    }

    const matches = primaryMatches.length > 0 ? primaryMatches : fallbackMatch ? [fallbackMatch] : [];
    const assigned = [];
    let mainUsed = false;
    let sideIdx = 0;
    for (const m of matches) {
      let slotKey;
      if (m.isSide) {
        sideIdx += 1;
        slotKey = sideIdx === 1 ? 'side' : `side-${sideIdx}`;
      } else if (!mainUsed) {
        mainUsed = true;
        slotKey = 'main';
      } else {
        sideIdx += 1;
        slotKey = sideIdx === 1 ? 'side' : `side-${sideIdx}`;
      }
      assigned.push({ ...m, slotKey });
    }
    return assigned;
  }

  function getSlotNativeIndicator(slot) {
    if (!slot) return null;
    if (slot.ctxIndBtn && slot.ctxIndBtn.isConnected) return slot.ctxIndBtn;
    const found = findNativeContextIndicator(slot.composerBox);
    slot.ctxIndBtn = found;
    return found;
  }

  function clearNativeCloseTimer() {
    if (nativeCloseTimer) {
      window.clearTimeout(nativeCloseTimer);
      nativeCloseTimer = null;
    }
  }

  function closeNativeContextPanelIfOpen() {
    clearNativeCloseTimer();
    const slot = activeNativeDialogSlotKey ? slots.get(activeNativeDialogSlotKey) : null;
    const nativeBtn = getSlotNativeIndicator(slot) || doc.querySelector('[data-testid="context-usage-indicator"][aria-expanded="true"]');
    if (nativeBtn && nativeBtn.getAttribute('aria-expanded') === 'true') {
      try {
        nativeBtn.click();
      } catch {
        // ignore
      }
    }
    nativePinnedByClick = false;
    nativeHoveringDialog = false;
  }

  function scheduleNativeContextClose() {
    clearNativeCloseTimer();
    if (nativePinnedByClick) return;
    nativeCloseTimer = window.setTimeout(() => {
      nativeCloseTimer = null;
      if (nativeHoveringPill || nativeHoveringDialog || nativePinnedByClick) return;
      closeNativeContextPanelIfOpen();
    }, 180);
  }

  function repositionNativeContextPanel(panel) {
    if (!panel) return;
    const dialog = panel.closest?.('[role="dialog"]');
    const positioner = dialog?.parentElement;
    const anchor = activeNativeAnchorEl && activeNativeAnchorEl.isConnected
      ? activeNativeAnchorEl
      : (activeNativeDialogSlotKey ? slots.get(activeNativeDialogSlotKey)?.ctxPillEl : null);
    if (!dialog || !positioner || !anchor) return;
    try {
      const aRect = anchor.getBoundingClientRect();
      const dRect = dialog.getBoundingClientRect();
      const popW = dRect.width || 320;
      const popH = dRect.height || 300;
      const winW = window.innerWidth || 1280;
      const x = Math.max(8, Math.min(winW - popW - 8, Math.round(aRect.left)));
      const y = Math.max(8, Math.round(aRect.top - popH - 10));
      positioner.style.setProperty('transform', `translate(${x}px, ${y}px)`, 'important');
    } catch {
      // ignore
    }
  }

  function bindNativeDialogHover(panel) {
    const dialog = panel?.closest?.('[role="dialog"]');
    if (!dialog || dialog.getAttribute('data-agy-hover-bound') === '1') return;
    dialog.setAttribute('data-agy-hover-bound', '1');
    dialog.addEventListener('mouseenter', () => {
      nativeHoveringDialog = true;
      clearNativeCloseTimer();
    });
    dialog.addEventListener('mouseleave', () => {
      nativeHoveringDialog = false;
      scheduleNativeContextClose();
    });
  }

  function openNativeContextPanel(slotKey, anchorEl) {
    clearNativeCloseTimer();
    const slot = slots.get(slotKey);
    const nativeBtn = getSlotNativeIndicator(slot);
    if (!nativeBtn) return;

    // If another slot's native panel is open, close it first
    if (activeNativeDialogSlotKey && activeNativeDialogSlotKey !== slotKey) {
      const prevBtn = getSlotNativeIndicator(slots.get(activeNativeDialogSlotKey));
      if (prevBtn && prevBtn !== nativeBtn && prevBtn.getAttribute('aria-expanded') === 'true') {
        try { prevBtn.click(); } catch { /* ignore */ }
      }
    }

    activeNativeDialogSlotKey = slotKey;
    activeNativeAnchorEl = anchorEl || slot.ctxPillEl;
    if (nativeBtn.getAttribute('aria-expanded') !== 'true') {
      try {
        nativeBtn.click();
      } catch {
        // ignore
      }
    }
    const syncPanel = () => {
      const panel = doc.querySelector('[data-testid="context-usage-panel"]');
      if (!panel) return;
      bindNativeDialogHover(panel);
      injectIntoNativeContextPanel();
      repositionNativeContextPanel(panel);
    };
    syncPanel();
    if (typeof window.requestAnimationFrame === 'function') {
      window.requestAnimationFrame(syncPanel);
    }
    window.setTimeout(syncPanel, 25);
  }

  function injectIntoNativeContextPanel() {
    const panel = doc.querySelector('[data-testid="context-usage-panel"]');
    if (!panel) {
      nativeHoveringDialog = false;
      nativePinnedByClick = false;
      return;
    }
    bindNativeDialogHover(panel);
    const slot =
      (activeNativeDialogSlotKey && slots.get(activeNativeDialogSlotKey)) ||
      slots.get('main') ||
      slots.values().next().value ||
      null;
    const data = slot?.popoverData;
    if (!data) return;

    const sig = `${data.cacheRead}|${data.cacheHit.toFixed(2)}|${data.inputNew}|${data.outTok}|${data.tokPerSec ?? ''}|${data.compactionCount}`;
    let extra = panel.querySelector('.agy-native-telemetry');
    if (extra && extra.getAttribute('data-agy-sig') === sig) {
      repositionNativeContextPanel(panel);
      return;
    }
    if (!extra) {
      extra = doc.createElement('div');
      extra.className = 'agy-native-telemetry';
      extra.setAttribute('data-agy-own', '1');
      panel.appendChild(extra);
    }
    extra.setAttribute('data-agy-sig', sig);
    extra.textContent = '';

    const dl = doc.createElement('dl');
    dl.className = 'agy-native-dl';
    const compactLabel =
      data.compactionCount === 0
        ? '0'
        : `${data.compactionCount} ${data.compactionCount === 1 ? 'time' : 'times'}`;
    const rows = [
      ['Cache read', `${fmtPopupTokens(data.cacheRead)} (${data.cacheHit.toFixed(2)}% hit)`],
      ['New input', fmtPopupTokens(data.inputNew)],
      ['Last output', `${fmtPopupTokens(data.outTok)} tok (${fmtSpeed(data.tokPerSec)})`],
      ['Compactions', compactLabel],
    ];
    for (const [label, val] of rows) {
      const dt = doc.createElement('dt');
      dt.className = 'agy-native-dt';
      dt.textContent = label;
      const dd = doc.createElement('dd');
      dd.className = 'agy-native-dd';
      dd.textContent = val;
      dl.appendChild(dt);
      dl.appendChild(dd);
    }
    extra.appendChild(dl);
    repositionNativeContextPanel(panel);
  }

  function buildSlotNodes(slotKey, theme) {
    const isMain = slotKey === 'main';

    const root = doc.createElement('span');
    if (isMain) root.id = 'agy-composer-telemetry';
    root.className = 'agy-composer-telemetry';
    root.setAttribute('data-agy-own', '1');
    root.setAttribute('data-agy-slot', slotKey);
    root.setAttribute('data-agy-theme', theme);

    const ctxPill = doc.createElement('span');
    if (isMain) ctxPill.id = 'agy-ctx-pill';
    ctxPill.className = 'agy-pill';
    ctxPill.setAttribute('tabindex', '-1');
    ctxPill.setAttribute('data-level', 'normal');
    ctxPill.setAttribute('data-ring-zone', 'low');

    const ringSvg = svgEl('svg', { class: 'agy-ring-svg', viewBox: '0 0 14 14', 'aria-hidden': 'true' });
    ringSvg.appendChild(svgEl('circle', { class: 'agy-ring-track', cx: '7', cy: '7', r: RING_RADIUS }));
    const ringFillAttrs = {
      class: 'agy-ring-fill',
      cx: '7',
      cy: '7',
      r: RING_RADIUS,
      'stroke-dasharray': RING_CIRCUMFERENCE.toFixed(2),
      'stroke-dashoffset': RING_CIRCUMFERENCE.toFixed(2),
    };
    if (isMain) ringFillAttrs.id = 'agy-ring-fill';
    const ringFill = svgEl('circle', ringFillAttrs);
    ringSvg.appendChild(ringFill);
    ctxPill.appendChild(ringSvg);

    const ctxText = doc.createElement('span');
    if (isMain) ctxText.id = 'agy-ctx-text';
    ctxText.className = 'agy-ctx-text';
    ctxText.textContent = '0.0% · 0 / 1M';
    ctxPill.appendChild(ctxText);

    const compactBadge = doc.createElement('span');
    if (isMain) compactBadge.id = 'agy-compact-badge';
    compactBadge.className = 'agy-compact-badge';
    const compactSvg = svgEl('svg', {
      class: 'agy-compact-svg',
      viewBox: '0 0 16 16',
      fill: 'none',
      stroke: 'currentColor',
      'stroke-width': '1.6',
      'stroke-linecap': 'round',
      'stroke-linejoin': 'round',
      'aria-hidden': 'true',
    });
    compactSvg.appendChild(svgEl('path', { d: 'M8 2v4m0 0l-2-2m2 2l2-2' }));
    compactSvg.appendChild(svgEl('path', { d: 'M3 8h10' }));
    compactSvg.appendChild(svgEl('path', { d: 'M8 14v-4m0 0l-2 2m2-2l2 2' }));
    compactBadge.appendChild(compactSvg);
    const compactText = doc.createElement('span');
    if (isMain) compactText.id = 'agy-compact-text';
    compactText.className = 'agy-compact-text';
    compactText.textContent = '0x';
    compactBadge.appendChild(compactText);
    ctxPill.appendChild(compactBadge);

    const cachePill = doc.createElement('span');
    if (isMain) cachePill.id = 'agy-cache-pill';
    cachePill.className = 'agy-pill agy-cache-pill';
    cachePill.setAttribute('tabindex', '-1');
    cachePill.setAttribute('title', 'Prompt cache hit rate');

    const cacheSvg = svgEl('svg', {
      class: 'agy-cache-svg',
      viewBox: '0 0 16 16',
      fill: 'none',
      stroke: 'currentColor',
      'stroke-width': '1.4',
      'stroke-linecap': 'round',
      'stroke-linejoin': 'round',
      'aria-hidden': 'true',
    });
    cacheSvg.appendChild(svgEl('ellipse', { cx: '8', cy: '4', rx: '4.8', ry: '2' }));
    cacheSvg.appendChild(svgEl('path', { d: 'M3.2 4v8c0 1.1 2.15 2 4.8 2s4.8-.9 4.8-2V4' }));
    cacheSvg.appendChild(svgEl('path', { d: 'M3.2 8c0 1.1 2.15 2 4.8 2s4.8-.9 4.8-2' }));
    cachePill.appendChild(cacheSvg);

    const cacheText = doc.createElement('span');
    if (isMain) cacheText.id = 'agy-cache-text';
    cacheText.className = 'agy-cache-text';
    cacheText.textContent = '--%';
    cachePill.appendChild(cacheText);

    const speedPill = doc.createElement('span');
    if (isMain) speedPill.id = 'agy-speed-pill';
    speedPill.className = 'agy-pill agy-speed-pill';
    speedPill.setAttribute('tabindex', '-1');

    const speedSvg = svgEl('svg', {
      class: 'agy-speed-svg',
      viewBox: '0 0 16 16',
      fill: 'none',
      stroke: 'currentColor',
      'stroke-width': '1.4',
      'stroke-linecap': 'round',
      'stroke-linejoin': 'round',
      'aria-hidden': 'true',
    });
    speedSvg.appendChild(svgEl('circle', { cx: '8', cy: '8', r: '6.2' }));
    speedSvg.appendChild(svgEl('path', { d: 'M8 8l2.8-2.6' }));
    speedSvg.appendChild(svgEl('path', { d: 'M4.6 10.6a4.4 4.4 0 0 1 6.8 0' }));
    speedPill.appendChild(speedSvg);

    const speedText = doc.createElement('span');
    if (isMain) speedText.id = 'agy-speed-text';
    speedText.className = 'agy-speed-text';
    speedText.textContent = '-- tok/s';
    speedPill.appendChild(speedText);

    root.appendChild(ctxPill);
    root.appendChild(cachePill);
    root.appendChild(speedPill);

    const glow = doc.createElement('div');
    if (isMain) glow.id = 'agy-composer-glow';
    glow.className = 'agy-composer-glow';
    glow.setAttribute('data-agy-own', '1');
    glow.setAttribute('data-agy-slot', slotKey);
    glow.setAttribute('aria-hidden', 'true');

    const attachNativeHover = (el) => {
      el.addEventListener('mouseenter', () => {
        nativeHoveringPill = true;
        openNativeContextPanel(slotKey, el);
      });
      el.addEventListener('mouseleave', () => {
        nativeHoveringPill = false;
        scheduleNativeContextClose();
      });
      el.addEventListener('click', (ev) => {
        const slot = slots.get(slotKey);
        const nativeBtn = getSlotNativeIndicator(slot);
        if (!nativeBtn) return;
        ev.preventDefault();
        ev.stopPropagation();
        clearNativeCloseTimer();
        const isOpen = nativeBtn.getAttribute('aria-expanded') === 'true' && activeNativeDialogSlotKey === slotKey;
        if (isOpen && nativePinnedByClick) {
          closeNativeContextPanelIfOpen();
        } else {
          nativePinnedByClick = true;
          openNativeContextPanel(slotKey, el);
        }
      });
    };
    attachNativeHover(ctxPill);

    return {
      slotKey,
      rootEl: root,
      ctxPillEl: ctxPill,
      ctxTextEl: ctxText,
      cachePillEl: cachePill,
      cacheTextEl: cacheText,
      compactBadgeEl: compactBadge,
      compactTextEl: compactText,
      ringFillEl: ringFill,
      speedPillEl: speedPill,
      speedTextEl: speedText,
      glowEl: glow,
      composerBox: null,
      modelBtn: null,
      ctxIndBtn: null,
      popoverData: null,
      ctxFullText: '',
      ctxShortText: '',
      resizeObs: null,
    };
  }

  function applySlotResponsiveLayout(slot) {
    if (!slot || !slot.rootEl || !slot.composerBox) return;
    try {
      const rect = slot.composerBox.getBoundingClientRect();
      const w = rect && Number.isFinite(rect.width) ? rect.width : 0;
      const compact = w > 0 && w < 660;
      const narrow = w > 0 && w < 520;
      const ultraNarrow = w > 0 && w < 400;
      slot.rootEl.className = ultraNarrow
        ? 'agy-composer-telemetry agy-compact agy-narrow agy-ultra-narrow'
        : narrow
          ? 'agy-composer-telemetry agy-compact agy-narrow'
          : compact
            ? 'agy-composer-telemetry agy-compact'
            : 'agy-composer-telemetry';
      if (slot.ctxTextEl && slot.ctxFullText) {
        const nextTxt = narrow ? (slot.ctxShortText || slot.ctxFullText) : slot.ctxFullText;
        if (slot.ctxTextEl.textContent !== nextTxt) {
          slot.ctxTextEl.textContent = nextTxt;
        }
      }
    } catch {
      // ignore
    }
  }

  function isSlotConnected(slot) {
    return Boolean(
      slot &&
      slot.rootEl && slot.rootEl.isConnected &&
      slot.glowEl && slot.glowEl.isConnected &&
      slot.composerBox && slot.composerBox.isConnected &&
      slot.modelBtn && slot.modelBtn.isConnected,
    );
  }

  function removeSlotNodes(slot) {
    if (!slot) return;
    if (slot.resizeObs) {
      try { slot.resizeObs.disconnect(); } catch { /* ignore */ }
      slot.resizeObs = null;
    }
    if (slot.slotKey === 'main') {
      window.__agyPixelCompanions?.sync({ composerBox: null, enabled: false });
    }
    if (activeNativeDialogSlotKey === slot.slotKey) closeNativeContextPanelIfOpen();
    try { slot.rootEl?.remove(); } catch { /* ignore */ }
    try { slot.glowEl?.remove(); } catch { /* ignore */ }
  }

  function mountIfNeeded() {
    ensureStyle();

    const anchors = findAllComposerAnchors();
    if (anchors.length === 0) {
      for (const slot of slots.values()) removeSlotNodes(slot);
      slots.clear();
      return false;
    }

    const activeKeys = new Set(anchors.map((a) => a.slotKey));
    for (const [key, slot] of [...slots.entries()]) {
      if (!activeKeys.has(key)) {
        removeSlotNodes(slot);
        slots.delete(key);
      }
    }

    let didAttach = false;
    for (const anchor of anchors) {
      const { slotKey, composerBox, modelBtn, toolbar, insertAfter, ctxIndBtn } = anchor;
      let slot = slots.get(slotKey);
      if (slot && slot.composerBox === composerBox && isSlotConnected(slot)) {
        slot.modelBtn = modelBtn;
        slot.ctxIndBtn = ctxIndBtn || findNativeContextIndicator(composerBox);
        continue;
      }
      if (slot) {
        removeSlotNodes(slot);
      }
      const theme = detectTheme(composerBox);
      slot = buildSlotNodes(slotKey, theme);
      slot.composerBox = composerBox;
      slot.modelBtn = modelBtn;
      slot.ctxIndBtn = ctxIndBtn || findNativeContextIndicator(composerBox);

      toolbar.insertBefore(slot.rootEl, insertAfter.nextSibling);
      try {
        const cs = window.getComputedStyle(composerBox);
        if (cs && cs.position === 'static') {
          composerBox.style.position = 'relative';
        }
      } catch {
        // ignore
      }
      composerBox.insertBefore(slot.glowEl, composerBox.firstChild);
      if (typeof ResizeObserver === 'function') {
        try {
          slot.resizeObs = new ResizeObserver(() => applySlotResponsiveLayout(slot));
          slot.resizeObs.observe(composerBox);
        } catch {
          // ignore
        }
      }
      applySlotResponsiveLayout(slot);
      slots.set(slotKey, slot);
      didAttach = true;
    }

    // Remove any orphaned duplicate nodes from prior runs
    for (const el of doc.querySelectorAll('.agy-composer-telemetry')) {
      const k = el.getAttribute('data-agy-slot');
      const s = slots.get(k);
      if (!s || s.rootEl !== el) el.remove();
    }
    for (const el of doc.querySelectorAll('.agy-composer-glow')) {
      const k = el.getAttribute('data-agy-slot');
      const s = slots.get(k);
      if (!s || s.glowEl !== el) el.remove();
    }

    if (didAttach && lastPayload) {
      render(lastPayload);
    }
    injectIntoNativeContextPanel();
    syncAllTriggerEffortBadges();
    attachCodeBlockEditors();
    return slots.size > 0;
  }

  function detectMainConversationId() {
    const href = String(window.location?.href || '');
    const fromUrl = UUID_RE.exec(href);
    if (fromUrl) return fromUrl[0];

    const tagged = doc.querySelectorAll('[data-conversation-id]');
    for (const el of tagged) {
      const v = el.getAttribute('data-conversation-id');
      if (v && UUID_RE.test(v)) return UUID_RE.exec(v)[0];
    }
    const store = getReduxStore();
    if (store) {
      try {
        const rootNode = store.getState()?.multiConvoLayout?.rootNode;
        const cid = rootNode && typeof rootNode.cascadeId === 'string' ? rootNode.cascadeId : '';
        if (cid && UUID_RE.test(cid)) return UUID_RE.exec(cid)[0];
      } catch {
        // ignore store read errors
      }
    }
    return null;
  }

  function extractUuidFromFiber(el, excludeId) {
    if (!el || typeof el !== 'object') return null;
    try {
      const key = Object.keys(el).find((k) => k.startsWith('__reactFiber$') || k.startsWith('__reactProps$'));
      if (!key) return null;
      let node = el[key];
      for (let i = 0; node && i < 28; i++) {
        const props = node.memoizedProps || (i === 0 ? node : null);
        if (props && typeof props === 'object') {
          for (const [pk, pv] of Object.entries(props)) {
            if (typeof pv === 'string' && FIBER_ID_KEY_RE.test(pk)) {
              const m = UUID_RE.exec(pv);
              if (m && m[0] !== excludeId) return m[0];
            } else if (pv && typeof pv === 'object' && !Array.isArray(pv)) {
              for (const [nk, nv] of Object.entries(pv)) {
                if (typeof nv === 'string' && FIBER_ID_KEY_RE.test(nk)) {
                  const m = UUID_RE.exec(nv);
                  if (m && m[0] !== excludeId) return m[0];
                }
              }
            }
          }
        }
        node = node.return;
      }
    } catch {
      // ignore React internals errors
    }
    return null;
  }

  function detectSideMeta(composerBox, mainConvId) {
    const sideRoot =
      findAncestorByTestId(composerBox, 'side-question-tab-content') ||
      findAncestorByTestId(composerBox, 'side-question-tab-composer') ||
      composerBox?.parentNode ||
      null;

    let convId = null;
    if (sideRoot) {
      // Check DOM attributes on sideRoot and its descendants/ancestors
      let cur = sideRoot;
      for (let i = 0; cur && cur !== doc.body && i < 5 && !convId; i++) {
        for (const attr of ['data-cascade-id', 'data-conversation-id', 'href']) {
          const val = typeof cur.getAttribute === 'function' ? cur.getAttribute(attr) : null;
          const m = val && UUID_RE.exec(val);
          if (m && m[0] !== mainConvId) {
            convId = m[0];
            break;
          }
        }
        cur = cur.parentNode;
      }
      if (!convId && typeof sideRoot.querySelectorAll === 'function') {
        for (const el of sideRoot.querySelectorAll('[data-cascade-id], [data-conversation-id]')) {
          const v = el.getAttribute('data-cascade-id') || el.getAttribute('data-conversation-id');
          const m = v && UUID_RE.exec(v);
          if (m && m[0] !== mainConvId) {
            convId = m[0];
            break;
          }
        }
      }
      if (!convId) {
        convId = extractUuidFromFiber(composerBox, mainConvId) || extractUuidFromFiber(sideRoot, mainConvId);
      }
    }

    const firstUserMsg = sideRoot ? findDescendantByTestId(sideRoot, 'user-message-content') : null;
    const anyPlanner = sideRoot
      ? findDescendantByTestId(sideRoot, 'planner-response-text') || findDescendantByTestId(sideRoot, 'agent-response')
      : null;
    const anyUser = sideRoot ? findDescendantByTestId(sideRoot, 'user-message') : null;
    const hasMessages = Boolean(firstUserMsg || anyPlanner || anyUser);
    const hintText = firstUserMsg
      ? String(firstUserMsg.textContent || '').trim().slice(0, 60) || null
      : null;

    return { conversationId: convId, hasMessages, hintText };
  }

  function detectGenerating(composerBox) {
    if (!composerBox || !composerBox.isConnected) return false;
    const buttons = [
      ...composerBox.querySelectorAll('button'),
      ...composerBox.querySelectorAll('[role="button"]'),
    ];
    for (const b of buttons) {
      const label = `${b.getAttribute('aria-label') || ''} ${b.getAttribute('title') || ''} ${b.textContent || ''}`;
      if (STOP_TEXT_RE.test(label)) return true;
    }
    return false;
  }

  function extractRowConversationId(row) {
    let id = row.getAttribute('data-cascade-id');
    if (!id || !UUID_RE.test(id)) {
      const link = row.querySelector('a');
      const href = link?.getAttribute('href') || '';
      const m = UUID_RE.exec(href);
      id = m ? m[0] : null;
    } else {
      id = UUID_RE.exec(id)[0];
    }
    return id;
  }

  function computeAgentSignals(payload) {
    let swarmRunning = 0;
    const swMap = payload && payload.swarmByParent;
    if (swMap && typeof swMap === 'object') {
      for (const v of Object.values(swMap)) {
        if (v && Number.isFinite(v.running) && v.running > 0) swarmRunning += Math.floor(v.running);
      }
    }
    const sideRunning = Array.isArray(payload?.sideRunningParentIds) ? payload.sideRunningParentIds.length : 0;
    let quotaLowPct = -1;
    if (Array.isArray(payload?.quotaGroups)) {
      for (const g of payload.quotaGroups) {
        if (!g || !Array.isArray(g.buckets)) continue;
        for (const b of g.buckets) {
          if (b && b.window === '5h' && Number.isFinite(b.remainingFraction)) {
            const pct = b.remainingFraction * 100;
            if (quotaLowPct < 0 || pct < quotaLowPct) quotaLowPct = pct;
          }
        }
      }
    }
    return { swarmRunning, sideRunning, quotaLowPct };
  }

  function renderSlot(slot, telemetry, cfg, isGenerating, agentSignals = null) {
    if (!slot || !isSlotConnected(slot)) return;
    const theme = detectTheme(slot.composerBox);
    const features = cfg.features || { context: true, cache: true, speed: true, glow: true, sidebar: true };
    const glowMode = cfg.glowMode || 'always';
    const showExactOnBar = Boolean(cfg.showExactOnBar);

    slot.rootEl.setAttribute('data-agy-theme', theme);
    applySlotResponsiveLayout(slot);

    const showCtx = features.context !== false;
    const showCache = features.cache !== false;
    slot.rootEl.setAttribute('data-agy-ctx-on', showCtx ? '1' : '0');
    const nativeBtn = getSlotNativeIndicator(slot);
    if (!showCtx) {
      slot.ctxPillEl.style.display = 'none';
    } else {
      slot.ctxPillEl.style.display = 'inline-flex';
      if (nativeBtn) {
        slot.ctxPillEl.classList.add('agy-ctx-clickable');
        slot.ctxPillEl.setAttribute('role', 'button');
        slot.ctxPillEl.setAttribute('aria-haspopup', 'dialog');
      } else {
        slot.ctxPillEl.classList.remove('agy-ctx-clickable');
        slot.ctxPillEl.removeAttribute('role');
        slot.ctxPillEl.removeAttribute('aria-haspopup');
      }
    }
    if (slot.cachePillEl) {
      slot.cachePillEl.style.display = showCache ? 'inline-flex' : 'none';
    }

    if (showCtx || showCache) {
      const pct = Number.isFinite(telemetry.percent) ? telemetry.percent : 0;
      const cur = Number.isFinite(telemetry.currentContext) ? telemetry.currentContext : 0;
      const lim = Number.isFinite(telemetry.limit) ? telemetry.limit : 1_000_000;
      const prefix = telemetry.isEstimated ? '~' : '';
      const curStr = showExactOnBar ? fmtExact(cur) : fmtCompact(cur);
      const limStr = `${prefix}${showExactOnBar ? fmtExact(lim) : fmtCompact(lim)}`;

      const level = telemetry.level || 'normal';
      const ringZone = getRingZone(pct, level);
      slot.ctxPillEl.setAttribute('data-level', level);
      slot.ctxPillEl.setAttribute('data-ring-zone', ringZone);
      slot.ctxFullText = `${fmtPct(pct)} · ${curStr} / ${limStr}`;
      slot.ctxShortText = fmtPct(pct);
      applySlotResponsiveLayout(slot);

      const compactionCount =
        Number.isFinite(telemetry.compactionCount) && telemetry.compactionCount > 0
          ? Math.floor(telemetry.compactionCount)
          : 0;
      if (compactionCount > 0) {
        slot.compactBadgeEl.style.display = 'inline-flex';
        slot.compactTextEl.textContent = `${compactionCount}x`;
      } else {
        slot.compactBadgeEl.style.display = 'none';
      }

      const clamped = Math.max(0, Math.min(100, pct));
      const offset = RING_CIRCUMFERENCE * (1 - clamped / 100);
      slot.ringFillEl.setAttribute('stroke-dashoffset', offset.toFixed(2));
      slot.ringFillEl.style.opacity = clamped > 0 ? '1' : '0';

      const rem = Number.isFinite(telemetry.remaining) ? telemetry.remaining : Math.max(0, lim - cur);
      const cacheRead = Number.isFinite(telemetry.cacheReadTokens) ? telemetry.cacheReadTokens : 0;
      const cacheHit = Number.isFinite(telemetry.cacheHitRate) ? telemetry.cacheHitRate : 0;
      const inputNew = Number.isFinite(telemetry.inputTokens) ? telemetry.inputTokens : 0;
      const outTok = Number.isFinite(telemetry.outputTokens) ? telemetry.outputTokens : 0;
      const hasTranscriptTokens = cacheRead > 0 || inputNew > 0;
      if (slot.cacheTextEl) {
        slot.cacheTextEl.textContent = fmtCacheHit(cacheHit, hasTranscriptTokens);
      }
      const modelText = telemetry.model || 'Unknown model';
      const estBadge = telemetry.isEstimated ? ' (estimated limit)' : '';

      slot.popoverData = {
        slotTitle: slot.slotKey === 'main' ? 'Context Window' : 'Side Chat Context',
        pct, cur, lim, prefix, rem, cacheRead, cacheHit, inputNew, outTok,
        tokPerSec: telemetry.tokPerSec, compactionCount, ringZone, modelText, estBadge,
      };
      injectIntoNativeContextPanel();
    }

    if (features.speed === false) {
      slot.speedPillEl.style.display = 'none';
    } else {
      slot.speedPillEl.style.display = 'inline-flex';
      slot.speedTextEl.textContent = fmtSpeed(telemetry.tokPerSec);
      slot.speedPillEl.className = isGenerating ? 'agy-pill agy-speed-pill agy-generating' : 'agy-pill agy-speed-pill';
    }

    if (slot.glowEl) {
      const showGlow =
        features.glow !== false &&
        glowMode !== 'off' &&
        (glowMode === 'always' || (glowMode === 'active' && isGenerating));
      slot.glowEl.style.display = showGlow ? 'block' : 'none';
      slot.glowEl.className = isGenerating ? 'agy-composer-glow agy-glow-active' : 'agy-composer-glow';
    }

    if (slot.slotKey === 'main') {
      const companionsOn = features.pixelCompanions !== false;
      window.__agyPixelCompanions?.sync({
        composerBox: slot.composerBox,
        theme,
        enabled: companionsOn,
        isGenerating,
        telemetry,
        agentSignals,
        config: cfg.companions || {},
      });
    }
  }

  function syncRootAttributes(theme, sidebarEnabled, glowEnabled, pickerEnabled = true, cbEnabled = true) {
    const htmlEl = doc.documentElement;
    if (!htmlEl || typeof htmlEl.setAttribute !== 'function') return;
    if (htmlEl.getAttribute('data-agy-theme') !== theme) {
      htmlEl.setAttribute('data-agy-theme', theme);
    }
    const sbVal = sidebarEnabled ? 'on' : 'off';
    if (htmlEl.getAttribute('data-agy-sidebar') !== sbVal) {
      htmlEl.setAttribute('data-agy-sidebar', sbVal);
    }
    const glVal = sidebarEnabled && glowEnabled ? 'on' : 'off';
    if (htmlEl.getAttribute('data-agy-sidebar-glow') !== glVal) {
      htmlEl.setAttribute('data-agy-sidebar-glow', glVal);
    }
    const mpVal = pickerEnabled ? 'on' : 'off';
    if (htmlEl.getAttribute('data-agy-model-picker') !== mpVal) {
      htmlEl.setAttribute('data-agy-model-picker', mpVal);
    }
    const cbVal = cbEnabled ? 'on' : 'off';
    if (htmlEl.getAttribute('data-agy-code-block') !== cbVal) {
      htmlEl.setAttribute('data-agy-code-block', cbVal);
    }
  }

  function buildSidebarSideIcon() {
    const iconWrap = doc.createElement('span');
    iconWrap.className = 'agy-sidebar-side-dot';
    iconWrap.setAttribute('data-agy-own', '1');
    iconWrap.setAttribute('aria-hidden', 'true');
    iconWrap.setAttribute('title', 'Side chat');
    const svg = svgEl('svg', {
      class: 'agy-sidebar-side-svg',
      width: '13',
      height: '13',
      viewBox: '0 -960 960 960',
      fill: 'currentColor',
      'aria-hidden': 'true',
    });
    svg.appendChild(svgEl('path', { d: SIDE_CHAT_ICON_PATH }));
    iconWrap.appendChild(svg);

    const countEl = doc.createElement('span');
    countEl.className = 'agy-sidebar-side-count';
    countEl.textContent = '';
    iconWrap.appendChild(countEl);
    return iconWrap;
  }

  function syncSidebarSideEl(el, isRunning, unreadCount) {
    if (!el) return;
    const count = Number.isFinite(unreadCount) && unreadCount > 0 ? Math.floor(unreadCount) : 0;
    const tip = isRunning
      ? count > 0
        ? `Side chat running · ${count} unread`
        : 'Side chat running'
      : count > 0
        ? `${count} unread side ${count === 1 ? 'chat' : 'chats'}`
        : 'Side chat';
    if (el.getAttribute('title') !== tip) {
      el.setAttribute('title', tip);
    }
    let countEl = el.querySelector('.agy-sidebar-side-count');
    if (!countEl && count > 0) {
      countEl = doc.createElement('span');
      countEl.className = 'agy-sidebar-side-count';
      el.appendChild(countEl);
    }
    if (countEl) {
      if (count > 0) {
        const txt = String(count);
        if (countEl.textContent !== txt) countEl.textContent = txt;
        countEl.style.display = 'inline';
      } else {
        if (countEl.textContent !== '') countEl.textContent = '';
        countEl.style.display = 'none';
      }
    }
  }

  function buildSidebarSwarmIcon() {
    const wrap = doc.createElement('span');
    wrap.className = 'agy-sidebar-swarm';
    wrap.setAttribute('data-agy-own', '1');
    wrap.setAttribute('aria-hidden', 'true');
    wrap.setAttribute('title', 'Swarm');
    const svg = svgEl('svg', {
      class: 'agy-sidebar-swarm-svg',
      width: '14',
      height: '14',
      viewBox: '0 0 24 24',
      fill: 'none',
      stroke: 'currentColor',
      'stroke-width': '2',
      'stroke-linecap': 'round',
      'stroke-linejoin': 'round',
      'aria-hidden': 'true',
    });
    svg.appendChild(svgEl('path', { d: 'M10.5 10.2C9.2 5.8 13.4 3.8 15.4 6.8c1 1.5.4 3.2-1.2 3.7' }));
    svg.appendChild(svgEl('ellipse', { cx: '11.8', cy: '14.8', rx: '6.6', ry: '4.3' }));
    svg.appendChild(svgEl('path', { d: 'M11.2 10.6v8.4M14.8 11.1v7.4' }));
    svg.appendChild(svgEl('circle', { cx: '7.6', cy: '14.1', r: '1', fill: 'currentColor', stroke: 'none' }));
    svg.appendChild(svgEl('path', { d: 'M6.8 11.4L4.4 9' }));
    svg.appendChild(svgEl('path', { d: 'M18.5 14.8h2.3' }));
    wrap.appendChild(svg);

    const countEl = doc.createElement('span');
    countEl.className = 'agy-sidebar-swarm-count';
    countEl.textContent = '';
    wrap.appendChild(countEl);
    return wrap;
  }

  function buildSidebarTeamworkIcon() {
    const wrap = doc.createElement('span');
    wrap.className = 'agy-sidebar-teamwork';
    wrap.setAttribute('data-agy-own', '1');
    wrap.setAttribute('aria-hidden', 'true');
    wrap.setAttribute('title', 'Teamwork');
    const svg = svgEl('svg', {
      class: 'agy-sidebar-teamwork-svg',
      width: '14',
      height: '14',
      viewBox: '0 0 24 24',
      fill: 'none',
      stroke: 'currentColor',
      'stroke-width': '2',
      'stroke-linecap': 'round',
      'stroke-linejoin': 'round',
      'aria-hidden': 'true',
    });
    svg.appendChild(svgEl('path', { d: 'M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2' }));
    svg.appendChild(svgEl('circle', { cx: '9', cy: '7', r: '3.2' }));
    svg.appendChild(svgEl('path', { d: 'M22 21v-2a4 4 0 0 0-3-3.87' }));
    svg.appendChild(svgEl('path', { d: 'M16 3.13a3.2 3.2 0 0 1 0 6.2' }));
    wrap.appendChild(svg);

    const countEl = doc.createElement('span');
    countEl.className = 'agy-sidebar-teamwork-count';
    countEl.textContent = '';
    wrap.appendChild(countEl);
    return wrap;
  }

  function syncSidebarTeamworkEl(el, running, total) {
    if (!el) return;
    const tip = running > 0
      ? `Teamwork running (${running} ${running === 1 ? 'agent' : 'agents'})`
      : total > 0
        ? `Teamwork (${total} ${total === 1 ? 'agent' : 'agents'})`
        : 'Teamwork';
    if (el.getAttribute('title') !== tip) {
      el.setAttribute('title', tip);
    }
    const countEl = el.querySelector('.agy-sidebar-teamwork-count');
    if (countEl) {
      if (running > 0) {
        const txt = String(running);
        if (countEl.textContent !== txt) countEl.textContent = txt;
        countEl.style.display = 'inline';
      } else {
        if (countEl.textContent !== '') countEl.textContent = '';
        countEl.style.display = 'none';
      }
    }
  }

  function syncSidebarSwarmEl(el, running, total) {
    if (!el) return;
    const tip = running > 0
      ? `Swarm running (${running} ${running === 1 ? 'worker' : 'workers'})`
      : total > 0
        ? `Swarm (${total} ${total === 1 ? 'worker' : 'workers'})`
        : 'Swarm';
    if (el.getAttribute('title') !== tip) {
      el.setAttribute('title', tip);
    }
    const countEl = el.querySelector('.agy-sidebar-swarm-count');
    if (countEl) {
      if (running > 0) {
        const txt = String(running);
        if (countEl.textContent !== txt) countEl.textContent = txt;
        countEl.style.display = 'inline';
      } else {
        if (countEl.textContent !== '') countEl.textContent = '';
        countEl.style.display = 'none';
      }
    }
  }

  function computeActiveSideSets(payloadSideRunningIds, payloadSideHasIds) {
    const runningSet = new Set();
    const hasSet = new Set();
    if (Array.isArray(payloadSideHasIds)) {
      for (const id of payloadSideHasIds) {
        if (id) hasSet.add(id);
      }
    }
    if (Array.isArray(payloadSideRunningIds)) {
      for (const id of payloadSideRunningIds) {
        if (id) {
          runningSet.add(id);
          hasSet.add(id);
        }
      }
    }
    const mainConvId = detectMainConversationId();
    if (mainConvId) {
      for (const [slotKey, slot] of slots.entries()) {
        if (slotKey !== 'main' && isSlotConnected(slot)) {
          hasSet.add(mainConvId);
          if (detectGenerating(slot.composerBox)) {
            runningSet.add(mainConvId);
            break;
          }
        }
      }
    }
    return { runningSet, hasSet };
  }

  function findRowPinMenuItem(row) {
    if (!row || typeof row !== 'object') return null;
    try {
      const fk = Object.keys(row).find((k) => k.startsWith('__reactFiber$'));
      if (!fk) return null;
      let node = row[fk];
      for (let i = 0; node && i < 10; i++) {
        const itemsFn = node.memoizedProps?.items;
        if (typeof itemsFn === 'function') {
          const items = itemsFn();
          if (Array.isArray(items)) {
            const pinItem = items.find(
              (it) =>
                it &&
                typeof it === 'object' &&
                (it.id === 'pin' || it.testId === 'conversation-pin-menu-item') &&
                typeof it.onClick === 'function',
            );
            if (pinItem) return pinItem;
          }
        }
        node = node.return;
      }
    } catch {
      // ignore React Fiber errors
    }
    return null;
  }

  function syncSidebarPinButtonMeta(btn, row) {
    if (!btn || !row) return;
    const pinned = row.getAttribute('data-pinned') === 'true';
    const label = pinned ? 'Unpin conversation' : 'Pin conversation';
    if (btn.getAttribute('aria-label') !== label) {
      btn.setAttribute('aria-label', label);
      btn.setAttribute('title', label);
    }
  }

  function buildSidebarPinButton() {
    const btn = doc.createElement('button');
    btn.type = 'button';
    btn.className =
      'agy-button agy-button-icon inline-flex items-center font-medium transition-colors select-none outline-none cursor-pointer justify-center disabled:opacity-50 bg-transparent text-muted-foreground hover:text-foreground hover:bg-secondary focus-visible:text-foreground focus-visible:bg-secondary h-6 w-6 shrink-0 flex items-center justify-center rounded-md agy-sidebar-pin-btn';
    btn.setAttribute('data-agy-own', '1');
    btn.setAttribute('data-testid', 'agy-conversation-pin-button');
    btn.setAttribute('data-no-drag', '');

    const pinSvg = svgEl('svg', {
      class: 'agy-pin-icon-pin',
      width: '16',
      height: '16',
      viewBox: '0 -960 960 960',
      fill: 'currentColor',
      'aria-hidden': 'true',
    });
    pinSvg.appendChild(svgEl('path', { d: PIN_ICON_PATH }));
    btn.appendChild(pinSvg);

    const unpinSvg = svgEl('svg', {
      class: 'agy-pin-icon-unpin',
      width: '16',
      height: '16',
      viewBox: '0 -960 960 960',
      fill: 'currentColor',
      'aria-hidden': 'true',
    });
    unpinSvg.appendChild(svgEl('path', { d: UNPIN_ICON_PATH }));
    btn.appendChild(unpinSvg);

    const refreshMeta = () => {
      const row = typeof btn.closest === 'function' ? btn.closest('[data-testid="conversation-row-sidebar"]') : null;
      if (row) syncSidebarPinButtonMeta(btn, row);
    };
    btn.addEventListener('mouseenter', refreshMeta);
    btn.addEventListener('focus', refreshMeta);
    btn.addEventListener('click', (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      if (typeof ev.stopImmediatePropagation === 'function') ev.stopImmediatePropagation();
      const row = typeof btn.closest === 'function' ? btn.closest('[data-testid="conversation-row-sidebar"]') : null;
      if (!row) return;
      const pinItem = findRowPinMenuItem(row);
      if (!pinItem) return;
      try {
        pinItem.onClick();
      } catch {
        // ignore native handler errors
      }
      window.setTimeout(() => {
        if (btn.isConnected && row.isConnected) {
          syncSidebarPinButtonMeta(btn, row);
        }
      }, 60);
    });

    return btn;
  }

  function ensureSidebarPinButton(row) {
    const actionsEl = row.querySelector('.agy-row-actions');
    if (!actionsEl) return;
    let btn = actionsEl.querySelector('.agy-sidebar-pin-btn');
    if (!btn) {
      if (!findRowPinMenuItem(row)) return;
      btn = buildSidebarPinButton();
      actionsEl.insertBefore(btn, actionsEl.firstChild);
    }
    syncSidebarPinButtonMeta(btn, row);
  }

  function setRowFlagAttr(row, attr, on) {
    if (on) {
      if (row.getAttribute(attr) !== '1') row.setAttribute(attr, '1');
    } else if (row.hasAttribute(attr)) {
      row.removeAttribute(attr);
    }
  }

  function isTeamworkWorkerSpec(spec) {
    if (!spec || typeof spec !== 'object') return false;
    const tn = String(spec.typeName || '').toLowerCase().trim();
    return tn.startsWith('teamwork');
  }

  function isSwarmWorkerSpec(spec) {
    if (!spec || typeof spec !== 'object') return false;
    const tn = String(spec.typeName || '').toLowerCase().trim();
    const rl = String(spec.role || '').toLowerCase().trim();
    return tn === 'worker' || rl.startsWith('swarm worker');
  }

  function isRunningSummaryStatus(status) {
    // Proto enum CascadeRunStatus: UNSPECIFIED=0, IDLE=1, RUNNING=2, CANCELING=3, BUSY=4
    return (
      status === 2 ||
      status === 4 ||
      status === 'CASCADE_RUN_STATUS_RUNNING' ||
      status === 'CASCADE_RUN_STATUS_BUSY'
    );
  }

  function isSideQuestionTrajectoryType(t) {
    // Proto enum CortexTrajectoryType: SIDE_QUESTION=22
    return t === 22 || t === 'CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION';
  }

  function extractSidebarActivityFromSummaries(summaries, externalSummaries) {
    const sideHasSet = new Set();
    const sideRunningSet = new Set();
    const sideToParent = new Map();
    const swarmByParent = {};
    const teamworkByParent = {};
    const entries = [];
    const seen = new Set();

    for (const src of [summaries, externalSummaries]) {
      if (!src || typeof src !== 'object') continue;
      for (const [id, s] of Object.entries(src)) {
        if (!id || !s || typeof s !== 'object' || seen.has(id)) continue;
        seen.add(id);
        entries.push([id, s]);
        const sq = s.annotations?.sideQuestionCascadeIds;
        if (Array.isArray(sq) && sq.length > 0) {
          sideHasSet.add(id);
          for (const sid of sq) {
            if (sid) sideToParent.set(sid, id);
          }
        }
      }
    }

    for (const [id, s] of entries) {
      if (isSideQuestionTrajectoryType(s.trajectoryType)) {
        const pid =
          sideToParent.get(id) ||
          String(s.trajectoryMetadata?.parentConversationId || s.trajectoryMetadata?.rootConversationId || '').trim();
        if (pid && pid !== id) {
          sideHasSet.add(pid);
          if (!s.killed && isRunningSummaryStatus(s.status)) {
            sideRunningSet.add(pid);
          }
        }
        continue;
      }

      const spec = s.trajectoryMetadata?.subagentSpec;
      const isTeamwork = isTeamworkWorkerSpec(spec);
      const isSwarm = !isTeamwork && isSwarmWorkerSpec(spec);
      if (!isTeamwork && !isSwarm) continue;
      const pid = String(
        s.trajectoryMetadata?.rootConversationId || s.trajectoryMetadata?.parentConversationId || '',
      ).trim();
      if (!pid || pid === id) continue;
      const targetMap = isTeamwork ? teamworkByParent : swarmByParent;
      const st = targetMap[pid] || { total: 0, running: 0 };
      st.total++;
      if (!s.killed && (isRunningSummaryStatus(s.status) || Boolean(s.notFullyIdle))) {
        st.running++;
      }
      targetMap[pid] = st;
    }

    return {
      sideHasIds: [...sideHasSet],
      sideRunningIds: [...sideRunningSet],
      swarmByParent,
      teamworkByParent,
    };
  }

  function mergeSwarmMaps(storeMap, rpcMap) {
    const hasStore = storeMap && typeof storeMap === 'object';
    const hasRpc = rpcMap && typeof rpcMap === 'object';
    if (!hasStore && !hasRpc) return null;
    const out = {};
    if (hasStore) {
      for (const [pid, info] of Object.entries(storeMap)) {
        if (!pid || !info) continue;
        const total = Number.isFinite(info.total) && info.total > 0 ? Math.floor(info.total) : 0;
        const running = Number.isFinite(info.running) && info.running > 0 ? Math.floor(info.running) : 0;
        if (total > 0 || running > 0) {
          out[pid] = { total: Math.max(total, running), running };
        }
      }
    }
    if (hasRpc) {
      for (const [pid, info] of Object.entries(rpcMap)) {
        if (!pid || !info) continue;
        const total = Number.isFinite(info.total) && info.total > 0 ? Math.floor(info.total) : 0;
        const running = Number.isFinite(info.running) && info.running > 0 ? Math.floor(info.running) : 0;
        if (total <= 0 && running <= 0) continue;
        const prev = out[pid];
        if (prev) {
          prev.total = Math.max(prev.total, total, running);
          prev.running = Math.max(prev.running, running);
        } else {
          out[pid] = { total: Math.max(total, running), running };
        }
      }
    }
    return Object.keys(out).length > 0 ? out : null;
  }

  /* ==========================================================================
     Side Chat Unread Tracker, Native Overview Highlights & Floating Card
     ========================================================================== */

  const SIDECHAT_UNREAD_STORAGE_KEY = 'agy_unread_sidechats_v1';
  const SIDE_QUESTION_TAB_PREFIX = 'side_question__';
  const SIDE_QUESTION_DRAFT_TAB = 'side_question__draft';

  let sideChatUnreadMap = loadPersistedSideChatUnread();
  let knownSideChatSnap = new Map(); // sideId -> { parentId, summary, running, stepCount, lastModifiedTime }
  let sideChatBaselineReady = false;
  let lastSideQuestionsByParent = null;
  let sideChatUnreadCardEl = null;
  let lastUnreadCardSig = '';

  function loadPersistedSideChatUnread() {
    try {
      if (typeof window === 'undefined' || !window.localStorage) return {};
      const raw = window.localStorage.getItem(SIDECHAT_UNREAD_STORAGE_KEY);
      if (!raw) return {};
      const parsed = JSON.parse(raw);
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return {};
      const clean = {};
      for (const [sid, entry] of Object.entries(parsed)) {
        if (!sid || !entry || typeof entry !== 'object') continue;
        const parentId = String(entry.parentId || '').trim();
        if (!parentId) continue;
        clean[sid] = {
          parentId,
          title: String(entry.title || 'Side Chat').trim() || 'Side Chat',
          finishedAt: Number.isFinite(entry.finishedAt) && entry.finishedAt > 0 ? entry.finishedAt : Date.now(),
        };
      }
      return clean;
    } catch {
      return {};
    }
  }

  function persistSideChatUnread() {
    try {
      if (typeof window === 'undefined' || !window.localStorage) return;
      const keys = Object.keys(sideChatUnreadMap);
      if (keys.length === 0) {
        window.localStorage.removeItem(SIDECHAT_UNREAD_STORAGE_KEY);
      } else {
        window.localStorage.setItem(SIDECHAT_UNREAD_STORAGE_KEY, JSON.stringify(sideChatUnreadMap));
      }
    } catch {
      // ignore storage quota/privacy errors
    }
  }

  function parseSideFinishedAtMs(isoStr, fallbackMs) {
    if (isoStr) {
      const ts = Date.parse(String(isoStr));
      if (Number.isFinite(ts) && ts > 0) return ts;
    }
    return fallbackMs;
  }

  function formatSideRelativeTime(tsMs, nowMs = Date.now()) {
    const diffSec = Math.max(0, Math.floor((nowMs - (Number(tsMs) || nowMs)) / 1000));
    if (diffSec < 45) return 'Just now';
    const diffMin = Math.floor(diffSec / 60);
    if (diffMin < 60) return `${diffMin}m ago`;
    const diffHr = Math.floor(diffMin / 60);
    if (diffHr < 24) return `${diffHr}h ago`;
    return `${Math.floor(diffHr / 24)}d ago`;
  }

  function isRightSidePanelOpen() {
    const btn = doc.querySelector('[data-testid="toggle-aux-sidebar"]');
    if (btn) {
      const exp = btn.getAttribute('aria-expanded');
      if (exp === 'true') return true;
      if (exp === 'false') return false;
    }
    const split = doc.querySelector('[data-testid="aux-pane-split"]');
    if (split && split.children && split.children.length >= 3) {
      const r = split.children[2].getBoundingClientRect?.();
      if (r && r.width > 20) return true;
    }
    return false;
  }

  function isOverviewPanelOpen() {
    const btn = doc.querySelector('[data-testid="toggle-overview-panel"]');
    if (btn) {
      const pressed = btn.getAttribute('aria-pressed');
      if (pressed === 'true') return true;
      if (pressed === 'false') return false;
    }
    const mainConvId = detectMainConversationId();
    const store = getReduxStore();
    if (mainConvId && store) {
      try {
        const ovMap = store.getState()?.sidePanelV2?.overviewPanelOpen;
        if (ovMap && typeof ovMap[mainConvId] === 'boolean') return ovMap[mainConvId];
      } catch {
        // ignore store read errors
      }
    }
    return false;
  }

  function getActiveViewedSideChatId() {
    if (!isRightSidePanelOpen()) return '';
    const mainConvId = detectMainConversationId();
    const store = getReduxStore();
    if (mainConvId && store) {
      try {
        const activeTabId = store.getState()?.sidePanelV2?.conversationPanes?.[mainConvId]?.activeTabId;
        if (
          typeof activeTabId === 'string' &&
          activeTabId !== SIDE_QUESTION_DRAFT_TAB &&
          activeTabId.startsWith(SIDE_QUESTION_TAB_PREFIX)
        ) {
          const sid = activeTabId.slice(SIDE_QUESTION_TAB_PREFIX.length).trim();
          if (sid) return sid;
        }
      } catch {
        // ignore store read errors
      }
    }
    return '';
  }

  function markSideChatRead(sideId) {
    if (!sideId || !sideChatUnreadMap[sideId]) return false;
    delete sideChatUnreadMap[sideId];
    persistSideChatUnread();
    return true;
  }

  function markParentSideChatsRead(parentId) {
    if (!parentId) return false;
    let changed = false;
    for (const [sid, entry] of Object.entries(sideChatUnreadMap)) {
      if (entry && entry.parentId === parentId) {
        delete sideChatUnreadMap[sid];
        changed = true;
      }
    }
    if (changed) persistSideChatUnread();
    return changed;
  }

  function getUnreadSideChatsByParent() {
    const counts = {};
    for (const entry of Object.values(sideChatUnreadMap)) {
      if (!entry || !entry.parentId) continue;
      counts[entry.parentId] = (counts[entry.parentId] || 0) + 1;
    }
    return counts;
  }

  function getUnreadSideChatsForParent(parentId) {
    if (!parentId) return [];
    const items = [];
    for (const [id, entry] of Object.entries(sideChatUnreadMap)) {
      if (!entry || entry.parentId !== parentId) continue;
      items.push({
        id,
        parentId: entry.parentId,
        title: entry.title || 'Side Chat',
        finishedAt: entry.finishedAt || 0,
      });
    }
    items.sort((a, b) => (b.finishedAt - a.finishedAt) || a.id.localeCompare(b.id));
    return items;
  }

  function reconcileSideChatUnread(sideQuestionsByParent, opts = {}) {
    const nowMs = Number.isFinite(opts.nowMs) ? opts.nowMs : Date.now();
    const viewedSideId = typeof opts.viewedSideId === 'string' ? opts.viewedSideId : getActiveViewedSideChatId();
    let changed = false;

    if (sideQuestionsByParent && typeof sideQuestionsByParent === 'object') {
      lastSideQuestionsByParent = sideQuestionsByParent;
      const currentMap = new Map();
      for (const [parentId, list] of Object.entries(sideQuestionsByParent)) {
        if (!parentId || !Array.isArray(list)) continue;
        for (const item of list) {
          if (!item || !item.id) continue;
          currentMap.set(item.id, {
            id: String(item.id),
            parentId: String(parentId),
            summary: String(item.summary || '').trim(),
            running: Boolean(item.running),
            stepCount: Number.isFinite(item.stepCount) ? item.stepCount : 0,
            lastModifiedTime: String(item.lastModifiedTime || '').trim(),
          });
        }
      }

      if (!sideChatBaselineReady) {
        knownSideChatSnap = currentMap;
        sideChatBaselineReady = true;
        // Prune persisted unread IDs that no longer exist on the server and refresh titles.
        for (const [sid, entry] of Object.entries(sideChatUnreadMap)) {
          const cur = currentMap.get(sid);
          if (!cur) {
            delete sideChatUnreadMap[sid];
            changed = true;
          } else if (cur.summary && cur.summary !== entry.title) {
            entry.title = cur.summary;
            changed = true;
          }
        }
      } else {
        for (const [sid, cur] of currentMap.entries()) {
          const prev = knownSideChatSnap.get(sid);
          if (cur.running) {
            if (sideChatUnreadMap[sid]) {
              delete sideChatUnreadMap[sid];
              changed = true;
            }
          } else {
            const finishedFromRunning = Boolean(prev && prev.running);
            const advancedWhileIdle = Boolean(
              prev &&
              !prev.running &&
              ((cur.stepCount > 0 && cur.stepCount > (prev.stepCount || 0)) ||
                (cur.lastModifiedTime && prev.lastModifiedTime && cur.lastModifiedTime > prev.lastModifiedTime)),
            );
            const brandNewFinished = !prev;
            if (finishedFromRunning || advancedWhileIdle || brandNewFinished) {
              if (sid !== viewedSideId) {
                sideChatUnreadMap[sid] = {
                  parentId: cur.parentId,
                  title: cur.summary || sideChatUnreadMap[sid]?.title || 'Side Chat',
                  finishedAt: parseSideFinishedAtMs(cur.lastModifiedTime, nowMs),
                };
                changed = true;
              }
            } else if (sideChatUnreadMap[sid] && cur.summary && cur.summary !== sideChatUnreadMap[sid].title) {
              sideChatUnreadMap[sid].title = cur.summary;
              changed = true;
            }
          }
        }
        // Remove deleted side chats from unread map.
        for (const sid of Object.keys(sideChatUnreadMap)) {
          if (!currentMap.has(sid)) {
            delete sideChatUnreadMap[sid];
            changed = true;
          }
        }
        knownSideChatSnap = currentMap;
      }
    }

    if (viewedSideId && sideChatUnreadMap[viewedSideId]) {
      delete sideChatUnreadMap[viewedSideId];
      changed = true;
    }

    if (changed) persistSideChatUnread();
    return changed;
  }

  function openSideChatInPanel(parentId, sideId) {
    if (!parentId || !sideId) return false;
    markSideChatRead(sideId);

    let dispatched = false;
    const store = getReduxStore();
    if (store && typeof store.dispatch === 'function') {
      try {
        store.dispatch({
          type: 'sidePanelV2/setContent',
          payload: {
            panelScope: { kind: 'cascadeId', cascadeId: parentId },
            content: {
              type: 'sideQuestionView',
              sideQuestionView: { cascadeId: sideId, parentCascadeId: parentId },
            },
            keepOpen: true,
          },
        });
        dispatched = true;
        if (!isRightSidePanelOpen()) {
          store.dispatch({
            type: 'sidePanel/setSidePanelOpen',
            payload: {
              panelScope: { kind: 'cascadeId', cascadeId: parentId },
              isOpen: true,
            },
          });
        }
      } catch {
        // fallback below
      }
    }

    window.setTimeout(() => {
      if (!isRightSidePanelOpen()) {
        const toggleBtn = doc.querySelector('[data-testid="toggle-aux-sidebar"]');
        if (toggleBtn && typeof toggleBtn.click === 'function') {
          try {
            toggleBtn.click();
          } catch {
            // ignore click errors
          }
        }
      }
      refreshSidebarAndUnreadUI();
    }, 40);

    refreshSidebarAndUnreadUI();
    return dispatched;
  }

  function removeFloatingSideChatUnreadCard() {
    if (sideChatUnreadCardEl) {
      try {
        sideChatUnreadCardEl.remove();
      } catch {
        // ignore
      }
      sideChatUnreadCardEl = null;
    }
    lastUnreadCardSig = '';
  }

  function clearOverviewSideQuestionHighlights() {
    for (const row of queryAllByTestId(doc.body, 'side-question-row')) {
      row.removeAttribute('data-agy-side-unread');
      row.removeAttribute('data-agy-side-running');
    }
    for (const pill of doc.querySelectorAll('.agy-overview-side-unread-pill')) {
      pill.remove();
    }
  }

  function renderOverviewSideQuestionHighlights(enabled) {
    const rows = queryAllByTestId(doc.body, 'side-question-row');
    if (!enabled) {
      clearOverviewSideQuestionHighlights();
      return;
    }
    let sectionRoot = null;
    let sectionUnread = 0;
    for (const row of rows) {
      const sid = String(row.getAttribute('data-cascade-id') || '').trim();
      const isUnread = Boolean(sid && sideChatUnreadMap[sid]);
      const isRunning = Boolean(sid && knownSideChatSnap.get(sid)?.running);
      setRowFlagAttr(row, 'data-agy-side-unread', isUnread);
      setRowFlagAttr(row, 'data-agy-side-running', isRunning);
      if (isUnread) sectionUnread++;
      if (!sectionRoot && row.parentElement && row.parentElement.parentElement) {
        sectionRoot = row.parentElement.parentElement;
      }
      if (sid && !row.dataset?.agySideUnreadBound) {
        if (row.dataset) row.dataset.agySideUnreadBound = '1';
        row.addEventListener(
          'click',
          () => {
            if (markSideChatRead(sid)) {
              refreshSidebarAndUnreadUI();
            }
          },
          true,
        );
      }
    }

    // Update/remove unread pill on the native "Side Questions" section header inside Overview.
    for (const pill of doc.querySelectorAll('.agy-overview-side-unread-pill')) {
      if (!sectionRoot || !sectionRoot.contains(pill) || sectionUnread === 0) {
        pill.remove();
      }
    }
    if (sectionRoot && sectionUnread > 0) {
      const headerEl = sectionRoot.firstElementChild;
      if (headerEl) {
        let pill = headerEl.querySelector('.agy-overview-side-unread-pill');
        if (!pill) {
          pill = doc.createElement('span');
          pill.className = 'agy-overview-side-unread-pill';
          pill.setAttribute('data-agy-own', '1');
          headerEl.appendChild(pill);
        }
        const txt = `${sectionUnread} new`;
        if (pill.textContent !== txt) pill.textContent = txt;
      }
    }
  }

  function computeFloatingUnreadTop() {
    const anchor =
      doc.querySelector('[data-testid="toggle-overview-panel"]') ||
      doc.querySelector('[data-testid="toggle-aux-sidebar"]');
    const r = anchor?.getBoundingClientRect?.();
    if (r && r.bottom > 0 && r.bottom < 120) {
      return Math.max(46, Math.round(r.bottom + 10));
    }
    return 48;
  }

  function renderFloatingSideChatUnreadCard(enabled, theme) {
    if (!enabled || isRightSidePanelOpen() || isOverviewPanelOpen()) {
      removeFloatingSideChatUnreadCard();
      return;
    }
    const mainConvId = detectMainConversationId();
    const items = getUnreadSideChatsForParent(mainConvId);
    if (!mainConvId || items.length === 0) {
      removeFloatingSideChatUnreadCard();
      return;
    }

    const topPx = computeFloatingUnreadTop();
    const nowMs = Date.now();
    const sig = `${theme}|${mainConvId}|${topPx}|${items.map((it) => `${it.id}:${it.title}:${formatSideRelativeTime(it.finishedAt, nowMs)}`).join('|')}`;
    if (sideChatUnreadCardEl && sideChatUnreadCardEl.isConnected && sig === lastUnreadCardSig) {
      return;
    }
    lastUnreadCardSig = sig;

    if (!sideChatUnreadCardEl || !sideChatUnreadCardEl.isConnected) {
      sideChatUnreadCardEl = doc.createElement('div');
      sideChatUnreadCardEl.className = 'agy-sidechat-unread-card';
      sideChatUnreadCardEl.setAttribute('data-agy-own', '1');
      sideChatUnreadCardEl.setAttribute('data-testid', 'agy-sidechat-unread-card');
      doc.body.appendChild(sideChatUnreadCardEl);
    }
    sideChatUnreadCardEl.style.top = `${topPx}px`;
    sideChatUnreadCardEl.setAttribute('data-agy-theme', theme || detectTheme());

    sideChatUnreadCardEl.innerHTML = '';

    const header = doc.createElement('div');
    header.className = 'agy-scu-header';

    const titleWrap = doc.createElement('div');
    titleWrap.className = 'agy-scu-title-wrap';
    const iconSvg = svgEl('svg', {
      class: 'agy-scu-icon',
      width: '13',
      height: '13',
      viewBox: '0 -960 960 960',
      fill: 'currentColor',
      'aria-hidden': 'true',
    });
    iconSvg.appendChild(svgEl('path', { d: SIDE_CHAT_ICON_PATH }));
    titleWrap.appendChild(iconSvg);

    const titleText = doc.createElement('span');
    titleText.className = 'agy-scu-title';
    titleText.textContent = 'Side Chats';
    titleWrap.appendChild(titleText);

    const badge = doc.createElement('span');
    badge.className = 'agy-scu-count';
    badge.textContent = String(items.length);
    titleWrap.appendChild(badge);
    header.appendChild(titleWrap);

    const clearBtn = doc.createElement('button');
    clearBtn.type = 'button';
    clearBtn.className = 'agy-scu-clear';
    clearBtn.textContent = 'Clear';
    clearBtn.title = 'Mark all side chats read';
    clearBtn.addEventListener('click', (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      if (markParentSideChatsRead(mainConvId)) {
        refreshSidebarAndUnreadUI();
      }
    });
    header.appendChild(clearBtn);
    sideChatUnreadCardEl.appendChild(header);

    const listEl = doc.createElement('div');
    listEl.className = 'agy-scu-list';

    for (const item of items) {
      const row = doc.createElement('div');
      row.className = 'agy-scu-item';
      row.setAttribute('role', 'button');
      row.setAttribute('tabindex', '0');
      row.setAttribute('data-sidechat-id', item.id);
      row.addEventListener('click', () => {
        openSideChatInPanel(item.parentId, item.id);
      });
      row.addEventListener('keydown', (ev) => {
        if (ev.key === 'Enter' || ev.key === ' ') {
          ev.preventDefault();
          openSideChatInPanel(item.parentId, item.id);
        }
      });

      const dot = doc.createElement('span');
      dot.className = 'agy-scu-dot';
      dot.setAttribute('aria-hidden', 'true');
      row.appendChild(dot);

      const textCol = doc.createElement('div');
      textCol.className = 'agy-scu-text';

      const nameEl = doc.createElement('div');
      nameEl.className = 'agy-scu-item-title';
      nameEl.textContent = item.title || 'Side Chat';
      textCol.appendChild(nameEl);

      const metaEl = doc.createElement('div');
      metaEl.className = 'agy-scu-item-meta';
      metaEl.textContent = formatSideRelativeTime(item.finishedAt, nowMs);
      textCol.appendChild(metaEl);

      row.appendChild(textCol);

      const dismissBtn = doc.createElement('button');
      dismissBtn.type = 'button';
      dismissBtn.className = 'agy-scu-dismiss';
      dismissBtn.textContent = '×';
      dismissBtn.title = 'Mark as read';
      dismissBtn.setAttribute('aria-label', 'Mark as read');
      dismissBtn.addEventListener('click', (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        if (markSideChatRead(item.id)) {
          refreshSidebarAndUnreadUI();
        }
      });
      row.appendChild(dismissBtn);

      listEl.appendChild(row);
    }

    sideChatUnreadCardEl.appendChild(listEl);
  }

  /* ==========================================================================
     User Message Bubble Mode Styling (/swarm · /teamwork · /btw)
     ========================================================================== */

  const USER_MSG_CMD_RE = /(?:^|[\s\n])\/(teamwork|swarm|btw)(?=$|[\s\n,:;.!?])/i;
  const USER_MSG_MENTION_RE = /^\/?(teamwork|swarm|btw)$/i;

  function detectUserMessageCommandMode(rawText) {
    if (!rawText) return null;
    // Strip fenced code blocks and inline code so pasted code never false-triggers.
    const cleaned = String(rawText)
      .replace(/```[\s\S]*?```/g, ' ')
      .replace(/`[^`\n]*`/g, ' ');
    const m = USER_MSG_CMD_RE.exec(cleaned);
    if (!m || !m[1]) return null;
    return m[1].toLowerCase();
  }

  function detectUserMessageMentionMode(bubbleEl) {
    if (!bubbleEl) return null;
    const scopes = [bubbleEl];
    const outer = bubbleEl.parentElement?.parentElement;
    if (outer) {
      const att = findDescendantByTestId(outer, 'user-message-attachments');
      if (att) scopes.push(att);
    }
    for (const scope of scopes) {
      const mentions = typeof scope.querySelectorAll === 'function'
        ? scope.querySelectorAll('.context-scope-mention')
        : [];
      for (const el of mentions) {
        const txt = String(el.textContent || '').trim();
        const m = USER_MSG_MENTION_RE.exec(txt);
        if (m && m[1]) return m[1].toLowerCase();
        // Also inspect React fiber slashCommand name when available
        try {
          const fk = Object.keys(el).find((k) => k.startsWith('__reactFiber$'));
          if (fk) {
            let n = el[fk];
            for (let i = 0; n && i < 6; i++) {
              const sc = n.memoizedProps?.item?.scopeItem;
              if (sc?.case === 'slashCommand') {
                const nm = String(sc.value?.info?.name || '').trim();
                const fm = USER_MSG_MENTION_RE.exec(nm);
                if (fm && fm[1]) return fm[1].toLowerCase();
              }
              n = n.child || n.return;
            }
          }
        } catch {
          // ignore fiber errors
        }
      }
    }
    return null;
  }

  function extractNonCodeMessageText(contentEl) {
    if (!contentEl) return '';
    // If DOM TreeWalker/childNodes is available, skip code cards & <pre>/<code> nodes.
    const parts = [];
    const walk = (node) => {
      if (!node) return;
      if (node.nodeType === 3) {
        parts.push(node.nodeValue || '');
        return;
      }
      if (node.nodeType === 1) {
        const tag = String(node.tagName || '').toUpperCase();
        if (tag === 'PRE' || tag === 'CODE') return;
        const cls = typeof node.className === 'string' ? node.className : '';
        if (
          cls.includes('agy-user-code-card') ||
          cls.includes('agy-user-inline-code') ||
          cls.includes('agy-msg-mode-chip')
        ) {
          return;
        }
        const kids = node.childNodes || node.children;
        if (kids && kids.length) {
          for (const ch of kids) walk(ch);
          return;
        }
      }
      if (typeof node.textContent === 'string' && (!node.childNodes || node.childNodes.length === 0)) {
        parts.push(node.textContent);
      }
    };
    walk(contentEl);
    if (parts.length === 0 && typeof contentEl.textContent === 'string') {
      return contentEl.textContent;
    }
    return parts.join('');
  }

  function isBubbleInsideSideChatPane(bubbleEl) {
    if (!bubbleEl) return false;
    let cur = bubbleEl.parentElement;
    for (let i = 0; cur && cur !== doc.body && i < 16; i++) {
      if (findDescendantByTestId(cur, 'side-question-tab-composer')) {
        if (!findDescendantByTestId(cur, 'conversation-row-sidebar')) {
          return true;
        }
        break;
      }
      cur = cur.parentElement;
    }
    const split = doc.querySelector('[data-testid="aux-pane-split"]');
    if (!split || !split.children || split.children.length < 3) return false;
    const rightPane = split.children[2];
    if (!rightPane || typeof rightPane.contains !== 'function' || !rightPane.contains(bubbleEl)) {
      return false;
    }
    if (findDescendantByTestId(rightPane, 'side-question-tab-composer')) return true;
    return Boolean(getActiveViewedSideChatId());
  }

  function buildUserMsgModeChip(mode) {
    const chip = doc.createElement('span');
    chip.className = 'agy-msg-mode-chip';
    chip.setAttribute('data-agy-own', '1');
    chip.setAttribute('data-agy-chip-mode', mode);
    chip.setAttribute('aria-hidden', 'true');

    let svg;
    let label = '';
    if (mode === 'swarm') {
      label = 'Swarm';
      svg = svgEl('svg', {
        class: 'agy-msg-mode-chip-svg',
        width: '12',
        height: '12',
        viewBox: '0 0 24 24',
        fill: 'none',
        stroke: 'currentColor',
        'stroke-width': '2',
        'stroke-linecap': 'round',
        'stroke-linejoin': 'round',
      });
      svg.appendChild(svgEl('path', { d: 'M10.5 10.2C9.2 5.8 13.4 3.8 15.4 6.8c1 1.5.4 3.2-1.2 3.7' }));
      svg.appendChild(svgEl('ellipse', { cx: '11.8', cy: '14.8', rx: '6.6', ry: '4.3' }));
      svg.appendChild(svgEl('path', { d: 'M11.2 10.6v8.4M14.8 11.1v7.4' }));
      svg.appendChild(svgEl('circle', { cx: '7.6', cy: '14.1', r: '1', fill: 'currentColor', stroke: 'none' }));
      svg.appendChild(svgEl('path', { d: 'M6.8 11.4L4.4 9' }));
      svg.appendChild(svgEl('path', { d: 'M18.5 14.8h2.3' }));
    } else if (mode === 'teamwork') {
      label = 'Teamwork';
      svg = svgEl('svg', {
        class: 'agy-msg-mode-chip-svg',
        width: '12',
        height: '12',
        viewBox: '0 0 24 24',
        fill: 'none',
        stroke: 'currentColor',
        'stroke-width': '2',
        'stroke-linecap': 'round',
        'stroke-linejoin': 'round',
      });
      svg.appendChild(svgEl('path', { d: 'M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2' }));
      svg.appendChild(svgEl('circle', { cx: '9', cy: '7', r: '3.2' }));
      svg.appendChild(svgEl('path', { d: 'M22 21v-2a4 4 0 0 0-3-3.87' }));
      svg.appendChild(svgEl('path', { d: 'M16 3.13a3.2 3.2 0 0 1 0 6.2' }));
    } else {
      label = 'Side Chat';
      svg = svgEl('svg', {
        class: 'agy-msg-mode-chip-svg',
        width: '12',
        height: '12',
        viewBox: '0 -960 960 960',
        fill: 'currentColor',
      });
      svg.appendChild(svgEl('path', { d: SIDE_CHAT_ICON_PATH }));
    }

    chip.appendChild(svg);
    const txt = doc.createElement('span');
    txt.textContent = label;
    chip.appendChild(txt);
    return chip;
  }

  function clearUserMessageModeStyles() {
    for (const el of doc.querySelectorAll('.agy-msg-mode-chip')) {
      el.remove();
    }
    for (const b of doc.querySelectorAll('[data-agy-msg-mode], [data-agy-msg-running]')) {
      b.removeAttribute('data-agy-msg-mode');
      b.removeAttribute('data-agy-msg-running');
    }
    for (const f of doc.querySelectorAll('[data-agy-msg-frame-mode]')) {
      f.removeAttribute('data-agy-msg-frame-mode');
    }
  }

  function renderUserMessageModeStyles(enabled, ctx = {}) {
    if (!enabled) {
      clearUserMessageModeStyles();
      return;
    }
    const bubbles = queryAllByTestId(doc.body, 'user-message-bubble');
    if (bubbles.length === 0) return;

    const mainConvId = ctx.mainConvId || detectMainConversationId();
    const swarmRunning = Boolean(mainConvId && ctx.swarmMap && ctx.swarmMap[mainConvId]?.running > 0);
    const teamworkRunning = Boolean(mainConvId && ctx.teamworkMap && ctx.teamworkMap[mainConvId]?.running > 0);
    let sideRunning = Boolean(mainConvId && ctx.sideRunningSet && ctx.sideRunningSet.has(mainConvId));
    if (!sideRunning) {
      for (const [slotKey, slot] of slots.entries()) {
        if (slotKey !== 'main' && isSlotConnected(slot) && detectGenerating(slot.composerBox)) {
          sideRunning = true;
          break;
        }
      }
    }

    const lastByMode = { swarm: null, teamwork: null, btw: null };
    const matchedBubbles = [];

    for (const bubble of bubbles) {
      const contentEl = findDescendantByTestId(bubble, 'user-message-content') || bubble;
      const inSide = isBubbleInsideSideChatPane(bubble);
      const mentionMode = detectUserMessageMentionMode(bubble);
      const cmdMode = mentionMode || detectUserMessageCommandMode(extractNonCodeMessageText(contentEl));
      const mode = cmdMode || (inSide ? 'btw' : null);
      const frame = bubble.parentElement && typeof bubble.parentElement.className === 'string' && bubble.parentElement.className.includes('agy-user-bubble-frame')
        ? bubble.parentElement
        : null;

      if (!mode) {
        if (bubble.hasAttribute('data-agy-msg-mode')) bubble.removeAttribute('data-agy-msg-mode');
        if (bubble.hasAttribute('data-agy-msg-running')) bubble.removeAttribute('data-agy-msg-running');
        if (frame && frame.hasAttribute('data-agy-msg-frame-mode')) frame.removeAttribute('data-agy-msg-frame-mode');
        const oldChip = bubble.querySelector('.agy-msg-mode-chip');
        if (oldChip) oldChip.remove();
        continue;
      }

      if (bubble.getAttribute('data-agy-msg-mode') !== mode) {
        bubble.setAttribute('data-agy-msg-mode', mode);
      }
      if (frame && frame.getAttribute('data-agy-msg-frame-mode') !== mode) {
        frame.setAttribute('data-agy-msg-frame-mode', mode);
      }

      const existingChip = bubble.querySelector('.agy-msg-mode-chip');
      if (!existingChip || existingChip.getAttribute('data-agy-chip-mode') !== mode) {
        if (existingChip) existingChip.remove();
        const chip = buildUserMsgModeChip(mode);
        bubble.insertBefore(chip, bubble.firstChild);
      }

      lastByMode[mode] = bubble;
      matchedBubbles.push({ bubble, mode });
    }

    for (const { bubble, mode } of matchedBubbles) {
      const isLatestRunning =
        bubble === lastByMode[mode] &&
        ((mode === 'swarm' && swarmRunning) ||
          (mode === 'teamwork' && teamworkRunning) ||
          (mode === 'btw' && sideRunning));
      setRowFlagAttr(bubble, 'data-agy-msg-running', isLatestRunning);
    }
  }

  function renderSideChatUnreadUI(enabled, theme) {
    const viewedId = getActiveViewedSideChatId();
    if (viewedId) markSideChatRead(viewedId);
    renderOverviewSideQuestionHighlights(enabled);
    renderFloatingSideChatUnreadCard(enabled, theme);
  }

  function refreshSidebarAndUnreadUI() {
    const cfg = lastPayload?.config || {};
    const features = cfg.features || {};
    const glowEnabled = features.glow !== false && (cfg.glowMode || 'always') !== 'off';
    renderSidebar(
      detectTheme(),
      features.sidebar !== false,
      glowEnabled,
      lastPayload?.sideRunningParentIds,
      lastPayload?.sideHasParentIds,
      lastPayload?.swarmByParent,
      lastPayload?.sideQuestionsByParent,
      lastPayload?.teamworkByParent,
    );
  }

  function renderSidebar(theme, enabled, glowEnabled = true, sideRunningIds = null, sideHasIds = null, swarmByParent = null, sideQuestionsByParent = null, teamworkByParent = null) {
    syncRootAttributes(theme, enabled, glowEnabled, modelPickerEnabled, codeBlockEnabled);
    if (sideQuestionsByParent && typeof sideQuestionsByParent === 'object') {
      reconcileSideChatUnread(sideQuestionsByParent);
    } else {
      const viewedId = getActiveViewedSideChatId();
      if (viewedId) markSideChatRead(viewedId);
    }
    const rows = queryAllByTestId(doc.body, 'conversation-row-sidebar');
    if (!enabled) {
      for (const el of doc.querySelectorAll('.agy-sidebar-side-dot, .agy-sidebar-swarm, .agy-sidebar-teamwork, .agy-sidebar-pin-btn')) {
        el.remove();
      }
      for (const row of rows) {
        row.removeAttribute('data-agy-side-has');
        row.removeAttribute('data-agy-side-running');
        row.removeAttribute('data-agy-side-unread');
        row.removeAttribute('data-agy-swarm-has');
        row.removeAttribute('data-agy-swarm-running');
        row.removeAttribute('data-agy-teamwork-has');
        row.removeAttribute('data-agy-teamwork-running');
      }
      renderSideChatUnreadUI(false, theme);
      renderUserMessageModeStyles(false);
      return;
    }

    const storeAct = readStoreSidebarActivity();
    const mergedSideRunning =
      storeAct && storeAct.sideRunningIds.length > 0
        ? [...(Array.isArray(sideRunningIds) ? sideRunningIds : []), ...storeAct.sideRunningIds]
        : sideRunningIds;
    const mergedSideHas =
      storeAct && storeAct.sideHasIds.length > 0
        ? [...(Array.isArray(sideHasIds) ? sideHasIds : []), ...storeAct.sideHasIds]
        : sideHasIds;

    const { runningSet: sideRunningSet, hasSet: sideHasSet } = computeActiveSideSets(mergedSideRunning, mergedSideHas);
    const swarmMap = mergeSwarmMaps(storeAct?.swarmByParent, swarmByParent);
    const teamworkMap = mergeSwarmMaps(storeAct?.teamworkByParent, teamworkByParent);
    const unreadByParent = getUnreadSideChatsByParent();

    for (const row of rows) {
      ensureSidebarPinButton(row);
      const id = extractRowConversationId(row);
      const isSideRunning = Boolean(id && sideRunningSet.has(id));
      const unreadCount = id ? (unreadByParent[id] || 0) : 0;
      const hasSide = Boolean(id && (sideHasSet.has(id) || isSideRunning || unreadCount > 0));
      const swarmInfo = id && swarmMap ? swarmMap[id] : null;
      const swarmRunning = swarmInfo && Number.isFinite(swarmInfo.running) && swarmInfo.running > 0 ? Math.floor(swarmInfo.running) : 0;
      const swarmTotal = swarmInfo && Number.isFinite(swarmInfo.total) && swarmInfo.total > 0 ? Math.floor(swarmInfo.total) : swarmRunning;
      const hasSwarm = swarmTotal > 0 || swarmRunning > 0;
      const isSwarmRunning = swarmRunning > 0;

      const twInfo = id && teamworkMap ? teamworkMap[id] : null;
      const twRunning = twInfo && Number.isFinite(twInfo.running) && twInfo.running > 0 ? Math.floor(twInfo.running) : 0;
      const twTotal = twInfo && Number.isFinite(twInfo.total) && twInfo.total > 0 ? Math.floor(twInfo.total) : twRunning;
      const hasTeamwork = twTotal > 0 || twRunning > 0;
      const isTeamworkRunning = twRunning > 0;

      setRowFlagAttr(row, 'data-agy-side-has', hasSide);
      setRowFlagAttr(row, 'data-agy-side-running', isSideRunning);
      setRowFlagAttr(row, 'data-agy-side-unread', unreadCount > 0);
      setRowFlagAttr(row, 'data-agy-swarm-has', hasSwarm);
      setRowFlagAttr(row, 'data-agy-swarm-running', isSwarmRunning);
      setRowFlagAttr(row, 'data-agy-teamwork-has', hasTeamwork);
      setRowFlagAttr(row, 'data-agy-teamwork-running', isTeamworkRunning);

      const statusEl = row.querySelector('.agy-row-status');
      if (!statusEl) continue;

      const existingTeamwork = statusEl.querySelector('.agy-sidebar-teamwork');
      if (hasTeamwork) {
        let tw = existingTeamwork;
        if (!tw) {
          tw = buildSidebarTeamworkIcon();
          statusEl.insertBefore(tw, statusEl.firstChild);
        }
        syncSidebarTeamworkEl(tw, twRunning, twTotal);
      } else if (existingTeamwork) {
        existingTeamwork.remove();
      }

      const existingSwarm = statusEl.querySelector('.agy-sidebar-swarm');
      if (hasSwarm) {
        let sw = existingSwarm;
        if (!sw) {
          sw = buildSidebarSwarmIcon();
          statusEl.insertBefore(sw, statusEl.firstChild);
        }
        syncSidebarSwarmEl(sw, swarmRunning, swarmTotal);
      } else if (existingSwarm) {
        existingSwarm.remove();
      }

      const existingSide = statusEl.querySelector('.agy-sidebar-side-dot');
      if (hasSide) {
        let dot = existingSide;
        if (!dot) {
          dot = buildSidebarSideIcon();
          statusEl.insertBefore(dot, statusEl.firstChild);
        }
        syncSidebarSideEl(dot, isSideRunning, unreadCount);
      } else if (existingSide) {
        existingSide.remove();
      }
    }

    renderSideChatUnreadUI(true, theme);
    renderUserMessageModeStyles(true, {
      mainConvId: detectMainConversationId(),
      swarmMap,
      teamworkMap,
      sideRunningSet,
    });
  }

  function render(payload) {
    lastPayload = payload;
    if (!payload) return;
    mountIfNeeded();

    const cfg = payload.config || {};
    const features = cfg.features || { context: true, cache: true, speed: true, glow: true, sidebar: true };
    const mainSlot = slots.get('main');
    if (mainSlot) {
      const isGenerating = Boolean(payload.isGenerating ?? detectGenerating(mainSlot.composerBox));
      renderSlot(mainSlot, payload.telemetry || {}, cfg, isGenerating, computeAgentSignals(payload));
    }

    const slotPayloads = payload.slots && typeof payload.slots === 'object' ? payload.slots : {};
    for (const [slotKey, slot] of slots.entries()) {
      if (slotKey === 'main') continue;
      const sp = slotPayloads[slotKey];
      const telemetry = sp?.telemetry || {
        currentContext: 0,
        limit: 1_000_000,
        percent: 0,
        level: 'normal',
        compactionCount: 0,
        tokPerSec: null,
      };
      const isGen = Boolean(sp?.isGenerating ?? detectGenerating(slot.composerBox));
      renderSlot(slot, telemetry, cfg, isGen);
    }

    const theme = detectTheme(mainSlot?.composerBox || null);
    const glowEnabled = features.glow !== false && (cfg.glowMode || 'always') !== 'off';
    modelPickerEnabled = features.modelPicker !== false;
    if (!modelPickerEnabled) {
      closeModelPicker();
    }
    codeBlockEnabled = features.codeBlock !== false;
    attachCodeBlockEditors();
    syncAllCodeBlockEditors();
    renderUserMessageCodeBlocks();
    if (features.hideMissingProjects === false) {
      window.__agyHiddenProjects = new Set();
    } else if (Array.isArray(payload.hiddenProjectIds)) {
      window.__agyHiddenProjects = new Set(payload.hiddenProjectIds);
    }
    renderSidebar(
      theme,
      features.sidebar !== false,
      glowEnabled,
      payload.sideRunningParentIds,
      payload.sideHasParentIds,
      payload.swarmByParent,
      payload.sideQuestionsByParent,
      payload.teamworkByParent,
    );
    renderTitlebarQuota(payload, theme);
    syncAllTriggerEffortBadges();
  }

  /* ==========================================================================
     Titlebar Model Quota Indicator (5h + Weekly)
     ========================================================================== */

  let titlebarQuotaEl = null;

  function formatQuotaCountdown(resetTimeIso, nowMs = Date.now()) {
    if (!resetTimeIso) return '';
    const ts = Date.parse(String(resetTimeIso));
    if (!Number.isFinite(ts)) return '';
    const diffMs = Math.max(0, ts - nowMs);
    const totalMin = Math.floor(diffMs / 60000);
    if (totalMin < 60) return `${totalMin}m`;
    if (totalMin < 1440) {
      const h = Math.floor(totalMin / 60);
      const m = totalMin % 60;
      return m > 0 ? `${h}h${m}m` : `${h}h`;
    }
    const d = Math.floor(totalMin / 1440);
    const h = Math.floor((totalMin % 1440) / 60);
    return h > 0 ? `${d}d${h}h` : `${d}d`;
  }

  function findMatchingQuotaGroup(groups, modelLabel) {
    if (!Array.isArray(groups) || groups.length === 0) return null;
    const raw = String(modelLabel || '').trim().toLowerCase();
    const base = raw.replace(/\s*\([^)]*\)\s*$/, '').trim();
    if (raw) {
      const hit = groups.find((g) => {
        if (!g) return false;
        const hay = `${g.displayName || ''} ${g.description || ''}`.toLowerCase();
        return hay.includes(raw) || (base && hay.includes(base));
      });
      if (hit) return hit;
    }
    return groups[0];
  }

  function formatTitlebarQuotaSummary(group, nowMs = Date.now()) {
    const buckets = Array.isArray(group?.buckets) ? group.buckets : [];
    const byWin = new Map();
    for (const b of buckets) {
      if (b && b.window) byWin.set(String(b.window).toLowerCase(), b);
    }
    const b5h = byWin.get('5h') || null;
    const bWk = byWin.get('weekly') || null;

    const toPct = (b) => (
      b && b.remainingFraction != null && Number.isFinite(Number(b.remainingFraction))
        ? Math.max(0, Math.min(100, Math.round(Number(b.remainingFraction) * 100)))
        : null
    );
    const pct5h = toPct(b5h);
    const pctWk = toPct(bWk);

    const parts = [];
    if (pct5h != null) parts.push(`5h ${pct5h}%`);
    if (pctWk != null) parts.push(`Wk ${pctWk}%`);
    const text = parts.length > 0 ? parts.join(' · ') : '5h — · Wk —';

    const vals = [pct5h, pctWk].filter((v) => v != null);
    const minPct = vals.length > 0 ? Math.min(...vals) : null;
    const level = minPct == null ? 'unknown' : minPct <= 15 ? 'critical' : minPct <= 35 ? 'warn' : 'normal';

    const tipParts = [];
    if (pct5h != null) {
      const cd = formatQuotaCountdown(b5h?.resetTime, nowMs);
      tipParts.push(cd ? `5h: ${pct5h}% (reset ${cd})` : `5h: ${pct5h}%`);
    }
    if (pctWk != null) {
      const cd = formatQuotaCountdown(bWk?.resetTime, nowMs);
      tipParts.push(cd ? `Weekly: ${pctWk}% (reset ${cd})` : `Weekly: ${pctWk}%`);
    }
    const titlePrefix = group?.displayName ? `${group.displayName} — ` : '';
    const title = tipParts.length > 0 ? `${titlePrefix}${tipParts.join(' · ')}` : text;

    return { text, pct5h, pctWk, level, title };
  }

  function removeTitlebarQuotaNodes() {
    try { titlebarQuotaEl?.remove(); } catch { /* ignore */ }
    titlebarQuotaEl = null;
  }

  function findTitlebarMountTarget() {
    const winW = window.innerWidth || 1280;
    const moreBtn = [...doc.querySelectorAll('button[aria-label="More actions"], button[aria-label="Toggle Overview Panel"]')].find((el) => {
      if (el.closest?.('.agy-titlebar-quota')) return false;
      const r = el.getBoundingClientRect?.();
      return r && r.width > 0 && r.height > 0 && r.top >= 0 && r.top < 80 && r.right > winW * 0.5;
    });
    if (moreBtn && moreBtn.parentElement) {
      return { container: moreBtn.parentElement, before: moreBtn };
    }
    const titlebar =
      doc.querySelector('.monaco-workbench .part.titlebar') ||
      doc.querySelector('.part.titlebar') ||
      doc.querySelector('[data-testid="titlebar"]');
    if (!titlebar) return null;
    const right = titlebar.querySelector('.titlebar-right');
    if (right) {
      const anchor =
        right.querySelector('.monaco-action-bar, .actions-container, button, [role="button"]') ||
        right.firstElementChild;
      return { container: right, before: anchor || null };
    }
    const btns = [...titlebar.querySelectorAll('button, [role="button"]')].filter((el) => {
      if (el.closest?.('.agy-titlebar-quota')) return false;
      const r = el.getBoundingClientRect?.();
      return r && r.width > 0 && r.height > 0 && r.right > winW * 0.5;
    });
    if (btns.length > 0) {
      btns.sort((a, b) => a.getBoundingClientRect().left - b.getBoundingClientRect().left);
      const firstRightBtn = btns[0];
      if (firstRightBtn.parentElement) {
        return { container: firstRightBtn.parentElement, before: firstRightBtn };
      }
    }
    return null;
  }

  function getActiveComposerModelLabel() {
    const mainSlot = slots.get('main');
    if (mainSlot?.modelBtn?.isConnected) {
      const txt = String(mainSlot.modelBtn.textContent || '').trim();
      if (txt) return txt;
    }
    const fallback = doc.querySelector('[data-testid="model-selector-trigger"]');
    return fallback ? String(fallback.textContent || '').trim() : '';
  }

  function renderTitlebarQuota(payload, theme) {
    const enabled = payload?.config?.features?.titlebarQuota !== false;
    const groups = Array.isArray(payload?.quotaGroups) ? payload.quotaGroups : [];
    if (!enabled || groups.length === 0) {
      removeTitlebarQuotaNodes();
      return;
    }
    const target = findTitlebarMountTarget();
    if (!target) return;

    if (!titlebarQuotaEl || !titlebarQuotaEl.isConnected) {
      titlebarQuotaEl = doc.createElement('div');
      titlebarQuotaEl.className = 'agy-titlebar-quota';
      titlebarQuotaEl.setAttribute('data-agy-own', '1');
    }
    if (titlebarQuotaEl.parentElement !== target.container) {
      target.container.insertBefore(titlebarQuotaEl, target.before || null);
    }

    const activeLabel = getActiveComposerModelLabel();
    const matched = findMatchingQuotaGroup(groups, activeLabel);
    const formatted = formatTitlebarQuotaSummary(matched, Date.now());
    const sig = `${theme}|${formatted.text}|${formatted.level}|${formatted.title}`;
    if (titlebarQuotaEl.getAttribute('data-agy-sig') !== sig) {
      titlebarQuotaEl.setAttribute('data-agy-sig', sig);
      titlebarQuotaEl.setAttribute('data-agy-theme', theme || 'dark');
      titlebarQuotaEl.setAttribute('data-level', formatted.level);
      titlebarQuotaEl.title = formatted.title;
      titlebarQuotaEl.textContent = formatted.text;
    }
  }

  /* ==========================================================================
     Unified Model + Effort Picker (Kiểu 1)
     ========================================================================== */

  const EFFORT_META = {
    minimal: { label: 'Minimal', rank: 0 },
    low: { label: 'Low', rank: 1 },
    medium: { label: 'Medium', rank: 2 },
    high: { label: 'High', rank: 3 },
    xhigh: { label: 'XHigh', rank: 4 },
    'extra high': { label: 'XHigh', rank: 4 },
    max: { label: 'Max', rank: 5 },
    ultra: { label: 'Ultra', rank: 5 },
    ultracode: { label: 'Ultracode', rank: 5 },
  };
  const EFFORT_SUFFIX_RE = /^(.*?)\s*\((Minimal|Low|Medium|High|XHigh|Extra High|Max|Ultra|Ultracode)\)\s*$/i;
  const THINKING_SUFFIX_RE = /^(.*?)\s*\(Thinking\)\s*$/i;

  function parseEffortSuffix(label) {
    if (typeof label !== 'string') return null;
    const m = EFFORT_SUFFIX_RE.exec(label.trim());
    if (!m) return null;
    const baseName = m[1].trim();
    if (!baseName) return null;
    const meta = EFFORT_META[m[2].toLowerCase()];
    if (!meta) return null;
    return {
      baseName,
      effortLabel: meta.label,
      effortRank: meta.rank,
    };
  }

  function getModelSelectorContext(triggerBtn) {
    if (!triggerBtn || typeof triggerBtn !== 'object') return null;
    try {
      const fk = Object.keys(triggerBtn).find((k) => k.startsWith('__reactFiber$'));
      if (!fk) return null;
      let node = triggerBtn[fk];
      for (let i = 0; node && i < 28; i++) {
        const val = node.memoizedProps?.value;
        if (
          val &&
          typeof val === 'object' &&
          Array.isArray(val.modelOptions) &&
          typeof val.setSelectedModel === 'function'
        ) {
          return val;
        }
        node = node.return;
      }
    } catch {
      // ignore React Fiber errors
    }
    return null;
  }

  function collectRawModelOptions(ctx) {
    if (!ctx || typeof ctx !== 'object') return [];
    const ordered = [];
    const seen = new Set();
    const pushOpt = (opt) => {
      if (!opt || typeof opt !== 'object' || !opt.label) return;
      const key = `${opt.value ?? ''}|${opt.label}`;
      if (seen.has(key)) return;
      seen.add(key);
      ordered.push(opt);
    };
    if (Array.isArray(ctx.modelSorts) && ctx.modelSorts.length > 0) {
      const firstSort = ctx.modelSorts[0];
      if (firstSort && Array.isArray(firstSort.groups)) {
        for (const grp of firstSort.groups) {
          if (grp && Array.isArray(grp.options)) {
            for (const opt of grp.options) pushOpt(opt);
          }
        }
      }
    }
    if (Array.isArray(ctx.modelOptions)) {
      for (const opt of ctx.modelOptions) pushOpt(opt);
    }
    if (Array.isArray(ctx.customModels)) {
      for (const opt of ctx.customModels) pushOpt(opt);
    }
    return ordered;
  }

  function groupModelOptions(rawOptions, selectedModel) {
    const list = Array.isArray(rawOptions) ? rawOptions : [];
    const plainBaseSet = new Set();
    for (const opt of list) {
      const lbl = String(opt?.label || '').trim();
      if (!lbl) continue;
      if (!EFFORT_SUFFIX_RE.test(lbl) && !THINKING_SUFFIX_RE.test(lbl)) {
        plainBaseSet.add(lbl.toLowerCase());
      }
    }

    const groups = [];
    const groupByKey = new Map();

    for (const opt of list) {
      const lbl = String(opt?.label || '').trim();
      if (!lbl) continue;

      let baseName = lbl;
      let effortLabel = null;
      let effortRank = -1;

      const eff = parseEffortSuffix(lbl);
      if (eff) {
        baseName = eff.baseName;
        effortLabel = eff.effortLabel;
        effortRank = eff.effortRank;
      } else {
        const tm = THINKING_SUFFIX_RE.exec(lbl);
        if (tm && tm[1].trim() && plainBaseSet.has(tm[1].trim().toLowerCase())) {
          baseName = tm[1].trim();
          effortLabel = 'Thinking';
          effortRank = 3;
        }
      }

      const key = baseName.toLowerCase();
      let grp = groupByKey.get(key);
      if (!grp) {
        grp = {
          key,
          name: baseName,
          iconUri: opt.iconDetails?.uri || '',
          tagTitle: opt.tagTitle || '',
          tagDescription: opt.tagDescription || '',
          disabled: true,
          variants: [],
        };
        groupByKey.set(key, grp);
        groups.push(grp);
      }

      if (!grp.iconUri && opt.iconDetails?.uri) grp.iconUri = opt.iconDetails.uri;
      if (!grp.tagTitle && opt.tagTitle) grp.tagTitle = opt.tagTitle;
      if (!grp.tagDescription && opt.tagDescription) grp.tagDescription = opt.tagDescription;
      if (!opt.disabled) grp.disabled = false;

      grp.variants.push({
        effortLabel,
        effortRank,
        option: opt,
      });
    }

    // Finalize each group's variants: sort ascending and label Standard when paired with Thinking
    for (const grp of groups) {
      if (grp.variants.length > 1) {
        const hasThinking = grp.variants.some((v) => v.effortLabel === 'Thinking');
        for (const v of grp.variants) {
          if (v.effortLabel === null) {
            v.effortLabel = hasThinking ? 'Standard' : 'Default';
            v.effortRank = 1;
          }
        }
        grp.variants.sort((a, b) => a.effortRank - b.effortRank);
      }
      grp.hasEffortSlider = grp.variants.length > 1;
    }

    let selectedGroupIdx = -1;
    let selectedVariantIdx = -1;
    const selVal = selectedModel?.value;
    const selLabel = String(selectedModel?.label || '').trim();
    for (let gi = 0; gi < groups.length; gi++) {
      const vs = groups[gi].variants;
      for (let vi = 0; vi < vs.length; vi++) {
        const o = vs[vi].option;
        const valMatch = selVal !== undefined && selVal !== null && o.value === selVal;
        const lblMatch = selLabel && String(o.label || '').trim() === selLabel;
        if (valMatch || lblMatch) {
          selectedGroupIdx = gi;
          selectedVariantIdx = vi;
          break;
        }
      }
      if (selectedGroupIdx !== -1) break;
    }

    return { groups, selectedGroupIdx, selectedVariantIdx };
  }

  function computeEffortTier(variantIdx, variantCount) {
    if (!Number.isFinite(variantIdx) || !Number.isFinite(variantCount) || variantCount <= 1) return null;
    const ratio = Math.max(0, Math.min(1, variantIdx / (variantCount - 1)));
    if (ratio <= 0.15) return '0';
    if (ratio <= 0.55) return '1';
    if (ratio < 0.9) return '2';
    return '3';
  }

  function pickBestVariant(group, prefRank, prefLabel) {
    if (!group || !Array.isArray(group.variants) || group.variants.length === 0) return null;
    const enabled = group.variants.filter((v) => !v.option?.disabled);
    const pool = enabled.length > 0 ? enabled : group.variants;
    if (pool.length === 1) return pool[0];

    if (prefLabel) {
      const exact = pool.find((v) => String(v.effortLabel || '').toLowerCase() === prefLabel.toLowerCase());
      if (exact) return exact;
    }
    if (typeof prefRank === 'number' && Number.isFinite(prefRank)) {
      let best = pool[0];
      let bestDiff = Math.abs(best.effortRank - prefRank);
      for (let i = 1; i < pool.length; i++) {
        const diff = Math.abs(pool[i].effortRank - prefRank);
        if (diff < bestDiff || (diff === bestDiff && pool[i].effortRank > best.effortRank)) {
          best = pool[i];
          bestDiff = diff;
        }
      }
      return best;
    }
    // Sensible default: prefer High, then Medium, else highest available
    return (
      pool.find((v) => v.effortLabel === 'High') ||
      pool.find((v) => v.effortLabel === 'Medium') ||
      pool[pool.length - 1]
    );
  }

  function isOrchestratorOption(opt) {
    if (!opt || typeof opt !== 'object') return false;
    return /orchestrator/i.test(String(opt.modelId || '')) || /^orchestrator\b/i.test(String(opt.label || '').trim());
  }

  function buildPickerState(ctx, activeSelectedModel, activeOrchPick) {
    const rawOptions = collectRawModelOptions(ctx);
    const hasOrchPlanners =
      Array.isArray(ctx?.orchestratorPlanners) &&
      ctx.orchestratorPlanners.length > 0 &&
      Boolean(ctx?.orchestratorPick && typeof ctx.orchestratorPick.select === 'function');

    const base = groupModelOptions(rawOptions, activeSelectedModel);
    if (!hasOrchPlanners) {
      const actGrp = base.selectedGroupIdx >= 0 ? base.groups[base.selectedGroupIdx] : null;
      return {
        groups: base.groups,
        selectedGroupIdx: base.selectedGroupIdx,
        effortTarget: actGrp && actGrp.hasEffortSlider
          ? {
              mode: 'model',
              group: actGrp,
              variantIdx: Math.max(0, base.selectedVariantIdx),
              orchOption: null,
            }
          : null,
      };
    }

    // Collapse all Orchestrator (...) options into a single 2-level Orchestrator row (matching native Rlc)
    const collapsed = [];
    let orchGroup = null;
    let orchGroupIdx = -1;
    let selectedGroupIdx = -1;
    let selectedNormalVariantIdx = -1;

    const preferredOrchOpt =
      ctx?.groups?.[0]?.options?.find((o) => isOrchestratorOption(o)) ||
      rawOptions.find((o) => isOrchestratorOption(o)) ||
      null;

    // Group orchestrator planners (Neon, Carbon, ...) with their own Effort variants
    const pickVal = activeOrchPick !== undefined ? activeOrchPick : ctx.orchestratorPick?.model;
    const activePlannerOpt =
      (!pickVal || pickVal === 0
        ? ctx.orchestratorDefaultPlanner || ctx.orchestratorPlanners[0]
        : ctx.orchestratorPlanners.find((p) => p.value === pickVal) ||
          ctx.orchestratorDefaultPlanner ||
          ctx.orchestratorPlanners[0]) || null;
    const plannerGrouped = groupModelOptions(ctx.orchestratorPlanners, activePlannerOpt);
    const planners = plannerGrouped.groups;
    const selectedPlannerIdx = plannerGrouped.selectedGroupIdx >= 0 ? plannerGrouped.selectedGroupIdx : 0;
    const selectedPlannerVariantIdx =
      plannerGrouped.selectedVariantIdx >= 0 ? plannerGrouped.selectedVariantIdx : 0;

    for (let i = 0; i < base.groups.length; i++) {
      const g = base.groups[i];
      const firstOpt = g.variants[0]?.option;
      if (isOrchestratorOption(firstOpt)) {
        if (!orchGroup) {
          orchGroup = {
            key: '__orchestrator__',
            name: 'Orchestrator',
            isOrchestrator: true,
            orchOption: preferredOrchOpt || firstOpt,
            iconUri: preferredOrchOpt?.iconDetails?.uri || g.iconUri,
            tagTitle: preferredOrchOpt?.tagTitle || g.tagTitle || 'New',
            tagDescription: 'Offloads routine steps to Hydrogen to save tokens',
            disabled: false,
            hasEffortSlider: false,
            variants: [{ effortLabel: null, effortRank: -1, option: preferredOrchOpt || firstOpt }],
            planners,
            selectedPlannerIdx,
            selectedPlannerVariantIdx,
          };
          orchGroupIdx = collapsed.length;
          collapsed.push(orchGroup);
        }
        if (i === base.selectedGroupIdx) {
          selectedGroupIdx = orchGroupIdx;
        }
        continue;
      }
      if (i === base.selectedGroupIdx) {
        selectedGroupIdx = collapsed.length;
        selectedNormalVariantIdx = base.selectedVariantIdx;
      }
      collapsed.push(g);
    }

    if (selectedGroupIdx < 0 && isOrchestratorOption(activeSelectedModel) && orchGroupIdx >= 0) {
      selectedGroupIdx = orchGroupIdx;
    }

    let effortTarget = null;
    if (selectedGroupIdx >= 0) {
      const selGrp = collapsed[selectedGroupIdx];
      if (selGrp.isOrchestrator) {
        const activePl = selGrp.planners[selGrp.selectedPlannerIdx];
        if (activePl && activePl.hasEffortSlider) {
          effortTarget = {
            mode: 'orchestrator-planner',
            group: activePl,
            variantIdx: Math.max(0, selGrp.selectedPlannerVariantIdx),
            orchOption: selGrp.orchOption,
          };
        }
      } else if (selGrp.hasEffortSlider) {
        effortTarget = {
          mode: 'model',
          group: selGrp,
          variantIdx: Math.max(0, selectedNormalVariantIdx),
          orchOption: null,
        };
      }
    }

    return {
      groups: collapsed,
      selectedGroupIdx,
      effortTarget,
    };
  }

  function clearTriggerEffortAttrs(btn) {
    if (!btn || typeof btn.removeAttribute !== 'function') return;
    btn.removeAttribute('data-agy-effort');
    btn.removeAttribute('data-agy-effort-tier');
  }

  function syncTriggerEffortBadge(btn) {
    if (!btn || !btn.isConnected || btn.getAttribute('data-testid') !== 'model-selector-trigger') return;
    if (!modelPickerEnabled || isInsideSettings(btn)) {
      clearTriggerEffortAttrs(btn);
      return;
    }
    const innerEffortSpan = typeof btn.querySelector === 'function' ? btn.querySelector('span > span') : null;
    if (!innerEffortSpan) {
      clearTriggerEffortAttrs(btn);
      return;
    }

    const ctx = getModelSelectorContext(btn);
    if (!ctx) {
      clearTriggerEffortAttrs(btn);
      return;
    }
    const isActiveBtn = btn === modelPickerTriggerEl;
    const activeSel = isActiveBtn && optimisticSelectedOption ? optimisticSelectedOption : ctx.selectedModel;
    const activePick = isActiveBtn && optimisticOrchPickModel !== undefined ? optimisticOrchPickModel : ctx.orchestratorPick?.model;
    const state = buildPickerState(ctx, activeSel, activePick);
    const target = state.effortTarget;
    if (!target || !target.group || !target.group.hasEffortSlider) {
      clearTriggerEffortAttrs(btn);
      return;
    }
    const variant = target.group.variants[target.variantIdx];
    if (!variant || !variant.effortLabel) {
      clearTriggerEffortAttrs(btn);
      return;
    }

    const tier = computeEffortTier(target.variantIdx, target.group.variants.length);
    if (!tier) {
      clearTriggerEffortAttrs(btn);
      return;
    }
    const efAttr = variant.effortLabel.toLowerCase();
    if (btn.getAttribute('data-agy-effort') !== efAttr) {
      btn.setAttribute('data-agy-effort', efAttr);
    }
    if (btn.getAttribute('data-agy-effort-tier') !== tier) {
      btn.setAttribute('data-agy-effort-tier', tier);
    }
  }

  function syncAllTriggerEffortBadges() {
    const triggers = queryAllByTestId(doc.body, 'model-selector-trigger');
    for (const btn of triggers) {
      syncTriggerEffortBadge(btn);
    }
  }

  function clearFlyoutCloseTimer() {
    if (modelPickerFlyoutCloseTimer) {
      window.clearTimeout(modelPickerFlyoutCloseTimer);
      modelPickerFlyoutCloseTimer = null;
    }
  }

  function hideModelPickerTooltip() {
    if (modelPickerTooltipEl) {
      try { modelPickerTooltipEl.remove(); } catch { /* ignore */ }
      modelPickerTooltipEl = null;
    }
  }

  function showModelPickerTooltip(anchorEl, text, theme) {
    if (!anchorEl || !text) return;
    if (!modelPickerTooltipEl || !modelPickerTooltipEl.isConnected) {
      modelPickerTooltipEl = doc.createElement('div');
      modelPickerTooltipEl.id = 'agy-model-picker-tooltip';
      modelPickerTooltipEl.setAttribute('role', 'tooltip');
      modelPickerTooltipEl.setAttribute('data-agy-own', '1');
      doc.body.appendChild(modelPickerTooltipEl);
    }
    modelPickerTooltipEl.setAttribute('data-agy-theme', theme || 'dark');
    modelPickerTooltipEl.textContent = text;
    try {
      const aRect = anchorEl.getBoundingClientRect();
      const tRect = modelPickerTooltipEl.getBoundingClientRect();
      const winW = window.innerWidth || 1280;
      const x = Math.max(8, Math.min(winW - tRect.width - 8, Math.round(aRect.left + aRect.width / 2 - tRect.width / 2)));
      let y = Math.round(aRect.top - tRect.height - 6);
      if (y < 8) y = Math.round(aRect.bottom + 6);
      modelPickerTooltipEl.style.left = `${x}px`;
      modelPickerTooltipEl.style.top = `${Math.max(8, y)}px`;
    } catch {
      // ignore
    }
  }

  function makeInfoBadge(description, theme) {
    const info = doc.createElement('span');
    info.className = 'agy-mp-info';
    info.textContent = '?';
    info.setAttribute('aria-label', description);
    info.addEventListener('mouseenter', () => showModelPickerTooltip(info, description, theme));
    info.addEventListener('mouseleave', hideModelPickerTooltip);
    return info;
  }

  function closeModelPickerFlyout() {
    clearFlyoutCloseTimer();
    hideModelPickerTooltip();
    modelPickerFlyoutOpen = false;
    modelPickerFlyoutAnchorEl = null;
    if (modelPickerFlyoutEl) {
      try { modelPickerFlyoutEl.remove(); } catch { /* ignore */ }
      modelPickerFlyoutEl = null;
    }
  }

  function scheduleCloseFlyout() {
    clearFlyoutCloseTimer();
    modelPickerFlyoutCloseTimer = window.setTimeout(() => {
      modelPickerFlyoutCloseTimer = null;
      closeModelPickerFlyout();
    }, 140);
  }

  function positionModelPickerFlyout() {
    if (!modelPickerFlyoutEl || !modelPickerPopupEl || !modelPickerPopupEl.isConnected) return;
    try {
      const mRect = modelPickerPopupEl.getBoundingClientRect();
      const aRect = (modelPickerFlyoutAnchorEl && modelPickerFlyoutAnchorEl.isConnected)
        ? modelPickerFlyoutAnchorEl.getBoundingClientRect()
        : mRect;
      const fRect = modelPickerFlyoutEl.getBoundingClientRect();
      const flyW = fRect.width || 260;
      const flyH = fRect.height || 180;
      const winW = window.innerWidth || 1280;
      const winH = window.innerHeight || 800;

      let x = Math.round(mRect.right + 6);
      if (x + flyW > winW - 8) {
        x = Math.max(8, Math.round(mRect.left - flyW - 6));
      }
      let y = Math.round(aRect.top - 6);
      if (y + flyH > winH - 8) {
        y = Math.max(8, winH - flyH - 8);
      }
      modelPickerFlyoutEl.style.left = `${x}px`;
      modelPickerFlyoutEl.style.top = `${Math.max(8, y)}px`;
    } catch {
      // ignore
    }
  }

  function positionModelPickerPopup() {
    if (!modelPickerPopupEl || !modelPickerTriggerEl || !modelPickerTriggerEl.isConnected) return;
    try {
      const aRect = modelPickerTriggerEl.getBoundingClientRect();
      const pRect = modelPickerPopupEl.getBoundingClientRect();
      const popW = pRect.width || 312;
      const popH = pRect.height || 300;
      const winW = window.innerWidth || 1280;
      const winH = window.innerHeight || 800;

      const x = Math.max(8, Math.min(winW - popW - 8, Math.round(aRect.left)));
      let y = Math.round(aRect.top - popH - 8);
      if (y < 8) {
        y = Math.min(winH - popH - 8, Math.round(aRect.bottom + 8));
      }
      modelPickerPopupEl.style.left = `${x}px`;
      modelPickerPopupEl.style.top = `${Math.max(8, y)}px`;
      if (modelPickerFlyoutEl && modelPickerFlyoutEl.isConnected) {
        positionModelPickerFlyout();
      }
    } catch {
      // ignore
    }
  }

  function closeModelPicker() {
    hideModelPickerTooltip();
    closeModelPickerFlyout();
    if (modelPickerPopupEl) {
      try { modelPickerPopupEl.remove(); } catch { /* ignore */ }
      modelPickerPopupEl = null;
    }
    modelPickerTriggerEl = null;
    modelPickerCtx = null;
    optimisticSelectedOption = null;
    optimisticOrchPickModel = undefined;
  }

  function applySelectedModelOption(option, variantMeta) {
    if (!option || option.disabled) return;
    const ctx = getModelSelectorContext(modelPickerTriggerEl) || modelPickerCtx;
    if (!ctx || typeof ctx.setSelectedModel !== 'function') return;

    if (variantMeta && variantMeta.effortLabel) {
      preferredEffortLabel = variantMeta.effortLabel;
      preferredEffortRank = variantMeta.effortRank;
    }
    optimisticSelectedOption = option;
    optimisticOrchPickModel = undefined;
    try {
      ctx.setSelectedModel(option);
    } catch {
      // ignore
    }
    const triggerRef = modelPickerTriggerEl;
    if (triggerRef) {
      syncTriggerEffortBadge(triggerRef);
      window.setTimeout(() => {
        optimisticSelectedOption = null;
        syncTriggerEffortBadge(triggerRef);
        notifyDaemonIfNeeded();
      }, 60);
    }
  }

  function applyOrchestratorPlanner(orchOption, plannerModelValue, variantMeta) {
    if (!orchOption) return;
    const ctx = getModelSelectorContext(modelPickerTriggerEl) || modelPickerCtx;
    if (!ctx || typeof ctx.setSelectedModel !== 'function') return;

    if (variantMeta && variantMeta.effortLabel) {
      preferredEffortLabel = variantMeta.effortLabel;
      preferredEffortRank = variantMeta.effortRank;
    }
    optimisticSelectedOption = orchOption;
    optimisticOrchPickModel = plannerModelValue;
    try {
      if (ctx.orchestratorPick && typeof ctx.orchestratorPick.select === 'function') {
        ctx.orchestratorPick.select(plannerModelValue);
      }
      ctx.setSelectedModel(orchOption);
    } catch {
      // ignore
    }
    const triggerRef = modelPickerTriggerEl;
    if (triggerRef) {
      syncTriggerEffortBadge(triggerRef);
      window.setTimeout(() => {
        optimisticSelectedOption = null;
        optimisticOrchPickModel = undefined;
        syncTriggerEffortBadge(triggerRef);
        notifyDaemonIfNeeded();
      }, 75);
    }
  }

  function updateEffortSliderDOM(effortBox, grp, curIdx) {
    const maxIdx = grp.variants.length - 1;
    const clampedIdx = Math.max(0, Math.min(maxIdx, curIdx));
    const variant = grp.variants[clampedIdx];
    const ratio = maxIdx > 0 ? clampedIdx / maxIdx : 1;
    const tier = computeEffortTier(clampedIdx, grp.variants.length) || '2';

    const valEl = effortBox.querySelector('.agy-mp-effort-val');
    if (valEl) {
      valEl.textContent = variant.effortLabel || '';
      valEl.setAttribute('data-tier', tier);
    }

    const fillEl = effortBox.querySelector('.agy-mp-slider-fill');
    if (fillEl) {
      fillEl.style.width = `calc(28px + ${ratio} * (100% - 28px))`;
      fillEl.style.opacity = String(0.34 + ratio * 0.66);
    }

    const thumbEl = effortBox.querySelector('.agy-mp-slider-thumb');
    if (thumbEl) {
      thumbEl.style.left = `calc(14px + ${ratio} * (100% - 28px))`;
    }

    const stopsEl = effortBox.querySelector('.agy-mp-slider-stops');
    if (stopsEl) {
      stopsEl.textContent = '';
      for (let i = 0; i <= maxIdx; i++) {
        if (i === clampedIdx) continue;
        const st = doc.createElement('span');
        st.className = 'agy-mp-slider-stop';
        st.style.left = `${(i / maxIdx) * 100}%`;
        stopsEl.appendChild(st);
      }
    }

    const inputEl = effortBox.querySelector('.agy-mp-slider-input');
    if (inputEl && Number(inputEl.value) !== clampedIdx) {
      inputEl.value = String(clampedIdx);
    }

    const ticks = effortBox.querySelectorAll('.agy-mp-tick');
    ticks.forEach((t, idx) => {
      if (idx === clampedIdx) t.classList.add('is-active');
      else t.classList.remove('is-active');
    });
  }

  function makeCheckSvg() {
    const chk = svgEl('svg', {
      width: '14',
      height: '14',
      viewBox: '0 0 16 16',
      fill: 'none',
      stroke: 'currentColor',
      'stroke-width': '2.2',
      'stroke-linecap': 'round',
      'stroke-linejoin': 'round',
      'aria-hidden': 'true',
    });
    chk.appendChild(svgEl('path', { d: 'M3.5 8.5l3 3 6-6.5' }));
    return chk;
  }

  function makeChevronRightSvg() {
    const svg = svgEl('svg', {
      width: '14',
      height: '14',
      viewBox: '0 0 16 16',
      fill: 'none',
      stroke: 'currentColor',
      'stroke-width': '1.8',
      'stroke-linecap': 'round',
      'stroke-linejoin': 'round',
      'aria-hidden': 'true',
    });
    svg.appendChild(svgEl('path', { d: 'M6 3.5L10.5 8 6 12.5' }));
    return svg;
  }

  function openOrchestratorFlyout(orchGrp, anchorRowEl, isOrchSelected, theme) {
    clearFlyoutCloseTimer();
    modelPickerFlyoutOpen = true;
    modelPickerFlyoutAnchorEl = anchorRowEl;

    if (!modelPickerFlyoutEl || !modelPickerFlyoutEl.isConnected) {
      modelPickerFlyoutEl = doc.createElement('div');
      modelPickerFlyoutEl.id = 'agy-model-picker-flyout';
      modelPickerFlyoutEl.setAttribute('role', 'menu');
      modelPickerFlyoutEl.setAttribute('aria-label', 'Orchestrator Planner selector');
      modelPickerFlyoutEl.setAttribute('data-agy-own', '1');
      modelPickerFlyoutEl.addEventListener('mouseenter', clearFlyoutCloseTimer);
      modelPickerFlyoutEl.addEventListener('mouseleave', scheduleCloseFlyout);
      doc.body.appendChild(modelPickerFlyoutEl);
    }

    modelPickerFlyoutEl.setAttribute('data-agy-theme', theme);
    modelPickerFlyoutEl.textContent = '';

    const head = doc.createElement('div');
    head.className = 'agy-mp-header';
    const ht = doc.createElement('span');
    ht.textContent = 'Planner model';
    head.appendChild(ht);
    modelPickerFlyoutEl.appendChild(head);

    const listEl = doc.createElement('div');
    listEl.className = 'agy-mp-list';

    orchGrp.planners.forEach((pl, pIdx) => {
      const isAct = isOrchSelected && pIdx === orchGrp.selectedPlannerIdx;
      const row = doc.createElement('button');
      row.type = 'button';
      row.className = isAct
        ? 'agy-mp-row is-active'
        : pl.disabled
          ? 'agy-mp-row is-disabled'
          : 'agy-mp-row';
      if (pl.disabled) row.setAttribute('aria-disabled', 'true');

      const left = doc.createElement('span');
      left.className = 'agy-mp-row-left';

      if (pl.iconUri) {
        const img = doc.createElement('img');
        img.className = 'agy-mp-icon';
        img.src = pl.iconUri;
        img.alt = '';
        img.setAttribute('aria-hidden', 'true');
        img.setAttribute('draggable', 'false');
        img.setAttribute('referrerpolicy', 'no-referrer');
        left.appendChild(img);
      }

      const titleLine = doc.createElement('span');
      titleLine.className = 'agy-mp-title-line';
      const nameEl = doc.createElement('span');
      nameEl.className = 'agy-mp-name';
      nameEl.textContent = pl.name;
      titleLine.appendChild(nameEl);
      if (pl.tagDescription) {
        titleLine.appendChild(makeInfoBadge(pl.tagDescription, theme));
      }
      left.appendChild(titleLine);
      row.appendChild(left);

      const checkWrap = doc.createElement('span');
      checkWrap.className = 'agy-mp-check';
      if (isAct) checkWrap.appendChild(makeCheckSvg());
      row.appendChild(checkWrap);

      row.addEventListener('click', (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        if (pl.disabled) return;
        const targetVar = pickBestVariant(pl, preferredEffortRank, preferredEffortLabel);
        if (!targetVar) return;
        applyOrchestratorPlanner(orchGrp.orchOption, targetVar.option.value, targetVar);
        renderModelPickerPopup();
      });

      listEl.appendChild(row);
    });

    modelPickerFlyoutEl.appendChild(listEl);
    positionModelPickerFlyout();
  }

  function renderModelPickerPopup() {
    if (!modelPickerPopupEl || !modelPickerTriggerEl || !modelPickerTriggerEl.isConnected) {
      closeModelPicker();
      return;
    }
    const ctx = getModelSelectorContext(modelPickerTriggerEl) || modelPickerCtx;
    if (!ctx) {
      closeModelPicker();
      return;
    }
    modelPickerCtx = ctx;

    const activeSel = optimisticSelectedOption || ctx.selectedModel;
    const activePick = optimisticOrchPickModel !== undefined ? optimisticOrchPickModel : ctx.orchestratorPick?.model;
    const { groups, selectedGroupIdx, effortTarget } = buildPickerState(ctx, activeSel, activePick);
    if (groups.length === 0) {
      closeModelPicker();
      return;
    }

    if (effortTarget && effortTarget.group) {
      const curVar = effortTarget.group.variants[effortTarget.variantIdx];
      if (curVar && curVar.effortLabel && preferredEffortRank === null) {
        preferredEffortLabel = curVar.effortLabel;
        preferredEffortRank = curVar.effortRank;
      }
    }

    const theme = detectTheme(modelPickerTriggerEl);
    modelPickerPopupEl.setAttribute('data-agy-theme', theme);
    modelPickerPopupEl.textContent = '';

    const header = doc.createElement('div');
    header.className = 'agy-mp-header';
    const hTitle = doc.createElement('span');
    hTitle.textContent = 'Model';
    const hKbd = doc.createElement('span');
    hKbd.className = 'agy-mp-kbd';
    hKbd.textContent = 'Ctrl+/';
    header.appendChild(hTitle);
    header.appendChild(hKbd);
    modelPickerPopupEl.appendChild(header);

    const listEl = doc.createElement('div');
    listEl.className = 'agy-mp-list';

    let orchRowEl = null;
    let orchGrpRef = null;
    let isOrchSelected = false;

    for (let gi = 0; gi < groups.length; gi++) {
      const grp = groups[gi];
      const isSelected = gi === selectedGroupIdx;

      const row = doc.createElement('button');
      row.type = 'button';
      row.className = isSelected
        ? 'agy-mp-row is-active'
        : grp.disabled
          ? 'agy-mp-row is-disabled'
          : 'agy-mp-row';
      if (grp.disabled) row.setAttribute('aria-disabled', 'true');

      const left = doc.createElement('span');
      left.className = 'agy-mp-row-left';

      if (grp.iconUri) {
        const img = doc.createElement('img');
        img.className = 'agy-mp-icon';
        img.src = grp.iconUri;
        img.alt = '';
        img.setAttribute('aria-hidden', 'true');
        img.setAttribute('draggable', 'false');
        img.setAttribute('referrerpolicy', 'no-referrer');
        left.appendChild(img);
      }

      const titleLine = doc.createElement('span');
      titleLine.className = 'agy-mp-title-line';
      const nameEl = doc.createElement('span');
      nameEl.className = 'agy-mp-name';
      nameEl.textContent = grp.name;
      titleLine.appendChild(nameEl);

      if (grp.tagDescription) {
        titleLine.appendChild(makeInfoBadge(grp.tagDescription, theme));
      }

      let badgeText = grp.tagTitle;
      if (grp.isOrchestrator && isSelected) {
        const activePl = grp.planners[grp.selectedPlannerIdx];
        if (activePl) {
          badgeText = activePl.name.replace(/^Gemini\s+\d+(?:\.\d+)?\s+/i, '');
        }
      }
      if (badgeText) {
        const tag = doc.createElement('span');
        tag.className = 'agy-mp-tag';
        tag.textContent = badgeText;
        titleLine.appendChild(tag);
      }

      left.appendChild(titleLine);
      row.appendChild(left);

      const rightWrap = doc.createElement('span');
      rightWrap.className = 'agy-mp-row-right';
      if (isSelected) {
        const checkWrap = doc.createElement('span');
        checkWrap.className = 'agy-mp-check';
        checkWrap.appendChild(makeCheckSvg());
        rightWrap.appendChild(checkWrap);
      }
      if (grp.isOrchestrator) {
        const chev = doc.createElement('span');
        chev.className = 'agy-mp-chevron';
        chev.appendChild(makeChevronRightSvg());
        rightWrap.appendChild(chev);
        orchRowEl = row;
        orchGrpRef = grp;
        isOrchSelected = isSelected;
      }
      row.appendChild(rightWrap);

      if (grp.isOrchestrator) {
        row.addEventListener('mouseenter', () => {
          openOrchestratorFlyout(grp, row, isSelected, theme);
        });
        row.addEventListener('mouseleave', () => {
          scheduleCloseFlyout();
        });
        row.addEventListener('click', (ev) => {
          ev.preventDefault();
          ev.stopPropagation();
          if (modelPickerFlyoutOpen && modelPickerFlyoutEl && modelPickerFlyoutEl.isConnected) {
            closeModelPickerFlyout();
          } else {
            openOrchestratorFlyout(grp, row, isSelected, theme);
          }
        });
      } else {
        row.addEventListener('mouseenter', () => {
          if (modelPickerFlyoutOpen) scheduleCloseFlyout();
        });
        row.addEventListener('click', (ev) => {
          ev.preventDefault();
          ev.stopPropagation();
          if (grp.disabled) return;
          closeModelPickerFlyout();
          if (isSelected) return;
          const targetVariant = pickBestVariant(grp, preferredEffortRank, preferredEffortLabel);
          if (!targetVariant) return;
          applySelectedModelOption(targetVariant.option, targetVariant);
          renderModelPickerPopup();
        });
      }

      listEl.appendChild(row);
    }
    modelPickerPopupEl.appendChild(listEl);

    // Unified Effort slider at bottom (works for BOTH normal models AND Orchestrator planners!)
    if (effortTarget && effortTarget.group && effortTarget.group.hasEffortSlider) {
      const targetGrp = effortTarget.group;
      const targetIdx = effortTarget.variantIdx;
      const effortBox = doc.createElement('div');
      effortBox.className = 'agy-mp-effort';

      const head = doc.createElement('div');
      head.className = 'agy-mp-effort-head';

      const title = doc.createElement('div');
      title.className = 'agy-mp-effort-title';
      const lbl = doc.createElement('span');
      lbl.className = 'agy-mp-effort-label';
      lbl.textContent = 'Effort';
      const val = doc.createElement('span');
      val.className = 'agy-mp-effort-val';
      title.appendChild(lbl);
      title.appendChild(val);

      const help = doc.createElement('span');
      help.className = 'agy-mp-effort-help';
      help.textContent = '?';
      const effortHelpText = targetGrp.tagDescription
        ? `${targetGrp.tagDescription} — Slide left for faster replies, right for deeper reasoning.`
        : 'Slide left for faster replies, right for deeper reasoning.';
      help.setAttribute('aria-label', effortHelpText);
      help.addEventListener('mouseenter', () => showModelPickerTooltip(help, effortHelpText, theme));
      help.addEventListener('mouseleave', hideModelPickerTooltip);

      head.appendChild(title);
      head.appendChild(help);
      effortBox.appendChild(head);

      const ends = doc.createElement('div');
      ends.className = 'agy-mp-ends';
      const faster = doc.createElement('span');
      faster.textContent = 'Faster';
      const smarter = doc.createElement('span');
      smarter.textContent = 'Smarter';
      ends.appendChild(faster);
      ends.appendChild(smarter);
      effortBox.appendChild(ends);

      const slider = doc.createElement('div');
      slider.className = 'agy-mp-slider';

      const fill = doc.createElement('div');
      fill.className = 'agy-mp-slider-fill';
      const matrix = doc.createElement('div');
      matrix.className = 'agy-mp-slider-matrix';
      fill.appendChild(matrix);
      slider.appendChild(fill);

      const stops = doc.createElement('div');
      stops.className = 'agy-mp-slider-stops';
      slider.appendChild(stops);

      const thumb = doc.createElement('div');
      thumb.className = 'agy-mp-slider-thumb';
      slider.appendChild(thumb);

      const commitEffortVariant = (nextVar) => {
        if (effortTarget.mode === 'orchestrator-planner') {
          applyOrchestratorPlanner(effortTarget.orchOption, nextVar.option.value, nextVar);
        } else {
          applySelectedModelOption(nextVar.option, nextVar);
        }
      };

      const maxIdx = targetGrp.variants.length - 1;
      const input = doc.createElement('input');
      input.type = 'range';
      input.min = '0';
      input.max = String(maxIdx);
      input.step = '1';
      input.value = String(Math.max(0, targetIdx));
      input.className = 'agy-mp-slider-input';
      input.setAttribute('aria-label', 'Effort');
      input.addEventListener('input', (ev) => {
        const nextIdx = Number(ev.target.value);
        const nextVar = targetGrp.variants[nextIdx];
        if (!nextVar || nextVar.option?.disabled) return;
        updateEffortSliderDOM(effortBox, targetGrp, nextIdx);
        commitEffortVariant(nextVar);
      });
      slider.appendChild(input);
      effortBox.appendChild(slider);

      const ticks = doc.createElement('div');
      ticks.className = 'agy-mp-ticks';
      targetGrp.variants.forEach((v, idx) => {
        const tb = doc.createElement('button');
        tb.type = 'button';
        tb.className = 'agy-mp-tick';
        tb.textContent = v.effortLabel || '';
        if (v.option?.disabled) tb.disabled = true;
        tb.addEventListener('click', (ev) => {
          ev.preventDefault();
          ev.stopPropagation();
          if (v.option?.disabled) return;
          updateEffortSliderDOM(effortBox, targetGrp, idx);
          commitEffortVariant(v);
        });
        ticks.appendChild(tb);
      });
      effortBox.appendChild(ticks);

      updateEffortSliderDOM(effortBox, targetGrp, Math.max(0, targetIdx));
      modelPickerPopupEl.appendChild(effortBox);
    }

    positionModelPickerPopup();

    // Keep Orchestrator flyout synced if it was open
    if (modelPickerFlyoutOpen && orchGrpRef && orchRowEl) {
      openOrchestratorFlyout(orchGrpRef, orchRowEl, isOrchSelected, theme);
    } else if (!orchGrpRef) {
      closeModelPickerFlyout();
    }
  }

  function openModelPicker(triggerBtn) {
    if (!modelPickerEnabled || !triggerBtn || !triggerBtn.isConnected) return false;
    const ctx = getModelSelectorContext(triggerBtn);
    if (!ctx) return false;

    closeNativeContextPanelIfOpen();
    closeModelPickerFlyout();
    if (ctx.open && typeof ctx.setIsOpen === 'function') {
      try { ctx.setIsOpen(false); } catch { /* ignore */ }
    }
    if (typeof ctx.refreshModels === 'function') {
      try { ctx.refreshModels(); } catch { /* ignore */ }
    }

    modelPickerTriggerEl = triggerBtn;
    modelPickerCtx = ctx;
    optimisticSelectedOption = null;
    optimisticOrchPickModel = undefined;

    if (!modelPickerPopupEl || !modelPickerPopupEl.isConnected) {
      modelPickerPopupEl = doc.createElement('div');
      modelPickerPopupEl.id = 'agy-model-picker-popup';
      modelPickerPopupEl.setAttribute('role', 'dialog');
      modelPickerPopupEl.setAttribute('aria-label', 'Model and Effort selector');
      modelPickerPopupEl.setAttribute('data-agy-own', '1');
      doc.body.appendChild(modelPickerPopupEl);
    }

    renderModelPickerPopup();
    if (typeof window.requestAnimationFrame === 'function') {
      window.requestAnimationFrame(positionModelPickerPopup);
    }
    return true;
  }

  function findActiveComposerModelTrigger() {
    const activeEl = doc.activeElement;
    if (activeEl && !isInsideSettings(activeEl)) {
      const sideScope =
        findAncestorByTestId(activeEl, 'side-question-tab-composer') ||
        findAncestorByTestId(activeEl, 'side-question-tab-content');
      if (sideScope) {
        const sideTrigger = findDescendantByTestId(sideScope, 'model-selector-trigger');
        if (sideTrigger && sideTrigger.isConnected && getModelSelectorContext(sideTrigger)) {
          return sideTrigger;
        }
      }
    }
    const mainSlot = slots.get('main');
    if (
      mainSlot?.modelBtn &&
      mainSlot.modelBtn.isConnected &&
      mainSlot.modelBtn.getAttribute('data-testid') === 'model-selector-trigger' &&
      getModelSelectorContext(mainSlot.modelBtn)
    ) {
      return mainSlot.modelBtn;
    }
    for (const btn of queryAllByTestId(doc.body, 'model-selector-trigger')) {
      if (!isInsideSettings(btn) && getModelSelectorContext(btn)) return btn;
    }
    return null;
  }

  function hijackNativeModelMenuIfOpen() {
    if (!modelPickerEnabled) return;
    for (const btn of queryAllByTestId(doc.body, 'model-selector-trigger')) {
      if (isInsideSettings(btn) || btn.getAttribute('aria-expanded') !== 'true') continue;
      const ctx = getModelSelectorContext(btn);
      if (!ctx) continue;
      if (typeof ctx.setIsOpen === 'function') {
        try { ctx.setIsOpen(false); } catch { /* ignore */ }
      }
      if (!modelPickerPopupEl || modelPickerTriggerEl !== btn) {
        openModelPicker(btn);
      }
      break;
    }
  }

  function findModelTriggerTarget(target) {
    if (!target || typeof target.closest !== 'function') return null;
    const btn = target.closest('[data-testid="model-selector-trigger"]');
    if (!btn || isInsideSettings(btn)) return null;
    return btn;
  }

  function onModelPickerPointerDownCapture(ev) {
    if (!modelPickerEnabled) return;
    if (modelPickerPopupEl && modelPickerPopupEl.isConnected) {
      const insidePopup = modelPickerPopupEl.contains(ev.target);
      const insideFlyout = Boolean(modelPickerFlyoutEl && modelPickerFlyoutEl.contains(ev.target));
      const onActiveTrigger = modelPickerTriggerEl && modelPickerTriggerEl.contains(ev.target);
      if (!insidePopup && !insideFlyout && !onActiveTrigger) {
        closeModelPicker();
      }
    }
    const trigger = findModelTriggerTarget(ev.target);
    if (!trigger) return;
    if (!getModelSelectorContext(trigger)) return;
    ev.preventDefault();
    ev.stopPropagation();
    if (typeof ev.stopImmediatePropagation === 'function') ev.stopImmediatePropagation();
  }

  function onModelPickerMouseDownCapture(ev) {
    if (!modelPickerEnabled) return;
    const trigger = findModelTriggerTarget(ev.target);
    if (!trigger) return;
    if (!getModelSelectorContext(trigger)) return;
    ev.preventDefault();
    ev.stopPropagation();
    if (typeof ev.stopImmediatePropagation === 'function') ev.stopImmediatePropagation();
  }

  function onModelPickerClickCapture(ev) {
    if (!modelPickerEnabled) return;
    const trigger = findModelTriggerTarget(ev.target);
    if (!trigger) return;
    if (!getModelSelectorContext(trigger)) return;
    ev.preventDefault();
    ev.stopPropagation();
    if (typeof ev.stopImmediatePropagation === 'function') ev.stopImmediatePropagation();
    if (modelPickerPopupEl && modelPickerTriggerEl === trigger) {
      closeModelPicker();
    } else {
      openModelPicker(trigger);
    }
  }

  function onModelPickerKeyDownCapture(ev) {
    if (!modelPickerEnabled) return;
    // Intercept Ctrl+/ (Linux/Win) and Cmd+/ (macOS) shortcut for toggleModelSelector
    if (
      (ev.ctrlKey || ev.metaKey) &&
      !ev.altKey &&
      !ev.shiftKey &&
      (ev.key === '/' || ev.code === 'Slash')
    ) {
      const trigger = findActiveComposerModelTrigger();
      if (trigger) {
        ev.preventDefault();
        ev.stopPropagation();
        if (typeof ev.stopImmediatePropagation === 'function') ev.stopImmediatePropagation();
        if (modelPickerPopupEl && modelPickerPopupEl.isConnected && modelPickerTriggerEl === trigger) {
          closeModelPicker();
        } else {
          openModelPicker(trigger);
        }
        return;
      }
    }
    if (ev.key === 'Escape' && modelPickerPopupEl && modelPickerPopupEl.isConnected) {
      ev.preventDefault();
      ev.stopPropagation();
      if (typeof ev.stopImmediatePropagation === 'function') ev.stopImmediatePropagation();
      const prevTrigger = modelPickerTriggerEl;
      closeModelPicker();
      try { prevTrigger?.focus?.(); } catch { /* ignore */ }
      return;
    }
    if (ev.key === 'Enter' || ev.key === ' ' || ev.key === 'ArrowDown' || ev.key === 'ArrowUp') {
      const trigger = findModelTriggerTarget(ev.target);
      if (!trigger || !getModelSelectorContext(trigger)) return;
      ev.preventDefault();
      ev.stopPropagation();
      if (typeof ev.stopImmediatePropagation === 'function') ev.stopImmediatePropagation();
      if (modelPickerPopupEl && modelPickerTriggerEl === trigger) {
        closeModelPicker();
      } else {
        openModelPicker(trigger);
      }
    }
  }

  function onModelPickerViewportChange() {
    if (modelPickerPopupEl && modelPickerPopupEl.isConnected) {
      positionModelPickerPopup();
    }
  }

  function bindModelPickerEvents() {
    if (modelPickerListenersBound) return;
    modelPickerListenersBound = true;
    doc.addEventListener('pointerdown', onModelPickerPointerDownCapture, true);
    doc.addEventListener('mousedown', onModelPickerMouseDownCapture, true);
    doc.addEventListener('click', onModelPickerClickCapture, true);
    window.addEventListener('keydown', onModelPickerKeyDownCapture, true);
    window.addEventListener('resize', onModelPickerViewportChange);
  }

  function unbindModelPickerEvents() {
    if (!modelPickerListenersBound) return;
    modelPickerListenersBound = false;
    doc.removeEventListener('pointerdown', onModelPickerPointerDownCapture, true);
    doc.removeEventListener('mousedown', onModelPickerMouseDownCapture, true);
    doc.removeEventListener('click', onModelPickerClickCapture, true);
    window.removeEventListener('keydown', onModelPickerKeyDownCapture, true);
    window.removeEventListener('resize', onModelPickerViewportChange);
  }

  /* ==========================================================================
     Fenced Code Block Input for Lexical Composers
     ========================================================================== */

  const FENCE_OPEN_RE = /^```([a-zA-Z0-9_+#.-]*)\s*$/;
  const FENCE_CLOSE_RE = /^```\s*$/;
  const INLINE_CODE_FIND_RE = /(^|[^`])(`[^`\n]+`)(?!`)/;

  function parseFenceOpen(line) {
    if (typeof line !== 'string') return null;
    const m = FENCE_OPEN_RE.exec(line);
    if (!m) return null;
    return { lang: m[1] || '' };
  }

  function isFenceClose(line) {
    return typeof line === 'string' && FENCE_CLOSE_RE.test(line);
  }

  function classifyCodeBlockParagraph(text) {
    if (typeof text !== 'string' || !text.startsWith('```')) {
      return { isCodeBlock: false, lang: '', isClosed: false, lines: typeof text === 'string' ? text.split('\n') : [''] };
    }
    const lines = text.split('\n');
    // A single-line "```lang" hasn't been opened into a block yet; wait until at least 2 lines exist.
    if (lines.length < 2) {
      return { isCodeBlock: false, lang: '', isClosed: false, lines };
    }
    const open = parseFenceOpen(lines[0]);
    if (!open) {
      return { isCodeBlock: false, lang: '', isClosed: false, lines };
    }
    const isClosed = isFenceClose(lines[lines.length - 1]);
    return { isCodeBlock: true, lang: open.lang, isClosed, lines };
  }

  function locateLineAtOffset(text, offset) {
    const safeText = typeof text === 'string' ? text : '';
    const clamped = Math.max(0, Math.min(Number.isFinite(offset) ? offset : 0, safeText.length));
    const before = safeText.slice(0, clamped);
    const lineIndex = before.split('\n').length - 1;
    const lineStart = before.lastIndexOf('\n') + 1;
    const nextNl = safeText.indexOf('\n', clamped);
    const lineEnd = nextNl === -1 ? safeText.length : nextNl;
    return {
      lineIndex,
      lineStart,
      lineEnd,
      col: clamped - lineStart,
      lineText: safeText.slice(lineStart, lineEnd),
    };
  }

  function computeCodeBlockAction(text, offset, opts = {}) {
    const {
      key = '',
      shiftKey = false,
      ctrlKey = false,
      metaKey = false,
      altKey = false,
      isComposing = false,
      menuOpen = false,
    } = opts;

    if (isComposing || menuOpen || ctrlKey || metaKey || altKey) {
      return { action: 'passthrough' };
    }
    const handledKeys =
      key === 'Enter' ||
      key === 'Tab' ||
      key === 'Backspace' ||
      key === 'Delete' ||
      key === 'ArrowLeft' ||
      key === 'ArrowUp' ||
      key === 'ArrowRight' ||
      key === 'ArrowDown';
    if (!handledKeys) {
      return { action: 'passthrough' };
    }

    const info = classifyCodeBlockParagraph(text);
    const loc = locateLineAtOffset(text, offset);

    if (info.isCodeBlock) {
      const lastBodyLine = info.isClosed ? Math.max(1, info.lines.length - 2) : info.lines.length - 1;
      const isCollapsed = opts.isCollapsed !== false;

      if (key === 'Enter') {
        if (shiftKey) {
          return { action: 'exit', needsClose: !info.isClosed };
        }
        // Manual closing fence on an unclosed block + Enter => close & exit
        if (!info.isClosed && loc.lineIndex > 0 && isFenceClose(loc.lineText)) {
          return { action: 'exit', needsClose: false };
        }
        // Caret on the closing ``` line of a closed block + Enter => exit cleanly
        if (info.isClosed && loc.lineIndex === info.lines.length - 1 && loc.col >= 3) {
          return { action: 'exit', needsClose: false };
        }
        return { action: 'newline' };
      }
      if (key === 'Tab') {
        return { action: shiftKey ? 'outdent' : 'indent', lineIndex: loc.lineIndex };
      }
      if (key === 'Backspace' && isCollapsed && !shiftKey) {
        if (loc.lineIndex === 0 || (loc.lineIndex === 1 && loc.col === 0)) {
          return { action: 'unwrap', isClosed: info.isClosed };
        }
        return { action: 'passthrough' };
      }
      if (key === 'Delete' && isCollapsed && !shiftKey && info.isClosed) {
        if (loc.lineIndex === lastBodyLine && loc.col >= loc.lineText.length) {
          return { action: 'block' };
        }
        if (loc.lineIndex > lastBodyLine) {
          return { action: 'block' };
        }
        return { action: 'passthrough' };
      }
      if (!shiftKey && isCollapsed) {
        if ((key === 'ArrowLeft' && loc.lineIndex === 1 && loc.col === 0) || (key === 'ArrowUp' && loc.lineIndex <= 1)) {
          return { action: 'escape-prev' };
        }
        if (
          info.isClosed &&
          ((key === 'ArrowRight' && loc.lineIndex === lastBodyLine && loc.col >= loc.lineText.length) ||
            (key === 'ArrowDown' && loc.lineIndex >= lastBodyLine))
        ) {
          return { action: 'escape-next' };
        }
      }
      return { action: 'passthrough' };
    }

    // Outside a code block: ``` or ```lang + Enter or Shift+Enter opens a code block
    if (key === 'Enter') {
      const open = parseFenceOpen(loc.lineText);
      if (open) {
        return {
          action: 'open',
          lang: open.lang,
          lineIndex: loc.lineIndex,
          splitBefore: loc.lineIndex > 0,
        };
      }
    }

    return { action: 'passthrough' };
  }

  function findUnclosedInlineTick(beforeCaret) {
    let openStart = -1;
    let i = 0;
    while (i < beforeCaret.length) {
      if (beforeCaret[i] === '`') {
        let j = i;
        while (j < beforeCaret.length && beforeCaret[j] === '`') j++;
        const runLen = j - i;
        if (runLen === 1) {
          if (openStart === -1) {
            openStart = i;
          } else {
            openStart = -1;
          }
        } else {
          openStart = -1;
        }
        i = j;
      } else {
        i += 1;
      }
    }
    return openStart;
  }

  function computeInlineCodeKeyAction(text, offset, opts = {}) {
    const {
      key = '',
      shiftKey = false,
      ctrlKey = false,
      metaKey = false,
      altKey = false,
      isComposing = false,
      menuOpen = false,
      isCollapsed = true,
    } = opts;

    if (isComposing || menuOpen || ctrlKey || metaKey || altKey || !isCollapsed) {
      return { action: 'passthrough' };
    }
    const isPrintableChar = typeof key === 'string' && key.length === 1 && key !== '`';
    if (key !== '`' && key !== 'ArrowRight' && key !== 'ArrowLeft' && !isPrintableChar) {
      return { action: 'passthrough' };
    }
    if ((key === '`' || key === 'ArrowRight' || key === 'ArrowLeft') && shiftKey) {
      return { action: 'passthrough' };
    }
    if (classifyCodeBlockParagraph(text).isCodeBlock) {
      return { action: 'passthrough' };
    }

    const loc = locateLineAtOffset(text, offset);

    if (key === '`') {
      const beforeCaret = loc.lineText.slice(0, loc.col);
      const afterCaret = loc.lineText.slice(loc.col);
      if (afterCaret.startsWith('`')) {
        return { action: 'passthrough' };
      }
      const openStart = findUnclosedInlineTick(beforeCaret);
      if (openStart !== -1 && openStart < beforeCaret.length - 1) {
        if (afterCaret.startsWith(' ')) {
          return { action: 'close-inline', insertText: '`', moveRight: 1 };
        }
        return { action: 'close-inline', insertText: '` ', moveRight: 0 };
      }
      return { action: 'passthrough' };
    }

    if (isPrintableChar) {
      const beforeCaret = loc.lineText.slice(0, loc.col);
      const afterCaret = loc.lineText.slice(loc.col);
      if (
        beforeCaret.length > 0 &&
        afterCaret.length >= 1 &&
        afterCaret[0] === '`' &&
        afterCaret[1] !== '`' &&
        afterCaret[1] !== ' '
      ) {
        const openStart = findUnclosedInlineTick(beforeCaret);
        if (openStart === beforeCaret.length - 1) {
          return { action: 'type-in-empty-inline', char: key };
        }
      }
      return { action: 'passthrough' };
    }

    if (key === 'ArrowRight' || key === 'ArrowLeft') {
      const line = loc.lineText;
      let scan = 0;
      while (scan < line.length) {
        const m = INLINE_CODE_FIND_RE.exec(line.slice(scan));
        if (!m) break;
        const start = scan + m.index + m[1].length;
        const end = start + m[2].length;
        if (key === 'ArrowRight' && loc.col === end - 1) {
          const hasTrailingSpace = line[end] === ' ';
          return { action: 'exit-inline-right', steps: hasTrailingSpace ? 2 : 1 };
        }
        if (key === 'ArrowLeft' && line[end] === ' ' && loc.col === end + 1) {
          return { action: 'enter-inline-left', steps: 2 };
        }
        scan = end;
      }
    }

    return { action: 'passthrough' };
  }

  function selectParagraphRange(pNode, startOffset, endOffset) {
    if (!pNode || typeof pNode.getChildren !== 'function') return false;
    const children = pNode.getChildren();
    let acc = 0;
    for (let i = 0; i < children.length; i++) {
      const child = children[i];
      const len = child.getTextContent().length;
      if (child.getType?.() === 'text' && startOffset >= acc && endOffset <= acc + len) {
        if (typeof child.select === 'function') {
          child.select(startOffset - acc, endOffset - acc);
          return true;
        }
      }
      acc += len;
    }
    return false;
  }

  function selectParagraphOffset(pNode, targetOffset) {
    if (!pNode || typeof pNode.getChildren !== 'function') return false;
    const children = pNode.getChildren();
    let acc = 0;
    for (let i = 0; i < children.length; i++) {
      const child = children[i];
      const len = child.getTextContent().length;
      if (child.getType?.() === 'text' && targetOffset >= acc && targetOffset <= acc + len) {
        const local = targetOffset - acc;
        if (typeof child.select === 'function') {
          child.select(local, local);
          return true;
        }
      }
      if (targetOffset === acc && typeof pNode.select === 'function') {
        pNode.select(i, i);
        return true;
      }
      acc += len;
    }
    if (typeof pNode.selectEnd === 'function') {
      pNode.selectEnd();
      return true;
    }
    return false;
  }

  function findLexicalCommand(editor, typeName) {
    if (!editor || !editor._commands || typeof editor._commands.keys !== 'function') return null;
    for (const cmd of editor._commands.keys()) {
      if (cmd && cmd.type === typeName) return cmd;
    }
    return null;
  }

  function getActiveLexicalState(editor) {
    return editor?._pendingEditorState || editor?.getEditorState?.() || null;
  }

  function createLexicalNode(editor, type, json) {
    const reg = editor?._nodes?.get?.(type);
    if (!reg || !reg.klass || typeof reg.klass.importJSON !== 'function') return null;
    return reg.klass.importJSON(json);
  }

  function createParagraphNode(editor) {
    return createLexicalNode(editor, 'paragraph', {
      type: 'paragraph',
      format: '',
      indent: 0,
      direction: null,
      version: 1,
    });
  }

  function createTextNode(editor, text) {
    return createLexicalNode(editor, 'text', {
      type: 'text',
      text: String(text),
      format: 0,
      style: '',
      mode: 'normal',
      detail: 0,
      version: 1,
    });
  }

  function createLineBreakNode(editor) {
    return createLexicalNode(editor, 'linebreak', {
      type: 'linebreak',
      version: 1,
    });
  }

  function resolvePointNode(state, point) {
    if (!point) return null;
    if (typeof point.getNode === 'function') {
      try {
        return point.getNode();
      } catch {
        // fallback to _nodeMap
      }
    }
    return state?._nodeMap?.get?.(point.key) || null;
  }

  function findTopLevelParagraph(node) {
    let cur = node;
    while (cur) {
      const parent = typeof cur.getParent === 'function' ? cur.getParent() : null;
      if (!parent) return null;
      if (typeof parent.getType === 'function' && parent.getType() === 'root') {
        return typeof cur.getType === 'function' && cur.getType() === 'paragraph' ? cur : null;
      }
      cur = parent;
    }
    return null;
  }

  function computeOffsetInParagraph(pNode, anchorNode, anchorType, anchorOffset) {
    if (!pNode || typeof pNode.getChildren !== 'function') return 0;
    const children = pNode.getChildren();
    if (anchorNode === pNode && anchorType === 'element') {
      let off = 0;
      const limit = Math.min(anchorOffset, children.length);
      for (let i = 0; i < limit; i++) {
        off += children[i].getTextContent().length;
      }
      return off;
    }

    let off = 0;
    const walk = (nodes) => {
      for (const child of nodes) {
        if (child === anchorNode) {
          if (anchorType === 'text') {
            off += anchorOffset;
          } else if (typeof child.getChildren === 'function') {
            const sub = child.getChildren();
            const lim = Math.min(anchorOffset, sub.length);
            for (let j = 0; j < lim; j++) off += sub[j].getTextContent().length;
          }
          return true;
        }
        if (typeof child.getChildren === 'function') {
          if (walk(child.getChildren())) return true;
        } else {
          off += child.getTextContent().length;
        }
      }
      return false;
    };
    walk(children);
    return off;
  }

  function getActiveParagraphContext(editor) {
    const state = getActiveLexicalState(editor);
    const sel = state?._selection;
    if (!sel || !sel.anchor || !sel.focus) return null;
    const anchorNode = resolvePointNode(state, sel.anchor);
    if (!anchorNode) return null;
    const pNode = findTopLevelParagraph(anchorNode);
    if (!pNode) return null;
    const text = pNode.getTextContent();
    const offset = computeOffsetInParagraph(pNode, anchorNode, sel.anchor.type, sel.anchor.offset);
    return { state, sel, pNode, text, offset };
  }

  function splitChildrenByLines(pNode) {
    const groups = [[]];
    for (const child of pNode.getChildren()) {
      if (typeof child.getType === 'function' && child.getType() === 'linebreak') {
        groups.push([]);
      } else {
        groups[groups.length - 1].push(child);
      }
    }
    return groups;
  }

  function execOpenCodeBlock(editor, pNode, lang, splitBefore, lineIndex) {
    const openText = '```' + (lang || '');
    const openNode = createTextNode(editor, openText);
    const br1 = createLineBreakNode(editor);
    const br2 = createLineBreakNode(editor);
    const closeNode = createTextNode(editor, '```');
    if (!openNode || !br1 || !br2 || !closeNode) return false;

    const lineGroups = splitChildrenByLines(pNode);
    const trailingGroups = lineGroups.slice(lineIndex + 1);
    const trailingSet = new Set();
    let hasTrailing = false;
    for (const grp of trailingGroups) {
      for (const n of grp) {
        trailingSet.add(n);
        hasTrailing = true;
      }
    }

    if (splitBefore && lineIndex > 0) {
      const beforeP = createParagraphNode(editor);
      if (beforeP) {
        const beforeGroups = lineGroups.slice(0, lineIndex);
        for (let g = 0; g < beforeGroups.length; g++) {
          if (g > 0) {
            const br = createLineBreakNode(editor);
            if (br) beforeP.append(br);
          }
          for (const node of beforeGroups[g]) {
            beforeP.append(node);
          }
        }
        pNode.insertBefore(beforeP);
      }
    }

    // Remove remaining non-trailing nodes (fence line + old linebreaks) without destroying moved trailing nodes
    for (const child of [...pNode.getChildren()]) {
      if (!trailingSet.has(child)) {
        child.remove();
      }
    }

    if (hasTrailing) {
      // Insert opening fence + blank inner line before the existing trailing content
      const firstTrailing = pNode.getFirstChild();
      const extraBr = createLineBreakNode(editor);
      if (firstTrailing && typeof firstTrailing.insertBefore === 'function') {
        firstTrailing.insertBefore(openNode);
        firstTrailing.insertBefore(br1);
        if (extraBr) firstTrailing.insertBefore(extraBr);
      } else {
        pNode.append(openNode);
        pNode.append(br1);
      }
      // Restore linebreaks between multiple trailing groups if any
      for (let g = 1; g < trailingGroups.length; g++) {
        const firstInGroup = trailingGroups[g][0];
        const tbr = createLineBreakNode(editor);
        if (firstInGroup && tbr && typeof firstInGroup.insertBefore === 'function') {
          firstInGroup.insertBefore(tbr);
        }
      }
      if (!classifyCodeBlockParagraph(pNode.getTextContent()).isClosed) {
        pNode.append(br2);
        pNode.append(closeNode);
      }
    } else {
      pNode.append(openNode);
      pNode.append(br1);
      pNode.append(br2);
      pNode.append(closeNode);
    }

    // Place collapsed caret on the empty inner line (right after br1)
    if (typeof pNode.select === 'function') {
      pNode.select(2, 2);
    }
    return true;
  }

  function execExitCodeBlock(editor, pNode, needsClose) {
    if (needsClose) {
      const closeNode = createTextNode(editor, '```');
      if (closeNode) {
        const children = pNode.getChildren();
        const lastChild = children.length > 0 ? children[children.length - 1] : null;
        const alreadyEndsWithBreak = Boolean(
          lastChild && typeof lastChild.getType === 'function' && lastChild.getType() === 'linebreak',
        );
        if (!alreadyEndsWithBreak) {
          const br = createLineBreakNode(editor);
          if (br) pNode.append(br);
        }
        pNode.append(closeNode);
      }
    }

    const next = typeof pNode.getNextSibling === 'function' ? pNode.getNextSibling() : null;
    if (
      next &&
      typeof next.getType === 'function' &&
      next.getType() === 'paragraph' &&
      next.getTextContent() === ''
    ) {
      if (typeof next.selectStart === 'function') {
        next.selectStart();
        return true;
      }
    }

    const newP = createParagraphNode(editor);
    if (!newP) return false;
    pNode.insertAfter(newP);
    if (typeof newP.selectStart === 'function') {
      newP.selectStart();
    } else if (typeof newP.select === 'function') {
      newP.select(0, 0);
    }
    return true;
  }

  function execOutdentLineInCodeBlock(pNode, lineIndex, sel) {
    const lineGroups = splitChildrenByLines(pNode);
    const group = lineGroups[lineIndex];
    if (!group || group.length === 0) return false;
    const first = group[0];
    if (!first || typeof first.getType !== 'function') return false;
    const firstType = first.getType();
    const firstKey = typeof first.getKey === 'function' ? first.getKey() : null;
    const allChildren = pNode.getChildren();
    const firstElemIdx = allChildren.indexOf(first);

    if (firstType === 'tab') {
      const anchorOnFirst = Boolean(firstKey && sel?.anchor?.key === firstKey);
      const focusOnFirst = Boolean(firstKey && sel?.focus?.key === firstKey);
      first.remove();
      if ((anchorOnFirst || focusOnFirst) && firstElemIdx >= 0 && typeof pNode.select === 'function') {
        pNode.select(firstElemIdx, firstElemIdx);
      }
      return true;
    }

    if (firstType !== 'text') return false;
    const raw = first.getTextContent();
    let removeCount = 0;
    if (raw.startsWith('  ')) removeCount = 2;
    else if (raw.startsWith(' ') || raw.startsWith('\t')) removeCount = 1;
    if (removeCount === 0) return false;

    const anchorOnFirst = Boolean(firstKey && sel?.anchor?.key === firstKey && sel?.anchor?.type === 'text');
    const focusOnFirst = Boolean(firstKey && sel?.focus?.key === firstKey && sel?.focus?.type === 'text');
    const nextAnchorOff = anchorOnFirst ? Math.max(0, sel.anchor.offset - removeCount) : null;
    const nextFocusOff = focusOnFirst ? Math.max(0, sel.focus.offset - removeCount) : null;

    if (removeCount >= raw.length) {
      first.remove();
      if ((anchorOnFirst || focusOnFirst) && firstElemIdx >= 0 && typeof pNode.select === 'function') {
        pNode.select(firstElemIdx, firstElemIdx);
      }
      return true;
    }

    if (typeof first.spliceText === 'function') {
      first.spliceText(0, removeCount, '', false);
    } else if (typeof first.setTextContent === 'function') {
      first.setTextContent(raw.slice(removeCount));
    } else {
      return false;
    }

    if (anchorOnFirst && focusOnFirst && typeof first.select === 'function') {
      first.select(nextAnchorOff, nextFocusOff);
    } else {
      if (anchorOnFirst && typeof sel.anchor.set === 'function') {
        sel.anchor.set(firstKey, nextAnchorOff, 'text');
      }
      if (focusOnFirst && typeof sel.focus.set === 'function') {
        sel.focus.set(firstKey, nextFocusOff, 'text');
      }
    }
    return true;
  }

  function execUnwrapCodeBlock(pNode, isClosed) {
    const ch = [...pNode.getChildren()];
    if (ch.length < 2) return false;
    // Remove opening fence text + first linebreak
    ch[0].remove();
    if (ch[1] && typeof ch[1].getType === 'function' && ch[1].getType() === 'linebreak') {
      ch[1].remove();
    }
    if (isClosed) {
      const rem = [...pNode.getChildren()];
      if (rem.length > 0 && isFenceClose(rem[rem.length - 1].getTextContent())) {
        rem[rem.length - 1].remove();
        const rem2 = [...pNode.getChildren()];
        if (rem2.length > 0 && typeof rem2[rem2.length - 1].getType === 'function' && rem2[rem2.length - 1].getType() === 'linebreak') {
          rem2[rem2.length - 1].remove();
        }
      }
    }
    if (typeof pNode.selectStart === 'function') {
      pNode.selectStart();
    } else if (typeof pNode.select === 'function') {
      pNode.select(0, 0);
    }
    return true;
  }

  function clearCodeBlockAttrsOnEditor(el) {
    if (!el || typeof el.querySelectorAll !== 'function') return;
    for (const p of el.querySelectorAll('p[data-agy-code-block], p[data-agy-code-lang], p[data-agy-code-active], p[data-agy-code-closed]')) {
      p.removeAttribute('data-agy-code-block');
      p.removeAttribute('data-agy-code-lang');
      p.removeAttribute('data-agy-code-active');
      p.removeAttribute('data-agy-code-closed');
    }
  }

  function syncEditorCodeBlocks(el, editor) {
    if (!el || !el.isConnected || !editor) return;
    if (!codeBlockEnabled) {
      clearCodeBlockAttrsOnEditor(el);
      return;
    }
    try {
      editor.read(() => {
        const state = editor.getEditorState();
        const root = state?._nodeMap?.get?.('root');
        if (!root || typeof root.getChildren !== 'function') return;

        let activePKey = null;
        if (doc.activeElement === el) {
          const sel = state._selection;
          const anchorNode = resolvePointNode(state, sel?.anchor);
          const activeP = findTopLevelParagraph(anchorNode);
          if (activeP && typeof activeP.getKey === 'function') {
            activePKey = activeP.getKey();
          }
        }

        const children = root.getChildren();
        const domMap = editor._keyToDOMMap;
        const tagged = new Set();

        for (let i = 0; i < children.length; i++) {
          const child = children[i];
          if (!child || typeof child.getType !== 'function' || child.getType() !== 'paragraph') continue;
          const key = typeof child.getKey === 'function' ? child.getKey() : null;
          const domEl = (key && domMap?.get?.(key)) || el.children?.[i] || null;
          if (!domEl || domEl.tagName !== 'P') continue;

          const info = classifyCodeBlockParagraph(child.getTextContent());
          if (info.isCodeBlock) {
            tagged.add(domEl);
            if (domEl.getAttribute('data-agy-code-block') !== '1') {
              domEl.setAttribute('data-agy-code-block', '1');
            }
            if (info.lang) {
              if (domEl.getAttribute('data-agy-code-lang') !== info.lang) {
                domEl.setAttribute('data-agy-code-lang', info.lang);
              }
            } else if (domEl.hasAttribute('data-agy-code-lang')) {
              domEl.removeAttribute('data-agy-code-lang');
            }
            if (info.isClosed) {
              if (domEl.getAttribute('data-agy-code-closed') !== '1') {
                domEl.setAttribute('data-agy-code-closed', '1');
              }
            } else if (domEl.hasAttribute('data-agy-code-closed')) {
              domEl.removeAttribute('data-agy-code-closed');
            }
            if (key && key === activePKey) {
              if (domEl.getAttribute('data-agy-code-active') !== '1') {
                domEl.setAttribute('data-agy-code-active', '1');
              }
            } else if (domEl.hasAttribute('data-agy-code-active')) {
              domEl.removeAttribute('data-agy-code-active');
            }
          } else if (domEl.hasAttribute('data-agy-code-block')) {
            domEl.removeAttribute('data-agy-code-block');
            domEl.removeAttribute('data-agy-code-lang');
            domEl.removeAttribute('data-agy-code-active');
            domEl.removeAttribute('data-agy-code-closed');
          }
        }

        for (const p of el.querySelectorAll('p[data-agy-code-block]')) {
          if (!tagged.has(p)) {
            p.removeAttribute('data-agy-code-block');
            p.removeAttribute('data-agy-code-lang');
            p.removeAttribute('data-agy-code-active');
            p.removeAttribute('data-agy-code-closed');
          }
        }
      });
    } catch {
      // ignore transient Lexical reconciliation errors
    }
    syncInlineCodeHighlights();
  }

  function clearInlinePillLayer(el) {
    const entry = boundCodeEditors.get(el);
    if (entry?.pillLayer) {
      try {
        entry.pillLayer.remove();
      } catch {
        // ignore
      }
      entry.pillLayer = null;
    }
  }

  function ensureInlinePillLayer(el) {
    const entry = boundCodeEditors.get(el);
    const parent = el?.parentElement;
    if (!entry || !parent) return null;
    if (entry.pillLayer && entry.pillLayer.isConnected && entry.pillLayer.parentElement === parent) {
      return entry.pillLayer;
    }
    const layer = doc.createElement('div');
    layer.className = 'agy-inline-pill-layer';
    layer.setAttribute('data-agy-own', '1');
    layer.setAttribute('aria-hidden', 'true');
    parent.insertBefore(layer, el);
    entry.pillLayer = layer;
    return layer;
  }

  function clearInlineCodeHighlights() {
    try {
      if (typeof window.CSS !== 'undefined' && window.CSS.highlights) {
        window.CSS.highlights.delete('agy-inline-code');
        window.CSS.highlights.delete('agy-inline-code-delim');
      }
    } catch {
      // ignore
    }
    for (const el of boundCodeEditors.keys()) {
      clearInlinePillLayer(el);
    }
  }

  function syncInlineCodeHighlights() {
    if (
      typeof doc.createRange !== 'function' ||
      typeof doc.createTreeWalker !== 'function'
    ) {
      return;
    }
    if (!codeBlockEnabled) {
      clearInlineCodeHighlights();
      return;
    }

    const hasHighlightsApi =
      typeof window.CSS !== 'undefined' &&
      Boolean(window.CSS.highlights) &&
      typeof window.Highlight === 'function';

    const bodyRanges = [];
    const delimRanges = [];
    try {
      for (const el of boundCodeEditors.keys()) {
        if (!el || !el.isConnected) continue;
        const fullRanges = [];
        for (const p of el.querySelectorAll('p')) {
          if (p.getAttribute('data-agy-code-block') === '1') continue;
          if (!(p.textContent || '').includes('`')) continue;
          const walker = doc.createTreeWalker(p, 4); // NodeFilter.SHOW_TEXT
          let tn;
          while ((tn = walker.nextNode())) {
            const val = tn.nodeValue;
            if (!val || !val.includes('`')) continue;
            let offset = 0;
            while (offset < val.length) {
              const slice = val.slice(offset);
              const m = INLINE_CODE_FIND_RE.exec(slice);
              if (!m) break;
              const start = offset + m.index + m[1].length;
              const end = start + m[2].length;

              const rFull = doc.createRange();
              rFull.setStart(tn, start);
              rFull.setEnd(tn, end);
              fullRanges.push(rFull);

              if (hasHighlightsApi) {
                const rOpen = doc.createRange();
                rOpen.setStart(tn, start);
                rOpen.setEnd(tn, start + 1);
                delimRanges.push(rOpen);

                const rBody = doc.createRange();
                rBody.setStart(tn, start + 1);
                rBody.setEnd(tn, end - 1);
                bodyRanges.push(rBody);

                const rClose = doc.createRange();
                rClose.setStart(tn, end - 1);
                rClose.setEnd(tn, end);
                delimRanges.push(rClose);
              }

              offset = end;
            }
          }
        }

        if (fullRanges.length === 0) {
          clearInlinePillLayer(el);
        } else {
          const layer = ensureInlinePillLayer(el);
          if (layer) {
            const elRect = el.getBoundingClientRect();
            const parentRect = el.parentElement.getBoundingClientRect();
            layer.style.left = `${Math.round(elRect.left - parentRect.left)}px`;
            layer.style.top = `${Math.round(elRect.top - parentRect.top)}px`;
            layer.style.width = `${Math.round(elRect.width)}px`;
            layer.style.height = `${Math.round(elRect.height)}px`;
            layer.textContent = '';

            for (const r of fullRanges) {
              const rects = typeof r.getClientRects === 'function' ? r.getClientRects() : [r.getBoundingClientRect()];
              for (const rect of rects) {
                if (!rect || rect.width <= 0 || rect.height <= 0) continue;
                const pill = doc.createElement('span');
                pill.className = 'agy-inline-pill';
                const left = rect.left - elRect.left - 1;
                const top = rect.top - elRect.top - 1;
                pill.style.left = `${Math.round(left)}px`;
                pill.style.top = `${Math.round(top)}px`;
                pill.style.width = `${Math.round(rect.width + 2)}px`;
                pill.style.height = `${Math.round(rect.height + 2)}px`;
                layer.appendChild(pill);
              }
            }
          }
        }
      }

      if (hasHighlightsApi) {
        if (bodyRanges.length > 0) {
          window.CSS.highlights.set('agy-inline-code', new window.Highlight(...bodyRanges));
        } else {
          window.CSS.highlights.delete('agy-inline-code');
        }
        if (delimRanges.length > 0) {
          window.CSS.highlights.set('agy-inline-code-delim', new window.Highlight(...delimRanges));
        } else {
          window.CSS.highlights.delete('agy-inline-code-delim');
        }
      }
    } catch {
      clearInlineCodeHighlights();
    }
  }

  function syncAllCodeBlockEditors() {
    for (const [el, entry] of boundCodeEditors.entries()) {
      syncEditorCodeBlocks(el, entry.editor);
    }
  }

  function isEditorComposing(editor, ev) {
    if (ev?.isComposing) return true;
    if (typeof editor?.isComposing === 'function') {
      try {
        return Boolean(editor.isComposing());
      } catch {
        // fallback below
      }
    }
    return editor?._compositionKey != null;
  }

  function bindCodeBlockEditor(el) {
    if (!el || boundCodeEditors.has(el)) return;
    const editor = el.__lexicalEditor;
    if (!editor || typeof editor.registerCommand !== 'function') return;

    const enterCmd = findLexicalCommand(editor, 'KEY_ENTER_COMMAND');
    if (!enterCmd) return;
    const keyDownCmd = findLexicalCommand(editor, 'KEYDOWN_COMMAND');
    const tabCmd = findLexicalCommand(editor, 'KEY_TAB_COMMAND');
    const lineBreakCmd = findLexicalCommand(editor, 'INSERT_LINE_BREAK_COMMAND');
    const backspaceCmd = findLexicalCommand(editor, 'KEY_BACKSPACE_COMMAND');
    const deleteCmd = findLexicalCommand(editor, 'KEY_DELETE_COMMAND');
    const arrowCmds = [
      ['ArrowLeft', findLexicalCommand(editor, 'KEY_ARROW_LEFT_COMMAND')],
      ['ArrowUp', findLexicalCommand(editor, 'KEY_ARROW_UP_COMMAND')],
      ['ArrowRight', findLexicalCommand(editor, 'KEY_ARROW_RIGHT_COMMAND')],
      ['ArrowDown', findLexicalCommand(editor, 'KEY_ARROW_DOWN_COMMAND')],
    ];
    const unsubs = [];

    if (enterCmd) {
      const unsubEnter = editor.registerCommand(
        enterCmd,
        (ev) => {
          if (!codeBlockEnabled || !ev) return false;
          const isComposing = isEditorComposing(editor, ev);
          const menuOpen = el.getAttribute('aria-expanded') === 'true';
          const ctx = getActiveParagraphContext(editor);
          if (!ctx) return false;

          const decision = computeCodeBlockAction(ctx.text, ctx.offset, {
            key: 'Enter',
            shiftKey: Boolean(ev.shiftKey),
            ctrlKey: Boolean(ev.ctrlKey),
            metaKey: Boolean(ev.metaKey),
            altKey: Boolean(ev.altKey),
            isComposing,
            menuOpen,
          });

          if (decision.action === 'passthrough') return false;

          ev.preventDefault();
          if (decision.action === 'open') {
            execOpenCodeBlock(editor, ctx.pNode, decision.lang, decision.splitBefore, decision.lineIndex);
            return true;
          }
          if (decision.action === 'newline') {
            if (lineBreakCmd) {
              editor.dispatchCommand(lineBreakCmd, false);
            } else {
              const br = createLineBreakNode(editor);
              if (br && typeof ctx.sel.insertNodes === 'function') {
                ctx.sel.insertNodes([br]);
              }
            }
            return true;
          }
          if (decision.action === 'exit') {
            execExitCodeBlock(editor, ctx.pNode, Boolean(decision.needsClose));
            return true;
          }
          return false;
        },
        2,
      );
      if (typeof unsubEnter === 'function') unsubs.push(unsubEnter);
    }

    if (tabCmd) {
      const unsubTab = editor.registerCommand(
        tabCmd,
        (ev) => {
          if (!codeBlockEnabled || !ev) return false;
          const isComposing = isEditorComposing(editor, ev);
          const menuOpen = el.getAttribute('aria-expanded') === 'true';
          const ctx = getActiveParagraphContext(editor);
          if (!ctx) return false;

          const decision = computeCodeBlockAction(ctx.text, ctx.offset, {
            key: 'Tab',
            shiftKey: Boolean(ev.shiftKey),
            ctrlKey: Boolean(ev.ctrlKey),
            metaKey: Boolean(ev.metaKey),
            altKey: Boolean(ev.altKey),
            isComposing,
            menuOpen,
          });

          if (decision.action === 'indent') {
            ev.preventDefault();
            if (typeof ctx.sel.insertRawText === 'function') {
              ctx.sel.insertRawText('  ');
            }
            return true;
          }
          if (decision.action === 'outdent') {
            ev.preventDefault();
            execOutdentLineInCodeBlock(ctx.pNode, decision.lineIndex, ctx.sel);
            return true;
          }
          return false;
        },
        2,
      );
      if (typeof unsubTab === 'function') unsubs.push(unsubTab);
    }

    if (backspaceCmd) {
      const unsubBs = editor.registerCommand(
        backspaceCmd,
        (ev) => {
          if (!codeBlockEnabled || !ev) return false;
          const isComposing = isEditorComposing(editor, ev);
          const menuOpen = el.getAttribute('aria-expanded') === 'true';
          const ctx = getActiveParagraphContext(editor);
          if (!ctx) return false;
          const isCollapsed = typeof ctx.sel.isCollapsed === 'function' ? ctx.sel.isCollapsed() : true;
          const decision = computeCodeBlockAction(ctx.text, ctx.offset, {
            key: 'Backspace',
            shiftKey: Boolean(ev.shiftKey),
            ctrlKey: Boolean(ev.ctrlKey),
            metaKey: Boolean(ev.metaKey),
            altKey: Boolean(ev.altKey),
            isComposing,
            menuOpen,
            isCollapsed,
          });
          if (decision.action === 'unwrap') {
            ev.preventDefault();
            execUnwrapCodeBlock(ctx.pNode, Boolean(decision.isClosed));
            return true;
          }
          return false;
        },
        2,
      );
      if (typeof unsubBs === 'function') unsubs.push(unsubBs);
    }

    if (deleteCmd) {
      const unsubDel = editor.registerCommand(
        deleteCmd,
        (ev) => {
          if (!codeBlockEnabled || !ev) return false;
          const isComposing = isEditorComposing(editor, ev);
          const menuOpen = el.getAttribute('aria-expanded') === 'true';
          const ctx = getActiveParagraphContext(editor);
          if (!ctx) return false;
          const isCollapsed = typeof ctx.sel.isCollapsed === 'function' ? ctx.sel.isCollapsed() : true;
          const decision = computeCodeBlockAction(ctx.text, ctx.offset, {
            key: 'Delete',
            shiftKey: Boolean(ev.shiftKey),
            ctrlKey: Boolean(ev.ctrlKey),
            metaKey: Boolean(ev.metaKey),
            altKey: Boolean(ev.altKey),
            isComposing,
            menuOpen,
            isCollapsed,
          });
          if (decision.action === 'block') {
            ev.preventDefault();
            return true;
          }
          return false;
        },
        2,
      );
      if (typeof unsubDel === 'function') unsubs.push(unsubDel);
    }

    for (const [arrowKey, arrowCmd] of arrowCmds) {
      if (!arrowCmd) continue;
      const unsubArrow = editor.registerCommand(
        arrowCmd,
        (ev) => {
          if (!codeBlockEnabled || !ev) return false;
          const isComposing = isEditorComposing(editor, ev);
          const menuOpen = el.getAttribute('aria-expanded') === 'true';
          const ctx = getActiveParagraphContext(editor);
          if (!ctx) return false;
          const isCollapsed = typeof ctx.sel.isCollapsed === 'function' ? ctx.sel.isCollapsed() : true;
          const decision = computeCodeBlockAction(ctx.text, ctx.offset, {
            key: arrowKey,
            shiftKey: Boolean(ev.shiftKey),
            ctrlKey: Boolean(ev.ctrlKey),
            metaKey: Boolean(ev.metaKey),
            altKey: Boolean(ev.altKey),
            isComposing,
            menuOpen,
            isCollapsed,
          });
          if (decision.action === 'escape-prev') {
            ev.preventDefault();
            const prev = typeof ctx.pNode.getPreviousSibling === 'function' ? ctx.pNode.getPreviousSibling() : null;
            if (prev && typeof prev.selectEnd === 'function') prev.selectEnd();
            return true;
          }
          if (decision.action === 'escape-next') {
            ev.preventDefault();
            const next = typeof ctx.pNode.getNextSibling === 'function' ? ctx.pNode.getNextSibling() : null;
            if (next && typeof next.selectStart === 'function') next.selectStart();
            return true;
          }
          if (arrowKey === 'ArrowRight' || arrowKey === 'ArrowLeft') {
            const inlineDecision = computeInlineCodeKeyAction(ctx.text, ctx.offset, {
              key: arrowKey,
              shiftKey: Boolean(ev.shiftKey),
              ctrlKey: Boolean(ev.ctrlKey),
              metaKey: Boolean(ev.metaKey),
              altKey: Boolean(ev.altKey),
              isComposing,
              menuOpen,
              isCollapsed,
            });
            if (inlineDecision.action === 'exit-inline-right') {
              ev.preventDefault();
              selectParagraphOffset(ctx.pNode, ctx.offset + inlineDecision.steps);
              return true;
            }
            if (inlineDecision.action === 'enter-inline-left') {
              ev.preventDefault();
              selectParagraphOffset(ctx.pNode, Math.max(0, ctx.offset - inlineDecision.steps));
              return true;
            }
          }
          return false;
        },
        2,
      );
      if (typeof unsubArrow === 'function') unsubs.push(unsubArrow);
    }

    if (keyDownCmd) {
      const unsubKeyDown = editor.registerCommand(
        keyDownCmd,
        (ev) => {
          if (!codeBlockEnabled || !ev || typeof ev.key !== 'string' || ev.key.length !== 1) return false;
          const isComposing = isEditorComposing(editor, ev);
          const menuOpen = el.getAttribute('aria-expanded') === 'true';
          const ctx = getActiveParagraphContext(editor);
          if (!ctx) return false;
          const isCollapsed = typeof ctx.sel.isCollapsed === 'function' ? ctx.sel.isCollapsed() : true;
          const decision = computeInlineCodeKeyAction(ctx.text, ctx.offset, {
            key: ev.key,
            shiftKey: Boolean(ev.shiftKey),
            ctrlKey: Boolean(ev.ctrlKey),
            metaKey: Boolean(ev.metaKey),
            altKey: Boolean(ev.altKey),
            isComposing,
            menuOpen,
            isCollapsed,
          });
          if (decision.action === 'close-inline') {
            ev.preventDefault();
            if (typeof ctx.sel.insertRawText === 'function') {
              ctx.sel.insertRawText(decision.insertText);
              if (decision.moveRight > 0) {
                selectParagraphOffset(ctx.pNode, ctx.offset + decision.insertText.length + decision.moveRight);
              }
              return true;
            }
            return false;
          }
          if (decision.action === 'type-in-empty-inline') {
            ev.preventDefault();
            if (selectParagraphRange(ctx.pNode, ctx.offset, ctx.offset + 1)) {
              const nextSel = getActiveLexicalState(editor)?._selection;
              if (nextSel && typeof nextSel.insertRawText === 'function') {
                nextSel.insertRawText(decision.char + '` ');
                selectParagraphOffset(ctx.pNode, ctx.offset + decision.char.length);
                return true;
              }
            }
            return false;
          }
          return false;
        },
        2,
      );
      if (typeof unsubKeyDown === 'function') unsubs.push(unsubKeyDown);
    }

    if (typeof editor.registerUpdateListener === 'function') {
      const unsubUpdate = editor.registerUpdateListener(() => {
        syncEditorCodeBlocks(el, editor);
      });
      if (typeof unsubUpdate === 'function') unsubs.push(unsubUpdate);
    }

    const onFocusBlur = () => syncEditorCodeBlocks(el, editor);
    const onScroll = () => syncInlineCodeHighlights();
    el.addEventListener('focus', onFocusBlur);
    el.addEventListener('blur', onFocusBlur);
    el.addEventListener('scroll', onScroll, { passive: true });

    boundCodeEditors.set(el, { editor, unsubs, onFocusBlur, onScroll, pillLayer: null });
    syncEditorCodeBlocks(el, editor);
  }

  function detachCodeBlockEditor(el) {
    const entry = boundCodeEditors.get(el);
    if (!entry) return;
    for (const unsub of entry.unsubs) {
      try {
        unsub();
      } catch {
        // ignore
      }
    }
    try {
      el.removeEventListener('focus', entry.onFocusBlur);
      el.removeEventListener('blur', entry.onFocusBlur);
      el.removeEventListener('scroll', entry.onScroll);
    } catch {
      // ignore
    }
    clearInlinePillLayer(el);
    clearCodeBlockAttrsOnEditor(el);
    boundCodeEditors.delete(el);
  }

  function attachCodeBlockEditors() {
    if (!codeBlockEnabled) {
      detachAllCodeBlockEditors();
      return;
    }
    for (const el of [...boundCodeEditors.keys()]) {
      const entry = boundCodeEditors.get(el);
      if (!el.isConnected || el.__lexicalEditor !== entry?.editor) {
        detachCodeBlockEditor(el);
      }
    }
    const editors = doc.querySelectorAll('[data-lexical-editor="true"]');
    for (const el of editors) {
      if (isHelperOrHiddenEditor(el) || isInsideSettings(el)) continue;
      if (!boundCodeEditors.has(el)) {
        bindCodeBlockEditor(el);
      }
    }
  }

  function detachAllCodeBlockEditors() {
    for (const el of [...boundCodeEditors.keys()]) {
      detachCodeBlockEditor(el);
    }
    clearInlineCodeHighlights();
  }

  function parseInlineCodeSegments(text) {
    if (typeof text !== 'string' || !text.includes('`')) return null;
    const segments = [];
    let rest = text;
    let cursor = 0;
    let hasInline = false;

    while (rest.length > 0) {
      const m = INLINE_CODE_FIND_RE.exec(rest);
      if (!m) {
        segments.push({ type: 'text', value: rest, start: cursor, end: cursor + rest.length });
        break;
      }
      const leadEnd = m.index + m[1].length;
      if (leadEnd > 0) {
        segments.push({ type: 'text', value: rest.slice(0, leadEnd), start: cursor, end: cursor + leadEnd });
      }
      const token = m[2];
      const tokStart = cursor + leadEnd;
      const tokEnd = tokStart + token.length;
      segments.push({ type: 'inline-code', value: token.slice(1, -1), start: tokStart, end: tokEnd });
      hasInline = true;
      cursor = tokEnd;
      rest = rest.slice(leadEnd + token.length);
    }

    return hasInline ? segments : null;
  }

  function extractCleanNodeText(node) {
    if (!node) return '';
    if (node.nodeType === 3) {
      return (node.nodeValue || '').replace(/\r\n/g, '\n');
    }
    if (node.nodeType !== 1) return '';
    if (node.tagName === 'BR') return '\n';
    if (
      (typeof node.getAttribute === 'function' && (
        node.getAttribute('aria-hidden') === 'true' ||
        node.getAttribute('data-find-ignore') === 'true'
      )) ||
      node.classList?.contains?.('sr-only')
    ) {
      return '';
    }
    const kids = node.childNodes;
    if (kids && kids.length > 0) {
      let out = '';
      for (const ch of kids) {
        out += extractCleanNodeText(ch);
      }
      return out;
    }
    return (node.textContent || '').replace(/\r\n/g, '\n');
  }

  function extractSourcePieces(srcEl) {
    if (!srcEl) return { fullText: '', pieces: [], sig: '' };
    const pieces = [];
    let fullText = '';
    const kids = srcEl.childNodes;
    if (kids && kids.length > 0) {
      for (const node of kids) {
        if (node.nodeType === 3) {
          const text = (node.nodeValue || '').replace(/\r\n/g, '\n');
          if (text.length > 0) {
            const start = fullText.length;
            fullText += text;
            pieces.push({ kind: 'text', text, start, end: fullText.length });
          }
        } else if (node.nodeType === 1) {
          if (node.tagName === 'BR') {
            const start = fullText.length;
            fullText += '\n';
            pieces.push({ kind: 'text', text: '\n', start, end: fullText.length });
          } else {
            const text = extractCleanNodeText(node);
            const start = fullText.length;
            fullText += text;
            pieces.push({ kind: 'el', el: node, text, start, end: fullText.length });
          }
        }
      }
    } else {
      fullText = (srcEl.textContent || '').replace(/\r\n/g, '\n');
      if (fullText.length > 0) {
        pieces.push({ kind: 'text', text: fullText, start: 0, end: fullText.length });
      }
    }
    const childElemCount = srcEl.children ? srcEl.children.length : 0;
    return { fullText, pieces, sig: `${fullText}\0${childElemCount}` };
  }

  function appendPlainRange(parent, absStart, absEnd, pieces, fallbackText) {
    if (!Array.isArray(pieces) || pieces.length === 0) {
      if (fallbackText) parent.appendChild(doc.createTextNode(fallbackText));
      return;
    }
    for (const p of pieces) {
      if (p.end <= absStart) continue;
      if (p.start >= absEnd) break;
      if (p.kind === 'el' && p.start >= absStart && p.end <= absEnd && typeof p.el?.cloneNode === 'function') {
        parent.appendChild(p.el.cloneNode(true));
      } else {
        const s = Math.max(absStart, p.start) - p.start;
        const e = Math.min(absEnd, p.end) - p.start;
        if (e > s) {
          parent.appendChild(doc.createTextNode(p.text.slice(s, e)));
        }
      }
    }
  }

  function appendFormattedText(parent, text, segStart = 0, pieces = null) {
    const inlineSegs = parseInlineCodeSegments(text);
    if (!inlineSegs) {
      if (Array.isArray(pieces) && pieces.length > 0) {
        appendPlainRange(parent, segStart, segStart + text.length, pieces, text);
      } else {
        parent.textContent = text;
      }
      return;
    }
    for (const seg of inlineSegs) {
      if (seg.type === 'inline-code') {
        const codeEl = doc.createElement('code');
        codeEl.className = 'agy-user-inline-code';
        codeEl.textContent = seg.value;
        parent.appendChild(codeEl);
      } else if (Array.isArray(pieces) && pieces.length > 0) {
        appendPlainRange(parent, segStart + seg.start, segStart + seg.end, pieces, seg.value);
      } else {
        parent.appendChild(doc.createTextNode(seg.value));
      }
    }
  }

  const USER_FENCE_OPEN_RE = /^[ \t]*(`{3,})([a-zA-Z0-9_+#.-]*)\s*$/;

  function parseUserMessageFencedBlocks(text) {
    if (typeof text !== 'string' || !text.includes('```')) return null;
    const norm = text.replace(/\r\n/g, '\n');
    const rawLines = norm.split('\n');
    const lineObjs = [];
    let offset = 0;
    for (const ln of rawLines) {
      lineObjs.push({ text: ln, start: offset, end: offset + ln.length });
      offset += ln.length + 1;
    }
    const segments = [];
    let textBuf = [];
    let hasCode = false;
    let i = 0;

    const flushText = () => {
      if (textBuf.length === 0) return;
      let segStart = textBuf[0].start;
      let segEnd = textBuf[textBuf.length - 1].end;
      while (segStart < segEnd && norm[segStart] === '\n') segStart += 1;
      while (segEnd > segStart && norm[segEnd - 1] === '\n') segEnd -= 1;
      if (segEnd > segStart) {
        segments.push({ type: 'text', value: norm.slice(segStart, segEnd), start: segStart, end: segEnd });
      }
      textBuf = [];
    };

    while (i < lineObjs.length) {
      const m = USER_FENCE_OPEN_RE.exec(lineObjs[i].text);
      if (m) {
        const fenceLen = m[1].length;
        const closeRe = new RegExp(`^[ \\t]*\`{${fenceLen},}\\s*$`);
        let closeIdx = -1;
        for (let j = i + 1; j < lineObjs.length; j++) {
          if (closeRe.test(lineObjs[j].text)) {
            closeIdx = j;
            break;
          }
        }
        if (closeIdx !== -1) {
          flushText();
          hasCode = true;
          segments.push({
            type: 'code',
            lang: m[2] || '',
            value: lineObjs.slice(i + 1, closeIdx).map((l) => l.text).join('\n'),
            start: lineObjs[i].start,
            end: lineObjs[closeIdx].end,
          });
          i = closeIdx + 1;
          continue;
        }
      }
      textBuf.push(lineObjs[i]);
      i += 1;
    }

    if (!hasCode) return null;
    flushText();
    return segments;
  }

  function clearUserMessageCodeBlock(container) {
    if (!container) return;
    const existing = container.querySelector(':scope > .agy-user-code-rendered, :scope > .agy-queued-code-rendered');
    if (existing) existing.remove();
    if (container.hasAttribute('data-agy-user-code')) {
      container.removeAttribute('data-agy-user-code');
    }
    if (container.hasAttribute('data-agy-queued-code')) {
      container.removeAttribute('data-agy-queued-code');
    }
  }

  function clearAllUserMessageCodeBlocks() {
    for (const container of queryAllByTestId(doc.body, 'user-message-content')) {
      clearUserMessageCodeBlock(container);
    }
    for (const host of doc.querySelectorAll('[data-agy-queued-code="1"]')) {
      clearUserMessageCodeBlock(host);
    }
    for (const el of doc.querySelectorAll('.agy-queued-code-rendered')) {
      el.remove();
    }
  }

  function buildUserCodeCard(seg, compact = false) {
    const card = doc.createElement('div');
    card.className = compact ? 'agy-user-code-card agy-queued-code-card' : 'agy-user-code-card';
    card.setAttribute('data-agy-own', '1');

    if (seg.lang && !compact) {
      const head = doc.createElement('div');
      head.className = 'agy-user-code-head';
      const langEl = doc.createElement('span');
      langEl.className = 'agy-user-code-lang';
      langEl.textContent = seg.lang;
      head.appendChild(langEl);
      card.appendChild(head);
    }

    if (!compact) {
      const copyBtn = doc.createElement('button');
      copyBtn.type = 'button';
      copyBtn.className = 'agy-user-code-copy';
      copyBtn.setAttribute('aria-label', 'Copy code');
      copyBtn.setAttribute('title', 'Copy code');
      copyBtn.textContent = 'Copy';
      copyBtn.addEventListener('click', (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        try {
          if (window.navigator?.clipboard?.writeText) {
            window.navigator.clipboard.writeText(seg.value);
          }
        } catch {
          // ignore clipboard errors
        }
        copyBtn.textContent = 'Copied';
        window.setTimeout(() => {
          if (copyBtn.isConnected) copyBtn.textContent = 'Copy';
        }, 1200);
      });
      card.appendChild(copyBtn);
    }

    const pre = doc.createElement('pre');
    pre.className = 'agy-user-code-pre';
    const code = doc.createElement('code');
    code.className = 'agy-user-code-code';
    code.textContent = seg.value;
    pre.appendChild(code);
    card.appendChild(pre);
    return card;
  }

  function renderQueuedMessageCodeBlocks() {
    const cards = queryAllByTestId(doc.body, 'queued-messages-card');
    if (!codeBlockEnabled) {
      for (const host of doc.querySelectorAll('[data-agy-queued-code="1"]')) {
        clearUserMessageCodeBlock(host);
      }
      return;
    }

    for (const card of cards) {
      const rows = card.querySelectorAll('[data-queued-msg-id]');
      for (const row of rows) {
        let srcEl = null;
        for (const cand of row.querySelectorAll('[data-quotable="true"]')) {
          if (cand.getAttribute('data-agy-own') === '1') continue;
          srcEl = cand;
          break;
        }
        const host = srcEl?.parentElement;
        if (!srcEl || !host) {
          if (host) clearUserMessageCodeBlock(host);
          continue;
        }

        const { fullText: rawText, pieces, sig } = extractSourcePieces(srcEl);
        if (!rawText.includes('`')) {
          clearUserMessageCodeBlock(host);
          continue;
        }

        const segments = parseUserMessageFencedBlocks(rawText);
        const hasInlineOnly = !segments && Boolean(parseInlineCodeSegments(rawText));
        if (!segments && !hasInlineOnly) {
          clearUserMessageCodeBlock(host);
          continue;
        }

        let rendered = null;
        for (const child of host.children || []) {
          if (child.classList?.contains?.('agy-queued-code-rendered')) {
            rendered = child;
            break;
          }
        }
        if (rendered && rendered.getAttribute('data-agy-sig') === sig) {
          if (host.getAttribute('data-agy-queued-code') !== '1') {
            host.setAttribute('data-agy-queued-code', '1');
          }
          continue;
        }

        if (!rendered) {
          rendered = doc.createElement('div');
          rendered.className = 'agy-queued-code-rendered whitespace-pre-wrap select-text flex-1 min-w-0';
          rendered.setAttribute('data-agy-own', '1');
          rendered.setAttribute('data-quotable', 'true');
          rendered.setAttribute('dir', 'auto');
          host.appendChild(rendered);
        }
        rendered.setAttribute('data-agy-sig', sig);
        rendered.textContent = '';

        const renderSegs = segments || [{ type: 'text', value: rawText, start: 0, end: rawText.length }];
        for (const seg of renderSegs) {
          if (seg.type === 'code') {
            rendered.appendChild(buildUserCodeCard(seg, true));
          } else {
            const textDiv = doc.createElement('div');
            textDiv.className = 'agy-user-text-seg';
            appendFormattedText(textDiv, seg.value, seg.start || 0, pieces);
            rendered.appendChild(textDiv);
          }
        }
        host.setAttribute('data-agy-queued-code', '1');
      }
    }
  }

  function renderUserMessageCodeBlocks() {
    const containers = queryAllByTestId(doc.body, 'user-message-content');
    if (!codeBlockEnabled) {
      for (const c of containers) clearUserMessageCodeBlock(c);
      renderQueuedMessageCodeBlocks();
      return;
    }

    for (const container of containers) {
      let srcEl = null;
      for (const child of container.children || []) {
        if (child.getAttribute('data-agy-own') === '1') continue;
        if (child.getAttribute('data-quotable') === 'true' || child.tagName === 'DIV') {
          srcEl = child;
          break;
        }
      }
      if (!srcEl) {
        clearUserMessageCodeBlock(container);
        continue;
      }

      const { fullText: rawText, pieces, sig } = extractSourcePieces(srcEl);
      if (!rawText.includes('`')) {
        clearUserMessageCodeBlock(container);
        continue;
      }

      const segments = parseUserMessageFencedBlocks(rawText);
      const hasInlineOnly = !segments && Boolean(parseInlineCodeSegments(rawText));
      if (!segments && !hasInlineOnly) {
        clearUserMessageCodeBlock(container);
        continue;
      }

      let rendered = null;
      for (const child of container.children || []) {
        if (child.classList?.contains?.('agy-user-code-rendered')) {
          rendered = child;
          break;
        }
      }
      if (rendered && rendered.getAttribute('data-agy-sig') === sig) {
        if (container.getAttribute('data-agy-user-code') !== '1') {
          container.setAttribute('data-agy-user-code', '1');
        }
        continue;
      }

      if (!rendered) {
        rendered = doc.createElement('div');
        rendered.className = 'agy-user-code-rendered whitespace-pre-wrap select-text';
        rendered.setAttribute('data-agy-own', '1');
        rendered.setAttribute('data-quotable', 'true');
        rendered.setAttribute('dir', 'auto');
        container.appendChild(rendered);
      }
      rendered.setAttribute('data-agy-sig', sig);
      rendered.textContent = '';

      const renderSegs = segments || [{ type: 'text', value: rawText, start: 0, end: rawText.length }];
      for (const seg of renderSegs) {
        if (seg.type === 'code') {
          rendered.appendChild(buildUserCodeCard(seg, false));
        } else {
          const textDiv = doc.createElement('div');
          textDiv.className = 'agy-user-text-seg';
          appendFormattedText(textDiv, seg.value, seg.start || 0, pieces);
          rendered.appendChild(textDiv);
        }
      }
      container.setAttribute('data-agy-user-code', '1');
    }

    renderQueuedMessageCodeBlocks();
  }

  function isOwnNode(node) {
    let cur = node;
    while (cur) {
      if (cur === styleEl) return true;
      if (typeof cur.getAttribute === 'function' && cur.getAttribute('data-agy-own') === '1') return true;
      if (cur.id && cur.id.startsWith('agy-')) return true;
      cur = cur.parentNode;
    }
    return false;
  }

  function getTrajContext() {
    if (cachedTrajCtx && typeof cachedTrajCtx.peek === 'function') {
      return cachedTrajCtx;
    }
    try {
      const root = doc.getElementById('root') || doc.body?.firstElementChild;
      if (!root) return null;
      const fk = Object.keys(root).find(
        (k) => k.startsWith('__reactContainer') || k.startsWith('__reactFiber'),
      );
      if (!fk) return null;
      let start = root[fk];
      if (start && start.current) start = start.current;
      const seen = new Set();
      const q = [start];
      let visited = 0;
      while (q.length && visited < 4000) {
        const n = q.shift();
        if (!n || seen.has(n)) continue;
        seen.add(n);
        visited++;
        const val = n.memoizedProps?.value;
        if (val && typeof val === 'object' && typeof val.peek === 'function' && typeof val.getAgentStates === 'function') {
          cachedTrajCtx = val;
          return cachedTrajCtx;
        }
        if (n.child) q.push(n.child);
        if (n.sibling) q.push(n.sibling);
      }
    } catch {
      // ignore fiber read errors
    }
    return null;
  }

  function getReduxStore() {
    if (cachedReduxStore && typeof cachedReduxStore.getState === 'function') {
      return cachedReduxStore;
    }
    try {
      const root = doc.getElementById('root') || doc.body?.firstElementChild;
      if (!root) return null;
      const fk = Object.keys(root).find(
        (k) => k.startsWith('__reactContainer') || k.startsWith('__reactFiber'),
      );
      if (!fk) return null;
      let start = root[fk];
      if (start && start.current) start = start.current;
      const seen = new Set();
      const q = [start];
      let visited = 0;
      while (q.length && visited < 4000) {
        const n = q.shift();
        if (!n || seen.has(n)) continue;
        seen.add(n);
        visited++;
        const candidate = n.memoizedProps?.value?.store || n.memoizedProps?.store;
        if (candidate && typeof candidate.getState === 'function') {
          const st = candidate.getState();
          if (st && typeof st === 'object' && st.trajectorySummaries) {
            cachedReduxStore = candidate;
            if (!reduxStoreUnsub && typeof candidate.subscribe === 'function') {
              let lastSpPanesRef = null;
              let lastSpOvRef = null;
              let lastSidePanelRef = null;
              let lastLayoutRef = null;
              reduxStoreUnsub = candidate.subscribe(() => {
                try {
                  const full = cachedReduxStore?.getState?.();
                  if (!full) return;
                  const ts = full.trajectorySummaries;
                  const sp2 = full.sidePanelV2;
                  const sumsChanged = ts && (ts.summaries !== cachedStoreSumsRef || ts.externalSummaries !== cachedStoreExtRef);
                  const uiChanged =
                    (sp2 && (sp2.conversationPanes !== lastSpPanesRef || sp2.overviewPanelOpen !== lastSpOvRef)) ||
                    full.sidePanel !== lastSidePanelRef ||
                    full.multiConvoLayout !== lastLayoutRef;
                  if (!sumsChanged && !uiChanged) return;
                  lastSpPanesRef = sp2?.conversationPanes || null;
                  lastSpOvRef = sp2?.overviewPanelOpen || null;
                  lastSidePanelRef = full.sidePanel || null;
                  lastLayoutRef = full.multiConvoLayout || null;
                  if (sidebarSyncTimer) return;
                  sidebarSyncTimer = window.setTimeout(() => {
                    sidebarSyncTimer = null;
                    refreshSidebarAndUnreadUI();
                  }, 120);
                } catch {
                  // ignore store listener errors
                }
              });
            }
            return cachedReduxStore;
          }
        }
        if (n.child) q.push(n.child);
        if (n.sibling) q.push(n.sibling);
      }
    } catch {
      // ignore fiber read errors
    }
    return null;
  }

  function readStoreSidebarActivity() {
    const store = getReduxStore();
    if (!store) return null;
    try {
      const ts = store.getState()?.trajectorySummaries;
      if (!ts || typeof ts !== 'object') return null;
      const sums = ts.summaries || null;
      const ext = ts.externalSummaries || null;
      if (cachedStoreSidebarActivity && sums === cachedStoreSumsRef && ext === cachedStoreExtRef) {
        return cachedStoreSidebarActivity;
      }
      const activity = extractSidebarActivityFromSummaries(sums, ext);
      cachedStoreSumsRef = sums;
      cachedStoreExtRef = ext;
      cachedStoreSidebarActivity = activity;
      return activity;
    } catch {
      return null;
    }
  }

  function extractContextUsageFromState(st) {
    const u = st?.contextWindowUsage;
    if (!u || !(u.maxContextTokens > 0)) return null;
    return {
      usedTokens: Number.isFinite(u.estimatedTokensUsed) && u.estimatedTokensUsed > 0
        ? Math.round(u.estimatedTokensUsed)
        : 0,
      maxTokens: Math.round(u.maxContextTokens),
      estimatedAfterCompaction: Boolean(u.estimatedAfterCompaction),
    };
  }

  function readAppContextUsage(convId) {
    if (!convId) return null;
    const ctx = getTrajContext();
    if (!ctx) return null;
    try {
      const st = ctx.peek(convId)?.getState?.();
      return extractContextUsageFromState(st);
    } catch {
      return null;
    }
  }

  function computeHostSnapshot() {
    const mainConvId = detectMainConversationId();
    const mainSlot = slots.get('main') || null;
    const mainModelLabel =
      mainSlot && mainSlot.modelBtn && mainSlot.modelBtn.isConnected
        ? String(mainSlot.modelBtn.textContent || '').trim() || null
        : null;
    const mainAppContext = readAppContextUsage(mainConvId);

    const composers = [];
    for (const [slotKey, slot] of slots.entries()) {
      if (!isSlotConnected(slot)) continue;
      const modelLabel =
        slot.modelBtn && slot.modelBtn.isConnected
          ? String(slot.modelBtn.textContent || '').trim() || null
          : null;
      const isGenerating = detectGenerating(slot.composerBox);
      if (slotKey === 'main') {
        composers.push({
          slot: 'main',
          conversationId: mainConvId,
          modelLabel,
          isGenerating,
          hasMessages: true,
          hintText: null,
          appContext: mainAppContext,
        });
      } else {
        const meta = detectSideMeta(slot.composerBox, mainConvId);
        const sideAppCtx = readAppContextUsage(meta.conversationId);
        composers.push({
          slot: slotKey,
          conversationId: meta.conversationId,
          modelLabel,
          isGenerating,
          hasMessages: meta.hasMessages,
          hintText: meta.hintText,
          appContext: sideAppCtx,
        });
      }
    }

    return {
      conversationId: mainConvId,
      modelLabel: mainModelLabel,
      isGenerating: mainSlot ? detectGenerating(mainSlot.composerBox) : false,
      mounted: slots.size > 0,
      appContext: mainAppContext,
      composers,
    };
  }

  function notifyDaemonIfNeeded() {
    if (typeof window.__agyNotify !== 'function') return;
    const snap = computeHostSnapshot();
    const composerSig = snap.composers
      .map((c) => `${c.slot}:${c.conversationId || ''}:${c.modelLabel || ''}:${c.isGenerating ? 1 : 0}:${c.hasMessages ? 1 : 0}:${c.hintText || ''}:${c.appContext ? `${c.appContext.usedTokens}/${c.appContext.maxTokens}` : ''}`)
      .join('|');
    const sig = `${snap.conversationId || ''}|${composerSig}`;
    if (sig === lastHostSig) return;
    lastHostSig = sig;
    try {
      window.__agyNotify('sync');
    } catch {
      // ignore if binding not active
    }
  }

  function startObserver() {
    if (typeof window.MutationObserver !== 'function') return;
    observer = new window.MutationObserver((records) => {
      if (Array.isArray(records) && records.length > 0 && records.every((r) => isOwnNode(r.target))) {
        return;
      }
      if (remountTimer) return;
      remountTimer = window.setTimeout(() => {
        remountTimer = null;
        mountIfNeeded();
        const cfg = lastPayload?.config || {};
        const features = cfg.features || {};
        const glowEnabled = features.glow !== false && (cfg.glowMode || 'always') !== 'off';
        renderSidebar(
          detectTheme(),
          features.sidebar !== false,
          glowEnabled,
          lastPayload?.sideRunningParentIds,
          lastPayload?.sideHasParentIds,
          lastPayload?.swarmByParent,
          lastPayload?.sideQuestionsByParent,
          lastPayload?.teamworkByParent,
        );
        injectIntoNativeContextPanel();
        hijackNativeModelMenuIfOpen();
        syncAllTriggerEffortBadges();
        attachCodeBlockEditors();
        renderUserMessageCodeBlocks();
        window.__agyPixelCompanions?.syncSettingsPage?.();
        notifyDaemonIfNeeded();
      }, 200);
    });
    if (doc.body) {
      observer.observe(doc.body, { childList: true, subtree: true });
    }
  }

  function destroy() {
    if (observer) {
      try {
        observer.disconnect();
      } catch {
        // ignore
      }
      observer = null;
    }
    if (remountTimer) {
      window.clearTimeout(remountTimer);
      remountTimer = null;
    }
    if (sidebarSyncTimer) {
      window.clearTimeout(sidebarSyncTimer);
      sidebarSyncTimer = null;
    }
    if (typeof reduxStoreUnsub === 'function') {
      try {
        reduxStoreUnsub();
      } catch {
        // ignore
      }
      reduxStoreUnsub = null;
    }
    clearNativeCloseTimer();
    closeModelPicker();
    unbindModelPickerEvents();
    detachAllCodeBlockEditors();
    clearAllUserMessageCodeBlocks();
    for (const slot of slots.values()) removeSlotNodes(slot);
    slots.clear();
    const htmlEl = doc.documentElement;
    if (htmlEl && typeof htmlEl.removeAttribute === 'function') {
      htmlEl.removeAttribute('data-agy-theme');
      htmlEl.removeAttribute('data-agy-sidebar');
      htmlEl.removeAttribute('data-agy-sidebar-glow');
      htmlEl.removeAttribute('data-agy-model-picker');
      htmlEl.removeAttribute('data-agy-code-block');
    }
    for (const btn of queryAllByTestId(doc.body, 'model-selector-trigger')) {
      clearTriggerEffortAttrs(btn);
    }
    for (const row of queryAllByTestId(doc.body, 'conversation-row-sidebar')) {
      row.removeAttribute('data-agy-side-has');
      row.removeAttribute('data-agy-side-running');
      row.removeAttribute('data-agy-side-unread');
      row.removeAttribute('data-agy-swarm-has');
      row.removeAttribute('data-agy-swarm-running');
      row.removeAttribute('data-agy-teamwork-has');
      row.removeAttribute('data-agy-teamwork-running');
    }
    clearOverviewSideQuestionHighlights();
    removeFloatingSideChatUnreadCard();
    clearUserMessageModeStyles();
    for (const sc of doc.querySelectorAll('[data-testid="settings-main-scroller"]')) {
      sc.removeAttribute('data-agy-companions-page');
    }
    for (const sb of doc.querySelectorAll('[data-testid="settings-sidebar"]')) {
      sb.classList?.remove('agy-settings-nav-suppressed');
    }
    for (const sel of [
      '.agy-composer-telemetry',
      '.agy-composer-glow',
      '.agy-native-telemetry',
      '.agy-sidebar-telemetry',
      '.agy-sidebar-side-dot',
      '.agy-sidebar-side-dot-only',
      '.agy-sidebar-swarm',
      '.agy-sidebar-swarm-only',
      '.agy-sidebar-teamwork',
      '.agy-msg-mode-chip',
      '.agy-sidebar-pin',
      '.agy-sidebar-pin-btn',
      '.agy-sidebar-running-border',
      '.agy-inline-pill-layer',
      '.agy-titlebar-quota',
      '#agy-composer-telemetry',
      '#agy-composer-glow',
      '#agy-composer-popover',
      '#agy-model-picker-popup',
      '#agy-model-picker-flyout',
      '#agy-model-picker-tooltip',
      '#agy-pixel-companions-host',
      '#agy-companions-settings-nav-group',
      '#agy-companions-settings-page',
      '#agy-composer-style',
    ]) {
      for (const el of doc.querySelectorAll(sel)) {
        el.remove();
      }
    }
    window.__agyPixelCompanions?.destroy();
    styleEl = null;
    lastHostSig = '';
    activeNativeDialogSlotKey = null;
    activeNativeAnchorEl = null;
    nativeHoveringPill = false;
    nativeHoveringDialog = false;
    nativePinnedByClick = false;
    cachedTrajCtx = null;
    cachedReduxStore = null;
    cachedStoreSumsRef = null;
    cachedStoreExtRef = null;
    cachedStoreSidebarActivity = null;
    if (window.__agyHiddenProjects) {
      window.__agyHiddenProjects = new Set();
    }
    delete window.__agyComposer;
  }

  window.__agyComposer = {
    version: VERSION,
    update: render,
    pushCompanionChat(lines) {
      window.__agyPixelCompanions?.pushChat(lines);
    },
    applyCompanionDecision(plan) {
      window.__agyPixelCompanions?.applyDecision(plan);
    },
    updateCompanionUsage(snap) {
      window.__agyPixelCompanions?.updateUsage(snap);
    },
    onCompanionTestResult(res) {
      window.__agyPixelCompanions?.onTestResult(res);
    },
    getHostState() {
      mountIfNeeded();
      return computeHostSnapshot();
    },
    _debugGroupModels: groupModelOptions,
    _debugComputeEffortTier: computeEffortTier,
    _debugPickBestVariant: pickBestVariant,
    _debugCodeBlock: {
      parseFenceOpen,
      isFenceClose,
      classifyCodeBlockParagraph,
      computeCodeBlockAction,
      computeInlineCodeKeyAction,
      parseUserMessageFencedBlocks,
      parseInlineCodeSegments,
      extractCleanNodeText,
      extractSourcePieces,
    },
    _debugTitlebarQuota: {
      formatQuotaCountdown,
      findMatchingQuotaGroup,
      formatTitlebarQuotaSummary,
    },
    _debugSidebar: {
      isSwarmWorkerSpec,
      isTeamworkWorkerSpec,
      extractSidebarActivityFromSummaries,
      mergeSwarmMaps,
      detectUserMessageCommandMode,
      renderUserMessageModeStyles,
    },
    _debugSideChatUnread: {
      reconcileSideChatUnread,
      getUnreadMap: () => ({ ...sideChatUnreadMap }),
      getUnreadCountByParent: getUnreadSideChatsByParent,
      getUnreadForParent: getUnreadSideChatsForParent,
      markSideChatRead,
      markParentSideChatsRead,
      openSideChatInPanel,
      renderSideChatUnreadUI,
      resetState: () => {
        sideChatUnreadMap = {};
        knownSideChatSnap = new Map();
        sideChatBaselineReady = false;
        lastSideQuestionsByParent = null;
        persistSideChatUnread();
        removeFloatingSideChatUnreadCard();
        clearOverviewSideQuestionHighlights();
      },
    },
    destroy,
  };

  mountIfNeeded();
  syncRootAttributes(detectTheme(), true, true, true, true);
  renderSidebar(detectTheme(), true, true);
  bindModelPickerEvents();
  attachCodeBlockEditors();
  renderUserMessageCodeBlocks();
  syncAllTriggerEffortBadges();
  startObserver();
})(__CSS_PLACEHOLDER__, __VERSION_PLACEHOLDER__);
