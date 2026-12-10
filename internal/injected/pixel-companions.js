(() => {
  'use strict';
  if (typeof window === 'undefined' || typeof document === 'undefined') return;

  if (window.__agyPixelCompanions && typeof window.__agyPixelCompanions.destroy === 'function') {
    try { window.__agyPixelCompanions.destroy(); } catch { /* ignore */ }
  }

  const doc = document;
  const STAGE_H = 168;
  const COMPACT_STAGE_H = 126;
  const P = 2;
  const SPRITE_W = 14 * P; // 28px
  const SPRITE_H = 13 * P; // 26px
  const STACK_STEP = 22;
  const COMPACT_STACK_STEP = 16;
  const MAX_STACK = 5;
  const MAX_WEATHER_PARTICLES = 24;
  const STORAGE_KEY = 'agy_pixel_companions_v1';
  const DROP_GRACE_MS = 25000;
  const FAVORITE_TREATS = { cat: '🐟', shiba: '🍖', frog: '🫐', owl: '🍪', bunny: '🥕' };

  const PET_DEFS = [
    { id: 'cat',   name: 'Mochi', label: 'Mochi (Purple Cat)', species: 'cat',   body: '#9b6dff', shade: '#6e42d6', belly: '#e6d8ff', earIn: '#f48fb1', eye: '#fde047', accent: '#c4b5fd' },
    { id: 'shiba', name: 'Yuzu',  label: 'Yuzu (Shiba)',       species: 'shiba', body: '#f59e42', shade: '#c96f1d', belly: '#fff3d6', earIn: '#9a4c10', eye: '#1f2937', accent: '#fde68a' },
    { id: 'frog',  name: 'Kero',  label: 'Kero (Mint Frog)',   species: 'frog',  body: '#4ade80', shade: '#16a34a', belly: '#dcfce7', earIn: '#f9a8d4', eye: '#111827', accent: '#86efac' },
    { id: 'owl',   name: 'Poko',  label: 'Poko (Sky Owl)',     species: 'owl',   body: '#38bdf8', shade: '#0284c7', belly: '#e0f2fe', earIn: '#fbbf24', eye: '#fef08a', accent: '#bae6fd' },
    { id: 'bunny', name: 'Mimi',  label: 'Mimi (Peach Bunny)', species: 'bunny', body: '#fed7aa', shade: '#ea9b5c', belly: '#fff7ed', earIn: '#f9a8d4', eye: '#3b2f2f', accent: '#ffedd5' },
  ];

  const PROPS = [
    { id: 'sky-orb',  num: 1,  fx: 0.30, y: STAGE_H - 42, w: 18, h: 18, dayName: 'Sun',           nightName: 'Crescent Moon' },
    { id: 'sky-env',  num: 2,  fx: 0.68, y: STAGE_H - 40, w: 26, h: 14, dayName: 'Fluffy Cloud',  nightName: 'Star Cluster' },
    { id: 'cottage',  num: 3,  fx: 0.06, y: 142, w: 30, h: 26, dayName: 'Cozy Cottage',  nightName: 'Lit Cottage' },
    { id: 'tree',     num: 4,  fx: 0.16, y: 132, w: 28, h: 36, dayName: 'Oak Tree',      nightName: 'Firefly Tree' },
    { id: 'lantern',  num: 5,  fx: 0.25, y: 136, w: 16, h: 32, dayName: 'Lamp Post',     nightName: 'Glowing Lantern' },
    { id: 'sprout',   num: 6,  fx: 0.34, y: 152, w: 18, h: 16, dayName: 'Potted Sprout', nightName: 'Glow-Shroom' },
    { id: 'bench',    num: 7,  fx: 0.44, y: 154, w: 32, h: 14, dayName: 'Park Bench',    nightName: 'Moonlit Bench' },
    { id: 'campfire', num: 8,  fx: 0.54, y: 150, w: 22, h: 18, dayName: 'Camp Logs',     nightName: 'Crackling Fire' },
    { id: 'mug',      num: 9,  fx: 0.63, y: 156, w: 16, h: 12, dayName: 'Coffee Mug',    nightName: 'Chamomile Tea' },
    { id: 'scope',    num: 10, fx: 0.74, y: 146, w: 20, h: 22, dayName: 'Telescope',     nightName: 'Stargazer Scope' },
    { id: 'pond',     num: 11, fx: 0.88, y: 160, w: 42, h: 8,  dayName: 'Sunlit Pond',   nightName: 'Moon Pond' },
  ];

  // --- Pure testable helpers ---

  function resolveTimeOfDay(dayNightMode, hour) {
    if (dayNightMode === 'dawn' || dayNightMode === 'day' || dayNightMode === 'dusk' || dayNightMode === 'night') {
      return dayNightMode;
    }
    let h = hour;
    if (!Number.isFinite(h)) {
      const d = new Date();
      h = d.getHours() + d.getMinutes() / 60;
    }
    if (h >= 5 && h < 9.5) return 'dawn';
    if (h >= 9.5 && h < 13.5) return 'day';
    if (h >= 13.5 && h < 15) return 'dusk';
    return 'night';
  }

  function resolveWeatherMode(weatherMode, timeOfDay, nowMsVal) {
    if (weatherMode === 'clear' || weatherMode === 'rain' || weatherMode === 'snow' || weatherMode === 'stars') {
      return weatherMode;
    }
    const ts = Number.isFinite(nowMsVal) ? nowMsVal : Date.now();
    const slot = Math.floor(ts / (25 * 60 * 1000));
    const h = (Math.imul(slot ^ 0x9e3779b9, 2654435761) >>> 0) % 100;
    const tod = timeOfDay || 'day';
    if (tod === 'night') {
      if (h < 65) return 'stars';
      if (h < 83) return 'snow';
      return 'rain';
    }
    if (tod === 'dusk') {
      if (h < 55) return 'clear';
      if (h < 80) return 'rain';
      return 'stars';
    }
    if (tod === 'dawn') {
      return h < 72 ? 'clear' : 'rain';
    }
    return h < 78 ? 'clear' : 'rain';
  }

  function propCenterX(propId, width) {
    const pr = PROPS.find((p) => p.id === propId);
    return pr ? pr.fx * width : -999;
  }

  function getPetEffect(petInfo, env) {
    if (!petInfo || !env) return null;
    const width = env.width > 0 ? env.width : 600;
    const cx = petInfo.x + SPRITE_W / 2;
    const depth = petInfo.depth || 0;
    const chainLen = petInfo.chainLen || 1;
    const hasChild = Boolean(petInfo.hasChild);
    const isNight = Boolean(env.isNight);
    const mode = env.mode || 'awake';

    if (petInfo.id === 'cat') {
      if ((depth === 4 && chainLen === 5) || mode === 'generating' || (isNight && depth >= 2 && !hasChild && mode !== 'dozing')) {
        return { id: 'cape', label: '🌈 Aurora Cape' };
      }
      return null;
    }
    if (petInfo.id === 'shiba') {
      const nearFire = isNight && Math.abs(cx - propCenterX('campfire', width)) < 68;
      if (mode === 'generating' || nearFire) {
        return { id: 'scarf', label: '🔥 Cheer Scarf' };
      }
      return null;
    }
    if (petInfo.id === 'frog') {
      const nearPond = Math.abs(cx - propCenterX('pond', width)) < 78;
      if ((nearPond || !isNight) && mode !== 'dozing') {
        return { id: 'lotus', label: '🪷 Lotus Hat' };
      }
      return null;
    }
    if (petInfo.id === 'owl') {
      const nearScope = Math.abs(cx - propCenterX('scope', width)) < 68;
      if ((isNight && mode !== 'dozing') || nearScope || depth >= 2) {
        return { id: 'wizard', label: '🌙 Starlight Hat' };
      }
      return null;
    }
    if (petInfo.id === 'bunny') {
      if (mode === 'dozing') {
        return { id: 'cloud', label: '☁️ Dream Cloud' };
      }
      const nearFlora = Math.abs(cx - propCenterX('tree', width)) < 65 || Math.abs(cx - propCenterX('sprout', width)) < 55;
      if (!isNight || nearFlora || mode === 'generating') {
        return { id: 'crown', label: '🌸 Blossom Crown' };
      }
      return null;
    }
    return null;
  }

  function computeStackDetach(list, targetId) {
    const out = list.map((p) => ({ ...p }));
    const target = out.find((p) => p.id === targetId);
    if (!target) return out;
    const child = out.find((p) => p.parentId === targetId);
    if (child) {
      child.parentId = target.parentId;
    }
    target.parentId = null;
    return out;
  }

  function clampSavedState(rawJSON) {
    if (typeof rawJSON !== 'string' || !rawJSON.trim()) return null;
    let parsed;
    try {
      parsed = JSON.parse(rawJSON);
    } catch {
      return null;
    }
    if (!parsed || typeof parsed !== 'object' || !parsed.pets || typeof parsed.pets !== 'object') {
      return null;
    }
    const validIds = new Set(PET_DEFS.map((d) => d.id));
    const result = {};
    for (const id of validIds) {
      const item = parsed.pets[id];
      if (!item || typeof item !== 'object') continue;
      let fx = Number(item.fx);
      if (!Number.isFinite(fx)) fx = 0.5;
      fx = Math.max(0.04, Math.min(0.96, fx));
      let parentId = typeof item.parentId === 'string' && validIds.has(item.parentId) && item.parentId !== id
        ? item.parentId
        : null;
      result[id] = { fx, parentId };
    }
    // Break any parent cycles or duplicate children
    const claimedParents = new Set();
    for (const id of validIds) {
      const entry = result[id];
      if (!entry || !entry.parentId) continue;
      if (claimedParents.has(entry.parentId)) {
        entry.parentId = null;
        continue;
      }
      // Cycle check
      const seen = new Set([id]);
      let cur = entry.parentId;
      let depth = 1;
      let bad = false;
      while (cur) {
        if (seen.has(cur) || depth >= MAX_STACK) {
          bad = true;
          break;
        }
        seen.add(cur);
        cur = result[cur]?.parentId || null;
        depth++;
      }
      if (bad) {
        entry.parentId = null;
      } else {
        claimedParents.add(entry.parentId);
      }
    }
    return result;
  }

  function buildSpeechQueue(lines) {
    if (!Array.isArray(lines)) return [];
    const validIds = new Set(PET_DEFS.map((d) => d.id));
    return lines
      .filter((ln) => ln && validIds.has(ln.pet) && typeof ln.text === 'string' && ln.text.trim())
      .slice(0, 3)
      .map((ln) => ({
        pet: ln.pet,
        text: ln.text.trim().slice(0, 120),
        durationMs: Math.max(2400, Math.min(5000, Number(ln.durationMs) || 3400)),
      }));
  }

  const SNOW_FALLBACK_LIFT_PX = 6;

  function computeSnowLift(composerRect, capRects, hasHideSnow) {
    if (!composerRect || (!hasHideSnow && (!Array.isArray(capRects) || capRects.length === 0))) {
      return 0;
    }
    const minW = (composerRect.width || 0) * 0.5;
    let bestLift = 0;
    if (Array.isArray(capRects)) {
      for (const cap of capRects) {
        if (!cap) continue;
        if (
          cap.width >= minW &&
          cap.height >= 4 &&
          cap.height <= 36 &&
          cap.top < composerRect.top &&
          cap.bottom >= composerRect.top - 6
        ) {
          const lift = Math.max(4, Math.min(12, Math.round(composerRect.top - cap.top) - 2));
          if (lift > bestLift) bestLift = lift;
        }
      }
    }
    if (bestLift > 0) return bestLift;
    return hasHideSnow ? SNOW_FALLBACK_LIFT_PX : 0;
  }

  function pickAnchorRect(innerRect, ancestorCandidates) {
    if (!innerRect) return { rect: null, index: -1 };
    let best = innerRect;
    let bestIdx = -1;
    if (!Array.isArray(ancestorCandidates)) return { rect: best, index: bestIdx };
    for (let i = 0; i < ancestorCandidates.length && i < 3; i++) {
      const cand = ancestorCandidates[i];
      if (!cand || !cand.rect || !cand.hasHeaderOrChrome) continue;
      const ar = cand.rect;
      if (
        ar.width >= innerRect.width - 8 &&
        ar.width <= innerRect.width + 32 &&
        Math.abs(ar.left - innerRect.left) <= 20 &&
        Math.abs(ar.bottom - innerRect.bottom) <= 24 &&
        ar.top < best.top &&
        innerRect.top - ar.top <= 120
      ) {
        best = ar;
        bestIdx = i;
      }
    }
    return { rect: best, index: bestIdx };
  }

  const MAX_PARTICLES = 90;

  function pickSpeciesTrick(species) {
    switch (species) {
      case 'cat': return 'aurora_blink';
      case 'shiba': return 'shiba_spin';
      case 'frog': return 'frog_leap';
      case 'owl': return 'owl_hover';
      case 'bunny': return 'bunny_hops';
      default: return 'backflip';
    }
  }

  function chooseNextAction(pet, env, roll) {
    const r = Number.isFinite(roll) ? roll : Math.random();
    const chainLen = (env && env.chainLen) || 1;
    const stayInPlace = Boolean(env && env.stayInPlace);
    const nearProp = Boolean(env && env.nearProp);
    const generating = Boolean(env && env.isGenerating);

    if (chainLen >= 4) {
      if (generating && r < 0.45) return 'dance';
      return r < 0.25 ? 'dance' : 'stand';
    }
    if (stayInPlace) {
      if (r < 0.28) return 'dance';
      if (r < 0.46) return 'trick';
      if (r < 0.58) return 'backflip';
      if (nearProp && r < 0.78) return 'prop_chill';
      return 'stand';
    }
    if (generating) {
      if (r < 0.28) return 'dance';
      if (r < 0.50) return 'trick';
      if (r < 0.66) return 'zoomies';
      if (r < 0.80) return 'backflip';
      return 'walk';
    }
    if (r < 0.26) return 'walk';
    if (r < 0.40) return 'zoomies';
    if (r < 0.54) return 'dance';
    if (r < 0.66) return 'trick';
    if (r < 0.76) return 'backflip';
    if (nearProp && r < 0.88) return 'prop_chill';
    return 'stand';
  }

  function applyTossPhysics(pet, width, groundY, dtScale = 1) {
    const dt = Number.isFinite(dtScale) && dtScale > 0 ? dtScale : 1;
    const minX = 8;
    const sw = getSpriteW();
    const maxX = Math.max(minX, (width || 600) - sw - 8);
    let landed = false;
    let bounced = false;

    pet.vy += 0.95 * dt;
    pet.x += pet.vx * dt;
    pet.y += pet.vy * dt;

    if (pet.x < minX) {
      pet.x = minX;
      pet.vx = Math.abs(pet.vx) * 0.62;
      pet.dir = 1;
      bounced = true;
    } else if (pet.x > maxX) {
      pet.x = maxX;
      pet.vx = -Math.abs(pet.vx) * 0.62;
      pet.dir = -1;
      bounced = true;
    }

    if (pet.y >= groundY) {
      pet.y = groundY;
      pet.vy = 0;
      pet.vx *= Math.pow(0.45, dt);
      if (Math.abs(pet.vx) < 0.25) pet.vx = 0;
      pet.squash = 0.45;
      landed = true;
    }
    return { landed, bounced };
  }

  function pickStackClimbPlan(petList, now) {
    if (!Array.isArray(petList) || petList.length < 2) return null;
    const byId = new Map(petList.map((p) => [p.id, p]));
    const childOf = new Map();
    for (const p of petList) {
      if (p.parentId && byId.has(p.parentId)) childOf.set(p.parentId, p);
    }
    const chainOf = (root) => {
      const chain = [root];
      let cur = root;
      let guard = 0;
      while (childOf.has(cur.id) && guard++ < MAX_STACK) {
        cur = childOf.get(cur.id);
        chain.push(cur);
      }
      return chain;
    };

    const stacks = [];
    for (const p of petList) {
      if (!p.parentId && !p.isDragged) {
        const chain = chainOf(p);
        if (chain.length < MAX_STACK) {
          stacks.push({ root: p, top: chain[chain.length - 1], height: chain.length });
        }
      }
    }
    if (stacks.length < 2) return null;

    // Prefer growing an existing stack of height 2..4; otherwise prefer shiba/frog as sturdy base.
    stacks.sort((a, b) => {
      if (b.height !== a.height) return b.height - a.height;
      const baseScore = (id) => (id === 'shiba' ? 2 : id === 'frog' ? 1 : 0);
      return baseScore(b.root.id) - baseScore(a.root.id);
    });
    const target = stacks[0];

    const climbers = petList.filter((p) =>
      p.id !== target.root.id &&
      !p.parentId &&
      !childOf.has(p.id) &&
      !p.isDragged &&
      p.action !== 'climb_approach' &&
      p.action !== 'climb_jump' &&
      (now >= (p.stayUntil || 0)),
    );
    if (climbers.length === 0) return null;

    let climber = null;
    if (target.height === MAX_STACK - 1) {
      // Mochi eagerly claims the 5th-floor aurora throne!
      climber = climbers.find((c) => c.id === 'cat') || climbers[0];
    } else {
      // Save Mochi for the top when other climbers are available
      const nonCat = climbers.filter((c) => c.id !== 'cat');
      climber = nonCat.length > 0 ? nonCat[0] : climbers[0];
    }
    if (!climber) return null;

    return {
      climberId: climber.id,
      rootId: target.root.id,
      topId: target.top.id,
      nextHeight: target.height + 1,
    };
  }

  // --- Runtime state ---

  let hostEl = null;
  let canvasEl = null;
  let ctx = null;
  let tooltipEl = null;
  let bubbleEl = null;
  let bubbleTextEl = null;
  let bubbleShimmerEl = null;
  let gearEl = null;
  let settingsPageEl = null;
  let settingsNavGroupEl = null;
  let settingsStatusEl = null;
  let usagePanelEl = null;
  let pendingOpenSettingsUntil = 0;
  let usageSnapshot = {
    todayDate: '',
    today: { requests: 0, inputTokens: 0, outputTokens: 0, estCostUsd: 0 },
    total: { requests: 0, inputTokens: 0, outputTokens: 0, estCostUsd: 0 },
    chat: { requests: 0, inputTokens: 0, outputTokens: 0, estCostUsd: 0 },
    decision: { requests: 0, inputTokens: 0, outputTokens: 0, estCostUsd: 0 },
    keys: [],
  };
  const hitboxes = new Map();
  const propHitboxes = new Map();
  const boundSettingsNodes = new WeakSet();

  let composerBox = null;
  let boundComposerBox = null;
  let observedAnchorBox = null;
  let resizeObs = null;
  let rafId = 0;
  let loopTimerId = 0;
  let lastFrameAt = 0;
  let lastPhysicsAt = 0;
  let rectSyncAt = 0;
  let tick = 0;
  let animClock = 0;

  const spriteCache = new Map();
  const glowSpriteCache = new Map();
  let propsCacheCanvas = null;
  let propsCacheW = 0;
  let propsCacheTod = null;
  let propsCacheTheme = null;
  let propsCacheScale = 0;
  const posCache = new Map();
  const sortedPets = [];
  let tooltipCache = { visible: false, text: '', left: '', top: '' };

  let W = 0;
  let hostLeft = 0;
  let hostTop = 0;
  let hostZIndex = 35;
  let snowCheckAt = 0;
  let cachedSnowInfo = { lift: 0, zIndex: 35 };
  let dpr = 1;

  let enabled = true;
  let theme = 'dark';
  let isGenerating = false;
  let wasGenerating = false;
  let telemetry = { percent: 0, tokPerSec: 0 };
  let compCfg = {
    dayNightMode: 'auto',
    idleMinutes: 2,
    chatEnabled: true,
    chatIntervalSec: 45,
    language: 'vi',
    decisionEnabled: false,
    decisionModel: 'gemini-decision-1',
    hasDecisionKey: false,
    provider: '',
    baseUrl: '',
    model: '',
    hasApiKey: false,
    apiKeyCount: 0,
    maskedApiKeys: [],
    decisionKeyCount: 0,
    llmConfigured: false,
    dailyMaxRequests: 0,
    dailyMaxVnd: 0,
    soundEnabled: false,
    weatherMode: 'auto',
    scale: 'normal',
    cursorWatch: false,
    roster: { cat: true, shiba: true, frog: true, owl: true, bunny: true },
    healthBuddyEnabled: false,
    healthIntervalMin: 45,
    budgetExceeded: false,
  };

  let lastTimeOfDay = '';
  let lastHighContextSent = false;
  let lastQuotaLowSent = false;
  let lastSpeedBurstSent = false;
  let lastCompactionCount = -1;
  let lastErrorCount = -1;
  let hasActiveStepError = false;
  let lastBoostCount = -1;
  let boostAuraUntil = 0;
  let activeSwarmCount = 0;
  let lastStepKind = '';
  let lastModelName = '';
  let lastSwarmRunning = 0;
  let lastSideRunning = 0;
  let lastCapeActive = false;
  let lastActivityAt = (typeof performance !== 'undefined' ? performance.now() : Date.now());
  let lastPeriodicChatAt = lastActivityAt;
  let sessionStartAt = lastActivityAt;
  let continuousCodingMs = 0;
  let isDozing = false;
  let isWindowFocused = typeof doc.hasFocus === 'function' ? Boolean(doc.hasFocus()) : true;
  let lastDecisionStateSig = '';
  const recentChatHistory = [];
  const typingTimestamps = [];
  let audioCtx = null;

  // Interactive props, weather, ball toy, treats & cursor watch state
  let cottageLitUntil = 0;
  let lanternBoostUntil = 0;
  let sproutGlowUntil = 0;
  let campfireFlareUntil = 0;
  const weatherParticles = [];
  let lastEffectiveWeather = '';
  const shootingStars = [];
  const ballState = { active: false, x: 100, y: 20, vx: 2.8, vy: 0, r: 5 };
  const treats = [];
  let cursorPos = { x: -1, y: -1, inside: false };
  let cursorWatchBound = false;

  const defaultFx = [0.46, 0.54, 0.84, 0.74, 0.19];
  const pets = PET_DEFS.map((def, i) => ({
    ...def,
    x: 60 + i * 70,
    y: STAGE_H - SPRITE_H,
    vx: 0,
    vy: 0,
    dir: i % 2 === 0 ? 1 : -1,
    parentId: null,
    walkTimer: 30 + i * 20,
    walkState: 'stand',
    action: 'stand',
    actionTimer: 35 + i * 18,
    actionTick: 0,
    flipAngle: 0,
    hoverY: 0,
    vanishTicks: 0,
    emote: '',
    emoteTimer: 0,
    lastClickAt: 0,
    afterimages: [],
    blinkTimer: 60 + i * 37,
    blinking: false,
    squash: 0,
    hopOffset: 0,
    typingBobOffset: 0,
    wakePop: 0,
    zzzPhase: i * 1.3,
    stayUntil: 0,
    climbTargetId: null,
    climbStartX: 0,
    climbStartY: 0,
    climbDestX: 0,
    climbDestY: 0,
    restoredFx: defaultFx[i],
  }));
  let stateRestored = false;
  const particles = [];

  function spawnParticle(p) {
    if (!p) return;
    if (particles.length >= MAX_PARTICLES) {
      particles.shift();
    }
    particles.push({
      shape: p.shape || 'dot',
      x: p.x,
      y: p.y,
      vx: p.vx || 0,
      vy: p.vy || 0,
      g: p.g || 0,
      life: p.life || 20,
      maxLife: p.life || 20,
      color: p.color || '#ffffff',
      r: p.r || 4,
      phase: Math.random() * Math.PI * 2,
    });
  }

  function spawnHeartBurst(x, y, n = 4) {
    for (let i = 0; i < n; i++) {
      spawnParticle({
        shape: 'heart',
        x: x + (Math.random() - 0.5) * 14,
        y: y + (Math.random() - 0.5) * 6,
        vx: (Math.random() - 0.5) * 0.9,
        vy: -0.7 - Math.random() * 0.6,
        life: 24 + Math.floor(Math.random() * 12),
        color: i % 2 === 0 ? '#f43f5e' : '#f472b6',
      });
    }
  }

  function spawnConfettiBurst(x, y, n = 14) {
    const colors = ['#a855f7', '#ec4899', '#ef4444', '#f97316', '#facc15', '#4ade80', '#38bdf8'];
    for (let i = 0; i < n; i++) {
      const ang = -Math.PI * 0.15 - Math.random() * Math.PI * 0.7;
      const spd = 1.4 + Math.random() * 2.4;
      spawnParticle({
        shape: i % 3 === 0 ? 'star' : 'confetti',
        x: x + (Math.random() - 0.5) * 8,
        y,
        vx: Math.cos(ang) * spd,
        vy: Math.sin(ang) * spd - 0.8,
        g: 0.12,
        life: 28 + Math.floor(Math.random() * 16),
        color: colors[i % colors.length],
      });
    }
  }

  function spawnStarShower(x, y, n = 6) {
    for (let i = 0; i < n; i++) {
      spawnParticle({
        shape: 'star',
        x: x + (Math.random() - 0.5) * 20,
        y: y + (Math.random() - 0.5) * 8,
        vx: (Math.random() - 0.5) * 0.7,
        vy: -0.4 - Math.random() * 0.6,
        life: 22 + Math.floor(Math.random() * 12),
        color: i % 2 === 0 ? '#fef08a' : '#c4b5fd',
      });
    }
  }

  function spawnDustPuff(x, y, dir = 1) {
    for (let i = 0; i < 3; i++) {
      spawnParticle({
        shape: 'dot',
        x: x + (Math.random() - 0.5) * 6,
        y: y - 2,
        vx: -dir * (0.4 + Math.random() * 0.6),
        vy: -0.2 - Math.random() * 0.4,
        life: 12 + Math.floor(Math.random() * 6),
        color: 'rgba(226, 232, 240, 0.75)',
      });
    }
  }

  function spawnRing(x, y, color = '#a855f7') {
    spawnParticle({
      shape: 'ring',
      x,
      y,
      life: 16,
      r: 5,
      color,
    });
  }

  function setPetEmote(pet, emote, ticks = 34) {
    pet.emote = emote;
    pet.emoteTimer = ticks;
  }

  function triggerPetTrick(pet, opts) {
    if (!pet) return;
    const trick = pickSpeciesTrick(pet.species);
    pet.action = trick;
    pet.actionTick = 0;
    pet.walkState = 'stand';
    const cx = pet.x + SPRITE_W / 2;
    const cy = pet.y + SPRITE_H / 2;
    if (trick === 'aurora_blink') {
      pet.actionTimer = 24;
      setPetEmote(pet, '✨', 30);
      spawnRing(cx, cy, '#a855f7');
      spawnStarShower(cx, pet.y + 4, 6);
    } else if (trick === 'shiba_spin') {
      pet.actionTimer = 28;
      setPetEmote(pet, '🔥', 32);
      spawnRing(cx, cy, '#f97316');
      spawnConfettiBurst(cx, pet.y + 6, 8);
    } else if (trick === 'frog_leap') {
      pet.actionTimer = 26;
      setPetEmote(pet, '🫧', 30);
      if (!pet.parentId) {
        pet.vy = -8.6;
        pet.vx = pet.dir * 2.3;
      } else {
        pet.hopOffset = 10;
      }
      spawnRing(cx, pet.y + SPRITE_H - 2, '#38bdf8');
    } else if (trick === 'owl_hover') {
      pet.actionTimer = 54;
      setPetEmote(pet, '🌙', 50);
      spawnStarShower(cx, pet.y, 5);
    } else if (trick === 'bunny_hops') {
      pet.actionTimer = 36;
      setPetEmote(pet, '🌸', 36);
      spawnHeartBurst(cx, pet.y + 4, 3);
    } else {
      pet.action = 'backflip';
      pet.actionTimer = 24;
    }
    playSfx('pet');
    if (!opts || !opts.silent) {
      dispatchCompanionEvent('trick', { actor: pet.id, detail: trick });
    }
  }

  function getScaleFactor() {
    return compCfg.scale === 'compact' ? 0.75 : 1.0;
  }

  function getStageH() {
    return compCfg.scale === 'compact' ? COMPACT_STAGE_H : STAGE_H;
  }

  function getStackStep() {
    return compCfg.scale === 'compact' ? COMPACT_STACK_STEP : STACK_STEP;
  }

  function getSpriteW() {
    return Math.round(SPRITE_W * getScaleFactor());
  }

  function getSpriteH() {
    return Math.round(SPRITE_H * getScaleFactor());
  }

  function isPetEnabled(id) {
    if (!compCfg.roster || typeof compCfg.roster !== 'object') return true;
    return compCfg.roster[id] !== false;
  }

  function enabledPets() {
    return pets.filter((p) => isPetEnabled(p.id));
  }

  function detachDisabledPets() {
    let changed = false;
    for (const p of pets) {
      if (!isPetEnabled(p.id)) {
        if (p.parentId || getChild(p)) {
          const detached = computeStackDetach(pets, p.id);
          for (let i = 0; i < pets.length; i++) {
            pets[i].parentId = detached[i].parentId;
          }
          changed = true;
        }
        const hb = hitboxes.get(p.id);
        if (hb && hb.style) hb.style.display = 'none';
      } else {
        const hb = hitboxes.get(p.id);
        if (hb && hb.style && hb.style.display === 'none') hb.style.display = '';
      }
    }
    if (changed) saveState();
  }

  function playSfx(kind) {
    if (!compCfg.soundEnabled) return;
    const AC = window.AudioContext || window.webkitAudioContext;
    if (typeof AC !== 'function') return;
    try {
      if (!audioCtx) audioCtx = new AC();
      if (audioCtx.state === 'suspended' && typeof audioCtx.resume === 'function') {
        audioCtx.resume().catch(() => {});
      }
      const now = audioCtx.currentTime || 0;
      const tone = (freq, startOffset, dur, type = 'square', vol = 0.045) => {
        const osc = audioCtx.createOscillator();
        const gain = audioCtx.createGain();
        osc.type = type;
        osc.frequency.setValueAtTime(freq, now + startOffset);
        gain.gain.setValueAtTime(vol, now + startOffset);
        gain.gain.exponentialRampToValueAtTime(0.001, now + startOffset + dur);
        osc.connect(gain);
        gain.connect(audioCtx.destination);
        osc.start(now + startOffset);
        osc.stop(now + startOffset + dur + 0.01);
      };
      if (kind === 'pet') {
        tone(587, 0, 0.06, 'square', 0.04);
        tone(880, 0.055, 0.08, 'square', 0.04);
      } else if (kind === 'stack5') {
        [523, 659, 784, 1046].forEach((f, idx) => tone(f, idx * 0.065, 0.09, 'square', 0.045));
      } else if (kind === 'done') {
        tone(523, 0, 0.07, 'triangle', 0.05);
        tone(659, 0.07, 0.07, 'triangle', 0.05);
        tone(784, 0.14, 0.11, 'triangle', 0.05);
      } else if (kind === 'step_error') {
        tone(330, 0, 0.09, 'sawtooth', 0.035);
        tone(220, 0.09, 0.13, 'sawtooth', 0.035);
      } else if (kind === 'ball_bounce') {
        tone(420, 0, 0.04, 'triangle', 0.035);
      } else if (kind === 'health') {
        tone(587, 0, 0.08, 'triangle', 0.045);
        tone(784, 0.09, 0.08, 'triangle', 0.045);
        tone(988, 0.18, 0.12, 'triangle', 0.045);
      }
    } catch {
      // ignore Web Audio restrictions
    }
  }

  function spawnShootingStar() {
    const w = W > 0 ? W : 600;
    const sh = getStageH();
    shootingStars.push({
      x: Math.round(w * (0.15 + Math.random() * 0.55)),
      y: Math.max(8, Math.round(sh * 0.12)),
      vx: 4.5 + Math.random() * 2.2,
      vy: 1.6 + Math.random() * 0.9,
      life: 24,
      maxLife: 24,
    });
  }

  function spawnBall() {
    markActivity(true);
    const w = W > 0 ? W : 600;
    const sh = getStageH();
    ballState.active = true;
    ballState.r = Math.max(4, Math.round(5 * getScaleFactor()));
    ballState.x = Math.round(w * 0.5);
    ballState.y = Math.max(12, Math.round(sh * 0.25));
    ballState.vx = (Math.random() < 0.5 ? -1 : 1) * (2.6 + Math.random() * 1.4);
    ballState.vy = -1.5;
    playSfx('ball_bounce');
  }

  function dropTreat(petId) {
    markActivity(true);
    const w = W > 0 ? W : 600;
    const sh = getStageH();
    const list = enabledPets();
    const target = (petId && getPetById(petId)) || list[Math.floor(Math.random() * Math.max(1, list.length))] || pets[0];
    if (!target) return;
    const tx = Math.max(16, Math.min(w - 24, Math.round(w * (0.18 + Math.random() * 0.64))));
    treats.push({
      id: `${target.id}-${Date.now()}-${treats.length}`,
      petId: target.id,
      icon: FAVORITE_TREATS[target.id] || '🍖',
      x: tx,
      y: sh - Math.round(12 * getScaleFactor()),
      life: 360,
    });
  }

  function clickProp(propId) {
    markActivity(true);
    const w = W > 0 ? W : 600;
    const sh = getStageH();
    const sf = getScaleFactor();
    const prop = PROPS.find((p) => p.id === propId);
    const cx = prop ? Math.round(prop.fx * w) : Math.round(w * 0.5);
    const py = prop ? Math.max(10, sh - Math.round((STAGE_H - prop.y) * sf)) : sh - 20;
    const now = nowMs();

    const summonPet = (preferredId, emote, act = 'prop_chill') => {
      const list = enabledPets().filter((p) => !p.parentId && !getChild(p) && p !== dragPet);
      if (list.length === 0) return null;
      let chosen = preferredId ? list.find((p) => p.id === preferredId) : null;
      if (!chosen) {
        chosen = list.reduce((best, cur) => (Math.abs(cur.x - cx) < Math.abs(best.x - cx) ? cur : best), list[0]);
      }
      chosen.x = Math.max(8, Math.min(w - getSpriteW() - 8, cx - Math.round(getSpriteW() / 2)));
      chosen.dir = cx >= chosen.x ? 1 : -1;
      chosen.hopOffset = 8;
      chosen.action = act;
      chosen.actionTick = 0;
      chosen.actionTimer = 46;
      setPetEmote(chosen, emote, 38);
      return chosen;
    };

    switch (propId) {
      case 'sky-orb': {
        const order = ['dawn', 'day', 'dusk', 'night'];
        const cur = currentTimeOfDay();
        const nextMode = order[(order.indexOf(cur) + 1) % order.length];
        compCfg.dayNightMode = nextMode;
        lastTimeOfDay = nextMode;
        propsCacheW = 0;
        propsCacheTod = null;
        spawnStarShower(cx, py + 8, 7);
        playSfx('pet');
        dispatchCompanionEvent('day_night', { detail: nextMode });
        sendNotify('companions:save:' + JSON.stringify({ dayNightMode: nextMode }));
        return { propId, dayNightMode: nextMode };
      }
      case 'sky-env': {
        const wOrder = ['clear', 'rain', 'snow', 'stars', 'auto'];
        const curW = wOrder.includes(compCfg.weatherMode) ? compCfg.weatherMode : 'auto';
        const nextW = wOrder[(wOrder.indexOf(curW) + 1) % wOrder.length];
        compCfg.weatherMode = nextW;
        if (nextW === 'clear' || nextW === 'auto') weatherParticles.length = 0;
        spawnStarShower(cx, py + 6, 5);
        playSfx('pet');
        sendNotify('companions:save:' + JSON.stringify({ weatherMode: nextW }));
        return { propId, weatherMode: nextW };
      }
      case 'cottage': {
        cottageLitUntil = cottageLitUntil > now ? 0 : now + 12000;
        spawnDustPuff(cx + 6, py - 4, 1);
        spawnDustPuff(cx + 6, py - 8, 1);
        spawnStarShower(cx, py + 8, 4);
        playSfx('pet');
        return { propId, lit: cottageLitUntil > now };
      }
      case 'tree': {
        const night = currentIsNight();
        for (let i = 0; i < 6; i++) {
          spawnParticle({
            shape: night ? 'star' : 'petal',
            x: cx + (Math.random() - 0.5) * 20,
            y: py + 6,
            vx: (Math.random() - 0.5) * 1.1,
            vy: night ? -0.4 - Math.random() * 0.4 : 0.4 + Math.random() * 0.4,
            life: 28,
            color: night ? '#fef08a' : '#f9a8d4',
          });
        }
        playSfx('pet');
        return { propId, night };
      }
      case 'lantern': {
        lanternBoostUntil = now + 12000;
        spawnStarShower(cx, py + 4, 5);
        playSfx('pet');
        return { propId, boosted: true };
      }
      case 'sprout': {
        sproutGlowUntil = now + 10000;
        spawnHeartBurst(cx, py + 2, 4);
        spawnStarShower(cx, py, 4);
        playSfx('pet');
        return { propId, glowing: true };
      }
      case 'bench': {
        const pet = summonPet(null, '♪', 'prop_chill');
        spawnRing(cx, py + 6, '#a855f7');
        playSfx('pet');
        return { propId, actor: pet?.id || '' };
      }
      case 'campfire': {
        campfireFlareUntil = now + 12000;
        for (let i = 0; i < 8; i++) {
          spawnParticle({
            shape: 'dot',
            x: cx + (Math.random() - 0.5) * 14,
            y: py + 8,
            vx: (Math.random() - 0.5) * 0.8,
            vy: -0.9 - Math.random() * 0.8,
            life: 20,
            color: i % 2 === 0 ? '#f97316' : '#facc15',
          });
        }
        const pet = summonPet('shiba', '🍡', 'prop_chill');
        playSfx('pet');
        return { propId, actor: pet?.id || '' };
      }
      case 'mug': {
        for (let i = 0; i < 5; i++) {
          spawnParticle({
            shape: 'dot',
            x: cx + (Math.random() - 0.5) * 8,
            y: py,
            vx: (Math.random() - 0.5) * 0.3,
            vy: -0.7 - Math.random() * 0.4,
            life: 20,
            color: 'rgba(226, 232, 240, 0.85)',
          });
        }
        const pet = summonPet('bunny', '🍵', 'dance');
        playSfx('pet');
        return { propId, actor: pet?.id || '' };
      }
      case 'scope': {
        spawnShootingStar();
        spawnStarShower(cx, py, 6);
        const pet = summonPet('owl', '🔭', 'prop_chill');
        playSfx('pet');
        return { propId, actor: pet?.id || '' };
      }
      case 'pond': {
        spawnRing(cx, sh - 4, '#38bdf8');
        for (let i = 0; i < 6; i++) {
          spawnParticle({
            shape: 'bubble',
            x: cx + (Math.random() - 0.5) * 24,
            y: sh - 6,
            vx: (Math.random() - 0.5) * 0.9,
            vy: -0.8 - Math.random() * 0.6,
            life: 24,
            color: '#7dd3fc',
          });
        }
        const pet = summonPet('frog', '💧', 'dance');
        playSfx('pet');
        return { propId, actor: pet?.id || '' };
      }
      default:
        return null;
    }
  }

  function triggerParty() {
    markActivity(true);
    const list = enabledPets();
    for (const pet of list) {
      pet.action = Math.random() < 0.5 ? 'dance' : pickSpeciesTrick(pet.species);
      pet.actionTimer = 55;
      pet.actionTick = 0;
      setPetEmote(pet, '🎉', 48);
      spawnConfettiBurst(pet.x + getSpriteW() / 2, pet.y + 4, 6);
    }
    playSfx('stack5');
  }

  function stackFive() {
    markActivity(true);
    const width = W > 0 ? W : 600;
    const sw = getSpriteW();
    const sh = getStageH();
    const sH = getSpriteH();
    const step = getStackStep();
    const centerX = Math.max(12, Math.min(width - sw - 12, Math.round(width * 0.5 - sw / 2)));
    const order = ['shiba', 'frog', 'owl', 'bunny', 'cat'].filter((id) => isPetEnabled(id));
    let prev = null;
    order.forEach((id, idx) => {
      const p = getPetById(id);
      if (!p) return;
      p.parentId = prev ? prev.id : null;
      p.x = centerX;
      p.y = sh - sH - idx * step;
      p.vx = 0;
      p.vy = 0;
      p.action = 'dance';
      p.actionTimer = 46;
      p.actionTick = 0;
      p.squash = 0.35;
      prev = p;
    });
    const topPet = prev || getPetById('cat');
    if (topPet) {
      spawnConfettiBurst(topPet.x + sw / 2, topPet.y, 18);
      spawnRing(topPet.x + sw / 2, topPet.y + 10, '#a855f7');
      setPetEmote(topPet, '🌈', 52);
    }
    playSfx('stack5');
    saveState();
    dispatchCompanionEvent('stack5');
  }

  // Drag state
  let dragPet = null;
  let dragDetached = false;
  let dragOffsetX = 0;
  let dragOffsetY = 0;
  let dragStartX = 0;
  let dragStartY = 0;
  let dragPrevX = 0;
  let dragPrevY = 0;
  let dragVx = 0;
  let dragVy = 0;
  let lastSocialAt = 0;
  let nextAutoStackAt = lastActivityAt + 75000;
  let stackCooldownUntil = lastActivityAt + 45000;
  let nextDecisionAt = lastActivityAt + 12000;
  let towerHoldUntil = 0;
  let hoverTargetPet = null;
  let hoveredPetId = null;

  // Speech bubble queue + cached layout measurements (avoids 30fps forced reflows)
  let speechQueue = [];
  let activeSpeech = null;
  let speechTimer = null;
  let cachedBubbleW = 150;
  let cachedBubbleH = 28;
  let lastBubbleX = -9999;
  let lastBubbleY = -9999;
  let lastBubbleTailX = -9999;
  let lastRawRectSig = '';
  let cachedAnchor = null;
  const hitboxCache = new Map();

  function nowMs() {
    return typeof performance !== 'undefined' && typeof performance.now === 'function'
      ? performance.now()
      : Date.now();
  }

  function getPetById(id) {
    return pets.find((p) => p.id === id) || null;
  }

  function getChild(pet) {
    return pets.find((p) => p.parentId === pet.id) || null;
  }

  function getStackRoot(pet) {
    let cur = pet;
    let guard = 0;
    while (cur.parentId && guard++ < 10) {
      const parent = getPetById(cur.parentId);
      if (!parent) break;
      cur = parent;
    }
    return cur;
  }

  function getStackChain(root) {
    const chain = [root];
    let cur = root;
    let guard = 0;
    while (guard++ < 10) {
      const child = getChild(cur);
      if (!child) break;
      chain.push(child);
      cur = child;
    }
    return chain;
  }

  function getStackDepth(pet) {
    let d = 0;
    let cur = pet;
    let guard = 0;
    while (cur.parentId && guard++ < 10) {
      const p = getPetById(cur.parentId);
      if (!p) break;
      cur = p;
      d++;
    }
    return d;
  }

  function getMaxStackHeight() {
    let maxH = 1;
    for (const pet of enabledPets()) {
      if (!pet.parentId) {
        const len = getStackChain(pet).length;
        if (len > maxH) maxH = len;
      }
    }
    return maxH;
  }

  function currentMode() {
    if (isGenerating) return 'generating';
    if (isDozing) return 'dozing';
    return 'awake';
  }

  function currentTimeOfDay() {
    const d = new Date();
    return resolveTimeOfDay(compCfg.dayNightMode || 'auto', d.getHours() + d.getMinutes() / 60);
  }

  function currentIsNight() {
    return currentTimeOfDay() === 'night';
  }

  function currentWeatherMode(nowMsVal) {
    return resolveWeatherMode(compCfg.weatherMode || 'auto', currentTimeOfDay(), nowMsVal);
  }

  function effectForPet(pet) {
    const root = getStackRoot(pet);
    return getPetEffect(
      {
        id: pet.id,
        x: pet.x,
        depth: getStackDepth(pet),
        chainLen: getStackChain(root).length,
        hasChild: Boolean(getChild(pet)),
      },
      {
        isNight: currentIsNight(),
        mode: currentMode(),
        width: W > 0 ? W : 600,
      },
    );
  }

  function saveState() {
    if (W <= 0) return;
    try {
      const data = { pets: {} };
      for (const p of pets) {
        const fx = Math.max(0.04, Math.min(0.96, (p.x + SPRITE_W / 2) / W));
        data.pets[p.id] = { fx: Number(fx.toFixed(4)), parentId: p.parentId || null };
      }
      window.localStorage?.setItem(STORAGE_KEY, JSON.stringify(data));
    } catch {
      // ignore storage quota/privacy errors
    }
  }

  function restoreStateIfNeeded() {
    if (stateRestored || W <= 0) return;
    stateRestored = true;
    let saved = null;
    try {
      saved = clampSavedState(window.localStorage?.getItem(STORAGE_KEY));
    } catch {
      saved = null;
    }
    const sh = getStageH();
    const sH = getSpriteH();
    const sw = getSpriteW();
    const step = getStackStep();
    pets.forEach((p, idx) => {
      const item = saved && saved[p.id];
      const fx = item ? item.fx : defaultFx[idx];
      p.x = Math.max(8, Math.min(W - sw - 8, Math.round(fx * W - sw / 2)));
      p.y = sh - sH;
      p.parentId = item ? item.parentId : null;
    });
    // Snap stacked heights cleanly
    for (const p of pets) {
      if (!p.parentId) {
        const chain = getStackChain(p);
        chain.forEach((m, idx) => {
          m.x = p.x;
          m.y = sh - sH - idx * step;
        });
      }
    }
    detachDisabledPets();
  }

  function markActivity(wake = true) {
    const now = nowMs();
    lastActivityAt = now;
    if (wake && isDozing) {
      isDozing = false;
      sessionStartAt = now;
      continuousCodingMs = 0;
      for (const p of enabledPets()) p.wakePop = 12;
      if (!compCfg.chatEnabled) {
        requestCompanionDecision('wake');
      }
    }
  }

  function sendNotify(payload) {
    try {
      if (typeof window.__agyNotify === 'function') {
        window.__agyNotify(payload);
      }
    } catch {
      // ignore
    }
  }

  function requestCompanionChat(eventName, extra) {
    const isForce = Boolean(extra && extra.force);
    if (!enabled) return;
    if (isForce && isDozing) markActivity(true);
    if (!isForce && (!compCfg.chatEnabled || isDozing)) return;
    const activeEffects = [];
    for (const p of enabledPets()) {
      const fx = effectForPet(p);
      if (fx) activeEffects.push(`${p.id}:${fx.id}`);
    }
    const activeTool = (typeof telemetry.activeTool === 'string' && telemetry.activeTool.trim())
      || (telemetry.lastStepKind === 'tool' ? 'tool' : '');
    const sessionDurationSec = sessionStartAt > 0 ? Math.max(0, Math.round((nowMs() - sessionStartAt) / 1000)) : 0;
    const req = {
      event: eventName || 'periodic',
      stackHeight: getMaxStackHeight(),
      timeOfDay: currentTimeOfDay(),
      isGenerating: Boolean(isGenerating),
      activeEffects,
      contextPct: Number.isFinite(telemetry.percent) ? Math.round(telemetry.percent) : 0,
      speedTokPerSec: Number.isFinite(telemetry.tokPerSec) ? Math.round(telemetry.tokPerSec) : 0,
    };
    if (isForce) req.force = true;
    if (recentChatHistory.length > 0) req.history = recentChatHistory.slice(-5);
    if (activeTool) req.activeTool = activeTool;
    if (sessionDurationSec > 0) req.sessionDurationSec = sessionDurationSec;
    if (extra && extra.actor) req.actor = extra.actor;
    if (extra && extra.detail) req.detail = extra.detail;
    sendNotify('companions:chat:' + JSON.stringify(req));
  }

  function requestCompanionDecision(recentEvent) {
    if (!enabled || !compCfg.decisionEnabled || !compCfg.hasDecisionKey || isDozing || dragPet) return;
    if (doc.hidden || !isWindowFocused) return;
    const tod = currentTimeOfDay();
    const pctBucket = Math.round((Number(telemetry.percent) || 0) / 5) * 5;
    const tpsBucket = Math.round((Number(telemetry.tokPerSec) || 0) / 20) * 20;
    const ev = recentEvent || (isGenerating ? 'generating' : 'coding');
    const sig = `${tod}|${isGenerating ? 1 : 0}|${pctBucket}|${tpsBucket}|${enabledPets().length}|${getMaxStackHeight()}|${ev}`;
    if (sig === lastDecisionStateSig) return;
    lastDecisionStateSig = sig;
    nextDecisionAt = nowMs() + 24000;
    const req = {
      timeOfDay: tod,
      hour: new Date().getHours(),
      isGenerating: Boolean(isGenerating),
      contextPct: Number.isFinite(telemetry.percent) ? Math.round(telemetry.percent) : 0,
      speedTokPerSec: Number.isFinite(telemetry.tokPerSec) ? Math.round(telemetry.tokPerSec) : 0,
      compactionCount: Number.isFinite(telemetry.compactionCount) ? Math.floor(telemetry.compactionCount) : 0,
      stackHeight: getMaxStackHeight(),
      recentEvent: ev,
      idleSec: Math.max(0, Math.round((nowMs() - lastActivityAt) / 1000)),
    };
    sendNotify('companions:decide:' + JSON.stringify(req));
  }

  function dispatchCompanionEvent(eventName, extra) {
    if (compCfg.chatEnabled) {
      requestCompanionChat(eventName, extra);
    } else if (compCfg.decisionEnabled && compCfg.hasDecisionKey) {
      requestCompanionDecision(eventName);
    }
  }

  function applyDecision(plan) {
    if (!plan || !enabled || isDozing) return;
    const now = nowMs();
    if (plan.buildTower && getMaxStackHeight() < MAX_STACK && now >= stackCooldownUntil) {
      nextAutoStackAt = now;
    }
    if (plan.actions && typeof plan.actions === 'object') {
      for (const pet of enabledPets()) {
        if (pet === dragPet || now < (pet.stayUntil || 0)) continue;
        const decided = plan.actions[pet.id];
        if (!decided) continue;
        const chainLen = getStackChain(getStackRoot(pet)).length;
        if (decided === 'climb' && !pet.parentId && !getChild(pet) && getMaxStackHeight() < MAX_STACK) {
          if (now >= stackCooldownUntil && getMaxStackHeight() >= 2) {
            nextAutoStackAt = now;
          } else {
            pet.action = 'backflip';
            pet.actionTick = 0;
            pet.actionTimer = 24;
          }
        } else if (decided === 'trick') {
          triggerPetTrick(pet, { silent: true });
        } else if (decided === 'dance') {
          pet.action = 'dance';
          pet.actionTick = 0;
          pet.actionTimer = 42;
          setPetEmote(pet, '♪', 36);
        } else if (decided === 'zoomies' && !pet.parentId && chainLen <= 2) {
          pet.action = 'zoomies';
          pet.actionTick = 0;
          pet.actionTimer = 30;
          setPetEmote(pet, '💨', 24);
        } else if (decided === 'prop_chill' && !pet.parentId) {
          pet.action = 'prop_chill';
          pet.actionTick = 0;
          pet.actionTimer = 46;
          setPetEmote(pet, currentIsNight() ? '✨' : '♪', 36);
        }
      }
    }
  }

  // --- Speech bubble queue ---

  function clearSpeech() {
    if (speechTimer) {
      clearTimeout(speechTimer);
      speechTimer = null;
    }
    speechQueue = [];
    activeSpeech = null;
    if (bubbleEl) {
      bubbleEl.style.opacity = '0';
      bubbleEl.style.display = 'none';
    }
  }

  function advanceSpeech() {
    if (speechTimer) {
      clearTimeout(speechTimer);
      speechTimer = null;
    }
    if (!enabled || speechQueue.length === 0) {
      activeSpeech = null;
      if (bubbleEl) {
        bubbleEl.style.opacity = '0';
        bubbleEl.style.display = 'none';
      }
      return;
    }
    activeSpeech = speechQueue.shift();
    if (bubbleEl) {
      if (bubbleTextEl) {
        bubbleTextEl.textContent = activeSpeech.text;
      } else {
        bubbleEl.textContent = activeSpeech.text;
      }
      if (bubbleShimmerEl) {
        bubbleShimmerEl.style.display = activeSpeech.pet === 'cat' ? 'block' : 'none';
      }
      bubbleEl.setAttribute('data-agy-pet', activeSpeech.pet);
      const maxW = Math.min(220, Math.max(120, (W > 0 ? W : 400) - 24));
      bubbleEl.style.maxWidth = `${maxW}px`;
      bubbleEl.classList.remove('agy-bubble-enter');
      bubbleEl.style.display = 'inline-flex';
      bubbleEl.style.opacity = '1';
      cachedBubbleW = bubbleEl.offsetWidth || 150;
      cachedBubbleH = bubbleEl.offsetHeight || 28;
      bubbleEl.classList.add('agy-bubble-enter');
      lastBubbleX = -9999;
      lastBubbleY = -9999;
      lastBubbleTailX = -9999;
      positionActiveBubble();
    }
    speechTimer = setTimeout(advanceSpeech, activeSpeech.durationMs);
  }

  function positionActiveBubble() {
    if (!bubbleEl || !activeSpeech || W <= 0) return;
    const pet = getPetById(activeSpeech.pet);
    if (!pet) return;
    const cx = pet.x + SPRITE_W / 2;
    const left = Math.max(6, Math.min(W - cachedBubbleW - 6, Math.round(cx - cachedBubbleW / 2)));
    const top = Math.max(4, Math.round(pet.y - cachedBubbleH - 10));
    if (left !== lastBubbleX || top !== lastBubbleY) {
      lastBubbleX = left;
      lastBubbleY = top;
      bubbleEl.style.transform = `translate3d(${left}px, ${top}px, 0)`;
    }
    const tailX = Math.max(10, Math.min(Math.max(10, cachedBubbleW - 18), Math.round(cx - left - 4)));
    if (tailX !== lastBubbleTailX) {
      lastBubbleTailX = tailX;
      if (typeof bubbleEl.style.setProperty === 'function') {
        bubbleEl.style.setProperty('--agy-tail-x', `${tailX}px`);
      }
    }
  }

  function pushChat(lines) {
    const clean = buildSpeechQueue(lines);
    if (clean.length === 0 || !enabled) return;
    for (const ln of clean) {
      recentChatHistory.push(ln.text);
      if (recentChatHistory.length > 5) recentChatHistory.shift();
    }
    speechQueue = clean;
    advanceSpeech();
  }

  // --- DOM mounting & hitboxes ---

  function ensureHost() {
    if (hostEl && hostEl.isConnected) return;
    hostEl = doc.createElement('div');
    hostEl.id = 'agy-pixel-companions-host';
    hostEl.className = 'agy-companions-host';
    hostEl.setAttribute('data-agy-own', '1');
    hostEl.setAttribute('data-agy-theme', theme);

    canvasEl = doc.createElement('canvas');
    canvasEl.className = 'agy-companions-canvas';
    canvasEl.style.height = `${getStageH()}px`;
    hostEl.appendChild(canvasEl);

    tooltipEl = doc.createElement('div');
    tooltipEl.className = 'agy-companion-tooltip';
    hostEl.appendChild(tooltipEl);

    bubbleEl = doc.createElement('div');
    bubbleEl.className = 'agy-companion-bubble';
    bubbleEl.style.display = 'none';
    bubbleShimmerEl = doc.createElement('span');
    bubbleShimmerEl.className = 'agy-bubble-shimmer';
    const shimmerBar = doc.createElement('span');
    shimmerBar.className = 'agy-bubble-shimmer-bar';
    bubbleShimmerEl.appendChild(shimmerBar);
    bubbleTextEl = doc.createElement('span');
    bubbleTextEl.className = 'agy-bubble-text';
    bubbleEl.appendChild(bubbleShimmerEl);
    bubbleEl.appendChild(bubbleTextEl);
    hostEl.appendChild(bubbleEl);

    propHitboxes.clear();
    for (const prop of PROPS) {
      const pbox = doc.createElement('div');
      pbox.className = 'agy-prop-hitbox';
      pbox.setAttribute('data-agy-prop', prop.id);
      pbox.setAttribute('data-agy-own', '1');
      pbox.title = prop.dayName;
      pbox.addEventListener('click', (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        clickProp(prop.id);
      });
      hostEl.appendChild(pbox);
      propHitboxes.set(prop.id, pbox);
    }

    gearEl = doc.createElement('button');
    gearEl.type = 'button';
    gearEl.className = 'agy-companions-gear';
    gearEl.setAttribute('data-agy-own', '1');
    gearEl.textContent = '⚙';
    gearEl.title = formatGearTooltip();
    gearEl.addEventListener('click', (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      openSettings(gearEl);
    });
    hostEl.appendChild(gearEl);

    hitboxes.clear();
    for (const pet of pets) {
      const box = doc.createElement('div');
      box.className = 'agy-companion-hitbox';
      box.setAttribute('data-agy-pet', pet.id);
      box.addEventListener('pointerdown', (ev) => onPetPointerDown(pet, ev));
      box.addEventListener('contextmenu', (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        markActivity(true);
        const choices = ['dance', 'backflip', 'trick'];
        const pick = choices[Math.floor(Math.random() * choices.length)];
        if (pick === 'trick') {
          triggerPetTrick(pet);
        } else {
          pet.action = pick;
          pet.actionTick = 0;
          pet.actionTimer = pick === 'dance' ? 48 : 24;
          setPetEmote(pet, pick === 'dance' ? '♪' : '✨', 34);
        }
      });
      box.addEventListener('mouseenter', () => {
        hoveredPetId = pet.id;
        updateTooltip();
      });
      box.addEventListener('mouseleave', () => {
        if (hoveredPetId === pet.id) {
          hoveredPetId = null;
          updateTooltip();
        }
      });
      hostEl.appendChild(box);
      hitboxes.set(pet.id, box);
    }

    if (doc.body && typeof doc.body.appendChild === 'function') {
      doc.body.appendChild(hostEl);
    }
    try {
      ctx = canvasEl.getContext ? canvasEl.getContext('2d') : null;
    } catch {
      ctx = null;
    }
  }

  function syncPropHitboxes() {
    if (W <= 0) return;
    const sh = getStageH();
    const sf = getScaleFactor();
    const night = currentIsNight();
    for (const prop of PROPS) {
      const pbox = propHitboxes.get(prop.id);
      if (!pbox) continue;
      const pw = Math.max(12, Math.round(prop.w * sf));
      const ph = Math.max(8, Math.round(prop.h * sf));
      const cx = Math.round(prop.fx * W);
      const pxLeft = Math.max(0, Math.min(W - pw, cx - Math.round(pw / 2)));
      const pxTop = Math.max(0, Math.min(sh - ph, sh - Math.round((STAGE_H - prop.y) * sf)));
      pbox.style.left = `${pxLeft}px`;
      pbox.style.top = `${pxTop}px`;
      pbox.style.width = `${pw}px`;
      pbox.style.height = `${ph}px`;
      pbox.style.zIndex = '4';
      pbox.title = night ? prop.nightName : prop.dayName;
    }
  }

  function updateTooltip() {
    if (!tooltipEl) return;
    if (!hoveredPetId || dragPet) {
      if (tooltipCache.visible) {
        tooltipCache.visible = false;
        tooltipEl.style.opacity = '0';
      }
      return;
    }
    const pet = getPetById(hoveredPetId);
    if (!pet || !isPetEnabled(pet.id)) {
      if (tooltipCache.visible) {
        tooltipCache.visible = false;
        tooltipEl.style.opacity = '0';
      }
      return;
    }
    const depth = getStackDepth(pet) + 1;
    const fx = effectForPet(pet);
    const text = `${pet.label} · ${depth}/5${fx ? ` · ${fx.label}` : ''}`;
    const left = `${Math.max(6, Math.min(Math.max(6, W - 200), Math.round(pet.x - 24)))}px`;
    const top = `${Math.max(4, Math.round(pet.y - 26))}px`;
    if (tooltipCache.text !== text) {
      tooltipCache.text = text;
      tooltipEl.textContent = text;
    }
    if (tooltipCache.left !== left) {
      tooltipCache.left = left;
      tooltipEl.style.left = left;
    }
    if (tooltipCache.top !== top) {
      tooltipCache.top = top;
      tooltipEl.style.top = top;
    }
    if (!tooltipCache.visible) {
      tooltipCache.visible = true;
      tooltipEl.style.opacity = '1';
    }
  }

  function detectSnowOverlay(box, rect) {
    const now = nowMs();
    if (now - snowCheckAt < 3000) {
      return cachedSnowInfo;
    }
    snowCheckAt = now;
    let hasHideSnow = false;
    let snowZ = 0;
    const capRects = [];

    try {
      const buttons = doc.querySelectorAll ? doc.querySelectorAll('button') : [];
      for (const btn of buttons) {
        if (!btn) continue;
        const txt = (btn.textContent || '').trim();
        const aria = (btn.getAttribute && btn.getAttribute('aria-label')) || '';
        if (/^\s*hide\s+snow\b/i.test(txt) || /hide\s+snow/i.test(aria)) {
          const br = btn.getBoundingClientRect ? btn.getBoundingClientRect() : null;
          if (!br || (br.width > 0 && br.height > 0)) {
            hasHideSnow = true;
            break;
          }
        }
      }

      const inspectCandidates = (parent) => {
        if (!parent || !parent.children) return;
        for (const el of parent.children) {
          if (!el || el === box) continue;
          if (el.getAttribute && el.getAttribute('data-agy-own') === '1') continue;
          const tag = (el.tagName || '').toUpperCase();
          if (tag !== 'SVG' && tag !== 'CANVAS' && tag !== 'IMG' && tag !== 'DIV') continue;
          const cr = el.getBoundingClientRect ? el.getBoundingClientRect() : null;
          if (!cr || cr.width <= 0 || cr.height <= 0) continue;
          if (cr.width >= rect.width * 0.5 && cr.height >= 4 && cr.height <= 36 && cr.top < rect.top && cr.bottom >= rect.top - 6) {
            capRects.push(cr);
            if (typeof window.getComputedStyle === 'function') {
              const z = parseInt(window.getComputedStyle(el).zIndex, 10);
              if (Number.isFinite(z) && z > snowZ && z < 9000) snowZ = z;
            }
          }
        }
      };
      inspectCandidates(box);
      inspectCandidates(box.parentElement);

      if (hasHideSnow && typeof doc.querySelectorAll === 'function' && typeof window.getComputedStyle === 'function') {
        const snowEls = doc.querySelectorAll('[class*="snow" i], [data-testid*="snow" i]');
        for (const el of snowEls) {
          const z = parseInt(window.getComputedStyle(el).zIndex, 10);
          if (Number.isFinite(z) && z > snowZ && z < 9000) snowZ = z;
        }
      }
    } catch {
      // ignore DOM inspection errors
    }

    const lift = computeSnowLift(rect, capRects, hasHideSnow);
    const zIndex = Math.min(9000, Math.max(35, snowZ > 0 ? snowZ + 1 : (hasHideSnow ? 45 : 35)));
    cachedSnowInfo = { lift, zIndex };
    return cachedSnowInfo;
  }

  function resolveAnchorBoxAndRect(box, innerRect) {
    if (!box || !innerRect) return { box, rect: innerRect };
    const candidates = [];
    const ancEls = [];
    let cur = box.parentElement;
    for (let depth = 0; cur && cur !== doc.body && depth < 3; depth++, cur = cur.parentElement) {
      let ar = null;
      try {
        ar = cur.getBoundingClientRect ? cur.getBoundingClientRect() : null;
      } catch {
        ar = null;
      }
      if (!ar || ar.width <= 0 || ar.height <= 0) continue;

      let hasHeaderOrChrome = false;
      try {
        if (typeof window.getComputedStyle === 'function') {
          const cs = window.getComputedStyle(cur);
          const bw = parseFloat(cs.borderTopWidth || '0') || 0;
          const br = parseFloat(cs.borderTopLeftRadius || '0') || 0;
          const bg = cs.backgroundColor || '';
          const hasBg = Boolean(bg && bg !== 'transparent' && bg !== 'rgba(0, 0, 0, 0)');
          if (bw > 0 || (br > 0 && hasBg)) {
            hasHeaderOrChrome = true;
          }
        }
        if (!hasHeaderOrChrome && cur.children) {
          for (const ch of cur.children) {
            if (!ch || ch === box) continue;
            if (ch.getAttribute && ch.getAttribute('data-agy-own') === '1') continue;
            const cr = ch.getBoundingClientRect ? ch.getBoundingClientRect() : null;
            if (cr && cr.width > 20 && cr.height >= 12 && cr.bottom <= innerRect.top + 4) {
              hasHeaderOrChrome = true;
              break;
            }
          }
        }
      } catch {
        // ignore style/child inspection errors
      }

      candidates.push({ rect: ar, hasHeaderOrChrome });
      ancEls.push(cur);
    }

    const picked = pickAnchorRect(innerRect, candidates);
    if (picked.index >= 0 && ancEls[picked.index]) {
      return { box: ancEls[picked.index], rect: picked.rect };
    }
    return { box, rect: innerRect };
  }

  function syncRect() {
    if (!hostEl || !composerBox || !composerBox.isConnected || !enabled) {
      if (hostEl) hostEl.style.display = 'none';
      return false;
    }
    let rawRect = null;
    try {
      rawRect = composerBox.getBoundingClientRect();
    } catch {
      return false;
    }
    if (!rawRect || rawRect.width < 120 || rawRect.top < 50) {
      hostEl.style.display = 'none';
      return false;
    }
    const rawSig = `${Math.round(rawRect.left)}|${Math.round(rawRect.top)}|${Math.round(rawRect.width)}|${Math.round(rawRect.bottom)}`;
    let anchor = cachedAnchor;
    if (!anchor || rawSig !== lastRawRectSig || !anchor.box || !anchor.box.isConnected) {
      anchor = resolveAnchorBoxAndRect(composerBox, rawRect);
      cachedAnchor = anchor;
      lastRawRectSig = rawSig;
    }
    const rect = anchor.rect;
    if (!rect || rect.width < 120 || rect.top < 50) {
      hostEl.style.display = 'none';
      return false;
    }
    if (resizeObs && anchor.box && anchor.box !== composerBox && anchor.box !== observedAnchorBox) {
      try {
        if (observedAnchorBox && typeof resizeObs.unobserve === 'function') {
          resizeObs.unobserve(observedAnchorBox);
        }
        resizeObs.observe(anchor.box);
        observedAnchorBox = anchor.box;
      } catch { /* ignore */ }
    }
    hostEl.style.display = 'block';
    hostEl.setAttribute('data-agy-theme', theme);
    const snowInfo = detectSnowOverlay(anchor.box, rect);
    if (snowInfo.zIndex !== hostZIndex) {
      hostZIndex = snowInfo.zIndex;
      hostEl.style.zIndex = String(hostZIndex);
    }
    const sh = getStageH();
    const sw = getSpriteW();
    const sH = getSpriteH();
    const nextW = Math.round(rect.width);
    const nextLeft = Math.round(rect.left);
    const nextTop = Math.round(rect.top - sh - snowInfo.lift);
    const curCanvasH = canvasEl ? canvasEl.height : 0;

    if (nextLeft !== hostLeft || nextTop !== hostTop || nextW !== W || curCanvasH !== sh) {
      const oldW = W;
      hostLeft = nextLeft;
      hostTop = nextTop;
      W = nextW;
      hostEl.style.left = `${hostLeft}px`;
      hostEl.style.top = `${hostTop}px`;
      hostEl.style.width = `${W}px`;
      hostEl.style.height = `${sh}px`;

      if (canvasEl) {
        canvasEl.style.height = `${sh}px`;
      }
      if (canvasEl && ctx) {
        // Pixel-art sprites use P=2 + image-rendering: pixelated, so dpr=1 saves 4x GPU fill/clear bandwidth
        dpr = 1;
        canvasEl.width = W;
        canvasEl.height = sh;
        canvasEl.style.width = `${W}px`;
        ctx.setTransform(1, 0, 0, 1, 0, 0);
        ctx.imageSmoothingEnabled = false;
        propsCacheW = 0;
      }

      if (!stateRestored) {
        restoreStateIfNeeded();
      } else if (oldW > 0 && Math.abs(oldW - W) > 4) {
        for (const p of pets) {
          if (!p.parentId) {
            p.x = Math.max(8, Math.min(W - sw - 8, (p.x / oldW) * W));
          }
        }
      }
      for (const p of pets) {
        if (!p.parentId && p !== dragPet && p.y > sh - sH) {
          p.y = sh - sH;
        }
      }
      syncPropHitboxes();
    }
    return true;
  }

  // --- Drag & Stack pointer handlers ---

  function onPetPointerDown(pet, ev) {
    if (!enabled || !hostEl || (ev.button != null && ev.button !== 0)) return;
    ev.preventDefault();
    ev.stopPropagation();
    markActivity(true);

    const x = ev.clientX - hostLeft;
    const y = ev.clientY - hostTop;
    dragPet = pet;
    dragDetached = false;
    dragOffsetX = x - pet.x;
    dragOffsetY = y - pet.y;
    dragStartX = x;
    dragStartY = y;
    dragPrevX = x;
    dragPrevY = y;
    dragVx = 0;
    dragVy = 0;
    pet.vx = 0;
    pet.vy = 0;
    pet.action = 'stand';
    pet.flipAngle = 0;
    pet.hoverY = 0;
    pet.vanishTicks = 0;
    hoveredPetId = null;
    updateTooltip();

    window.addEventListener('pointermove', onWindowPointerMove);
    window.addEventListener('pointerup', onWindowPointerUp);
    window.addEventListener('pointercancel', onWindowPointerUp);
  }

  function findStackTarget(dragged) {
    const dcx = dragged.x + SPRITE_W / 2;
    const dby = dragged.y + SPRITE_H;
    let best = null;
    let bestDist = Infinity;

    for (const pet of pets) {
      if (pet === dragged) continue;
      const root = getStackRoot(pet);
      const chain = getStackChain(root);
      if (chain.length >= MAX_STACK) continue;
      const top = chain[chain.length - 1];
      const tcx = top.x + SPRITE_W / 2;
      const distX = Math.abs(dcx - tcx);
      const distY = Math.abs(dby - (top.y + 8));
      if (distX < 30 && distY < 48 && distX < bestDist) {
        best = top;
        bestDist = distX;
      }
    }
    return best;
  }

  function onWindowPointerMove(ev) {
    if (!dragPet) return;
    const x = ev.clientX - hostLeft;
    const y = ev.clientY - hostTop;
    const moved = Math.hypot(x - dragStartX, y - dragStartY);
    if (!dragDetached && moved >= 5) {
      const childAbove = getChild(dragPet);
      if (childAbove) {
        childAbove.parentId = dragPet.parentId;
      }
      dragPet.parentId = null;
      dragDetached = true;
    }
    if (dragDetached) {
      markActivity(true);
      dragVx = dragVx * 0.55 + (x - dragPrevX) * 0.45;
      dragVy = dragVy * 0.55 + (y - dragPrevY) * 0.45;
      dragPrevX = x;
      dragPrevY = y;
      dragPet.x = Math.max(4, Math.min(W - getSpriteW() - 4, x - dragOffsetX));
      dragPet.y = Math.max(4, Math.min(getStageH() - getSpriteH(), y - dragOffsetY));
      dragPet.vy = 0;
      hoverTargetPet = findStackTarget(dragPet);
    }
  }

  function onWindowPointerUp() {
    window.removeEventListener('pointermove', onWindowPointerMove);
    window.removeEventListener('pointerup', onWindowPointerUp);
    window.removeEventListener('pointercancel', onWindowPointerUp);
    if (!dragPet) return;

    const pet = dragPet;
    if (!dragDetached) {
      const now = nowMs();
      if (now - pet.lastClickAt < 340) {
        // Double-click triggers species special trick!
        pet.lastClickAt = 0;
        triggerPetTrick(pet);
      } else {
        // Single-click pet / boop (preserves stack)
        pet.lastClickAt = now;
        pet.hopOffset = 8;
        pet.wakePop = 12;
        setPetEmote(pet, '❤️', 26);
        spawnHeartBurst(pet.x + getSpriteW() / 2, pet.y + 4, 4);
        playSfx('pet');
        dispatchCompanionEvent('pet');
      }
    } else {
      const target = findStackTarget(pet);
      if (target) {
        pet.parentId = target.id;
        pet.squash = 0.4;
        pet.vx = 0;
        pet.vy = 0;
      } else if (Math.abs(dragVx) > 2.2 || dragVy < -2.2) {
        // Playful toss momentum!
        pet.vx = Math.max(-9, Math.min(9, dragVx * 1.1));
        pet.vy = Math.max(-10, Math.min(-2, dragVy * 0.9));
        pet.dir = pet.vx >= 0 ? 1 : -1;
        setPetEmote(pet, '💨', 24);
      }
      pet.stayUntil = nowMs() + DROP_GRACE_MS;
      saveState();

      if (getMaxStackHeight() >= 5) {
        const topPet = getStackChain(getStackRoot(pet)).slice(-1)[0] || pet;
        spawnConfettiBurst(topPet.x + getSpriteW() / 2, topPet.y, 18);
        spawnRing(topPet.x + getSpriteW() / 2, topPet.y + 10, '#a855f7');
        for (const m of getStackChain(getStackRoot(pet))) {
          m.action = 'dance';
          m.actionTimer = 42;
          m.actionTick = 0;
        }
        playSfx('stack5');
        dispatchCompanionEvent('stack5');
      } else {
        const cat = getPetById('cat');
        const capeNow = Boolean(cat && isPetEnabled('cat') && effectForPet(cat)?.id === 'cape');
        if (capeNow && !lastCapeActive) {
          spawnRing(cat.x + getSpriteW() / 2, cat.y + 10, '#a855f7');
          dispatchCompanionEvent('cape');
        }
      }
    }

    dragPet = null;
    dragDetached = false;
    hoverTargetPet = null;
  }

  // --- Pixel rendering ---

  function pxOn(targetCtx, x, y, w, h, color) {
    targetCtx.fillStyle = color;
    targetCtx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h));
  }

  function px(x, y, w, h, color) {
    ctx.fillStyle = color;
    ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h));
  }

  function drawGridOn(targetCtx, grid, palette, ox, oy, flipX) {
    const cols = grid[0].length;
    for (let r = 0; r < grid.length; r++) {
      const row = grid[r];
      for (let c = 0; c < cols; c++) {
        const ch = row[c];
        if (ch === '.' || ch === ' ') continue;
        const col = palette[ch];
        if (!col) continue;
        const drawC = flipX ? (cols - 1 - c) : c;
        targetCtx.fillStyle = col;
        targetCtx.fillRect(Math.round(ox + drawC * P), Math.round(oy + r * P), P, P);
      }
    }
  }

  function drawGrid(grid, palette, ox, oy, flipX) {
    drawGridOn(ctx, grid, palette, ox, oy, flipX);
  }

  const MOON_GRID = [
    '..YYYY..',
    '.YYYY...',
    'YYYY....',
    'YYY.....',
    'YYYY....',
    '.YYYYY..',
    '..YYYY..',
  ];
  const MOON_PAL = { Y: '#fef08a' };

  function getGlowSprite(r, innerRgba, midRgba) {
    const key = `${r}|${innerRgba}|${midRgba}`;
    const hit = glowSpriteCache.get(key);
    if (hit !== undefined) return hit;
    const c = doc.createElement('canvas');
    if (!c || typeof c.getContext !== 'function') {
      glowSpriteCache.set(key, null);
      return null;
    }
    const size = r * 2 + 2;
    c.width = size;
    c.height = size;
    const gctx = c.getContext('2d');
    if (!gctx) {
      glowSpriteCache.set(key, null);
      return null;
    }
    drawRadialGlowOn(gctx, r + 1, r + 1, r, innerRgba, midRgba);
    glowSpriteCache.set(key, c);
    return c;
  }

  function drawCachedGlow(targetCtx, cx, cy, r, innerRgba, midRgba, alpha = 1) {
    const sprite = getGlowSprite(r, innerRgba, midRgba);
    if (sprite && typeof targetCtx.drawImage === 'function') {
      const prevAlpha = targetCtx.globalAlpha;
      targetCtx.globalAlpha = (Number.isFinite(prevAlpha) ? prevAlpha : 1) * alpha;
      targetCtx.drawImage(sprite, Math.round(cx - r - 1), Math.round(cy - r - 1));
      targetCtx.globalAlpha = prevAlpha;
      return;
    }
    drawRadialGlowOn(targetCtx, cx, cy, r, innerRgba, midRgba);
  }

  function drawRadialGlowOn(targetCtx, cx, cy, r, innerRgba, midRgba) {
    if (!targetCtx || typeof targetCtx.createRadialGradient !== 'function' || typeof targetCtx.arc !== 'function') {
      return;
    }
    const g = targetCtx.createRadialGradient(cx, cy, 1, cx, cy, r);
    g.addColorStop(0, innerRgba);
    g.addColorStop(0.5, midRgba);
    g.addColorStop(1, 'rgba(0, 0, 0, 0)');
    targetCtx.fillStyle = g;
    targetCtx.beginPath();
    targetCtx.arc(cx, cy, r, 0, Math.PI * 2);
    targetCtx.fill();
  }

  function drawPixelHillsOn(targetCtx, width, by, color, heights) {
    targetCtx.fillStyle = color;
    const step = 4;
    for (let x = 0; x < width; x += step) {
      const u = x / width;
      let h = 0;
      for (const [freq, phase, amp] of heights) {
        h += (Math.sin(u * Math.PI * freq + phase) + 1) * 0.5 * amp;
      }
      const ph = Math.max(2, Math.round(h / 2) * 2);
      targetCtx.fillRect(x, by - ph, step, ph);
    }
  }

  function drawPixelGroundOn(targetCtx, width, by, tod) {
    const isNight = tod === 'night' || tod === true;
    const isDusk = tod === 'dusk';
    const sf = getScaleFactor();
    const pond = PROPS.find((p) => p.id === 'pond');
    const pondW = pond ? Math.round(pond.w * sf) : Math.round(42 * sf);
    const pondLeft = pond ? Math.round(pond.fx * width) - Math.round(pondW / 2) + 2 : width;
    const pondRight = pondLeft + pondW - 4;

    const soil = isNight ? 'rgba(30, 27, 56, 0.82)' : (isDusk ? 'rgba(68, 42, 68, 0.72)' : 'rgba(134, 197, 130, 0.55)');
    const grass = isNight ? 'rgba(52, 92, 104, 0.72)' : (isDusk ? 'rgba(92, 114, 96, 0.76)' : 'rgba(74, 180, 108, 0.78)');
    const tuft = isNight ? 'rgba(94, 234, 212, 0.34)' : 'rgba(34, 197, 94, 0.75)';
    const pebble = isNight ? 'rgba(148, 163, 184, 0.28)' : 'rgba(120, 113, 108, 0.35)';

    const drawSeg = (x1, x2) => {
      if (x2 <= x1) return;
      targetCtx.fillStyle = soil;
      targetCtx.fillRect(x1, by - 2, x2 - x1, 2);
      targetCtx.fillStyle = grass;
      targetCtx.fillRect(x1, by - 4, x2 - x1, 2);
    };
    drawSeg(6, pondLeft - 2);
    drawSeg(pondRight + 2, width - 6);

    for (let x = 14; x < width - 14; x += 18) {
      if (x > pondLeft - 8 && x < pondRight + 8) continue;
      const hash = (x * 17) % 11;
      if (hash < 6) {
        targetCtx.fillStyle = tuft;
        targetCtx.fillRect(x, by - 6, 2, 2);
        if (hash < 3) targetCtx.fillRect(x + 2, by - 5, 2, 1);
      } else if (hash === 7) {
        targetCtx.fillStyle = pebble;
        targetCtx.fillRect(x, by - 2, 4, 2);
      }
    }
  }

  function drawHabitatBackground(targetCtx, tod) {
    if (!targetCtx || W <= 0 || typeof targetCtx.createLinearGradient !== 'function') return;
    const mode = tod === true ? 'night' : (tod === false ? 'day' : (tod || 'day'));
    const isNight = mode === 'night';
    const isDawn = mode === 'dawn';
    const isDusk = mode === 'dusk';
    const by = getStageH();
    const skyH = Math.round(60 * getScaleFactor());
    const isLightIde = theme === 'light';

    // 1. Soft fading horizon sky (strictly 0% alpha at top edge)
    const grad = targetCtx.createLinearGradient(0, by - skyH, 0, by);
    if (isNight) {
      grad.addColorStop(0, 'rgba(20, 18, 46, 0)');
      grad.addColorStop(0.55, 'rgba(28, 22, 62, 0.22)');
      grad.addColorStop(1, 'rgba(24, 20, 52, 0.44)');
    } else if (isDawn) {
      grad.addColorStop(0, 'rgba(251, 146, 60, 0)');
      grad.addColorStop(0.50, 'rgba(244, 114, 182, 0.16)');
      grad.addColorStop(1, 'rgba(253, 186, 116, 0.28)');
    } else if (isDusk) {
      grad.addColorStop(0, 'rgba(139, 92, 246, 0)');
      grad.addColorStop(0.50, 'rgba(249, 115, 22, 0.18)');
      grad.addColorStop(1, 'rgba(168, 85, 247, 0.28)');
    } else if (!isLightIde) {
      // Warm golden-amber sunlit mist for Dark IDE
      grad.addColorStop(0, 'rgba(251, 191, 36, 0)');
      grad.addColorStop(0.50, 'rgba(245, 158, 11, 0.14)');
      grad.addColorStop(1, 'rgba(253, 224, 71, 0.24)');
    } else {
      // Soft warm honey-sunlight mist for Light IDE
      grad.addColorStop(0, 'rgba(253, 224, 71, 0)');
      grad.addColorStop(0.55, 'rgba(254, 240, 138, 0.28)');
      grad.addColorStop(1, 'rgba(253, 230, 138, 0.44)');
    }
    targetCtx.fillStyle = grad;
    targetCtx.fillRect(0, by - skyH, W, skyH);

    // 2. Subtle Soft Aurora ribbon (Night) OR warm sunbeam halo (Dawn/Day/Dusk)
    if (isNight && typeof targetCtx.bezierCurveTo === 'function') {
      const aur = targetCtx.createLinearGradient(W * 0.14, by - 44, W * 0.88, by - 20);
      aur.addColorStop(0, 'rgba(124, 92, 255, 0)');
      aur.addColorStop(0.28, 'rgba(124, 92, 255, 0.14)');
      aur.addColorStop(0.52, 'rgba(192, 132, 252, 0.16)');
      aur.addColorStop(0.72, 'rgba(244, 114, 182, 0.11)');
      aur.addColorStop(0.88, 'rgba(94, 234, 212, 0.13)');
      aur.addColorStop(1, 'rgba(94, 234, 212, 0)');
      targetCtx.fillStyle = aur;
      targetCtx.beginPath();
      targetCtx.moveTo(W * 0.12, by - 36);
      targetCtx.bezierCurveTo(W * 0.34, by - 54, W * 0.62, by - 26, W * 0.88, by - 44);
      targetCtx.lineTo(W * 0.88, by - 24);
      targetCtx.bezierCurveTo(W * 0.62, by - 12, W * 0.34, by - 34, W * 0.12, by - 20);
      targetCtx.closePath();
      targetCtx.fill();
    } else if (!isNight && typeof targetCtx.createRadialGradient === 'function') {
      const sunX = W * 0.30;
      const sunG = targetCtx.createRadialGradient(sunX, by - 34 * getScaleFactor(), 4, sunX, by - 30 * getScaleFactor(), Math.min(180, W * 0.36));
      const inner = isDusk ? 'rgba(251, 146, 60, 0.24)' : (isDawn ? 'rgba(249, 168, 212, 0.24)' : 'rgba(254, 240, 138, 0.22)');
      const mid = isDusk ? 'rgba(168, 85, 247, 0.10)' : 'rgba(251, 191, 36, 0.10)';
      sunG.addColorStop(0, inner);
      sunG.addColorStop(0.45, mid);
      sunG.addColorStop(1, 'rgba(251, 191, 36, 0)');
      targetCtx.fillStyle = sunG;
      targetCtx.fillRect(0, by - skyH, W, skyH);
    }

    // 3. Subtle distant rolling pixel hills
    const hillColor1 = isNight
      ? 'rgba(49, 46, 98, 0.34)'
      : (isDusk ? 'rgba(109, 40, 92, 0.30)' : (isDawn ? 'rgba(219, 132, 132, 0.24)' : (isLightIde ? 'rgba(217, 168, 78, 0.26)' : 'rgba(180, 132, 52, 0.26)')));
    const hillColor2 = isNight
      ? 'rgba(34, 38, 74, 0.44)'
      : (isDusk ? 'rgba(64, 42, 74, 0.38)' : (isLightIde ? 'rgba(120, 176, 102, 0.32)' : 'rgba(116, 148, 72, 0.30)'));
    const sf = getScaleFactor();
    drawPixelHillsOn(targetCtx, W, by - 2, hillColor1, [[1.8, 0.4, 16 * sf], [3.5, 1.9, 8 * sf]]);
    drawPixelHillsOn(targetCtx, W, by - 2, hillColor2, [[2.4, 2.2, 10 * sf], [5.0, 0.6, 5 * sf]]);

    // 4. Feather mask: strictly 100% transparent at top edge + smooth left/right melt
    if (typeof targetCtx.save === 'function' && typeof targetCtx.restore === 'function') {
      targetCtx.save();
      targetCtx.globalCompositeOperation = 'destination-in';
      const fadeTopY = by - skyH;
      const vMask = targetCtx.createLinearGradient(0, fadeTopY, 0, by - Math.round(22 * sf));
      vMask.addColorStop(0, 'rgba(0, 0, 0, 0)');
      vMask.addColorStop(0.35, 'rgba(0, 0, 0, 0.22)');
      vMask.addColorStop(0.75, 'rgba(0, 0, 0, 0.80)');
      vMask.addColorStop(1, 'rgba(0, 0, 0, 1)');
      targetCtx.fillStyle = vMask;
      targetCtx.fillRect(0, fadeTopY, W, by - fadeTopY);

      const hMask = targetCtx.createLinearGradient(0, 0, W, 0);
      const edgeFrac = Math.min(0.06, 22 / Math.max(W, 1));
      hMask.addColorStop(0, 'rgba(0, 0, 0, 0)');
      hMask.addColorStop(edgeFrac, 'rgba(0, 0, 0, 1)');
      hMask.addColorStop(1 - edgeFrac, 'rgba(0, 0, 0, 1)');
      hMask.addColorStop(1, 'rgba(0, 0, 0, 0)');
      targetCtx.fillStyle = hMask;
      targetCtx.fillRect(0, 0, W, by);
      targetCtx.restore();
    }

    // 5. Crisp pixel ground strip anchoring props & pets
    drawPixelGroundOn(targetCtx, W, by, mode);
  }

  function drawPropsStatic(targetCtx, tod) {
    drawHabitatBackground(targetCtx, tod);
    const isNight = tod === 'night';
    const isDusk = tod === 'dusk';
    const sf = getScaleFactor();
    const by = getStageH();

    for (const prop of PROPS) {
      const cx = Math.round(prop.fx * W);
      const bx = cx - Math.round(prop.w / 2);
      const hasScale = sf !== 1 && typeof targetCtx.save === 'function' && typeof targetCtx.scale === 'function';
      if (hasScale) {
        targetCtx.save();
        targetCtx.translate(cx, by);
        targetCtx.scale(sf, sf);
        targetCtx.translate(-cx, -STAGE_H);
      }
      const pby = hasScale ? STAGE_H : by;

      switch (prop.id) {
        case 'sky-orb': {
          const ox = cx - 8, oy = pby - 44;
          if (!isNight) {
            drawCachedGlow(targetCtx, ox + 8, oy + 8, 16, 'rgba(253, 224, 71, 0.30)', 'rgba(251, 191, 36, 0.10)');
            pxOn(targetCtx, ox + 3, oy + 3, 10, 10, isDusk ? '#fb923c' : (tod === 'dawn' ? '#f472b6' : '#fbbf24'));
            pxOn(targetCtx, ox + 5, oy + 5, 6, 6, isDusk ? '#fdba74' : '#fef08a');
          } else {
            drawCachedGlow(targetCtx, ox + 6, oy + 6, 15, 'rgba(254, 240, 138, 0.20)', 'rgba(196, 181, 253, 0.06)');
            drawGridOn(targetCtx, MOON_GRID, MOON_PAL, ox, oy, false);
          }
          break;
        }
        case 'cottage': {
          const x = bx, y = pby - 26;
          if (isNight || isDusk) {
            drawCachedGlow(targetCtx, x + 19, y + 17, 15, 'rgba(253, 224, 71, 0.24)', 'rgba(251, 191, 36, 0.07)');
          }
          pxOn(targetCtx, x + 20, y - 4, 4, 8, isNight ? '#475569' : '#94a3b8');
          const roof = isNight ? '#4c1d95' : '#e11d48';
          pxOn(targetCtx, x + 4, y, 22, 4, roof);
          pxOn(targetCtx, x + 2, y + 4, 26, 4, roof);
          pxOn(targetCtx, x, y + 8, 30, 2, isNight ? '#3b0764' : '#be123c');
          pxOn(targetCtx, x + 3, y + 10, 24, 16, isNight ? '#334155' : '#fef3c7');
          pxOn(targetCtx, x + 6, y + 16, 6, 10, isNight ? '#78350f' : '#b45309');
          pxOn(targetCtx, x + 15, y + 14, 8, 6, (isNight || isDusk) ? '#fde047' : '#38bdf8');
          pxOn(targetCtx, x + 18, y + 14, 2, 6, (isNight || isDusk) ? '#f59e0b' : '#ffffff');
          break;
        }
        case 'tree': {
          const x = bx + 2, y = pby - 36;
          pxOn(targetCtx, x + 10, y + 20, 6, 16, isNight ? '#451a03' : '#92400e');
          const c1 = isNight ? '#115e59' : '#22c55e';
          const c2 = isNight ? '#134e4a' : '#16a34a';
          const c3 = isNight ? '#2dd4bf' : '#86efac';
          pxOn(targetCtx, x + 6, y, 14, 6, c1);
          pxOn(targetCtx, x + 2, y + 6, 22, 10, c1);
          pxOn(targetCtx, x, y + 12, 26, 10, c2);
          pxOn(targetCtx, x + 6, y + 4, 4, 4, c3);
          pxOn(targetCtx, x + 14, y + 8, 4, 4, c3);
          break;
        }
        case 'lantern': {
          const x = cx - 5, y = pby - 32;
          pxOn(targetCtx, x + 4, y + 8, 2, 24, '#475569');
          pxOn(targetCtx, x + 2, y + 30, 6, 2, '#334155');
          pxOn(targetCtx, x + 1, y + 2, 8, 2, '#334155');
          pxOn(targetCtx, x + 2, y + 4, 6, 6, (isNight || isDusk) ? '#fde047' : '#94a3b8');
          pxOn(targetCtx, x + 2, y + 10, 6, 2, '#334155');
          break;
        }
        case 'sprout': {
          const x = cx - 7, y = pby - 16;
          if (isNight) {
            drawCachedGlow(targetCtx, cx, y + 3, 12, 'rgba(34, 211, 238, 0.28)', 'rgba(168, 85, 247, 0.08)');
          }
          pxOn(targetCtx, x + 2, y + 8, 10, 2, '#ea580c');
          pxOn(targetCtx, x + 3, y + 10, 8, 6, '#c2410c');
          if (!isNight) {
            pxOn(targetCtx, x + 6, y + 4, 2, 4, '#16a34a');
            pxOn(targetCtx, x + 2, y + 2, 4, 3, '#4ade80');
            pxOn(targetCtx, x + 8, y + 1, 4, 3, '#22c55e');
          } else {
            pxOn(targetCtx, x + 6, y + 4, 2, 4, '#e0e7ff');
            pxOn(targetCtx, x + 2, y + 1, 10, 4, '#22d3ee');
            pxOn(targetCtx, x + 4, y, 6, 2, '#a855f7');
            pxOn(targetCtx, x + 5, y + 2, 2, 2, '#f0f9ff');
          }
          break;
        }
        case 'bench': {
          const x = bx, y = pby - 14;
          const wood = isNight ? '#57534e' : '#b45309';
          const hi = isNight ? '#78716c' : '#d97706';
          pxOn(targetCtx, x + 2, y, 28, 3, hi);
          pxOn(targetCtx, x + 2, y + 4, 28, 3, wood);
          pxOn(targetCtx, x, y + 8, 32, 3, hi);
          pxOn(targetCtx, x + 4, y + 11, 3, 3, '#334155');
          pxOn(targetCtx, x + 25, y + 11, 3, 3, '#334155');
          break;
        }
        case 'campfire': {
          const x = cx - 10, y = pby - 18;
          pxOn(targetCtx, x + 2, y + 14, 16, 4, '#78350f');
          pxOn(targetCtx, x + 4, y + 12, 12, 3, '#92400e');
          pxOn(targetCtx, x, y + 15, 4, 3, '#64748b');
          pxOn(targetCtx, x + 16, y + 15, 4, 3, '#64748b');
          break;
        }
        case 'mug': {
          const x = cx - 6, y = pby - 12;
          pxOn(targetCtx, x + 2, y + 2, 8, 10, isNight ? '#c4b5fd' : '#f8fafc');
          pxOn(targetCtx, x + 10, y + 4, 3, 6, isNight ? '#a78bfa' : '#cbd5e1');
          break;
        }
        case 'scope': {
          const x = cx - 8, y = pby - 22;
          pxOn(targetCtx, x + 8, y + 10, 2, 12, '#475569');
          pxOn(targetCtx, x + 4, y + 14, 2, 8, '#475569');
          pxOn(targetCtx, x + 12, y + 14, 2, 8, '#475569');
          pxOn(targetCtx, x + 2, y + 8, 6, 4, '#ca8a04');
          pxOn(targetCtx, x + 6, y + 6, 8, 4, '#eab308');
          pxOn(targetCtx, x + 12, y + 4, 5, 4, '#fde047');
          break;
        }
        case 'pond': {
          const x = bx, y = pby - 8;
          pxOn(targetCtx, x + 2, y + 2, 38, 6, isNight ? '#1e3a8a' : '#38bdf8');
          pxOn(targetCtx, x + 6, y + 4, 30, 4, isNight ? '#1d4ed8' : '#7dd3fc');
          pxOn(targetCtx, x, y + 4, 4, 4, '#94a3b8');
          pxOn(targetCtx, x + 38, y + 4, 4, 4, '#94a3b8');
          pxOn(targetCtx, x + 34, y - 4, 2, 8, isNight ? '#115e59' : '#16a34a');
          pxOn(targetCtx, x + 33, y - 6, 4, 2, '#92400e');
          break;
        }
      }
      if (hasScale) targetCtx.restore();
    }
  }

  function ensurePropsCache(tod) {
    if (W <= 0) return null;
    const sf = getScaleFactor();
    const sh = getStageH();
    if (propsCacheCanvas && propsCacheW === W && propsCacheTod === tod && propsCacheTheme === theme && propsCacheScale === sf) {
      return propsCacheCanvas;
    }
    const c = propsCacheCanvas || doc.createElement('canvas');
    if (!c || typeof c.getContext !== 'function') return null;
    c.width = W;
    c.height = sh;
    const pctx = c.getContext('2d');
    if (!pctx) return null;
    pctx.imageSmoothingEnabled = false;
    pctx.clearRect(0, 0, W, sh);
    drawPropsStatic(pctx, tod);
    propsCacheCanvas = c;
    propsCacheW = W;
    propsCacheTod = tod;
    propsCacheTheme = theme;
    propsCacheScale = sf;
    return c;
  }

  const NIGHT_STARS = [[0, 3, 0], [10, 0, 10], [20, 5, 22], [6, 10, 30], [16, 10, 16]];
  const AMBIENT_NIGHT_STARS = [[0.10, 48, 0], [0.22, 42, 7], [0.43, 50, 14], [0.58, 44, 21], [0.76, 48, 28], [0.91, 40, 35]];

  function drawProps(tod) {
    const mode = tod === true ? 'night' : (tod === false ? 'day' : (tod || 'day'));
    const isNight = mode === 'night';
    const isDusk = mode === 'dusk';
    const cached = ensurePropsCache(mode);
    if (cached && typeof ctx.drawImage === 'function') {
      ctx.drawImage(cached, 0, 0);
    } else {
      drawPropsStatic(ctx, mode);
    }

    // Animated prop accents only (~10 lightweight draws)
    const t = tick;
    const now = nowMs();
    const sf = getScaleFactor();
    const by = getStageH();
    if (isNight || isDusk) {
      for (const [fx, dy, ph] of AMBIENT_NIGHT_STARS) {
        const bright = ((t + ph) % 42) < 28;
        px(Math.round(fx * W), by - Math.round(dy * sf), 2, 2, bright ? 'rgba(226, 232, 240, 0.55)' : 'rgba(148, 163, 184, 0.24)');
      }
    }
    for (const prop of PROPS) {
      const cx = Math.round(prop.fx * W);
      const bx = cx - Math.round(prop.w * sf / 2);

      switch (prop.id) {
        case 'sky-orb': {
          if (!isNight) {
            const ox = cx - Math.round(8 * sf), oy = by - Math.round(44 * sf);
            const pulse = Math.floor(t / 14) % 2;
            const ray = isDusk ? '#fb923c' : '#f59e0b';
            px(ox + Math.round(7 * sf), oy - 1 - pulse, 2, 3, ray);
            px(ox + Math.round(7 * sf), oy + Math.round(14 * sf) + pulse, 2, 3, ray);
            px(ox - 1 - pulse, oy + Math.round(7 * sf), 3, 2, ray);
            px(ox + Math.round(14 * sf) + pulse, oy + Math.round(7 * sf), 3, 2, ray);
          }
          break;
        }
        case 'sky-env': {
          const drift = Math.round(Math.sin(t * 0.02) * 5);
          const ox = cx - 12 + drift, oy = by - Math.round(42 * sf);
          if (!isNight) {
            px(ox + 5, oy + 2, 12, 4, 'rgba(248,250,252,0.88)');
            px(ox + 2, oy + 5, 20, 6, 'rgba(255,255,255,0.92)');
            px(ox + 4, oy + 10, 16, 2, 'rgba(203,213,225,0.8)');
          } else {
            for (const [sx, sy, ph] of NIGHT_STARS) {
              const bright = ((t + ph) % 36) < 18;
              px(cx - 10 + sx, oy + sy, 2, 2, bright ? '#fef9c3' : '#94a3b8');
            }
          }
          break;
        }
        case 'cottage': {
          const x = bx, y = by - Math.round(26 * sf);
          const smY = y - 8 - ((Math.floor(t / 10)) % 8);
          px(x + Math.round(21 * sf), smY, 3, 3, 'rgba(203,213,225,0.55)');
          if (cottageLitUntil > now) {
            drawCachedGlow(ctx, x + Math.round(19 * sf), y + Math.round(17 * sf), 16, 'rgba(253, 224, 71, 0.32)', 'rgba(251, 191, 36, 0.12)', 0.9);
          }
          break;
        }
        case 'tree': {
          if (isNight) {
            const x = bx + 2, y = by - Math.round(36 * sf);
            px(x + 4 + Math.round(Math.sin(t * 0.08) * 6), y + 8 + Math.round(Math.cos(t * 0.1) * 4), 2, 2, '#fef08a');
            px(x + 20 + Math.round(Math.cos(t * 0.07) * 5), y + 14 + Math.round(Math.sin(t * 0.09) * 4), 2, 2, '#a3e635');
          }
          break;
        }
        case 'lantern': {
          if (isNight || isDusk || lanternBoostUntil > now) {
            const y = by - Math.round(32 * sf);
            const alpha = (lanternBoostUntil > now ? 1.0 : 0.85) + Math.sin(t * 0.25) * 0.12;
            drawCachedGlow(ctx, cx, y + Math.round(7 * sf), 18, 'rgba(253, 224, 71, 0.30)', 'rgba(251, 191, 36, 0.10)', alpha);
          }
          break;
        }
        case 'sprout': {
          if (sproutGlowUntil > now) {
            drawCachedGlow(ctx, cx, by - Math.round(13 * sf), 14, 'rgba(34, 211, 238, 0.32)', 'rgba(168, 85, 247, 0.12)', 0.9);
          }
          break;
        }
        case 'campfire': {
          if (isNight || isDusk || campfireFlareUntil > now) {
            const x = cx - Math.round(10 * sf), y = by - Math.round(18 * sf);
            const alpha = (campfireFlareUntil > now ? 1.0 : 0.88) + Math.sin(t * 0.32) * 0.12;
            drawCachedGlow(ctx, cx, y + Math.round(10 * sf), 18, 'rgba(249, 115, 22, 0.32)', 'rgba(250, 204, 21, 0.11)', alpha);
            const f = Math.floor(t / 5) % 3;
            px(x + Math.round(5 * sf), y + Math.round(6 * sf) - (f === 1 ? 2 : 0), Math.round(10 * sf), Math.round(8 * sf), '#f97316');
            px(x + Math.round(7 * sf), y + Math.round(8 * sf) - (f === 2 ? 2 : 0), Math.round(6 * sf), Math.round(6 * sf), '#facc15');
            px(x + Math.round(9 * sf), y + Math.round(3 * sf) - f, 2, 3, '#ef4444');
          }
          break;
        }
        case 'mug': {
          const x = cx - Math.round(6 * sf), y = by - Math.round(12 * sf);
          const st = Math.floor(t / 9) % 4;
          px(x + 4, y - 2 - st, 2, 3, 'rgba(226,232,240,0.6)');
          px(x + 7, y - 4 - ((st + 2) % 4), 2, 3, 'rgba(226,232,240,0.45)');
          break;
        }
        case 'scope': {
          if (isNight && (t % 40) < 10) {
            const x = cx - Math.round(8 * sf), y = by - Math.round(22 * sf);
            px(x + Math.round(17 * sf), y + 2, 2, 2, '#ffffff');
          }
          break;
        }
        case 'pond': {
          const x = bx, y = by - Math.round(8 * sf);
          const rip = Math.floor(t / 12) % 2;
          px(x + Math.round(10 * sf) + rip * 4, y + Math.round(4 * sf), Math.round(8 * sf), 2, isNight ? '#fef08a' : '#e0f2fe');
          break;
        }
      }
    }
  }

  function drawRainbowCape(ox, oy, flipX) {
    const colors = ['#a855f7', '#ec4899', '#ef4444', '#f97316', '#facc15', '#38bdf8'];
    const flutter = Math.sin(tick * 0.35) > 0 ? 1 : 0;
    const side = flipX ? 1 : -1;
    const baseX = flipX ? ox + SPRITE_W - 6 : ox + 4;
    const baseY = oy + 12;
    for (let i = 0; i < 6; i++) {
      const bandY = baseY + i * 2;
      const drift = side * (4 + i * 1.4 + (i % 2 === flutter ? 2 : 0));
      const xStart = side < 0 ? baseX + drift - 4 : baseX;
      px(xStart, bandY, Math.abs(drift) + 4, 2.5, colors[i]);
    }
    px(ox + 12, oy + 12, 4, 2, '#fef08a');
  }

  function drawPetEffectBehind(effect, ox, oy, flipX) {
    if (!effect) return;
    if (effect.id === 'cape') {
      drawRainbowCape(ox, oy, flipX);
    } else if (effect.id === 'cloud') {
      const bob = Math.sin(tick * 0.14) * 1;
      px(ox - 2, oy + SPRITE_H - 6 + bob, SPRITE_W + 4, 6, '#e0f2fe');
      px(ox + 2, oy + SPRITE_H - 8 + bob, SPRITE_W - 4, 4, '#f8fafc');
      px(ox - 4, oy + SPRITE_H - 4 + bob, SPRITE_W + 8, 3, '#bae6fd');
    }
  }

  function drawPetEffectFront(effect, ox, oy, flipX) {
    if (!effect) return;
    if (effect.id === 'scarf') {
      const side = flipX ? 1 : -1;
      const tailX = flipX ? ox + SPRITE_W - 6 : ox + 2;
      const wave = Math.floor(tick / 6) % 2;
      px(ox + 6, oy + 14, 16, 3, '#ef4444');
      px(ox + 10, oy + 14, 4, 3, '#facc15');
      px(tailX + side * 2, oy + 15 + wave, 5, 3, '#dc2626');
      px(tailX + side * 4, oy + 17 + wave, 4, 2, '#facc15');
    } else if (effect.id === 'lotus') {
      px(ox + 4, oy + 1, 20, 3, '#16a34a');
      px(ox + 6, oy - 1, 16, 2, '#4ade80');
      px(ox + 12, oy - 4, 4, 3, '#f472b6');
      px(ox + 13, oy - 5, 2, 2, '#fbcfe8');
    } else if (effect.id === 'wizard') {
      px(ox + 4, oy + 1, 20, 2, '#312e81');
      px(ox + 7, oy - 2, 14, 3, '#4338ca');
      px(ox + 9, oy - 5, 10, 3, '#4f46e5');
      px(ox + 12, oy - 8, 5, 3, '#6366f1');
      px(ox + 7, oy, 14, 1.5, '#facc15');
      const ang = tick * 0.14;
      px(ox + SPRITE_W / 2 + Math.cos(ang) * 14, oy + 2 + Math.sin(ang) * 4, 2, 2, '#fef08a');
    } else if (effect.id === 'crown') {
      px(ox + 6, oy + 4, 16, 2, '#4ade80');
      px(ox + 7, oy + 2, 4, 4, '#f472b6');
      px(ox + 8, oy + 3, 2, 2, '#fef08a');
      px(ox + 12, oy + 1, 4, 4, '#fb7185');
      px(ox + 13, oy + 2, 2, 2, '#fef9c3');
      px(ox + 17, oy + 2, 4, 4, '#f9a8d4');
      px(ox + 18, oy + 3, 2, 2, '#fef08a');
    }
  }

  const SPRITE_GRIDS = {
    sleep: [
      '..............', '..............', '..............', '..............',
      '....BB..BB....', '...BIBBBIB....', '..BBBBBBBBB...', '.BBLLBBBLLBB..',
      '.BBEEBBBEEBB..', '.BBBBLLLLBBB..', '.SSBBBBBBBSS..', '..SSSSSSSSS...', '..............',
    ],
    cat: [
      [
        '..............', '..BB......BB..', '..BIB....BIB..', '..BBBBBBBBBB..',
        '..BBBBBBBBBB..', '..BBEBBBBBEB..', '..BBBBPBBBBB..', '...BBLLLLBB...',
        '..SBBBBBBBBS..', '.SSBBLLLLBBSS.', '.S.BBBBBBBB...', '..SS......SS..', '..............',
      ],
      [
        '..............', '..BB......BB..', '..BIB....BIB..', '..BBBBBBBBBB..',
        '..BBBBBBBBBB..', '..BBEBBBBBEB..', '..BBBBPBBBBB..', '...BBLLLLBB...',
        '..SBBBBBBBBS..', '.SSBBLLLLBBSS.', '.S.BBBBBBBB...', '...SS....SS...', '..............',
      ],
    ],
    shiba: [
      [
        '..............', '..BB......BB..', '..BIBBBBBIB...', '..BBBBBBBBBB..',
        '..BBLLBBLLBB..', '..BLELBBLELB..', '..BLLLKKLLLB..', '...LLLLLLLL...',
        '..SBBBBBBBBS..', '.SSBBLLLLBBSS.', '...BBBBBBBB...', '..LL......LL..', '..............',
      ],
      [
        '..............', '..BB......BB..', '..BIBBBBBIB...', '..BBBBBBBBBB..',
        '..BBLLBBLLBB..', '..BLELBBLELB..', '..BLLLKKLLLB..', '...LLLLLLLL...',
        '..SBBBBBBBBS..', '.SSBBLLLLBBSS.', '...BBBBBBBB...', '...LL....LL...', '..............',
      ],
    ],
    frog: [
      [
        '..............', '..............', '...BBB..BBB...', '..BWEBBBEWB...',
        '..BBBBBBBBBB..', '.BBBBBBBBBBBB.', '.BBIBBBBBBIBB.', '.BBBLLLLLLBBB.',
        '..BBLLLLLLBB..', '..SBBBBBBBBS..', '..SSBBBBBBSS..', '..SS......SS..', '..............',
      ],
      [
        '..............', '..............', '...BBB..BBB...', '..BWEBBBEWB...',
        '..BBBBBBBBBB..', '.BBBBBBBBBBBB.', '.BBIBBBBBBIBB.', '.BBBLLLLLLBBB.',
        '..BBLLLLLLBB..', '..SBBBBBBBBS..', '..SSBBBBBBSS..', '...SS....SS...', '..............',
      ],
    ],
    owl: [
      [
        '..............', '..SS......SS..', '...BBBBBBBB...', '..BBBBBBBBBB..',
        '..BWEBBBBWEB..', '..BBBBYYBBBB..', '..SSLLLLLLSS..', '.SSBLLLLLBSS..',
        '.SSBLLLLLLBS..', '..SSLLLLLLSS..', '...BBBBBBBB...', '....YY..YY....', '..............',
      ],
      [
        '..............', '..SS......SS..', '...BBBBBBBB...', '..BBBBBBBBBB..',
        '..BWEBBBBWEB..', '..BBBBYYBBBB..', '..SSLLLLLLSS..', '.SSBLLLLLBSS..',
        '.SSBLLLLLLBS..', '..SSLLLLLLSS..', '...BBBBBBBB...', '...YY....YY...', '..............',
      ],
    ],
    bunny: [
      [
        '...BB....BB...', '...BI....BI...', '...BI....BI...', '...BBBBBBBB...',
        '..BBBBBBBBBB..', '..BBEBBBBBEB..', '..BBBBPBBBBB..', '...BBLLLLBB...',
        '..BBBBBBBBBB..', '.W.BBLLLLBB...', '...BBBBBBBB...', '..SS......SS..', '..............',
      ],
      [
        '...BB....BB...', '...BI....BI...', '...BI....BI...', '...BBBBBBBB...',
        '..BBBBBBBBBB..', '..BBEBBBBBEB..', '..BBBBPBBBBB..', '...BBLLLLBB...',
        '..BBBBBBBBBB..', '.W.BBLLLLBB...', '...BBBBBBBB...', '...SS....SS...', '..............',
      ],
    ],
  };

  function getCachedSprite(pet, sleeping, blinking, step, flipX) {
    const mode = sleeping ? 'z' : (blinking ? 'b' : 'o');
    const st = sleeping ? 0 : (step ? 1 : 0);
    const sf = getScaleFactor();
    const key = `${pet.id}|${mode}|${st}|${flipX ? 1 : 0}|${sf}`;
    const hit = spriteCache.get(key);
    if (hit !== undefined) return hit;

    const c = doc.createElement('canvas');
    if (!c || typeof c.getContext !== 'function') {
      spriteCache.set(key, null);
      return null;
    }
    c.width = getSpriteW();
    c.height = getSpriteH();
    const sctx = c.getContext('2d');
    if (!sctx) {
      spriteCache.set(key, null);
      return null;
    }
    sctx.imageSmoothingEnabled = false;
    if (sf !== 1 && typeof sctx.scale === 'function') {
      sctx.scale(sf, sf);
    }
    const pal = {
      B: pet.body, S: pet.shade, L: pet.belly, I: pet.earIn,
      E: (blinking || sleeping) ? pet.shade : pet.eye,
      A: pet.accent, W: '#ffffff', K: '#1f2937', P: '#f472b6', Y: '#fbbf24',
    };
    const grid = sleeping ? SPRITE_GRIDS.sleep : (SPRITE_GRIDS[pet.species] || SPRITE_GRIDS.bunny)[st];
    drawGridOn(sctx, grid, pal, 0, 0, flipX);
    spriteCache.set(key, c);
    return c;
  }

  function drawCompanion(pet, drawX, drawY, isDragged) {
    const sleeping = isDozing && !isGenerating && !isDragged;
    if (pet.vanishTicks > 0 && !isDragged) {
      return;
    }
    const sf = getScaleFactor();
    const sw = getSpriteW();
    const sH = getSpriteH();
    const sh = getStageH();
    const flipX = pet.dir < 0;
    const walking = !sleeping && !isDragged && !pet.parentId && (pet.action === 'walk' || pet.action === 'zoomies');
    const stepDiv = pet.action === 'zoomies' ? 2 : 5;
    const step = walking ? (Math.floor(tick / stepDiv) % 2) : 0;
    const breathe = sleeping ? (Math.sin(tick * 0.18 + pet.zzzPhase) > 0 ? 1 : 0) : 0;
    const danceBounce = (!sleeping && !isDragged && pet.action === 'dance')
      ? Math.abs(Math.sin(tick * 0.45)) * 4 * sf
      : 0;
    const danceTilt = (!sleeping && !isDragged && pet.action === 'dance')
      ? Math.sin(tick * 0.45) * 0.12
      : 0;
    const effect = pet._effect !== undefined ? pet._effect : effectForPet(pet);

    // Zoomies afterimage silhouettes
    if (pet.afterimages && pet.afterimages.length > 0 && !sleeping && !isDragged) {
      for (const ghost of pet.afterimages) {
        ctx.save();
        ctx.globalAlpha = ghost.alpha;
        px(ghost.x + 4 * sf, ghost.y + 6 * sf, Math.max(4, sw - 8 * sf), Math.max(4, sH - 8 * sf), pet.accent);
        ctx.restore();
      }
    }

    const sy = pet.squash > 0.02 ? 1 - pet.squash * 0.22 : 1;
    const sx = pet.squash > 0.02 ? 1 + pet.squash * 0.16 : 1;

    ctx.save();
    const ox = drawX;
    const oy = drawY + breathe - pet.hopOffset * sf - (pet.typingBobOffset || 0) * sf - pet.hoverY * sf - danceBounce;
    const cx = drawX + sw / 2;
    const cy = oy + sH / 2;

    if (!pet.parentId && !isDragged) {
      const shadowScale = Math.max(0.45, 1 - (pet.hopOffset + pet.hoverY) / 48);
      const shw = Math.round((sw - 6 * sf) * shadowScale);
      px(drawX + (sw - shw) / 2, sh - 2, shw, 2, 'rgba(0,0,0,0.22)');
    }

    if (pet.flipAngle !== 0) {
      ctx.translate(cx, cy);
      ctx.rotate(pet.flipAngle);
      ctx.translate(-cx, -cy);
    } else {
      ctx.translate(cx, drawY + sH);
      ctx.scale(sx, sy);
      if (isDragged) ctx.rotate(Math.sin(tick * 0.35) * 0.09);
      else if (danceTilt !== 0) ctx.rotate(danceTilt);
      ctx.translate(-cx, -(drawY + sH));
    }

    if (sf !== 1 && typeof ctx.scale === 'function') {
      ctx.save();
      ctx.translate(ox, oy);
      ctx.scale(sf, sf);
      ctx.translate(-ox, -oy);
    }
    drawPetEffectBehind(effect, ox, oy, flipX);
    if (sf !== 1 && typeof ctx.scale === 'function') ctx.restore();

    const spriteImg = getCachedSprite(pet, sleeping, pet.blinking, step, flipX);
    if (spriteImg && typeof ctx.drawImage === 'function') {
      ctx.drawImage(spriteImg, Math.round(ox), Math.round(oy));
    } else {
      const pal = {
        B: pet.body, S: pet.shade, L: pet.belly, I: pet.earIn,
        E: (pet.blinking || sleeping) ? pet.shade : pet.eye,
        A: pet.accent, W: '#ffffff', K: '#1f2937', P: '#f472b6', Y: '#fbbf24',
      };
      const grid = sleeping ? SPRITE_GRIDS.sleep : (SPRITE_GRIDS[pet.species] || SPRITE_GRIDS.bunny)[step ? 1 : 0];
      drawGrid(grid, pal, ox, oy, flipX);
    }

    if (sf !== 1 && typeof ctx.scale === 'function') {
      ctx.save();
      ctx.translate(ox, oy);
      ctx.scale(sf, sf);
      ctx.translate(-ox, -oy);
    }
    drawPetEffectFront(effect, ox, oy, flipX);
    if (sf !== 1 && typeof ctx.scale === 'function') ctx.restore();

    if (pet.wakePop > 0) {
      px(ox + Math.round(13 * sf), oy - Math.round(10 * sf), 2, Math.max(3, Math.round(5 * sf)), '#fbbf24');
      px(ox + Math.round(13 * sf), oy - Math.round(3 * sf), 2, 2, '#fbbf24');
    } else if (pet.emoteTimer > 0 && pet.emote && !sleeping) {
      const eBob = Math.sin(tick * 0.25) * 1.5;
      ctx.font = `${Math.round(11 * sf)}px sans-serif`;
      ctx.fillText(pet.emote, Math.round(ox + 8 * sf), Math.round(oy - 5 + eBob));
    }

    if (sleeping && !getChild(pet)) {
      const zCycle = (tick * 0.14 + pet.zzzPhase) % 3;
      const zx = ox + sw - 2 + Math.sin(zCycle * 2) * 3;
      const zy = oy - 4 - zCycle * 7;
      ctx.fillStyle = currentIsNight() ? '#c4b5fd' : '#6366f1';
      ctx.font = `bold ${Math.round(11 * sf)}px monospace`;
      ctx.fillText(zCycle > 1.5 ? 'Z' : 'z', Math.round(zx), Math.round(zy));
    }

    ctx.restore();
  }

  function computePositions() {
    posCache.clear();
    const step = getStackStep();
    for (let i = 0; i < pets.length; i++) {
      const pet = pets[i];
      if (!isPetEnabled(pet.id)) continue;
      if (pet === dragPet) {
        posCache.set(pet.id, { x: pet.x, y: pet.y });
        continue;
      }
      if (!pet.parentId) {
        const chain = getStackChain(pet);
        chain.forEach((member, idx) => {
          if (member === dragPet || !isPetEnabled(member.id)) return;
          const sway = idx > 0
            ? Math.sin(tick * 0.1 + idx * 0.7) * (idx * (chain.length >= 4 ? 0.9 : 0.4))
            : 0;
          const targetX = pet.x + sway;
          const targetY = pet.y - idx * step;
          member.x += (targetX - member.x) * 0.4;
          member.y += (targetY - member.y) * 0.4;
          posCache.set(member.id, { x: member.x, y: member.y });
        });
      }
    }
    return posCache;
  }

  function updatePhysics(now, explicitDtMs) {
    const dtMs = Number.isFinite(explicitDtMs)
      ? Math.max(0, explicitDtMs)
      : (lastPhysicsAt > 0 ? Math.max(1, now - lastPhysicsAt) : 33.333);
    lastPhysicsAt = now;
    const dtScale = Math.max(0.25, Math.min(3.0, dtMs / 33.333));
    animClock += dtScale;
    tick = Math.max(tick + 1, Math.floor(animClock));

    const sh = getStageH();
    const sw = getSpriteW();
    const sH = getSpriteH();
    const activePets = enabledPets();

    const idleLimitMs = Math.max(6000, (Number(compCfg.idleMinutes) || 2) * 60000);
    if (!isGenerating && !dragPet && !isDozing && (now - lastActivityAt > idleLimitMs)) {
      isDozing = true;
      continuousCodingMs = 0;
    }

    // Health Buddy / Pomodoro continuous coding reminder
    if (!isDozing && enabled && compCfg.healthBuddyEnabled) {
      continuousCodingMs += Math.max(0, Math.min(600000, dtMs));
      const healthIntervalMs = Math.max(5, Math.min(180, Number(compCfg.healthIntervalMin) || 45)) * 60000;
      if (continuousCodingMs >= healthIntervalMs) {
        continuousCodingMs = 0;
        const buddy = activePets.find((p) => p.id === 'bunny' || p.id === 'owl') || activePets[0];
        if (buddy) {
          buddy.hopOffset = 8;
          setPetEmote(buddy, '💧', 48);
          playSfx('health');
          const msg = compCfg.language === 'en'
            ? 'Time for a sip of water & a quick stretch! 💧'
            : 'Uống ngụm nước & vươn vai nhẹ nhàng nào! 💧';
          pushChat([{ pet: buddy.id, text: msg, durationMs: 4200 }]);
        }
      }
    } else if (isDozing || !enabled) {
      continuousCodingMs = 0;
    }

    // Periodic Decision Brain tick (guarded by focus & state signature inside requestCompanionDecision)
    if (compCfg.decisionEnabled && compCfg.hasDecisionKey && !isDozing && !dragPet && now >= nextDecisionAt) {
      nextDecisionAt = now + 24000;
      requestCompanionDecision(isGenerating ? 'generating' : 'coding');
    }

    // Periodic chatter trigger while awake
    const chatIntervalMs = Math.max(15000, (Number(compCfg.chatIntervalSec) || 45) * 1000);
    if (compCfg.chatEnabled && !isDozing && !dragPet && (now - lastPeriodicChatAt >= chatIntervalMs)) {
      lastPeriodicChatAt = now;
      requestCompanionChat('periodic');
    }

    // Track 4-state day/night transitions (single-dispatch)
    const tod = currentTimeOfDay();
    if (lastTimeOfDay && tod !== lastTimeOfDay) {
      propsCacheTod = null;
      dispatchCompanionEvent('day_night', { detail: tod });
    }
    lastTimeOfDay = tod;

    for (const pet of activePets) {
      pet._effect = effectForPet(pet);
    }
    const cat = getPetById('cat');
    lastCapeActive = Boolean(cat && isPetEnabled('cat') && cat._effect && cat._effect.id === 'cape');

    // Dynamic weather particles (capped at MAX_WEATHER_PARTICLES = 24)
    const wMode = currentWeatherMode(now);
    if (wMode !== lastEffectiveWeather) {
      weatherParticles.length = 0;
      lastEffectiveWeather = wMode;
    }
    if (wMode === 'clear') {
      weatherParticles.length = 0;
    } else if (W > 20) {
      if (wMode === 'rain' || wMode === 'snow') {
        while (weatherParticles.length < MAX_WEATHER_PARTICLES) {
          weatherParticles.push({
            kind: wMode,
            x: Math.random() * W,
            y: Math.random() * sh,
            vx: wMode === 'rain' ? -1.4 : (Math.random() - 0.5) * 0.45,
            vy: wMode === 'rain' ? (4.6 + Math.random() * 1.8) : (0.55 + Math.random() * 0.45),
            phase: Math.random() * Math.PI * 2,
          });
        }
        for (const wp of weatherParticles) {
          wp.x += (wp.vx + (wp.kind === 'snow' ? Math.sin(animClock * 0.08 + wp.phase) * 0.35 : 0)) * dtScale;
          wp.y += wp.vy * dtScale;
          if (wp.y > sh - 3) {
            wp.y = -4;
            wp.x = Math.random() * W;
          }
          if (wp.x < 0) wp.x += W;
          if (wp.x > W) wp.x -= W;
        }
      } else if (wMode === 'stars') {
        weatherParticles.length = 0;
        if (tick % 45 === 0 && shootingStars.length < 3) {
          spawnShootingStar();
        }
      }
    }
    for (let i = shootingStars.length - 1; i >= 0; i--) {
      const ss = shootingStars[i];
      ss.x += ss.vx * dtScale;
      ss.y += ss.vy * dtScale;
      ss.life -= dtScale;
      if (ss.life <= 0) shootingStars.splice(i, 1);
    }

    // Ball toy physics
    if (ballState.active && W > 20) {
      ballState.vy += 0.48 * dtScale;
      ballState.x += ballState.vx * dtScale;
      ballState.y += ballState.vy * dtScale;
      const minBX = ballState.r + 4;
      const maxBX = Math.max(minBX, W - ballState.r - 4);
      const groundBallY = sh - ballState.r - 2;
      if (ballState.x < minBX) {
        ballState.x = minBX;
        ballState.vx = Math.abs(ballState.vx) * 0.82;
        playSfx('ball_bounce');
      } else if (ballState.x > maxBX) {
        ballState.x = maxBX;
        ballState.vx = -Math.abs(ballState.vx) * 0.82;
        playSfx('ball_bounce');
      }
      if (ballState.y >= groundBallY) {
        ballState.y = groundBallY;
        if (Math.abs(ballState.vy) > 1.3) {
          ballState.vy = -Math.abs(ballState.vy) * 0.72;
          playSfx('ball_bounce');
        } else {
          ballState.vy = 0;
        }
        ballState.vx *= Math.pow(0.96, dtScale);
      }
    }

    // Treats countdown
    for (let i = treats.length - 1; i >= 0; i--) {
      treats[i].life -= dtScale;
      if (treats[i].life <= 0) treats.splice(i, 1);
    }

    for (const pet of activePets) {
      if (pet.squash > 0) pet.squash *= Math.pow(0.78, dtScale);
      if (pet.wakePop > 0) pet.wakePop = Math.max(0, pet.wakePop - dtScale);
      if (pet.emoteTimer > 0) pet.emoteTimer = Math.max(0, pet.emoteTimer - dtScale);
      if (pet.vanishTicks > 0) pet.vanishTicks = Math.max(0, pet.vanishTicks - dtScale);
      if (pet.hopOffset > 0) pet.hopOffset = Math.max(0, pet.hopOffset - 1.1 * dtScale);
      if (pet.typingBobOffset > 0) pet.typingBobOffset = Math.max(0, pet.typingBobOffset - 0.5 * dtScale);
      if (pet.afterimages.length > 0) {
        for (let i = pet.afterimages.length - 1; i >= 0; i--) {
          pet.afterimages[i].alpha -= 0.09 * dtScale;
          if (pet.afterimages[i].alpha <= 0) pet.afterimages.splice(i, 1);
        }
      }

      pet.blinkTimer -= dtScale;
      if (pet.blinkTimer <= 0) {
        pet.blinking = !pet.blinking;
        pet.blinkTimer = pet.blinking ? 5 : (45 + Math.floor(Math.random() * 90));
      }

      if (pet === dragPet) continue;

      const groundY = sh - sH;

      // In-place action animations (also work for stacked pets!)
      if (!isDozing || isGenerating) {
        if (pet.action === 'backflip') {
          pet.actionTick += dtScale;
          const prog = Math.min(1, pet.actionTick / 20);
          pet.hopOffset = Math.sin(prog * Math.PI) * 26;
          pet.flipAngle = prog * Math.PI * 2 * (pet.dir >= 0 ? 1 : -1);
          if (prog >= 1) {
            pet.flipAngle = 0;
            pet.hopOffset = 0;
            pet.squash = 0.4;
            pet.action = 'stand';
            pet.actionTimer = 30;
            spawnStarShower(pet.x + sw / 2, pet.y + 8, 4);
          }
        } else if (pet.action === 'dance') {
          pet.actionTick += dtScale;
          if (Math.floor(pet.actionTick) % 14 === 0 && Math.floor(pet.actionTick - dtScale) % 14 !== 0) {
            spawnParticle({
              shape: 'note',
              x: pet.x + sw / 2 + (Math.random() - 0.5) * 10,
              y: pet.y - 2,
              vx: (Math.random() - 0.5) * 0.4,
              vy: -0.65,
              life: 24,
              color: pet.accent,
            });
          }
        } else if (pet.action === 'aurora_blink') {
          const prevTick = Math.floor(pet.actionTick);
          pet.actionTick += dtScale;
          const curTick = Math.floor(pet.actionTick);
          if (prevTick < 5 && curTick >= 5) {
            pet.vanishTicks = 6;
            spawnRing(pet.x + sw / 2, pet.y + 12, '#a855f7');
          } else if (prevTick < 11 && curTick >= 11) {
            if (!pet.parentId && !getChild(pet) && W > 80) {
              const delta = pet.dir * 38;
              pet.x = Math.max(12, Math.min(W - sw - 12, pet.x + delta));
            }
            spawnRing(pet.x + sw / 2, pet.y + 12, '#ec4899');
            spawnStarShower(pet.x + sw / 2, pet.y + 6, 6);
            pet.squash = 0.35;
          }
        } else if (pet.action === 'shiba_spin') {
          pet.actionTick += dtScale;
          pet.flipAngle = (pet.actionTick / 12) * Math.PI * 2;
          pet.hopOffset = Math.sin(Math.min(1, pet.actionTick / 26) * Math.PI) * 14;
          if (Math.floor(pet.actionTick) % 6 === 0) {
            spawnParticle({
              shape: 'star',
              x: pet.x + sw / 2,
              y: pet.y + 10,
              vx: (Math.random() - 0.5) * 1.8,
              vy: -0.9 - Math.random() * 0.6,
              life: 18,
              color: '#facc15',
            });
          }
          if (pet.actionTick >= 26) {
            pet.flipAngle = 0;
            pet.hopOffset = 0;
            pet.squash = 0.4;
          }
        } else if (pet.action === 'owl_hover') {
          pet.actionTick += dtScale;
          const targetH = pet.actionTick < 42 ? 24 + Math.sin(pet.actionTick * 0.35) * 3 : 0;
          pet.hoverY += (targetH - pet.hoverY) * Math.min(1, 0.22 * dtScale);
          if (Math.floor(pet.actionTick) % 7 === 0 && pet.actionTick < 44) {
            spawnParticle({
              shape: 'star',
              x: pet.x + sw / 2 + (Math.random() - 0.5) * 16,
              y: pet.y - pet.hoverY + sH - 4,
              vx: (Math.random() - 0.5) * 0.4,
              vy: 0.45,
              life: 20,
              color: '#fef08a',
            });
          }
        } else if (pet.action === 'bunny_hops') {
          pet.actionTick += dtScale;
          const hopPhase = (pet.actionTick % 12) / 12;
          pet.hopOffset = Math.sin(hopPhase * Math.PI) * 16;
          if (Math.floor(pet.actionTick) % 12 === 1) {
            spawnParticle({
              shape: 'petal',
              x: pet.x + sw / 2,
              y: pet.y + 4,
              vx: -pet.dir * 0.6 + (Math.random() - 0.5) * 0.4,
              vy: -0.5,
              life: 26,
              color: '#f9a8d4',
            });
          }
          if (!pet.parentId && !getChild(pet)) {
            pet.x = Math.max(12, Math.min(W - sw - 12, pet.x + pet.dir * 0.9 * dtScale));
          }
        } else if (pet.action === 'prop_chill') {
          const first = pet.actionTick === 0;
          pet.actionTick += dtScale;
          if (first) {
            setPetEmote(pet, currentIsNight() ? '✨' : '♪', 36);
          }
        } else {
          if (pet.hoverY > 0.2) pet.hoverY *= Math.pow(0.8, dtScale);
          else pet.hoverY = 0;
          pet.flipAngle = 0;
        }
      } else {
        pet.hoverY = 0;
        pet.flipAngle = 0;
      }

      if (!pet.parentId) {
        if (pet.action === 'climb_jump') {
          pet.actionTick += dtScale;
          const root = pet.climbTargetId ? getPetById(pet.climbTargetId) : null;
          const chain = root && !root.parentId ? getStackChain(root) : null;
          const top = chain && chain.length < MAX_STACK ? chain[chain.length - 1] : null;
          if (!top || top === pet || top === dragPet || !isPetEnabled(top.id)) {
            pet.action = 'stand';
            pet.climbTargetId = null;
            pet.actionTimer = 24;
          } else {
            const prog = Math.min(1, pet.actionTick / 14);
            const destX = top.x;
            const destY = top.y - getStackStep();
            pet.x = pet.climbStartX + (destX - pet.climbStartX) * prog;
            pet.y = pet.climbStartY + (destY - pet.climbStartY) * prog - Math.sin(prog * Math.PI) * 22;
            if (prog >= 1) {
              pet.parentId = top.id;
              pet.x = destX;
              pet.y = destY;
              pet.vx = 0;
              pet.vy = 0;
              pet.squash = 0.42;
              pet.climbTargetId = null;
              pet.action = 'dance';
              pet.actionTick = 0;
              pet.actionTimer = 34;
              spawnStarShower(pet.x + sw / 2, pet.y + 4, 4);
              const newHeight = getStackChain(root).length;
              if (newHeight >= MAX_STACK) {
                spawnConfettiBurst(pet.x + sw / 2, pet.y, 18);
                spawnRing(pet.x + sw / 2, pet.y + 10, '#a855f7');
                setPetEmote(pet, '🌈', 54);
                towerHoldUntil = now + 18000 + Math.random() * 8000;
                stackCooldownUntil = now + 150000 + Math.random() * 90000;
                nextAutoStackAt = stackCooldownUntil;
                playSfx('stack5');
                dispatchCompanionEvent('stack5', { actor: pet.id });
              } else {
                towerHoldUntil = now + 16000 + Math.random() * 8000;
                dispatchCompanionEvent('self_stack', { actor: pet.id, detail: `height_${newHeight}` });
              }
              saveState();
            }
          }
          continue;
        }

        if (pet.action === 'climb_approach') {
          const root = pet.climbTargetId ? getPetById(pet.climbTargetId) : null;
          const chain = root && !root.parentId ? getStackChain(root) : null;
          pet.actionTimer -= dtScale;
          if (!root || !chain || chain.length >= MAX_STACK || root === dragPet || !isPetEnabled(root.id) || pet.actionTimer <= 0) {
            pet.action = 'stand';
            pet.climbTargetId = null;
            pet.actionTimer = 24;
          } else {
            const dx = root.x - pet.x;
            pet.dir = dx >= 0 ? 1 : -1;
            if (Math.abs(dx) <= 24) {
              pet.action = 'climb_jump';
              pet.actionTick = 0;
              pet.climbStartX = pet.x;
              pet.climbStartY = pet.y;
              spawnDustPuff(pet.x + sw / 2, sh, pet.dir);
            } else {
              pet.x += pet.dir * 1.6 * dtScale;
              pet.walkState = 'walk';
            }
          }
          continue;
        }

        if (pet.y < groundY || Math.abs(pet.vx) > 0.25 || pet.vy !== 0) {
          const prevY = pet.y;
          const res = applyTossPhysics(pet, W, groundY, dtScale);
          if (res.bounced) {
            spawnDustPuff(pet.x + sw / 2, pet.y + sH / 2, pet.dir);
          }
          if (res.landed && prevY < groundY - 2) {
            spawnDustPuff(pet.x + sw / 2, sh, pet.dir);
            if (pet.action === 'frog_leap') {
              spawnRing(pet.x + sw / 2, sh - 4, '#38bdf8');
              for (let b = 0; b < 5; b++) {
                spawnParticle({
                  shape: 'bubble',
                  x: pet.x + sw / 2 + (Math.random() - 0.5) * 18,
                  y: pet.y + 10,
                  vx: (Math.random() - 0.5) * 0.8,
                  vy: -0.7 - Math.random() * 0.5,
                  life: 24,
                  color: '#7dd3fc',
                });
              }
              pet.action = 'stand';
              pet.actionTimer = 35;
            }
          }
        } else if (!isDozing || isGenerating) {
          // Treat seeking (highest ground priority when awake)
          const myTreatIdx = treats.findIndex((t) => t.petId === pet.id || !isPetEnabled(t.petId));
          if (myTreatIdx >= 0 && !getChild(pet) && now >= pet.stayUntil) {
            const tr = treats[myTreatIdx];
            const dx = tr.x - (pet.x + sw / 2);
            pet.dir = dx >= 0 ? 1 : -1;
            if (Math.abs(dx) <= 16) {
              treats.splice(myTreatIdx, 1);
              pet.action = 'dance';
              pet.actionTick = 0;
              pet.actionTimer = 38;
              pet.hopOffset = 8;
              setPetEmote(pet, '❤️', 36);
              spawnHeartBurst(pet.x + sw / 2, pet.y + 4, 5);
              playSfx('pet');
            } else {
              pet.x = Math.max(8, Math.min(W - sw - 8, pet.x + pet.dir * 1.8 * dtScale));
              pet.walkState = 'walk';
            }
            continue;
          }

          // Ball chasing when ball is active
          if (ballState.active && !getChild(pet) && now >= pet.stayUntil) {
            const dx = ballState.x - (pet.x + sw / 2);
            pet.dir = dx >= 0 ? 1 : -1;
            pet.walkState = 'walk';
            pet.x = Math.max(8, Math.min(W - sw - 8, pet.x + pet.dir * 1.9 * dtScale));
            if (Math.abs(dx) < 18 && ballState.y >= sh - ballState.r - 18) {
              ballState.vy = -5.5 - Math.random() * 2;
              ballState.vx = pet.dir * (3.2 + Math.random() * 1.8);
              pet.hopOffset = 6;
              playSfx('ball_bounce');
            }
            continue;
          }

          const chainLen = getStackChain(pet).length;
          pet.actionTimer -= dtScale;
          if (pet.actionTimer <= 0) {
            pet.flipAngle = 0;
            pet.hoverY = 0;
            const cx = pet.x + sw / 2;
            const nearProp = ['campfire', 'pond', 'mug', 'bench', 'scope'].some(
              (id) => Math.abs(cx - propCenterX(id, W > 0 ? W : 600)) < 48,
            );
            const nextAct = chooseNextAction(pet, {
              chainLen,
              stayInPlace: now < pet.stayUntil,
              nearProp,
              isGenerating,
            });
            pet.actionTick = 0;
            if (nextAct === 'trick') {
              triggerPetTrick(pet);
            } else {
              pet.action = nextAct;
              pet.walkState = (nextAct === 'walk' || nextAct === 'zoomies') ? 'walk' : 'stand';
              if (nextAct === 'walk') {
                pet.dir = Math.random() < 0.5 ? -1 : 1;
                pet.actionTimer = 32 + Math.floor(Math.random() * 48);
              } else if (nextAct === 'zoomies') {
                pet.dir = Math.random() < 0.5 ? -1 : 1;
                pet.actionTimer = 26 + Math.floor(Math.random() * 20);
                setPetEmote(pet, '💨', 24);
                if (Math.random() < 0.45) dispatchCompanionEvent('zoomies', { actor: pet.id });
              } else if (nextAct === 'dance') {
                pet.actionTimer = 36 + Math.floor(Math.random() * 24);
                setPetEmote(pet, '♪', 36);
              } else if (nextAct === 'backflip') {
                pet.actionTimer = 24;
              } else if (nextAct === 'prop_chill') {
                pet.actionTimer = 44 + Math.floor(Math.random() * 30);
              } else {
                pet.actionTimer = 36 + Math.floor(Math.random() * 54);
              }
            }
          }

          if (pet.action === 'walk' && now >= pet.stayUntil) {
            const spd = (isGenerating ? 1.2 : 0.7) * dtScale;
            pet.x += pet.dir * spd;
            if (pet.x < 12) { pet.x = 12; pet.dir = 1; }
            if (pet.x > W - sw - 12) { pet.x = W - sw - 12; pet.dir = -1; }
          } else if (pet.action === 'zoomies' && now >= pet.stayUntil) {
            pet.x += pet.dir * 2.4 * dtScale;
            if (tick % 3 === 0) {
              pet.afterimages.push({ x: pet.x, y: pet.y, alpha: 0.35 });
              spawnDustPuff(pet.x + (pet.dir > 0 ? 4 : sw - 4), sh, pet.dir);
            }
            if (pet.x < 12) { pet.x = 12; pet.dir = 1; pet.squash = 0.35; }
            if (pet.x > W - sw - 12) { pet.x = W - sw - 12; pet.dir = -1; pet.squash = 0.35; }
          } else if (compCfg.cursorWatch && cursorPos.inside && (pet.action === 'stand' || pet.action === 'prop_chill')) {
            pet.dir = cursorPos.x >= (pet.x + sw / 2) ? 1 : -1;
          }
        }
      }
    }

    // Social high-five between two nearby unstacked awake pets
    if ((!isDozing || isGenerating) && now - lastSocialAt > 12000 && tick % 20 === 0) {
      const groundPets = activePets.filter((p) => !p.parentId && !getChild(p) && p !== dragPet && p.y >= sh - sH - 1);
      for (let i = 0; i < groundPets.length; i++) {
        for (let j = i + 1; j < groundPets.length; j++) {
          const a = groundPets[i];
          const b = groundPets[j];
          if (Math.abs(a.x - b.x) < 34) {
            lastSocialAt = now;
            a.dir = b.x >= a.x ? 1 : -1;
            b.dir = -a.dir;
            a.hopOffset = 9;
            b.hopOffset = 9;
            a.action = 'dance';
            b.action = 'dance';
            a.actionTimer = 30;
            b.actionTimer = 30;
            setPetEmote(a, '❤️', 28);
            setPetEmote(b, '✨', 28);
            const midX = (a.x + b.x + sw) / 2;
            spawnHeartBurst(midX, sh - sH - 4, 3);
            spawnStarShower(midX, sh - sH - 6, 3);
            dispatchCompanionEvent('highfive', { actor: a.id, detail: b.id });
            i = groundPets.length;
            break;
          }
        }
      }
    }

    // Autonomous self-stacking (up to 5 high) & graceful auto-dismount
    if ((!isDozing || isGenerating) && !dragPet && W > 120 && tick % 15 === 0) {
      const maxH = getMaxStackHeight();
      if (maxH >= 2 && towerHoldUntil > 0 && now >= towerHoldUntil) {
        // Find tallest stack whose members aren't in manual drop-grace
        let tallestChain = null;
        for (const p of activePets) {
          if (!p.parentId) {
            const ch = getStackChain(p);
            if (ch.length >= 2 && (!tallestChain || ch.length > tallestChain.length)) {
              tallestChain = ch;
            }
          }
        }
        if (tallestChain && tallestChain.every((m) => now >= (m.stayUntil || 0))) {
          const top = tallestChain[tallestChain.length - 1];
          top.parentId = null;
          top.vx = (Math.random() < 0.5 ? -1 : 1) * (3.2 + Math.random() * 1.4);
          top.vy = -6.5;
          top.action = 'backflip';
          top.actionTick = 0;
          top.actionTimer = 24;
          setPetEmote(top, '🤸', 30);
          spawnStarShower(top.x + sw / 2, top.y + 6, 4);
          dispatchCompanionEvent('dismount', { actor: top.id });
          if (tallestChain.length <= 2) {
            towerHoldUntil = 0;
            stackCooldownUntil = now + 150000 + Math.random() * 90000;
            nextAutoStackAt = stackCooldownUntil;
          } else {
            towerHoldUntil = now + 2800 + Math.random() * 2000;
          }
          saveState();
        }
      } else if (maxH < Math.min(MAX_STACK, activePets.length) && now >= nextAutoStackAt && (maxH >= 2 || now >= stackCooldownUntil)) {
        const snapshot = activePets.map((p) => ({
          id: p.id,
          parentId: p.parentId,
          action: p.action,
          stayUntil: p.stayUntil,
          isDragged: p === dragPet,
        }));
        const plan = pickStackClimbPlan(snapshot, now);
        if (plan) {
          const climber = getPetById(plan.climberId);
          if (climber) {
            climber.action = 'climb_approach';
            climber.climbTargetId = plan.rootId;
            climber.actionTick = 0;
            climber.actionTimer = 140;
            setPetEmote(climber, '⬆️', 40);
          }
          // Rally next climber fairly soon so they organically build up to 5 high
          nextAutoStackAt = now + 4500 + Math.random() * 3500;
        } else {
          nextAutoStackAt = now + 10000 + Math.random() * 8000;
        }
      }
    }

    if (tick % 6 === 0 && !isDozing) {
      for (const pet of activePets) {
        const fx = pet._effect;
        if (!fx) continue;
        if (fx.id === 'cape') {
          const colors = ['#c084fc', '#f472b6', '#fbbf24', '#38bdf8', '#4ade80'];
          spawnParticle({
            shape: Math.random() < 0.35 ? 'star' : 'dot',
            x: pet.x + (pet.dir > 0 ? 2 : sw - 2) + (Math.random() - 0.5) * 8,
            y: pet.y + 12 + (Math.random() - 0.5) * 10,
            vx: -pet.dir * (0.5 + Math.random() * 0.5),
            vy: -0.35 - Math.random() * 0.4,
            life: 18 + Math.floor(Math.random() * 10),
            color: colors[Math.floor(Math.random() * colors.length)],
          });
        } else if (fx.id === 'scarf' && Math.random() < 0.6) {
          spawnParticle({
            shape: 'dot',
            x: pet.x + sw / 2 + (Math.random() - 0.5) * 14,
            y: pet.y + 10,
            vx: (Math.random() - 0.5) * 0.6,
            vy: -0.6 - Math.random() * 0.4,
            life: 14 + Math.floor(Math.random() * 8),
            color: Math.random() < 0.5 ? '#f97316' : '#facc15',
          });
        } else if (fx.id === 'lotus' && Math.random() < 0.5) {
          spawnParticle({
            shape: 'bubble',
            x: pet.x + sw / 2 + (Math.random() - 0.5) * 12,
            y: pet.y + 2,
            vx: (Math.random() - 0.5) * 0.25,
            vy: -0.55 - Math.random() * 0.3,
            life: 18 + Math.floor(Math.random() * 10),
            color: Math.random() < 0.5 ? '#7dd3fc' : '#e0f2fe',
          });
        } else if (fx.id === 'wizard' && Math.random() < 0.45) {
          spawnParticle({
            shape: 'star',
            x: pet.x + sw / 2 + (Math.random() - 0.5) * 16,
            y: pet.y - 2,
            vx: (Math.random() - 0.5) * 0.3,
            vy: -0.4 - Math.random() * 0.25,
            life: 18 + Math.floor(Math.random() * 10),
            color: Math.random() < 0.5 ? '#fef08a' : '#a5b4fc',
          });
        } else if (fx.id === 'crown' && Math.random() < 0.5) {
          spawnParticle({
            shape: 'petal',
            x: pet.x + sw / 2 + (Math.random() - 0.5) * 14,
            y: pet.y + 2,
            vx: 0.4 + (Math.random() - 0.5) * 0.3,
            vy: 0.3 + Math.random() * 0.2,
            life: 22 + Math.floor(Math.random() * 10),
            color: Math.random() < 0.5 ? '#f9a8d4' : '#fbcfe8',
          });
        }
      }
    }

    for (let i = particles.length - 1; i >= 0; i--) {
      const pt = particles[i];
      if (pt.shape === 'ring') {
        pt.r += 1.4 * dtScale;
      } else {
        pt.vy += (pt.g || 0) * dtScale;
        pt.x += (pt.vx + (pt.shape === 'petal' ? Math.sin(tick * 0.2 + pt.phase) * 0.35 : 0)) * dtScale;
        pt.y += pt.vy * dtScale;
      }
      pt.life -= dtScale;
      if (pt.life <= 0) particles.splice(i, 1);
    }
  }

  function renderFrame() {
    if (!ctx || W <= 0) return;
    const sh = getStageH();
    const sw = getSpriteW();
    const sH = getSpriteH();
    const sf = getScaleFactor();
    ctx.clearRect(0, 0, W, sh);
    const tod = currentTimeOfDay();

    drawProps(tod);

    // Weather particles & shooting stars
    for (const wp of weatherParticles) {
      if (wp.kind === 'rain') {
        px(wp.x, wp.y, 1, 5, 'rgba(125, 211, 252, 0.7)');
      } else {
        px(wp.x, wp.y, 2, 2, 'rgba(248, 250, 252, 0.85)');
      }
    }
    for (const ss of shootingStars) {
      px(ss.x, ss.y, 3, 2, '#fef08a');
      px(ss.x - 4, ss.y - 1, 4, 1, 'rgba(254, 240, 138, 0.55)');
    }

    sortedPets.length = 0;
    for (let i = 0; i < pets.length; i++) {
      if (isPetEnabled(pets[i].id)) sortedPets.push(pets[i]);
    }

    // Boost power-up aura glow beneath companions when /boost is active
    const nowFrame = nowMs();
    const boostActive = boostAuraUntil > nowFrame;
    if (boostActive && !isDozing) {
      for (let i = 0; i < sortedPets.length; i++) {
        const pet = sortedPets[i];
        const pulse = 0.22 + Math.sin(tick * 0.35 + pet.zzzPhase) * 0.1;
        ctx.fillStyle = `rgba(250, 204, 21, ${pulse.toFixed(2)})`;
        ctx.fillRect(Math.round(pet.x - 2), Math.round(pet.y - 2), sw + 4, sH + 2);
      }
      if (tick % 4 === 0 && sortedPets.length > 0) {
        const p = sortedPets[tick % sortedPets.length];
        spawnParticle({
          shape: Math.random() < 0.5 ? 'star' : 'dot',
          x: p.x + sw / 2 + (Math.random() - 0.5) * 16,
          y: p.y + sH - 4,
          vx: (Math.random() - 0.5) * 0.5,
          vy: -1.1 - Math.random() * 0.7,
          life: 16,
          color: Math.random() < 0.5 ? '#facc15' : '#c084fc',
        });
      }
    }

    // Animated pixel bees orbiting the habitat while /swarm or /teamwork workers are running
    if (activeSwarmCount > 0 && !isDozing) {
      const beeCount = Math.min(5, activeSwarmCount);
      for (let i = 0; i < beeCount; i++) {
        const phase = tick * 0.09 + i * 1.45;
        const bx = Math.round(W * (0.14 + 0.72 * ((Math.sin(phase * 0.7 + i) + 1) / 2)));
        const by = Math.round(sh - 48 * sf - Math.sin(phase * 1.8) * 14 * sf - (i % 2) * 8);
        const wingUp = (tick + i) % 4 < 2;
        px(bx + 1, by - (wingUp ? 2 : 1), 2, 2, 'rgba(248, 250, 252, 0.92)');
        px(bx + 4, by - (wingUp ? 2 : 1), 2, 2, 'rgba(248, 250, 252, 0.92)');
        px(bx, by, 7, 4, '#facc15');
        px(bx + 2, by, 1.5, 4, '#1f2937');
        px(bx + 5, by, 1.5, 4, '#1f2937');
        if (tick % 10 === i) {
          spawnParticle({
            shape: 'dot',
            x: bx,
            y: by + 2,
            vx: -0.3,
            vy: 0.15,
            life: 12,
            color: 'rgba(250, 204, 21, 0.7)',
          });
        }
      }
    }

    // Treats
    for (const tr of treats) {
      ctx.font = `${Math.round(12 * sf)}px sans-serif`;
      ctx.fillText(tr.icon, Math.round(tr.x - 6), Math.round(tr.y));
    }

    // Pixel ball toy
    if (ballState.active) {
      const r = ballState.r;
      px(ballState.x - r, ballState.y - r, r * 2, r * 2, '#f97316');
      px(ballState.x - r + 2, ballState.y - r + 1, Math.max(2, r - 1), 2, '#fef08a');
    }

    const pos = computePositions();
    if (dragPet && hoverTargetPet) {
      const chain = getStackChain(getStackRoot(hoverTargetPet));
      const top = chain[chain.length - 1];
      const tp = pos.get(top.id);
      if (tp) {
        ctx.strokeStyle = '#a855f7';
        ctx.lineWidth = 2;
        ctx.setLineDash([4, 3]);
        ctx.strokeRect(Math.round(tp.x - 2), Math.round(tp.y - getStackStep()), sw + 4, sH);
        ctx.setLineDash([]);
      }
    }

    sortedPets.sort((a, b) => {
      if (a === dragPet) return 1;
      if (b === dragPet) return -1;
      return getStackDepth(a) - getStackDepth(b);
    });
    for (const pet of sortedPets) {
      const p = pos.get(pet.id) || { x: pet.x, y: pet.y };
      drawCompanion(pet, p.x, p.y, pet === dragPet);
      const hb = hitboxes.get(pet.id);
      if (hb) {
        const rx = Math.round(p.x - 2);
        const ry = Math.round(p.y - 2);
        const rz = 10 + getStackDepth(pet);
        const prev = hitboxCache.get(pet.id);
        if (!prev || prev.x !== rx || prev.y !== ry) {
          hb.style.transform = `translate3d(${rx}px, ${ry}px, 0)`;
        }
        if (!prev || prev.z !== rz) {
          hb.style.zIndex = String(rz);
        }
        if (!prev || prev.sf !== sf) {
          hb.style.width = `${Math.round(32 * sf)}px`;
          hb.style.height = `${Math.round(30 * sf)}px`;
        }
        if (!prev) {
          hitboxCache.set(pet.id, { x: rx, y: ry, z: rz, sf });
        } else {
          prev.x = rx;
          prev.y = ry;
          prev.z = rz;
          prev.sf = sf;
        }
      }
    }

    // Cursor / laser watch dot
    if (compCfg.cursorWatch && cursorPos.inside) {
      px(cursorPos.x - 1, cursorPos.y - 1, 3, 3, '#ef4444');
    }

    if (particles.length > 0) {
      for (let i = 0; i < particles.length; i++) {
        const pt = particles[i];
        const alpha = Math.min(1, pt.life / Math.max(1, pt.maxLife * 0.45));
        ctx.globalAlpha = alpha;
        const x = Math.round(pt.x);
        const y = Math.round(pt.y);
        if (pt.shape === 'heart') {
          px(x - 2, y - 1, 2, 2, pt.color);
          px(x + 1, y - 1, 2, 2, pt.color);
          px(x - 1, y + 1, 3, 2, pt.color);
          px(x, y + 3, 1, 1, pt.color);
        } else if (pt.shape === 'star') {
          px(x, y - 2, 2, 6, pt.color);
          px(x - 2, y, 6, 2, pt.color);
        } else if (pt.shape === 'note') {
          px(x, y - 3, 2, 5, pt.color);
          px(x + 2, y - 3, 3, 2, pt.color);
          px(x - 2, y + 1, 3, 2, pt.color);
        } else if (pt.shape === 'bubble') {
          ctx.strokeStyle = pt.color;
          ctx.lineWidth = 1.5;
          ctx.strokeRect(x - 2, y - 2, 4, 4);
        } else if (pt.shape === 'petal') {
          px(x, y, 3, 2, pt.color);
        } else if (pt.shape === 'confetti') {
          px(x, y, (tick + x) % 2 === 0 ? 3 : 2, 2, pt.color);
        } else if (pt.shape === 'ring') {
          ctx.strokeStyle = pt.color;
          ctx.lineWidth = 2;
          ctx.beginPath();
          ctx.arc(x, y, pt.r, 0, Math.PI * 2);
          ctx.stroke();
        } else {
          px(x, y, 2, 2, pt.color);
        }
      }
      ctx.globalAlpha = 1;
    }

    if (activeSpeech) positionActiveBubble();
    if (hoveredPetId) updateTooltip();
  }

  function computeTargetFrameMs(now) {
    if (isDozing && !isGenerating && !dragPet) return 166; // ~6 FPS dozing
    const effW = currentWeatherMode(now);
    if (dragPet || isGenerating || particles.length > 0 || activeSwarmCount > 0 || boostAuraUntil > now || ballState.active || shootingStars.length > 0 || effW === 'rain' || effW === 'snow') {
      return 33; // ~30 FPS active
    }
    let anyWalk = false;
    for (let i = 0; i < pets.length; i++) {
      const p = pets[i];
      if (!isPetEnabled(p.id)) continue;
      if (
        p.vy !== 0 ||
        Math.abs(p.vx) > 0.25 ||
        p.hopOffset > 0 ||
        p.typingBobOffset > 0 ||
        p.hoverY > 0.2 ||
        p.flipAngle !== 0 ||
        p.squash > 0.05 ||
        p.afterimages.length > 0 ||
        (p.action !== 'stand' && p.action !== 'prop_chill' && p.action !== 'walk')
      ) {
        return 33; // ~30 FPS for tricks/jumps/zoomies/dance/climb
      }
      if (p.action === 'walk') anyWalk = true;
    }
    return anyWalk ? 48 : 100; // ~21 FPS normal stroll, 10 FPS all idle
  }

  function stopLoop() {
    if (rafId) {
      try { cancelAnimationFrame(rafId); } catch { /* ignore */ }
      rafId = 0;
    }
    if (loopTimerId) {
      try { clearTimeout(loopTimerId); } catch { /* ignore */ }
      loopTimerId = 0;
    }
  }

  function startLoop() {
    if (rafId || loopTimerId || !enabled || doc.hidden || !composerBox || !composerBox.isConnected) return;
    lastFrameAt = 0;

    const scheduleNext = (targetMs) => {
      if (!enabled || doc.hidden || !composerBox || !composerBox.isConnected) return;
      if (targetMs >= 50) {
        // Avoid spinning 60-120Hz rAF callbacks while idle/dozing
        loopTimerId = setTimeout(onTimer, targetMs);
      } else {
        rafId = requestAnimationFrame(onRaf);
      }
    };

    const runStep = (ts) => {
      if (!enabled || doc.hidden || !composerBox || !composerBox.isConnected) {
        if (hostEl) hostEl.style.display = 'none';
        return false;
      }
      if (ts - rectSyncAt > 1000) {
        rectSyncAt = ts;
        if (!syncRect()) {
          return false; // 0 FPS while off-screen/narrow; ResizeObserver resumes
        }
      }
      const now = nowMs();
      const targetMs = computeTargetFrameMs(now);
      if (!lastFrameAt || ts - lastFrameAt >= targetMs) {
        const dtMs = lastFrameAt ? (ts - lastFrameAt) : targetMs;
        lastFrameAt = ts;
        updatePhysics(now, dtMs);
        renderFrame();
      }
      scheduleNext(computeTargetFrameMs(now));
      return true;
    };

    const onTimer = () => {
      loopTimerId = 0;
      runStep(nowMs());
    };

    const onRaf = (ts) => {
      rafId = 0;
      runStep(ts);
    };

    rafId = requestAnimationFrame(onRaf);
  }

  // --- Antigravity Settings Page Integration ---

  function fmtTokShort(n) {
    const v = Number(n) || 0;
    if (v >= 1_000_000) return `${(v / 1_000_000).toFixed(2)}M`;
    if (v >= 1_000) return `${(v / 1_000).toFixed(1)}k`;
    return String(Math.round(v));
  }

  const VND_PER_USD = 25500;

  function fmtCostVND(usd) {
    const v = (Number(usd) || 0) * VND_PER_USD;
    if (v <= 0) return '0đ';
    if (v < 1) return '<1đ';
    return `${Math.round(v).toLocaleString('vi-VN')}đ`;
  }

  function formatGearTooltip() {
    const t = usageSnapshot && usageSnapshot.today ? usageSnapshot.today : null;
    if (!t || !t.requests) return 'Pixel Companions Settings';
    const totTok = (t.inputTokens || 0) + (t.outputTokens || 0);
    return `Pixel Companions Settings — Hôm nay: ${t.requests} calls · ${fmtTokShort(totTok)} tok · ~${fmtCostVND(t.estCostUsd)}`;
  }

  function renderUsagePanel(container) {
    if (!container) return;
    container.textContent = '';
    const u = usageSnapshot || {};
    const today = u.today || { requests: 0, inputTokens: 0, outputTokens: 0, estCostUsd: 0 };
    const total = u.total || { requests: 0, inputTokens: 0, outputTokens: 0, estCostUsd: 0 };
    const chat = u.chat || { requests: 0, inputTokens: 0, outputTokens: 0, estCostUsd: 0 };
    const dec = u.decision || { requests: 0, inputTokens: 0, outputTokens: 0, estCostUsd: 0 };
    const keys = Array.isArray(u.keys) ? u.keys : [];

    if (compCfg.budgetExceeded) {
      const warn = doc.createElement('div');
      warn.className = 'agy-sp-budget-warn';
      warn.textContent = '⚠ Daily budget cap reached — using offline dialogue bank.';
      container.appendChild(warn);
    }

    const cards = doc.createElement('div');
    cards.className = 'agy-cs-usage-cards';
    for (const [label, b] of [['Today', today], ['Total', total]]) {
      const card = doc.createElement('div');
      card.className = 'agy-cs-usage-card';
      const hd = doc.createElement('div');
      hd.className = 'agy-cs-usage-card-title';
      hd.textContent = label;
      const cost = doc.createElement('div');
      cost.className = 'agy-cs-usage-cost';
      cost.textContent = `~${fmtCostVND(b.estCostUsd)}`;
      const meta = doc.createElement('div');
      meta.className = 'agy-cs-usage-meta';
      meta.textContent = `${b.requests || 0} calls · ${fmtTokShort(b.inputTokens)} in / ${fmtTokShort(b.outputTokens)} out`;
      card.appendChild(hd);
      card.appendChild(cost);
      card.appendChild(meta);
      cards.appendChild(card);
    }
    container.appendChild(cards);

    const breakdown = doc.createElement('div');
    breakdown.className = 'agy-cs-usage-list';
    for (const [label, b] of [['💬 Chat Model', chat], ['🧠 Decision Brain', dec]]) {
      const row = doc.createElement('div');
      row.className = 'agy-cs-usage-row';
      const l = doc.createElement('span');
      l.className = 'agy-cs-label';
      l.textContent = label;
      const v = doc.createElement('span');
      v.className = 'agy-cs-usage-val';
      v.textContent = `${b.requests || 0} req · ${fmtTokShort((b.inputTokens || 0) + (b.outputTokens || 0))} tok · ${fmtCostVND(b.estCostUsd)}`;
      row.appendChild(l);
      row.appendChild(v);
      breakdown.appendChild(row);
    }
    container.appendChild(breakdown);

    if (keys.length > 0) {
      const klbl = doc.createElement('div');
      klbl.className = 'agy-cs-label';
      klbl.textContent = `API Keys (${keys.length})`;
      container.appendChild(klbl);

      const klist = doc.createElement('div');
      klist.className = 'agy-cs-usage-list';
      for (const k of keys) {
        const row = doc.createElement('div');
        row.className = 'agy-cs-usage-row';
        const mk = doc.createElement('span');
        mk.className = 'agy-cs-key-pill';
        mk.textContent = k.maskedKey;
        const st = doc.createElement('span');
        st.className = 'agy-cs-usage-val';
        const cd = k.cooldownSec > 0 ? ` · cooldown ${k.cooldownSec}s` : ' · OK';
        const errTxt = k.errors > 0 ? ` (${k.errors} err)` : '';
        st.textContent = `${k.requests || 0} req${errTxt}${cd}`;
        if (k.cooldownSec > 0) st.style.color = '#f59e0b';
        row.appendChild(mk);
        row.appendChild(st);
        klist.appendChild(row);
      }
      container.appendChild(klist);
    }

    const foot = doc.createElement('div');
    foot.className = 'agy-cs-usage-foot';
    const note = doc.createElement('span');
    note.className = 'agy-cs-usage-note';
    note.textContent = 'Ước tính ~25.500đ/USD (AI Studio free = 0đ)';
    const resetBtn = doc.createElement('button');
    resetBtn.type = 'button';
    resetBtn.className = 'agy-cs-mini-btn';
    resetBtn.textContent = 'Reset Stats';
    resetBtn.addEventListener('click', () => {
      sendNotify('companions:reset-usage');
    });
    foot.appendChild(note);
    foot.appendChild(resetBtn);
    container.appendChild(foot);
  }

  function updateUsage(snap) {
    if (!snap || typeof snap !== 'object') return;
    usageSnapshot = snap;
    if (gearEl) gearEl.title = formatGearTooltip();
    if (usagePanelEl && usagePanelEl.isConnected) {
      renderUsagePanel(usagePanelEl);
    }
  }

  function isSettingsOpen() {
    const scroller = doc.querySelector ? doc.querySelector('[data-testid="settings-main-scroller"]') : null;
    if (scroller && scroller.getAttribute('data-agy-companions-page') === 'open') return true;
    return Boolean(settingsPageEl && settingsPageEl.isConnected && settingsPageEl.style.display !== 'none');
  }

  function deactivateSettingsPage() {
    const scroller = doc.querySelector ? doc.querySelector('[data-testid="settings-main-scroller"]') : null;
    const sidebar = doc.querySelector ? doc.querySelector('[data-testid="settings-sidebar"]') : null;
    if (scroller) scroller.removeAttribute('data-agy-companions-page');
    if (sidebar && sidebar.classList) sidebar.classList.remove('agy-settings-nav-suppressed');
    if (settingsPageEl) {
      if (settingsPageEl.classList?.contains('agy-settings-page-overlay')) {
        try { settingsPageEl.remove(); } catch { /* ignore */ }
        settingsPageEl = null;
        settingsStatusEl = null;
        usagePanelEl = null;
      } else if (settingsPageEl.style) {
        settingsPageEl.style.display = 'none';
      }
    }
    const navBtn = doc.querySelector ? doc.querySelector('[data-testid="settings-nav-item-agy-companions"]') : null;
    if (navBtn) {
      navBtn.classList?.remove('is-active');
      navBtn.removeAttribute?.('aria-current');
    }
  }

  function closeSettings() {
    pendingOpenSettingsUntil = 0;
    deactivateSettingsPage();
    if (settingsPageEl) {
      try { settingsPageEl.remove(); } catch { /* ignore */ }
      settingsPageEl = null;
      settingsStatusEl = null;
      usagePanelEl = null;
    }
  }

  function buildSettingsPageEl(isOverlay) {
    const page = doc.createElement('div');
    page.id = 'agy-companions-settings-page';
    page.className = isOverlay ? 'agy-settings-page agy-settings-page-overlay' : 'agy-settings-page';
    page.setAttribute('data-agy-own', '1');
    page.setAttribute('data-agy-theme', theme);

    let clearKeyRequested = false;

    const header = doc.createElement('div');
    header.className = 'agy-sp-header';
    const titleWrap = doc.createElement('div');
    const title = doc.createElement('h2');
    title.className = 'agy-sp-title';
    title.textContent = '🐾 Pixel Companions';
    const sub = doc.createElement('p');
    sub.className = 'agy-sp-subtitle';
    sub.textContent = 'Customize your pixel desktop buddies, interactive habitat, local/cloud LLM banter, and wellness reminders.';
    titleWrap.appendChild(title);
    titleWrap.appendChild(sub);
    header.appendChild(titleWrap);

    if (isOverlay) {
      const backBtn = doc.createElement('button');
      backBtn.type = 'button';
      backBtn.className = 'agy-cs-btn';
      backBtn.textContent = '← Back';
      backBtn.addEventListener('click', deactivateSettingsPage);
      header.appendChild(backBtn);
    }
    page.appendChild(header);

    const quickRow = doc.createElement('div');
    quickRow.className = 'agy-cs-quick-actions';
    for (const [label, handler] of [
      ['🎉 Party', () => triggerParty()],
      ['🗼 Stack 5', () => stackFive()],
      ['💬 Chat Now', () => requestCompanionChat('periodic', { force: true })],
      ['⚽ Ball', () => spawnBall()],
      ['🍖 Drop Treat', () => dropTreat()],
    ]) {
      const qb = doc.createElement('button');
      qb.type = 'button';
      qb.className = 'agy-cs-preset-btn';
      qb.textContent = label;
      qb.addEventListener('click', handler);
      quickRow.appendChild(qb);
    }
    page.appendChild(quickRow);

    const makeSection = (heading) => {
      const sec = doc.createElement('section');
      sec.className = 'agy-sp-section';
      const h3 = doc.createElement('h3');
      h3.className = 'agy-sp-section-title';
      h3.textContent = heading;
      const card = doc.createElement('div');
      card.className = 'agy-sp-card';
      sec.appendChild(h3);
      sec.appendChild(card);
      page.appendChild(sec);
      return card;
    };

    const makeRow = (labelText, descText, controlEl) => {
      const row = doc.createElement('div');
      row.className = 'agy-cs-row';
      const lw = doc.createElement('div');
      lw.className = 'agy-cs-label-wrap';
      const lbl = doc.createElement('label');
      lbl.className = 'agy-cs-label';
      lbl.textContent = labelText;
      lw.appendChild(lbl);
      if (descText) {
        const desc = doc.createElement('span');
        desc.className = 'agy-cs-desc';
        desc.textContent = descText;
        lw.appendChild(desc);
      }
      row.appendChild(lw);
      row.appendChild(controlEl);
      return row;
    };

    const makeSelect = (options, current) => {
      const sel = doc.createElement('select');
      sel.className = 'agy-cs-input';
      for (const [val, txt] of options) {
        const opt = doc.createElement('option');
        opt.value = val;
        opt.textContent = txt;
        if (current === val) opt.selected = true;
        sel.appendChild(opt);
      }
      return sel;
    };

    // 1. General & Habitat
    const genCard = makeSection('General & Habitat');

    const enabledChk = doc.createElement('input');
    enabledChk.type = 'checkbox';
    enabledChk.setAttribute('data-agy-field', 'pixelCompanions');
    enabledChk.checked = Boolean(enabled);
    genCard.appendChild(makeRow('Show Companions', 'Render the pixel companions stage above the chat composer.', enabledChk));

    const todSel = makeSelect([
      ['auto', 'Auto (05:00 Dawn · 09:30 Day · 13:30 Dusk · 15:00 Night)'],
      ['dawn', 'Dawn'],
      ['day', 'Day'],
      ['dusk', 'Dusk'],
      ['night', 'Night'],
    ], compCfg.dayNightMode || 'auto');
    todSel.setAttribute('data-agy-field', 'dayNightMode');
    genCard.appendChild(makeRow('Day / Night', 'Cycle sky lighting, aurora, and glowing props.', todSel));

    const weatherSel = makeSelect([
      ['auto', 'Auto (theo khung giờ)'],
      ['clear', 'Clear'],
      ['rain', 'Rain'],
      ['snow', 'Snow'],
      ['stars', 'Shooting Stars'],
    ], compCfg.weatherMode || 'auto');
    weatherSel.setAttribute('data-agy-field', 'weatherMode');
    genCard.appendChild(makeRow('Weather', 'Dynamic sky particles across the stage.', weatherSel));

    const scaleSel = makeSelect([
      ['normal', 'Normal (168px)'],
      ['compact', 'Compact (126px)'],
    ], compCfg.scale || 'normal');
    scaleSel.setAttribute('data-agy-field', 'scale');
    genCard.appendChild(makeRow('Stage Scale', 'Adjust habitat height and companion sprite size.', scaleSel));

    const langSel = makeSelect([
      ['vi', 'Tiếng Việt'],
      ['en', 'English'],
    ], compCfg.language || 'vi');
    langSel.setAttribute('data-agy-field', 'language');
    genCard.appendChild(makeRow('Language', 'Language for AI banter and offline dialogue.', langSel));

    const idleMinInp = doc.createElement('input');
    idleMinInp.type = 'number';
    idleMinInp.min = '0.1';
    idleMinInp.max = '120';
    idleMinInp.step = '0.5';
    idleMinInp.className = 'agy-cs-input agy-cs-input-num';
    idleMinInp.setAttribute('data-agy-field', 'idleMinutes');
    idleMinInp.value = String(Number(compCfg.idleMinutes) || 2);
    genCard.appendChild(makeRow('Idle Doze (min)', 'Minutes of inactivity before companions curl up to sleep.', idleMinInp));

    const cursorChk = doc.createElement('input');
    cursorChk.type = 'checkbox';
    cursorChk.setAttribute('data-agy-field', 'cursorWatch');
    cursorChk.checked = Boolean(compCfg.cursorWatch);
    genCard.appendChild(makeRow('Cursor / Laser Watch', 'Idle companions track your pointer across the habitat.', cursorChk));

    const soundChk = doc.createElement('input');
    soundChk.type = 'checkbox';
    soundChk.setAttribute('data-agy-field', 'soundEnabled');
    soundChk.checked = Boolean(compCfg.soundEnabled);
    genCard.appendChild(makeRow('8-bit Chiptune SFX', 'Opt-in synthesized retro audio chimes (0 KB assets).', soundChk));

    // 2. Roster
    const rosterCard = makeSection('Roster');
    const rosterGrid = doc.createElement('div');
    rosterGrid.className = 'agy-sp-roster-grid';
    const rosterChks = {};
    for (const def of PET_DEFS) {
      const lbl = doc.createElement('label');
      lbl.className = 'agy-sp-roster-item';
      const chk = doc.createElement('input');
      chk.type = 'checkbox';
      chk.setAttribute('data-agy-roster', def.id);
      chk.checked = isPetEnabled(def.id);
      rosterChks[def.id] = chk;
      const txt = doc.createElement('span');
      txt.textContent = def.label;
      lbl.appendChild(chk);
      lbl.appendChild(txt);
      rosterGrid.appendChild(lbl);
    }
    rosterCard.appendChild(rosterGrid);

    // 3. AI Chatter & Local LLM
    const aiCard = makeSection('AI Chatter & Local LLM');

    const chatChk = doc.createElement('input');
    chatChk.type = 'checkbox';
    chatChk.setAttribute('data-agy-field', 'chatEnabled');
    chatChk.checked = compCfg.chatEnabled !== false;
    aiCard.appendChild(makeRow('Auto Chat', 'Allow periodic & event-driven speech bubbles.', chatChk));

    const chatIntInp = doc.createElement('input');
    chatIntInp.type = 'number';
    chatIntInp.min = '15';
    chatIntInp.max = '3600';
    chatIntInp.step = '5';
    chatIntInp.className = 'agy-cs-input agy-cs-input-num';
    chatIntInp.setAttribute('data-agy-field', 'chatIntervalSec');
    chatIntInp.value = String(Number(compCfg.chatIntervalSec) || 45);
    aiCard.appendChild(makeRow('Chat Interval (sec)', 'Minimum cooldown between automatic chatter.', chatIntInp));

    const initialProvider = (compCfg.provider === 'openai' || compCfg.provider === 'gemini') ? compCfg.provider : '';
    const providerSel = makeSelect([
      ['', 'Offline only'],
      ['openai', 'OpenAI-compatible (Ollama / LM Studio)'],
      ['gemini', 'Gemini API'],
    ], initialProvider);
    providerSel.setAttribute('data-agy-field', 'provider');
    aiCard.appendChild(makeRow('LLM Provider', 'Choose offline dialogue, local OpenAI-compatible server, or Gemini.', providerSel));

    const baseUrlInp = doc.createElement('input');
    baseUrlInp.type = 'text';
    baseUrlInp.className = 'agy-cs-input';
    baseUrlInp.setAttribute('data-agy-field', 'baseUrl');
    baseUrlInp.placeholder = 'http://localhost:11434/v1';
    baseUrlInp.value = compCfg.baseUrl || '';

    const modelInp = doc.createElement('input');
    modelInp.type = 'text';
    modelInp.className = 'agy-cs-input';
    modelInp.setAttribute('data-agy-field', 'model');
    modelInp.placeholder = 'Auto (gemini-2.5-flash-lite / qwen2.5:1.5b)';
    modelInp.value = compCfg.model || '';

    const presetRow = doc.createElement('div');
    presetRow.className = 'agy-cs-row';
    const presetLbl = doc.createElement('span');
    presetLbl.className = 'agy-cs-label';
    presetLbl.textContent = 'Quick Presets';
    const presetBtns = doc.createElement('div');
    presetBtns.className = 'agy-cs-presets';
    for (const [label, prov, url, mod] of [
      ['Ollama Local', 'openai', 'http://localhost:11434/v1', 'llama3.2'],
      ['LM Studio', 'openai', 'http://localhost:1234/v1', 'local-model'],
      ['Gemini Flash-Lite', 'gemini', '', 'gemini-2.5-flash-lite'],
    ]) {
      const pb = doc.createElement('button');
      pb.type = 'button';
      pb.className = 'agy-cs-preset-btn';
      pb.textContent = label;
      pb.addEventListener('click', () => {
        providerSel.value = prov;
        baseUrlInp.value = url;
        modelInp.value = mod;
      });
      presetBtns.appendChild(pb);
    }
    presetRow.appendChild(presetLbl);
    presetRow.appendChild(presetBtns);
    aiCard.appendChild(presetRow);

    aiCard.appendChild(makeRow('Base URL', 'Endpoint for Ollama, LM Studio, or OpenAI-compatible proxy.', baseUrlInp));
    aiCard.appendChild(makeRow('Chat Model', 'Model ID used for companion banter.', modelInp));

    const keySection = doc.createElement('div');
    keySection.className = 'agy-cs-row agy-cs-row-col';
    const keyHead = doc.createElement('div');
    keyHead.className = 'agy-cs-usage-row';
    const keyLbl = doc.createElement('label');
    keyLbl.className = 'agy-cs-label';
    const maskedList = Array.isArray(compCfg.maskedApiKeys) ? compCfg.maskedApiKeys : [];
    const savedCount = maskedList.length || Number(compCfg.apiKeyCount) || (compCfg.hasApiKey ? 1 : 0);
    keyLbl.textContent = savedCount > 0 ? `API Keys (${savedCount} saved)` : 'API Keys (optional for Ollama / LM Studio)';
    const clearKeyBtn = doc.createElement('button');
    clearKeyBtn.type = 'button';
    clearKeyBtn.className = 'agy-cs-mini-btn';
    clearKeyBtn.textContent = 'Clear keys';
    clearKeyBtn.style.display = savedCount > 0 ? 'inline-block' : 'none';
    keyHead.appendChild(keyLbl);
    keyHead.appendChild(clearKeyBtn);
    keySection.appendChild(keyHead);

    const savedListEl = doc.createElement('div');
    savedListEl.className = 'agy-cs-saved-keys';
    const removedKeyIndices = new Set();
    const updateKeyHeader = () => {
      const remaining = clearKeyRequested ? 0 : Math.max(0, savedCount - removedKeyIndices.size);
      keyLbl.textContent = remaining > 0 ? `API Keys (${remaining} saved)` : 'API Keys (optional for Ollama / LM Studio)';
      clearKeyBtn.style.display = remaining > 0 ? 'inline-block' : 'none';
    };
    if (maskedList.length > 0) {
      maskedList.forEach((mk, idx) => {
        const pill = doc.createElement('span');
        pill.className = 'agy-cs-key-pill';
        const txt = doc.createElement('span');
        txt.className = 'agy-cs-key-text';
        txt.textContent = mk;
        const rmBtn = doc.createElement('button');
        rmBtn.type = 'button';
        rmBtn.className = 'agy-cs-key-remove';
        rmBtn.textContent = '×';
        rmBtn.title = 'Remove this key';
        rmBtn.addEventListener('click', (ev) => {
          ev.preventDefault();
          ev.stopPropagation();
          removedKeyIndices.add(idx);
          pill.remove();
          updateKeyHeader();
        });
        pill.appendChild(txt);
        pill.appendChild(rmBtn);
        savedListEl.appendChild(pill);
      });
      keySection.appendChild(savedListEl);
    }

    const keyInp = doc.createElement('textarea');
    keyInp.rows = 2;
    keyInp.className = 'agy-cs-input agy-cs-key-textarea';
    keyInp.placeholder = 'Add Gemini / OpenAI API key(s) (1 per line or comma-separated)...';
    clearKeyBtn.addEventListener('click', () => {
      clearKeyRequested = true;
      removedKeyIndices.clear();
      keyInp.value = '';
      keyInp.placeholder = 'All saved keys will be cleared on Save';
      savedListEl.style.display = 'none';
      updateKeyHeader();
    });
    keyInp.addEventListener('input', () => {
      if (keyInp.value.trim()) clearKeyRequested = false;
    });
    keySection.appendChild(keyInp);
    aiCard.appendChild(keySection);

    const decChk = doc.createElement('input');
    decChk.type = 'checkbox';
    decChk.setAttribute('data-agy-field', 'decisionEnabled');
    decChk.checked = Boolean(compCfg.decisionEnabled);
    aiCard.appendChild(makeRow('Decision Brain', 'Allow autonomous choreography planning when window is focused.', decChk));

    const decModelInp = doc.createElement('input');
    decModelInp.type = 'text';
    decModelInp.className = 'agy-cs-input';
    decModelInp.setAttribute('data-agy-field', 'decisionModel');
    decModelInp.placeholder = 'gemini-decision-1';
    decModelInp.value = compCfg.decisionModel || 'gemini-decision-1';
    aiCard.appendChild(makeRow('Decision Model', 'Model ID for autonomous choreography.', decModelInp));

    // 4. Budget & Health Buddy
    const bhCard = makeSection('Budget & Health Buddy');

    const maxReqInp = doc.createElement('input');
    maxReqInp.type = 'number';
    maxReqInp.min = '0';
    maxReqInp.max = '100000';
    maxReqInp.className = 'agy-cs-input agy-cs-input-num';
    maxReqInp.setAttribute('data-agy-field', 'dailyMaxRequests');
    maxReqInp.value = String(Number(compCfg.dailyMaxRequests) || 0);
    bhCard.appendChild(makeRow('Daily Max Requests', '0 = unlimited. Falls back to offline bank once reached.', maxReqInp));

    const maxVndInp = doc.createElement('input');
    maxVndInp.type = 'number';
    maxVndInp.min = '0';
    maxVndInp.max = '100000000';
    maxVndInp.step = '500';
    maxVndInp.className = 'agy-cs-input agy-cs-input-num';
    maxVndInp.setAttribute('data-agy-field', 'dailyMaxVnd');
    maxVndInp.value = String(Number(compCfg.dailyMaxVnd) || 0);
    bhCard.appendChild(makeRow('Daily Max VND', '0 = unlimited. Estimated daily spend cap.', maxVndInp));

    const healthChk = doc.createElement('input');
    healthChk.type = 'checkbox';
    healthChk.setAttribute('data-agy-field', 'healthBuddyEnabled');
    healthChk.checked = Boolean(compCfg.healthBuddyEnabled);
    bhCard.appendChild(makeRow('Health Buddy Reminder', 'Gentle hydration & stretch bubble after continuous coding.', healthChk));

    const healthIntInp = doc.createElement('input');
    healthIntInp.type = 'number';
    healthIntInp.min = '5';
    healthIntInp.max = '180';
    healthIntInp.className = 'agy-cs-input agy-cs-input-num';
    healthIntInp.setAttribute('data-agy-field', 'healthIntervalMin');
    healthIntInp.value = String(Number(compCfg.healthIntervalMin) || 45);
    bhCard.appendChild(makeRow('Reminder Interval (min)', 'Continuous coding interval (5–180 min).', healthIntInp));

    // 5. Usage & Cost
    const usageCard = makeSection('Usage & Cost');
    const usageBody = doc.createElement('div');
    usageBody.className = 'agy-cs-usage-body';
    usagePanelEl = usageBody;
    renderUsagePanel(usageBody);
    usageCard.appendChild(usageBody);

    const buildPatch = () => {
      const rosterPatch = {};
      for (const def of PET_DEFS) {
        rosterPatch[def.id] = Boolean(rosterChks[def.id]?.checked);
      }
      return {
        pixelCompanions: enabledChk.checked,
        dayNightMode: todSel.value,
        weatherMode: weatherSel.value,
        scale: scaleSel.value,
        language: langSel.value,
        idleMinutes: Math.max(0.1, Math.min(120, Number(idleMinInp.value) || 2)),
        cursorWatch: cursorChk.checked,
        soundEnabled: soundChk.checked,
        roster: rosterPatch,
        chatEnabled: chatChk.checked,
        chatIntervalSec: Math.max(15, Math.min(3600, Math.round(Number(chatIntInp.value) || 45))),
        decisionEnabled: decChk.checked,
        decisionModel: decModelInp.value.trim() || 'gemini-decision-1',
        dailyMaxRequests: Math.max(0, Math.round(Number(maxReqInp.value) || 0)),
        dailyMaxVnd: Math.max(0, Number(maxVndInp.value) || 0),
        healthBuddyEnabled: healthChk.checked,
        healthIntervalMin: Math.max(5, Math.min(180, Math.round(Number(healthIntInp.value) || 45))),
        llm: {
          provider: providerSel.value,
          baseUrl: baseUrlInp.value.trim(),
          model: modelInp.value.trim(),
          apiKey: keyInp.value.trim(),
          appendApiKeys: true,
          removeKeyIndices: Array.from(removedKeyIndices),
          clearApiKey: clearKeyRequested,
        },
      };
    };

    const actions = doc.createElement('div');
    actions.className = 'agy-cs-actions';

    const statusLine = doc.createElement('div');
    statusLine.className = 'agy-cs-status';
    settingsStatusEl = statusLine;

    const btnGroup = doc.createElement('div');
    btnGroup.className = 'agy-cs-btn-group';

    const testBrainBtn = doc.createElement('button');
    testBrainBtn.type = 'button';
    testBrainBtn.className = 'agy-cs-btn';
    testBrainBtn.textContent = 'Test Brain';
    testBrainBtn.addEventListener('click', () => {
      statusLine.textContent = 'Testing brain...';
      statusLine.setAttribute('data-state', 'pending');
      sendNotify('companions:test-decision:' + JSON.stringify(buildPatch()));
    });

    const testBtn = doc.createElement('button');
    testBtn.type = 'button';
    testBtn.className = 'agy-cs-btn';
    testBtn.textContent = 'Test Chat';
    testBtn.addEventListener('click', () => {
      statusLine.textContent = 'Testing...';
      statusLine.setAttribute('data-state', 'pending');
      sendNotify('companions:test:' + JSON.stringify(buildPatch()));
    });

    const saveBtn = doc.createElement('button');
    saveBtn.type = 'button';
    saveBtn.className = 'agy-cs-btn agy-cs-btn-primary';
    saveBtn.textContent = 'Save';
    saveBtn.addEventListener('click', () => {
      const patch = buildPatch();
      const prevScale = compCfg.scale;
      compCfg = {
        ...compCfg,
        dayNightMode: patch.dayNightMode,
        weatherMode: patch.weatherMode,
        scale: patch.scale,
        language: patch.language,
        idleMinutes: patch.idleMinutes,
        cursorWatch: patch.cursorWatch,
        soundEnabled: patch.soundEnabled,
        roster: patch.roster,
        chatEnabled: patch.chatEnabled,
        chatIntervalSec: patch.chatIntervalSec,
        decisionEnabled: patch.decisionEnabled,
        decisionModel: patch.decisionModel,
        dailyMaxRequests: patch.dailyMaxRequests,
        dailyMaxVnd: patch.dailyMaxVnd,
        healthBuddyEnabled: patch.healthBuddyEnabled,
        healthIntervalMin: patch.healthIntervalMin,
        provider: patch.llm.provider,
        baseUrl: patch.llm.baseUrl,
        model: patch.llm.model,
      };
      if (prevScale !== compCfg.scale) {
        spriteCache.clear();
        propsCacheW = 0;
      }
      detachDisabledPets();
      syncCursorWatchListener();
      if (enabled && composerBox && composerBox.isConnected) syncRect();
      sendNotify('companions:save:' + JSON.stringify(patch));
      statusLine.textContent = '✓ Saved';
      statusLine.setAttribute('data-state', 'ok');
    });

    btnGroup.appendChild(testBrainBtn);
    btnGroup.appendChild(testBtn);
    btnGroup.appendChild(saveBtn);
    actions.appendChild(statusLine);
    actions.appendChild(btnGroup);
    page.appendChild(actions);

    return page;
  }

  function activateSettingsPage() {
    const sidebar = doc.querySelector ? doc.querySelector('[data-testid="settings-sidebar"]') : null;
    if (!sidebar) return false;
    const scroller = doc.querySelector ? doc.querySelector('[data-testid="settings-main-scroller"]') : null;
    const navBtn = doc.querySelector ? doc.querySelector('[data-testid="settings-nav-item-agy-companions"]') : null;
    if (navBtn) {
      navBtn.classList?.add('is-active');
      navBtn.setAttribute?.('aria-current', 'page');
    }

    if (settingsPageEl) {
      try { settingsPageEl.remove(); } catch { /* ignore */ }
      settingsPageEl = null;
      settingsStatusEl = null;
      usagePanelEl = null;
    }

    if (scroller) {
      scroller.setAttribute('data-agy-companions-page', 'open');
      sidebar.classList?.add('agy-settings-nav-suppressed');
      settingsPageEl = buildSettingsPageEl(false);
      scroller.appendChild(settingsPageEl);
      try { scroller.scrollTop = 0; } catch { /* ignore */ }
    } else {
      const parent = sidebar.parentElement || doc.body;
      settingsPageEl = buildSettingsPageEl(true);
      if (parent && typeof parent.appendChild === 'function') {
        parent.appendChild(settingsPageEl);
      }
    }
    return true;
  }

  function insertSettingsNavGroup(sidebar, navGroup) {
    const buttons = sidebar.querySelectorAll ? Array.from(sidebar.querySelectorAll('button')) : [];
    const convBtn = (sidebar.querySelector && sidebar.querySelector('[data-testid="settings-nav-item-Conversations"]'))
      || buttons.find((b) => (b.textContent || '').trim() === 'Conversations');
    const fbBtn = (sidebar.querySelector && sidebar.querySelector('[data-testid="settings-nav-item-Provide Feedback"]'))
      || buttons.find((b) => {
        const t = (b.textContent || '').trim();
        return t === 'Give Feedback' || t === 'Provide Feedback';
      });

    // Walk up from anchor buttons to find the nav list container holding sibling nav items/spacers
    const findNavContainer = (anchor) => {
      let cur = anchor;
      while (cur && cur !== sidebar && cur.parentElement) {
        const parent = cur.parentElement;
        const siblings = Array.from(parent.children || []);
        if (siblings.some((s) => s.classList?.contains('flex-1')) || siblings.length >= 3) {
          return { container: parent, child: cur };
        }
        cur = parent;
      }
      return { container: sidebar, child: anchor };
    };

    // Priority 1: directly before the direct-child .flex-1 spacer in the nav container (never inside search input)
    const fbLoc = fbBtn ? findNavContainer(fbBtn) : null;
    const convLoc = convBtn ? findNavContainer(convBtn) : null;
    const navContainer = (fbLoc && fbLoc.container) || (convLoc && convLoc.container) || sidebar;
    const spacer = Array.from(navContainer.children || []).find((ch) => ch && ch.classList?.contains('flex-1') && ch !== navGroup);
    if (spacer && spacer.parentElement) {
      if (navGroup.parentElement !== spacer.parentElement || navGroup.nextSibling !== spacer) {
        spacer.parentElement.insertBefore(navGroup, spacer);
      }
      return;
    }

    // Priority 2: directly after Conversations wrapper
    if (convLoc && convLoc.child && convLoc.container) {
      if (navGroup.parentElement !== convLoc.container || convLoc.child.nextSibling !== navGroup) {
        convLoc.container.insertBefore(navGroup, convLoc.child.nextSibling || null);
      }
      return;
    }

    // Priority 3: directly before Give Feedback / Provide Feedback wrapper
    if (fbLoc && fbLoc.child && fbLoc.container) {
      if (navGroup.parentElement !== fbLoc.container || navGroup.nextSibling !== fbLoc.child) {
        fbLoc.container.insertBefore(navGroup, fbLoc.child);
      }
      return;
    }

    // Priority 4: append to sidebar
    if (navGroup.parentElement !== sidebar) {
      sidebar.appendChild(navGroup);
    }
  }

  function syncSettingsPage() {
    if (!doc.querySelector) return false;
    const sidebar = doc.querySelector('[data-testid="settings-sidebar"]');
    if (!sidebar) {
      settingsNavGroupEl = null;
      return false;
    }

    let navGroup = doc.querySelector('#agy-companions-settings-nav-group');
    if (!navGroup) {
      navGroup = doc.createElement('div');
      navGroup.id = 'agy-companions-settings-nav-group';
      navGroup.className = 'agy-settings-nav-group';
      navGroup.setAttribute('data-agy-own', '1');

      const heading = doc.createElement('div');
      heading.className = 'agy-settings-nav-heading';
      heading.textContent = 'Plugins';

      const navBtn = doc.createElement('button');
      navBtn.type = 'button';
      navBtn.className = 'agy-settings-nav-btn';
      navBtn.setAttribute('data-testid', 'settings-nav-item-agy-companions');
      navBtn.setAttribute('data-agy-own', '1');
      navBtn.textContent = '🐾 Pixel Companions';
      navBtn.addEventListener('click', (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        activateSettingsPage();
      });

      navGroup.appendChild(heading);
      navGroup.appendChild(navBtn);
    }
    settingsNavGroupEl = navGroup;
    insertSettingsNavGroup(sidebar, navGroup);

    // Hide nav group while Settings search is active
    const searchInput = doc.querySelector('[data-testid="settings-search-input"]');
    const searchResults = doc.querySelector('[data-testid="settings-search-results"]');
    const hasSearchQuery = Boolean(searchInput && typeof searchInput.value === 'string' && searchInput.value.trim());
    let hasVisibleResults = false;
    if (searchResults) {
      const isHiddenClass = Boolean(searchResults.classList?.contains?.('hidden'));
      const isComputedNone = typeof window.getComputedStyle === 'function'
        && window.getComputedStyle(searchResults)?.display === 'none';
      hasVisibleResults = !searchResults.hidden
        && searchResults.getAttribute?.('hidden') === null
        && searchResults.style?.display !== 'none'
        && !isHiddenClass
        && !isComputedNone;
    }
    if (navGroup.style) {
      navGroup.style.display = (hasSearchQuery || hasVisibleResults) ? 'none' : '';
    }

    if (!boundSettingsNodes.has(sidebar)) {
      boundSettingsNodes.add(sidebar);
      sidebar.addEventListener('click', (ev) => {
        const target = ev && ev.target;
        if (!target || (settingsNavGroupEl && settingsNavGroupEl.contains && settingsNavGroupEl.contains(target))) {
          return;
        }
        const btn = target.closest ? target.closest('button, [data-testid^="settings-nav-item-"]') : null;
        if (btn && btn.getAttribute?.('data-testid') !== 'settings-nav-item-agy-companions') {
          deactivateSettingsPage();
        }
      });
    }
    if (searchResults && !boundSettingsNodes.has(searchResults)) {
      boundSettingsNodes.add(searchResults);
      searchResults.addEventListener('click', () => {
        deactivateSettingsPage();
      });
    }

    if (pendingOpenSettingsUntil > nowMs()) {
      pendingOpenSettingsUntil = 0;
      activateSettingsPage();
    }
    return true;
  }

  function findNativeSettingsButton() {
    if (!doc.querySelector) return null;
    const byTestId = doc.querySelector('[data-testid="settings-button"]:not([data-agy-own="1"])');
    if (byTestId) return byTestId;
    const byAria = doc.querySelector('button[aria-label*="Settings" i]:not([data-agy-own="1"]):not(.agy-companions-gear)');
    if (byAria) return byAria;
    const buttons = doc.querySelectorAll ? Array.from(doc.querySelectorAll('button')) : [];
    return buttons.find((b) =>
      b &&
      b.getAttribute?.('data-agy-own') !== '1' &&
      !b.classList?.contains('agy-companions-gear') &&
      (b.textContent || '').trim() === 'Settings',
    ) || null;
  }

  function toggleSettings() {
    if (isSettingsOpen()) {
      closeSettings();
      return;
    }
    openSettings();
  }

  function openSettings() {
    const sidebar = doc.querySelector ? doc.querySelector('[data-testid="settings-sidebar"]') : null;
    if (sidebar) {
      pendingOpenSettingsUntil = 0;
      syncSettingsPage();
      activateSettingsPage();
      return;
    }
    pendingOpenSettingsUntil = nowMs() + 3000;
    const nativeBtn = findNativeSettingsButton();
    if (nativeBtn && typeof nativeBtn.click === 'function') {
      nativeBtn.click();
    }
    syncSettingsPage();
  }

  function onTestResult(res) {
    if (!settingsStatusEl) return;
    if (res && res.ok) {
      settingsStatusEl.textContent = `✓ Connected (${res.source || 'offline'})`;
      settingsStatusEl.setAttribute('data-state', 'ok');
    } else {
      settingsStatusEl.textContent = `✗ ${(res && res.error) || 'Connection failed'}`;
      settingsStatusEl.setAttribute('data-state', 'error');
    }
  }

  // --- Composer activity & lifecycle bindings ---

  function onComposerActivity() {
    const now = nowMs();
    markActivity(true);
    typingTimestamps.push(now);
    while (typingTimestamps.length > 0 && typingTimestamps[0] < now - 2000) {
      typingTimestamps.shift();
    }
    const cadence = typingTimestamps.length / 2;
    const bob = Math.min(4, 1.2 + cadence * 0.45);
    const active = enabledPets();
    for (const pet of active) {
      if (pet !== dragPet) {
        pet.typingBobOffset = bob;
      }
    }
    if (cadence >= 4 && active.length > 0) {
      const typer = active[typingTimestamps.length % active.length];
      if (typer && typer.emoteTimer <= 0) {
        setPetEmote(typer, '⌨', 20);
      }
    }
  }

  function onWindowFocus() {
    isWindowFocused = true;
  }

  function onWindowBlur() {
    isWindowFocused = false;
  }

  function onCursorWatchMove(ev) {
    if (!compCfg.cursorWatch || !hostEl || W <= 0) {
      cursorPos.inside = false;
      return;
    }
    const x = ev.clientX - hostLeft;
    const y = ev.clientY - hostTop;
    const sh = getStageH();
    cursorPos.x = x;
    cursorPos.y = y;
    cursorPos.inside = x >= 0 && x <= W && y >= 0 && y <= sh;
  }

  function syncCursorWatchListener() {
    const want = Boolean(compCfg.cursorWatch && enabled);
    if (want && !cursorWatchBound) {
      cursorWatchBound = true;
      window.addEventListener('pointermove', onCursorWatchMove, { passive: true });
    } else if (!want && cursorWatchBound) {
      cursorWatchBound = false;
      cursorPos.inside = false;
      window.removeEventListener('pointermove', onCursorWatchMove, { passive: true });
    }
  }

  function bindComposerEvents(box) {
    if (boundComposerBox === box) return;
    if (boundComposerBox) {
      try {
        boundComposerBox.removeEventListener('keydown', onComposerActivity, true);
        boundComposerBox.removeEventListener('input', onComposerActivity, true);
      } catch { /* ignore */ }
    }
    if (resizeObs) {
      try { resizeObs.disconnect(); } catch { /* ignore */ }
      resizeObs = null;
    }
    observedAnchorBox = null;
    boundComposerBox = box;
    if (box) {
      try {
        box.addEventListener('keydown', onComposerActivity, true);
        box.addEventListener('input', onComposerActivity, true);
        if (typeof ResizeObserver === 'function') {
          resizeObs = new ResizeObserver(() => {
            if (syncRect()) startLoop();
          });
          resizeObs.observe(box);
        }
      } catch { /* ignore */ }
    }
  }

  function onVisibilityChange() {
    if (doc.hidden) {
      stopLoop();
    } else if (enabled && composerBox) {
      syncRect();
      startLoop();
    }
  }

  function onBeforeUnload() {
    saveState();
  }

  function sync(opts) {
    if (!opts) return;
    const prevEnabled = enabled;
    composerBox = opts.composerBox || null;
    theme = opts.theme || theme;
    enabled = opts.enabled !== false;
    if (!prevEnabled && enabled) {
      sessionStartAt = nowMs();
    }
    const nextGen = Boolean(opts.isGenerating);
    if (opts.telemetry) telemetry = opts.telemetry;
    if (opts.config && typeof opts.config === 'object') {
      const prevScale = compCfg.scale;
      compCfg = { ...compCfg, ...opts.config };
      if (prevScale !== compCfg.scale) {
        spriteCache.clear();
        propsCacheW = 0;
      }
      detachDisabledPets();
      if (opts.config.usage && typeof opts.config.usage === 'object') {
        updateUsage(opts.config.usage);
      }
    }
    syncCursorWatchListener();

    // Evaluate step_error BEFORE generation completion so error_recovered fires cleanly
    const errCount = Number.isFinite(telemetry.errorCount) ? Math.floor(telemetry.errorCount) : 0;
    let errorIncreasedThisSync = false;
    if (lastErrorCount >= 0 && errCount > lastErrorCount) {
      errorIncreasedThisSync = true;
      hasActiveStepError = true;
      markActivity(true);
      playSfx('step_error');
      dispatchCompanionEvent('step_error');
    }
    lastErrorCount = errCount;

    isGenerating = nextGen;
    if (nextGen && !wasGenerating) {
      markActivity(true);
      dispatchCompanionEvent('generating');
    } else if (!nextGen && wasGenerating) {
      markActivity(true);
      if (!errorIncreasedThisSync && hasActiveStepError) {
        hasActiveStepError = false;
        const sw = getSpriteW();
        for (const pet of enabledPets()) {
          if (pet !== dragPet) {
            pet.hopOffset = 10;
            setPetEmote(pet, pet.id === 'cat' ? '🎉' : '✨', 42);
            spawnConfettiBurst(pet.x + sw / 2, pet.y + 4, 6);
          }
        }
        playSfx('stack5');
        dispatchCompanionEvent('error_recovered');
      } else if (!errorIncreasedThisSync) {
        playSfx('done');
        dispatchCompanionEvent('done');
      }
    }
    wasGenerating = nextGen;

    const pct = Number(telemetry.percent) || 0;
    if (pct >= 80 && !lastHighContextSent) {
      lastHighContextSent = true;
      dispatchCompanionEvent('high_context');
    } else if (pct < 70) {
      lastHighContextSent = false;
    }

    // Dynamic agent events from transcript telemetry & daemon signals
    const compCount = Number.isFinite(telemetry.compactionCount) ? Math.floor(telemetry.compactionCount) : 0;
    if (lastCompactionCount >= 0 && compCount > lastCompactionCount) {
      markActivity(true);
      const midPet = (isPetEnabled('cat') && getPetById('cat')) || enabledPets()[0];
      if (midPet) spawnConfettiBurst(midPet.x + getSpriteW() / 2, midPet.y, 12);
      dispatchCompanionEvent('compaction');
    }
    lastCompactionCount = compCount;

    const boostCount = Number.isFinite(telemetry.boostCount) ? Math.floor(telemetry.boostCount) : 0;
    if (lastBoostCount >= 0 && boostCount > lastBoostCount) {
      markActivity(true);
      boostAuraUntil = nowMs() + 25000;
      const sw = getSpriteW();
      for (const pet of enabledPets()) {
        if (pet !== dragPet) {
          pet.hopOffset = 10;
          setPetEmote(pet, '⚡', 44);
          spawnRing(pet.x + sw / 2, pet.y + 12, '#facc15');
        }
      }
      dispatchCompanionEvent('boost');
    }
    lastBoostCount = boostCount;

    const stepKind = typeof telemetry.lastStepKind === 'string' ? telemetry.lastStepKind : '';
    if (nextGen && stepKind === 'tool' && lastStepKind !== 'tool') {
      dispatchCompanionEvent('tool_running');
    }
    lastStepKind = stepKind;

    const modelName = typeof telemetry.model === 'string' ? telemetry.model.trim() : '';
    if (modelName && lastModelName && modelName !== lastModelName) {
      dispatchCompanionEvent('model_switch', { detail: modelName });
    }
    if (modelName) lastModelName = modelName;

    const tps = Number(telemetry.tokPerSec) || 0;
    if (nextGen && tps >= 100 && !lastSpeedBurstSent) {
      lastSpeedBurstSent = true;
      const shiba = getPetById('shiba');
      if (shiba && isPetEnabled('shiba') && !shiba.parentId && shiba !== dragPet) {
        shiba.action = 'zoomies';
        shiba.actionTimer = 32;
        setPetEmote(shiba, '💨', 30);
      }
      dispatchCompanionEvent('speed_burst', { actor: 'shiba', detail: `${Math.round(tps)}tok/s` });
    } else if (!nextGen || tps < 70) {
      lastSpeedBurstSent = false;
    }

    const sig = opts.agentSignals || null;
    if (sig) {
      const sw = Number(sig.swarmRunning) || 0;
      activeSwarmCount = sw;
      if (sw > 0 && lastSwarmRunning === 0) {
        markActivity(true);
        for (const pet of enabledPets()) {
          if (pet !== dragPet) {
            pet.hopOffset = 7;
            if (!pet.parentId) {
              pet.action = 'dance';
              pet.actionTick = 0;
              pet.actionTimer = 44;
            }
            setPetEmote(pet, '🐝', 42);
          }
        }
        dispatchCompanionEvent('swarm_running', { detail: `${sw}_workers` });
      }
      lastSwarmRunning = sw;

      const sd = Number(sig.sideRunning) || 0;
      if (sd > 0 && lastSideRunning === 0) {
        dispatchCompanionEvent('side_chat_running');
      }
      lastSideRunning = sd;

      const qPct = Number(sig.quotaLowPct);
      if (Number.isFinite(qPct) && qPct >= 0 && qPct <= 20 && !lastQuotaLowSent) {
        lastQuotaLowSent = true;
        dispatchCompanionEvent('quota_low', { detail: `${Math.round(qPct)}%` });
      } else if (Number.isFinite(qPct) && qPct > 25) {
        lastQuotaLowSent = false;
      }
    }

    if (settingsPageEl) {
      settingsPageEl.setAttribute('data-agy-theme', theme);
    }

    if (!enabled || !composerBox || !composerBox.isConnected) {
      stopLoop();
      clearSpeech();
      if (dragPet) {
        window.removeEventListener('pointermove', onWindowPointerMove);
        window.removeEventListener('pointerup', onWindowPointerUp);
        window.removeEventListener('pointercancel', onWindowPointerUp);
        dragPet = null;
        dragDetached = false;
        hoverTargetPet = null;
      }
      bindComposerEvents(null);
      if (hostEl) hostEl.style.display = 'none';
      return;
    }

    ensureHost();
    bindComposerEvents(composerBox);
    if (syncRect()) {
      startLoop();
    }
  }

  function destroy() {
    saveState();
    stopLoop();
    clearSpeech();
    closeSettings();
    if (settingsNavGroupEl) {
      try { settingsNavGroupEl.remove(); } catch { /* ignore */ }
      settingsNavGroupEl = null;
    }
    bindComposerEvents(null);
    if (cursorWatchBound) {
      cursorWatchBound = false;
      window.removeEventListener('pointermove', onCursorWatchMove, { passive: true });
    }
    window.removeEventListener('focus', onWindowFocus);
    window.removeEventListener('blur', onWindowBlur);
    window.removeEventListener('pointermove', onWindowPointerMove);
    window.removeEventListener('pointerup', onWindowPointerUp);
    window.removeEventListener('pointercancel', onWindowPointerUp);
    window.removeEventListener('beforeunload', onBeforeUnload);
    doc.removeEventListener('visibilitychange', onVisibilityChange);
    if (hostEl) {
      try { hostEl.remove(); } catch { /* ignore */ }
      hostEl = null;
    }
    canvasEl = null;
    ctx = null;
    tooltipEl = null;
    tooltipCache = { visible: false, text: '', left: '', top: '' };
    bubbleEl = null;
    bubbleTextEl = null;
    bubbleShimmerEl = null;
    gearEl = null;
    spriteCache.clear();
    glowSpriteCache.clear();
    propsCacheCanvas = null;
    propsCacheW = 0;
    propsCacheTod = null;
    propsCacheTheme = null;
    propsCacheScale = 0;
    posCache.clear();
    sortedPets.length = 0;
    hitboxes.clear();
    propHitboxes.clear();
    hitboxCache.clear();
    cachedAnchor = null;
    lastRawRectSig = '';
    composerBox = null;
    delete window.__agyPixelCompanions;
  }

  doc.addEventListener('visibilitychange', onVisibilityChange);
  window.addEventListener('beforeunload', onBeforeUnload);
  window.addEventListener('focus', onWindowFocus);
  window.addEventListener('blur', onWindowBlur);

  window.__agyPixelCompanions = {
    sync,
    syncSettingsPage,
    pushChat,
    applyDecision,
    updateUsage,
    onTestResult,
    openSettings,
    toggleSettings,
    closeSettings,
    triggerParty,
    stackFive,
    destroy,
    _debug: {
      resolveTimeOfDay,
      resolveWeatherMode,
      getPetEffect,
      computeStackDetach,
      clampSavedState,
      buildSpeechQueue,
      computeSnowLift,
      pickAnchorRect,
      pickSpeciesTrick,
      chooseNextAction,
      applyTossPhysics,
      pickStackClimbPlan,
      clickProp,
      spawnBall,
      dropTreat,
      getBallState: () => ({ ...ballState }),
      getTreats: () => treats.map((t) => ({ ...t })),
      getWeatherParticles: () => weatherParticles.length,
      getShootingStars: () => shootingStars.length,
      getCursorPos: () => ({ ...cursorPos }),
      getGlowCacheSize: () => glowSpriteCache.size,
      getTooltipCache: () => ({ ...tooltipCache }),
      updatePhysics,
      renderFrame,
      updateTooltip,
      onComposerActivity,
      getScaleFactor,
      getStageH,
      getPets: () => pets.map((p) => ({
        id: p.id, x: p.x, y: p.y, dir: p.dir, parentId: p.parentId,
        hopOffset: p.hopOffset, typingBobOffset: p.typingBobOffset,
        emote: p.emote, action: p.action,
      })),
      getPropHitboxes: () => Array.from(propHitboxes.entries()).map(([id, el]) => ({
        id, left: el.style.left, top: el.style.top, height: el.style.height, zIndex: el.style.zIndex,
      })),
      requestCompanionDecision,
      requestCompanionChat,
      setWindowFocused: (v) => { isWindowFocused = Boolean(v); },
      setHoveredPet: (id) => { hoveredPetId = id; },
    },
  };
})();
