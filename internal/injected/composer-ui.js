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
  const SIDEBAR_RING_RADIUS = 4.6;
  const SIDEBAR_RING_CIRCUMFERENCE = 2 * Math.PI * SIDEBAR_RING_RADIUS;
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
  let popoverEl = null;
  let observer = null;
  let remountTimer = null;
  let lastPayload = null;
  let lastPopoverSig = '';
  let lastHostSig = '';
  let hoverSlotKey = null;
  let hoverAnchorEl = null;
  let activeNativeDialogSlotKey = null;
  let cachedTrajCtx = null;
  const knownSidebarMap = new Map(); // convId -> { percent, level, compactionCount }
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

  function findRightToolbarAnchor(composerBox) {
    if (!composerBox || typeof composerBox.querySelector !== 'function') return null;
    const ctxInd = composerBox.querySelector('[data-testid="context-usage-indicator"]');
    const permBtn = composerBox.querySelector('[data-testid="permissions-selector-trigger"]');
    const rightGroup =
      ctxInd?.parentNode ||
      permBtn?.parentNode ||
      composerBox.querySelector('.agy-composer-footer > .shrink-0');
    if (!rightGroup) return null;

    if (ctxInd && ctxInd.parentNode === rightGroup) {
      return { toolbar: rightGroup, insertBeforeNode: ctxInd, insertAfter: null, isRight: true, ctxIndBtn: ctxInd };
    }
    if (permBtn && permBtn.parentNode === rightGroup) {
      return { toolbar: rightGroup, insertBeforeNode: null, insertAfter: permBtn, isRight: true, ctxIndBtn: null };
    }
    const lastChild = rightGroup.lastElementChild || null;
    if (lastChild) {
      return { toolbar: rightGroup, insertBeforeNode: lastChild, insertAfter: null, isRight: true, ctxIndBtn: null };
    }
    return { toolbar: rightGroup, insertBeforeNode: null, insertAfter: null, isRight: true, ctxIndBtn: null };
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
              const rightAnchor = findRightToolbarAnchor(cur);
              const anchor = rightAnchor || { ...findHorizontalRowAnchor(modelBtn, cur), insertBeforeNode: null, isRight: false, ctxIndBtn: null };
              primaryMatches.push({ composerBox: cur, modelBtn, ...anchor, isSide });
            }
            break;
          }
          if ((isCard || isSide) && buttons[0]?.parentNode) {
            const anchorBtn = buttons[1]?.parentNode ? buttons[1] : buttons[0];
            if (!seenBoxes.has(cur)) {
              seenBoxes.add(cur);
              const rightAnchor = findRightToolbarAnchor(cur);
              const anchor = rightAnchor || { ...findHorizontalRowAnchor(anchorBtn, cur), insertBeforeNode: null, isRight: false, ctxIndBtn: null };
              primaryMatches.push({ composerBox: cur, modelBtn: anchorBtn, ...anchor, isSide });
            }
            break;
          }
          if (hasFooter && buttons[1]?.parentNode) {
            const rightAnchor = findRightToolbarAnchor(cur);
            const anchor = rightAnchor || { ...findHorizontalRowAnchor(buttons[1], cur), insertBeforeNode: null, isRight: false, ctxIndBtn: null };
            fallbackMatch = { composerBox: cur, modelBtn: buttons[1], ...anchor, isSide };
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

  function ensurePopover() {
    popoverEl = doc.getElementById('agy-composer-popover');
    if (!popoverEl) {
      popoverEl = doc.createElement('div');
      popoverEl.id = 'agy-composer-popover';
      popoverEl.setAttribute('data-agy-own', '1');
      doc.body.appendChild(popoverEl);
    }
    return popoverEl;
  }

  function hidePopover() {
    hoverSlotKey = null;
    hoverAnchorEl = null;
    if (popoverEl) popoverEl.style.display = 'none';
  }

  function positionPopover(anchorPill) {
    if (!popoverEl || !anchorPill) return;
    const rect = anchorPill.getBoundingClientRect();
    const popWidth = 270;
    const winW = window.innerWidth || 1280;
    const isRightSide = Boolean(anchorPill.closest?.('.agy-composer-telemetry[data-agy-right="1"]'));
    const rawLeft = isRightSide ? rect.right - popWidth : rect.left;
    const left = Math.max(8, Math.min(winW - popWidth - 8, rawLeft));
    const top = Math.max(8, rect.top - 10);
    popoverEl.style.left = `${Math.round(left)}px`;
    popoverEl.style.top = `${Math.round(top)}px`;
    popoverEl.style.transform = 'translateY(-100%)';
  }

  function injectIntoNativeContextPanel() {
    const panel = doc.querySelector('[data-testid="context-usage-panel"]');
    if (!panel) return;
    const slot =
      (activeNativeDialogSlotKey && slots.get(activeNativeDialogSlotKey)) ||
      slots.get('main') ||
      slots.values().next().value ||
      null;
    const data = slot?.popoverData;
    if (!data) return;

    const sig = `${data.cacheRead}|${data.cacheHit.toFixed(2)}|${data.inputNew}|${data.outTok}|${data.tokPerSec ?? ''}|${data.compactionCount}|${data.modelText}|${data.estBadge}`;
    let extra = panel.querySelector('.agy-native-telemetry');
    if (extra && extra.getAttribute('data-agy-sig') === sig) return;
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
      ['Cache read', `${fmtExact(data.cacheRead)} (${data.cacheHit.toFixed(2)}% hit)`],
      ['New input', fmtExact(data.inputNew)],
      ['Last output', `${fmtExact(data.outTok)} tok (${fmtSpeed(data.tokPerSec)})`],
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

    const modelLine = doc.createElement('div');
    modelLine.className = 'agy-native-model';
    modelLine.textContent = `Model: ${data.modelText}${data.estBadge}`;
    extra.appendChild(modelLine);
  }

  function renderPopoverDom(data, theme) {
    if (!popoverEl || !data) return;
    const sig = `${theme}|${data.slotTitle}|${data.ringZone}|${data.pct.toFixed(1)}|${data.cur}|${data.lim}|${data.prefix}|${data.rem}|${data.cacheRead}|${data.cacheHit.toFixed(2)}|${data.inputNew}|${data.outTok}|${data.tokPerSec ?? ''}|${data.compactionCount}|${data.modelText}|${data.estBadge}`;
    if (sig === lastPopoverSig && popoverEl.children && popoverEl.children.length > 0) return;
    lastPopoverSig = sig;
    popoverEl.setAttribute('data-agy-theme', theme);
    popoverEl.setAttribute('data-ring-zone', data.ringZone);
    popoverEl.textContent = '';

    const header = doc.createElement('div');
    header.className = 'agy-pop-header';
    const hTitle = doc.createElement('span');
    hTitle.textContent = data.slotTitle || 'Context Window';
    const hPct = doc.createElement('span');
    hPct.className = 'agy-pop-pct';
    hPct.textContent = fmtPct(data.pct);
    header.appendChild(hTitle);
    header.appendChild(hPct);
    popoverEl.appendChild(header);

    const compactLabel =
      data.compactionCount === 0
        ? '0'
        : `${data.compactionCount} ${data.compactionCount === 1 ? 'time' : 'times'}`;

    const rows = [
      ['Context', `${fmtExact(data.cur)} / ${data.prefix}${fmtExact(data.lim)} tokens`],
      ['Remaining', `${fmtExact(data.rem)} tokens`],
      ['Cache read', `${fmtExact(data.cacheRead)} (${data.cacheHit.toFixed(2)}% hit)`],
      ['New input', fmtExact(data.inputNew)],
      ['Last output', `${fmtExact(data.outTok)} tok (${fmtSpeed(data.tokPerSec)})`],
      ['Compactions', compactLabel],
    ];
    for (const [label, val] of rows) {
      const row = doc.createElement('div');
      row.className = 'agy-pop-row';
      const lEl = doc.createElement('span');
      lEl.className = 'agy-pop-label';
      lEl.textContent = label;
      const vEl = doc.createElement('span');
      vEl.className = 'agy-pop-val';
      vEl.textContent = val;
      row.appendChild(lEl);
      row.appendChild(vEl);
      popoverEl.appendChild(row);
    }

    const muted = doc.createElement('div');
    muted.className = 'agy-pop-muted';
    muted.textContent = `Model: ${data.modelText}${data.estBadge}`;
    popoverEl.appendChild(muted);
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
    speedPill.className = 'agy-pill';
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

    const attachPopoverHover = (el) => {
      el.addEventListener('mouseenter', () => {
        if (doc.querySelector('[data-testid="context-usage-panel"]')) return;
        hoverSlotKey = slotKey;
        hoverAnchorEl = el;
        const slot = slots.get(slotKey);
        ensurePopover();
        if (slot && slot.popoverData) {
          renderPopoverDom(slot.popoverData, detectTheme(slot.composerBox));
        }
        positionPopover(el);
        popoverEl.style.display = 'block';
      });
      el.addEventListener('mouseleave', () => {
        if (hoverSlotKey === slotKey && hoverAnchorEl === el) hidePopover();
      });
    };
    attachPopoverHover(ctxPill);
    attachPopoverHover(cachePill);

    ctxPill.addEventListener('click', (ev) => {
      const slot = slots.get(slotKey);
      const nativeBtn =
        slot?.ctxIndBtn && slot.ctxIndBtn.isConnected
          ? slot.ctxIndBtn
          : slot?.composerBox?.querySelector?.('[data-testid="context-usage-indicator"]');
      if (!nativeBtn) return;
      ev.preventDefault();
      ev.stopPropagation();
      hidePopover();
      activeNativeDialogSlotKey = slotKey;
      try {
        nativeBtn.click();
      } catch {
        // ignore click forwarding failure
      }
      window.setTimeout(injectIntoNativeContextPanel, 20);
    });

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
    };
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
    if (hoverSlotKey === slot.slotKey) hidePopover();
    try { slot.rootEl?.remove(); } catch { /* ignore */ }
    try { slot.glowEl?.remove(); } catch { /* ignore */ }
  }

  function mountIfNeeded() {
    ensureStyle();
    ensurePopover();

    const anchors = findAllComposerAnchors();
    if (anchors.length === 0) {
      for (const slot of slots.values()) removeSlotNodes(slot);
      slots.clear();
      hidePopover();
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
      const { slotKey, composerBox, modelBtn, toolbar, insertBeforeNode, insertAfter, isRight, ctxIndBtn } = anchor;
      let slot = slots.get(slotKey);
      if (slot && slot.composerBox === composerBox && isSlotConnected(slot)) {
        slot.modelBtn = modelBtn;
        slot.ctxIndBtn = ctxIndBtn || composerBox.querySelector?.('[data-testid="context-usage-indicator"]') || null;
        slot.rootEl.setAttribute('data-agy-right', isRight ? '1' : '0');
        continue;
      }
      if (slot) {
        removeSlotNodes(slot);
      }
      const theme = detectTheme(composerBox);
      slot = buildSlotNodes(slotKey, theme);
      slot.composerBox = composerBox;
      slot.modelBtn = modelBtn;
      slot.ctxIndBtn = ctxIndBtn || composerBox.querySelector?.('[data-testid="context-usage-indicator"]') || null;
      slot.rootEl.setAttribute('data-agy-right', isRight ? '1' : '0');

      if (insertBeforeNode && insertBeforeNode.parentNode === toolbar) {
        toolbar.insertBefore(slot.rootEl, insertBeforeNode);
      } else if (insertAfter && insertAfter.parentNode === toolbar) {
        toolbar.insertBefore(slot.rootEl, insertAfter.nextSibling);
      } else {
        toolbar.appendChild(slot.rootEl);
      }
      try {
        const cs = window.getComputedStyle(composerBox);
        if (cs && cs.position === 'static') {
          composerBox.style.position = 'relative';
        }
      } catch {
        // ignore
      }
      composerBox.insertBefore(slot.glowEl, composerBox.firstChild);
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

  function collectSidebarState() {
    const rows = queryAllByTestId(doc.body, 'conversation-row-sidebar');
    const seen = new Set();
    const sidebarIds = [];
    const runningSidebarIds = [];
    for (const row of rows) {
      const id = extractRowConversationId(row);
      if (id && !seen.has(id)) {
        seen.add(id);
        sidebarIds.push(id);
        if (findDescendantByTestId(row, 'status-loading-spinner')) {
          runningSidebarIds.push(id);
        }
        if (sidebarIds.length >= 80) break;
      }
    }
    return { rows, sidebarIds, runningSidebarIds };
  }

  function renderSlot(slot, telemetry, cfg, isGenerating) {
    if (!slot || !isSlotConnected(slot)) return;
    const theme = detectTheme(slot.composerBox);
    const features = cfg.features || { context: true, cache: true, speed: true, glow: true, sidebar: true };
    const glowMode = cfg.glowMode || 'always';
    const showExactOnBar = Boolean(cfg.showExactOnBar);

    slot.rootEl.setAttribute('data-agy-theme', theme);
    try {
      const rect = slot.composerBox.getBoundingClientRect();
      const narrow = Boolean(rect && rect.width > 0 && rect.width < 480);
      const ultraNarrow = Boolean(rect && rect.width > 0 && rect.width < 320);
      slot.rootEl.className = ultraNarrow
        ? 'agy-composer-telemetry agy-narrow agy-ultra-narrow'
        : narrow
          ? 'agy-composer-telemetry agy-narrow'
          : 'agy-composer-telemetry';
    } catch {
      // ignore
    }

    const showCtx = features.context !== false;
    const showCache = features.cache !== false;
    slot.rootEl.setAttribute('data-agy-ctx-on', showCtx ? '1' : '0');
    const nativeBtn =
      slot.ctxIndBtn && slot.ctxIndBtn.isConnected
        ? slot.ctxIndBtn
        : slot.composerBox?.querySelector?.('[data-testid="context-usage-indicator"]') || null;
    slot.ctxIndBtn = nativeBtn;
    if (!showCtx) {
      slot.ctxPillEl.style.display = 'none';
      if (!showCache && hoverSlotKey === slot.slotKey) hidePopover();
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
      if (!showCache && hoverAnchorEl === slot.cachePillEl) hidePopover();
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
      slot.ctxTextEl.textContent = `${fmtPct(pct)} · ${curStr} / ${limStr}`;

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

      if (hoverSlotKey === slot.slotKey) {
        if (doc.querySelector('[data-testid="context-usage-panel"]')) {
          hidePopover();
        } else {
          renderPopoverDom(slot.popoverData, theme);
          positionPopover(hoverAnchorEl || slot.ctxPillEl);
        }
      } else if (!hoverSlotKey && slot.slotKey === 'main') {
        // Keep popover DOM freshly populated with main telemetry for tests & instant hover
        renderPopoverDom(slot.popoverData, theme);
      }
      injectIntoNativeContextPanel();
    }

    if (features.speed === false) {
      slot.speedPillEl.style.display = 'none';
    } else {
      slot.speedPillEl.style.display = 'inline-flex';
      slot.speedTextEl.textContent = fmtSpeed(telemetry.tokPerSec);
      slot.speedPillEl.className = isGenerating ? 'agy-pill agy-generating' : 'agy-pill';
    }

    if (slot.glowEl) {
      const showGlow =
        features.glow !== false &&
        glowMode !== 'off' &&
        (glowMode === 'always' || (glowMode === 'active' && isGenerating));
      slot.glowEl.style.display = showGlow ? 'block' : 'none';
      slot.glowEl.className = isGenerating ? 'agy-composer-glow agy-glow-active' : 'agy-composer-glow';
    }
  }

  function syncRootAttributes(theme, sidebarEnabled, glowEnabled) {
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
  }

  function buildSidebarBadge(theme) {
    const wrap = doc.createElement('span');
    wrap.className = 'agy-sidebar-telemetry';
    wrap.setAttribute('data-agy-own', '1');
    wrap.setAttribute('data-agy-theme', theme);
    wrap.setAttribute('data-ring-zone', 'low');

    const ringSvg = svgEl('svg', { class: 'agy-sidebar-ring-svg', viewBox: '0 0 14 14', 'aria-hidden': 'true' });
    ringSvg.appendChild(svgEl('circle', { class: 'agy-sidebar-ring-track', cx: '7', cy: '7', r: SIDEBAR_RING_RADIUS }));
    const ringFill = svgEl('circle', {
      class: 'agy-sidebar-ring-fill',
      cx: '7',
      cy: '7',
      r: SIDEBAR_RING_RADIUS,
      'stroke-dasharray': SIDEBAR_RING_CIRCUMFERENCE.toFixed(2),
      'stroke-dashoffset': SIDEBAR_RING_CIRCUMFERENCE.toFixed(2),
    });
    ringSvg.appendChild(ringFill);
    wrap.appendChild(ringSvg);

    const pctEl = doc.createElement('span');
    pctEl.className = 'agy-sidebar-pct';
    pctEl.textContent = '0%';
    wrap.appendChild(pctEl);

    const sideDotEl = doc.createElement('span');
    sideDotEl.className = 'agy-sidebar-side-dot';
    sideDotEl.setAttribute('aria-hidden', 'true');
    sideDotEl.setAttribute('title', 'Side chat running');
    wrap.appendChild(sideDotEl);

    const compactEl = doc.createElement('span');
    compactEl.className = 'agy-sidebar-compact';
    compactEl.textContent = '';
    wrap.appendChild(compactEl);

    return wrap;
  }

  function computeActiveSideRunningSet(payloadSideRunningIds) {
    const set = new Set();
    if (Array.isArray(payloadSideRunningIds)) {
      for (const id of payloadSideRunningIds) {
        if (id) set.add(id);
      }
    }
    const mainConvId = detectMainConversationId();
    if (mainConvId) {
      for (const [slotKey, slot] of slots.entries()) {
        if (slotKey !== 'main' && isSlotConnected(slot) && detectGenerating(slot.composerBox)) {
          set.add(mainConvId);
          break;
        }
      }
    }
    return set;
  }

  function renderSidebar(sidebarMap, theme, enabled, glowEnabled = true, sideRunningIds = null) {
    syncRootAttributes(theme, enabled, glowEnabled);
    if (sidebarMap && typeof sidebarMap === 'object') {
      for (const [id, info] of Object.entries(sidebarMap)) {
        if (info) knownSidebarMap.set(id, info);
      }
    }
    const rows = queryAllByTestId(doc.body, 'conversation-row-sidebar');
    if (!enabled) {
      for (const el of doc.querySelectorAll('.agy-sidebar-telemetry, .agy-sidebar-side-dot-only')) {
        el.remove();
      }
      for (const row of rows) {
        row.removeAttribute('data-agy-side-running');
      }
      return;
    }

    const sideRunningSet = computeActiveSideRunningSet(sideRunningIds);

    for (const row of rows) {
      const id = extractRowConversationId(row);
      const isSideRunning = Boolean(id && sideRunningSet.has(id));
      if (isSideRunning) {
        if (row.getAttribute('data-agy-side-running') !== '1') {
          row.setAttribute('data-agy-side-running', '1');
        }
      } else if (row.hasAttribute('data-agy-side-running')) {
        row.removeAttribute('data-agy-side-running');
      }

      const info = id ? (sidebarMap?.[id] ?? knownSidebarMap.get(id) ?? null) : null;
      const statusEl = row.querySelector('.agy-row-status');
      const existing = row.querySelector('.agy-sidebar-telemetry');
      const standaloneDot = row.querySelector('.agy-sidebar-side-dot-only');

      if (!info || !statusEl) {
        if (existing) existing.remove();
        if (isSideRunning && statusEl) {
          if (!standaloneDot) {
            const dot = doc.createElement('span');
            dot.className = 'agy-sidebar-side-dot agy-sidebar-side-dot-only';
            dot.setAttribute('data-agy-own', '1');
            dot.setAttribute('aria-hidden', 'true');
            dot.setAttribute('title', 'Side chat running');
            statusEl.insertBefore(dot, statusEl.firstChild);
          }
        } else if (standaloneDot) {
          standaloneDot.remove();
        }
        continue;
      }

      if (standaloneDot) standaloneDot.remove();

      const pct = Number.isFinite(info.percent) ? Math.max(0, info.percent) : 0;
      const level = info.level || 'normal';
      const ringZone = getRingZone(pct, level);
      const compactionCount =
        Number.isFinite(info.compactionCount) && info.compactionCount > 0
          ? Math.floor(info.compactionCount)
          : 0;
      const sig = `${theme}|${ringZone}|${Math.round(pct)}|${compactionCount}`;

      let badge = existing;
      if (!badge) {
        badge = buildSidebarBadge(theme);
        statusEl.insertBefore(badge, statusEl.firstChild);
      } else if (badge.parentNode !== statusEl) {
        statusEl.insertBefore(badge, statusEl.firstChild);
      }

      if (badge.getAttribute('data-agy-sig') === sig) continue;
      badge.setAttribute('data-agy-sig', sig);
      badge.setAttribute('data-agy-theme', theme);
      badge.setAttribute('data-ring-zone', ringZone);

      const ringFill = badge.querySelector('.agy-sidebar-ring-fill');
      if (ringFill) {
        const clamped = Math.max(0, Math.min(100, pct));
        const offset = SIDEBAR_RING_CIRCUMFERENCE * (1 - clamped / 100);
        ringFill.setAttribute('stroke-dashoffset', offset.toFixed(2));
        ringFill.style.opacity = clamped > 0 ? '1' : '0';
      }
      const pctEl = badge.querySelector('.agy-sidebar-pct');
      if (pctEl) {
        pctEl.textContent = `${Math.round(pct)}%`;
      }
      const compactEl = badge.querySelector('.agy-sidebar-compact');
      if (compactEl) {
        if (compactionCount > 0) {
          compactEl.style.display = 'inline-block';
          compactEl.textContent = `${compactionCount}x`;
        } else {
          compactEl.style.display = 'none';
          compactEl.textContent = '';
        }
      }
    }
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
      renderSlot(mainSlot, payload.telemetry || {}, cfg, isGenerating);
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
    if (features.hideMissingProjects === false) {
      window.__agyHiddenProjects = new Set();
    } else if (Array.isArray(payload.hiddenProjectIds)) {
      window.__agyHiddenProjects = new Set(payload.hiddenProjectIds);
    }
    renderSidebar(payload.sidebar, theme, features.sidebar !== false, glowEnabled, payload.sideRunningParentIds);
  }

  function isOwnNode(node) {
    let cur = node;
    while (cur) {
      if (cur === popoverEl || cur === styleEl) return true;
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

  function collectAppContexts() {
    const out = {};
    const ctx = getTrajContext();
    if (!ctx || typeof ctx.getAgentStates !== 'function') return out;
    try {
      const map = ctx.getAgentStates();
      if (!map || typeof map[Symbol.iterator] !== 'function') return out;
      for (const [id] of map) {
        if (!id) continue;
        const st = ctx.peek(id)?.getState?.();
        const u = extractContextUsageFromState(st);
        if (u) out[id] = u;
      }
    } catch {
      // ignore
    }
    return out;
  }

  function computeHostSnapshot() {
    const mainConvId = detectMainConversationId();
    const mainSlot = slots.get('main') || null;
    const mainModelLabel =
      mainSlot && mainSlot.modelBtn && mainSlot.modelBtn.isConnected
        ? String(mainSlot.modelBtn.textContent || '').trim() || null
        : null;
    const mainAppContext = readAppContextUsage(mainConvId);
    const appContexts = collectAppContexts();
    if (mainConvId && mainAppContext) {
      appContexts[mainConvId] = mainAppContext;
    }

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
        if (meta.conversationId && sideAppCtx) {
          appContexts[meta.conversationId] = sideAppCtx;
        }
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

    const { sidebarIds, runningSidebarIds } = collectSidebarState();
    return {
      conversationId: mainConvId,
      modelLabel: mainModelLabel,
      isGenerating: mainSlot ? detectGenerating(mainSlot.composerBox) : false,
      mounted: slots.size > 0,
      appContext: mainAppContext,
      appContexts,
      composers,
      sidebarIds,
      runningSidebarIds,
    };
  }

  function notifyDaemonIfNeeded() {
    if (typeof window.__agyNotify !== 'function') return;
    const snap = computeHostSnapshot();
    const unseenSidebar = snap.sidebarIds.filter((id) => !knownSidebarMap.has(id));
    const composerSig = snap.composers
      .map((c) => `${c.slot}:${c.conversationId || ''}:${c.modelLabel || ''}:${c.isGenerating ? 1 : 0}:${c.hasMessages ? 1 : 0}:${c.hintText || ''}:${c.appContext ? `${c.appContext.usedTokens}/${c.appContext.maxTokens}` : ''}`)
      .join('|');
    const sig = `${snap.conversationId || ''}|${composerSig}|run:${snap.runningSidebarIds.join(',')}|unseen:${unseenSidebar.join(',')}`;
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
        renderSidebar(lastPayload?.sidebar || null, detectTheme(), features.sidebar !== false, glowEnabled, lastPayload?.sideRunningParentIds);
        injectIntoNativeContextPanel();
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
    hidePopover();
    for (const slot of slots.values()) removeSlotNodes(slot);
    slots.clear();
    knownSidebarMap.clear();
    const htmlEl = doc.documentElement;
    if (htmlEl && typeof htmlEl.removeAttribute === 'function') {
      htmlEl.removeAttribute('data-agy-theme');
      htmlEl.removeAttribute('data-agy-sidebar');
      htmlEl.removeAttribute('data-agy-sidebar-glow');
    }
    for (const row of queryAllByTestId(doc.body, 'conversation-row-sidebar')) {
      row.removeAttribute('data-agy-side-running');
    }
    for (const sel of [
      '.agy-composer-telemetry',
      '.agy-composer-glow',
      '.agy-native-telemetry',
      '.agy-sidebar-telemetry',
      '.agy-sidebar-side-dot-only',
      '.agy-sidebar-pin',
      '.agy-sidebar-running-border',
      '#agy-composer-telemetry',
      '#agy-composer-glow',
      '#agy-composer-popover',
      '#agy-composer-style',
    ]) {
      for (const el of doc.querySelectorAll(sel)) {
        el.remove();
      }
    }
    popoverEl = null;
    styleEl = null;
    lastPopoverSig = '';
    lastHostSig = '';
    activeNativeDialogSlotKey = null;
    cachedTrajCtx = null;
    if (window.__agyHiddenProjects) {
      window.__agyHiddenProjects = new Set();
    }
    delete window.__agyComposer;
  }

  window.__agyComposer = {
    version: VERSION,
    update: render,
    getHostState() {
      mountIfNeeded();
      return computeHostSnapshot();
    },
    destroy,
  };

  mountIfNeeded();
  syncRootAttributes(detectTheme(), true, true);
  startObserver();
})(__CSS_PLACEHOLDER__, __VERSION_PLACEHOLDER__);
