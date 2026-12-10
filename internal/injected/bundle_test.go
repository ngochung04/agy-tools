package injected

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func TestBuildInjectionScriptIncludesModelPicker(t *testing.T) {
	script := BuildInjectionScript()
	if strings.Contains(script, "__CSS_PLACEHOLDER__") || strings.Contains(script, "__VERSION_PLACEHOLDER__") {
		t.Fatalf("unresolved placeholder in injection script")
	}
	for _, needle := range []string{
		"agy-model-picker-popup",
		"agy-model-picker-flyout",
		"data-agy-effort-tier",
		"groupModelOptions",
		"buildPickerState",
		"applyOrchestratorPlanner",
		"computeEffortTier",
		"pickBestVariant",
		"agy-sidebar-pin-btn",
		"agy-conversation-pin-button",
		"conversation-archive-button",
		"agy-sidebar-side-svg",
		"buildSidebarSideIcon",
		"agy-sidebar-swarm",
		"agy-sidebar-swarm-svg",
		"agy-sidebar-swarm-count",
		"buildSidebarSwarmIcon",
		"data-agy-swarm-running",
		"data-agy-side-has",
		"findRowPinMenuItem",
		"ensureSidebarPinButton",
	} {
		if !strings.Contains(script, needle) {
			t.Fatalf("expected injection script to contain %q", needle)
		}
	}
}

func TestBuildInjectionScriptIncludesCodeBlock(t *testing.T) {
	script := BuildInjectionScript()
	for _, needle := range []string{
		"parseFenceOpen",
		"isFenceClose",
		"classifyCodeBlockParagraph",
		"computeCodeBlockAction",
		"computeInlineCodeKeyAction",
		"attachCodeBlockEditors",
		"syncEditorCodeBlocks",
		"data-agy-code-block",
		"data-agy-code-lang",
		"data-agy-code-active",
		"data-agy-code-closed",
		"execUnwrapCodeBlock",
		"parseUserMessageFencedBlocks",
		"parseInlineCodeSegments",
		"syncInlineCodeHighlights",
		"agy-inline-code",
		"agy-titlebar-quota",
		"formatTitlebarQuotaSummary",
		"renderTitlebarQuota",
		"renderUserMessageCodeBlocks",
		"renderQueuedMessageCodeBlocks",
		"agy-user-code-rendered",
		"agy-queued-code-rendered",
		"agy-user-inline-code",
		"_debugCodeBlock",
	} {
		if !strings.Contains(script, needle) {
			t.Fatalf("expected injection script to contain %q", needle)
		}
	}
	for _, cssNeedle := range []string{
		`data-agy-code-block="on"`,
		`p[data-agy-code-block="1"]`,
		`data-agy-code-closed="1"`,
		`data-agy-user-code="1"`,
		`.agy-user-code-card`,
		`.agy-user-inline-code`,
		`.agy-inline-pill`,
		`.agy-queued-code-card`,
		`::highlight(agy-inline-code)`,
		`Shift+Enter to exit`,
	} {
		if !strings.Contains(cssText, cssNeedle) {
			t.Fatalf("expected composer-ui.css to contain %q", cssNeedle)
		}
	}
}

func TestSidebarReduxActivityExtraction(t *testing.T) {
	script := BuildInjectionScript()
	for _, needle := range []string{
		"extractSidebarActivityFromSummaries",
		"readStoreSidebarActivity",
		"mergeSwarmMaps",
		"_debugSidebar",
	} {
		if !strings.Contains(script, needle) {
			t.Fatalf("expected injection script to contain %q", needle)
		}
	}

	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}

	harness := `
const fs = require('fs');
const vm = require('vm');
const noop = () => {};
const makeEl = () => ({
  style: {},
  attributes: {},
  children: [],
  setAttribute(k, v) { this.attributes[k] = String(v); },
  getAttribute(k) { return this.attributes[k] ?? null; },
  hasAttribute(k) { return k in this.attributes; },
  removeAttribute(k) { delete this.attributes[k]; },
  appendChild(c) { this.children.push(c); return c; },
  insertBefore(c) { this.children.unshift(c); return c; },
  remove: noop,
  addEventListener: noop,
  removeEventListener: noop,
  querySelector: () => null,
  querySelectorAll: () => [],
  classList: { add: noop, remove: noop, contains: () => false },
});
const doc = {
  documentElement: makeEl(),
  head: makeEl(),
  body: makeEl(),
  createElement: () => makeEl(),
  createElementNS: () => makeEl(),
  getElementById: () => null,
  querySelector: () => null,
  querySelectorAll: () => [],
  addEventListener: noop,
  removeEventListener: noop,
};
const sandbox = {
  window: null,
  document: doc,
  addEventListener: noop,
  removeEventListener: noop,
  setTimeout,
  clearTimeout,
  console,
  URL,
  CSS: {},
};
sandbox.window = sandbox;
vm.runInNewContext(fs.readFileSync(0, 'utf8'), sandbox);
const dbg = sandbox.window.__agyComposer._debugSidebar;

const summaries = {
  'p-side': {
    status: 1,
    annotations: { sideQuestionCascadeIds: ['s-1', 's-2'] },
  },
  'p-swarm-idle': { status: 1 },
  'w-1': {
    status: 1,
    killed: true,
    notFullyIdle: false,
    trajectoryMetadata: {
      rootConversationId: 'p-swarm-idle',
      subagentSpec: { typeName: 'worker', role: 'Swarm Worker (be)' },
    },
  },
  'w-2': {
    status: 2,
    killed: false,
    notFullyIdle: false,
    trajectoryMetadata: {
      rootConversationId: 'p-swarm-run',
      subagentSpec: { typeName: 'teamwork_preview_worker', role: 'Implementation Worker' },
    },
  },
  'w-3': {
    status: 1,
    killed: false,
    notFullyIdle: true,
    trajectoryMetadata: {
      parentConversationId: 'p-swarm-run',
      subagentSpec: { typeName: 'worker', role: 'Swarm Worker (qa)' },
    },
  },
  'sub-research': {
    status: 2,
    killed: false,
    trajectoryMetadata: {
      rootConversationId: 'p-regular',
      subagentSpec: { typeName: 'research', role: 'Codebase Researcher' },
    },
  },
  'sq-running': {
    status: 2,
    killed: false,
    trajectoryType: 22,
    trajectoryMetadata: { parentConversationId: 'p-side-run' },
  },
};
const externalSummaries = {
  // Duplicate of w-1 must NOT be double-counted
  'w-1': summaries['w-1'],
  'w-ext': {
    status: 1,
    killed: false,
    trajectoryMetadata: {
      rootConversationId: 'p-swarm-idle',
      subagentSpec: { typeName: 'worker', role: 'Swarm Worker (fe)' },
    },
  },
};

const act = dbg.extractSidebarActivityFromSummaries(summaries, externalSummaries);
const merged = dbg.mergeSwarmMaps(act.swarmByParent, {
  'p-swarm-run': { total: 1, running: 1 },
  'p-rpc-only': { total: 2, running: 1 },
});
console.log(JSON.stringify({ act, merged }));
`
	cmd := exec.Command(nodeBin, "-e", harness)
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node harness failed: %v\n%s", err, string(out))
	}

	var res struct {
		Act struct {
			SideHasIds       []string `json:"sideHasIds"`
			SideRunningIds   []string `json:"sideRunningIds"`
			SwarmByParent    map[string]struct {
				Total   int `json:"total"`
				Running int `json:"running"`
			} `json:"swarmByParent"`
			TeamworkByParent map[string]struct {
				Total   int `json:"total"`
				Running int `json:"running"`
			} `json:"teamworkByParent"`
		} `json:"act"`
		Merged map[string]struct {
			Total   int `json:"total"`
			Running int `json:"running"`
		} `json:"merged"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("unmarshal harness output: %v\n%s", err, string(out))
	}

	hasSide := map[string]bool{}
	for _, id := range res.Act.SideHasIds {
		hasSide[id] = true
	}
	if !hasSide["p-side"] || !hasSide["p-side-run"] {
		t.Fatalf("expected p-side and p-side-run in sideHasIds, got %v", res.Act.SideHasIds)
	}
	if len(res.Act.SideRunningIds) != 1 || res.Act.SideRunningIds[0] != "p-side-run" {
		t.Fatalf("expected [p-side-run] in sideRunningIds, got %v", res.Act.SideRunningIds)
	}
	if got := res.Act.SwarmByParent["p-swarm-idle"]; got.Total != 2 || got.Running != 0 {
		t.Fatalf("expected p-swarm-idle {2,0} (deduped across summaries+ext), got %+v", got)
	}
	if got := res.Act.SwarmByParent["p-swarm-run"]; got.Total != 1 || got.Running != 1 {
		t.Fatalf("expected p-swarm-run swarm {1,1}, got %+v", got)
	}
	if got := res.Act.TeamworkByParent["p-swarm-run"]; got.Total != 1 || got.Running != 1 {
		t.Fatalf("expected p-swarm-run teamwork {1,1}, got %+v", got)
	}
	if _, ok := res.Act.SwarmByParent["p-regular"]; ok {
		t.Fatalf("regular research subagent must not be counted as swarm: %+v", res.Act.SwarmByParent)
	}
	if got := res.Merged["p-swarm-run"]; got.Total != 1 || got.Running != 1 {
		t.Fatalf("expected merged p-swarm-run {1,1}, got %+v", got)
	}
	if got := res.Merged["p-rpc-only"]; got.Total != 2 || got.Running != 1 {
		t.Fatalf("expected merged p-rpc-only {2,1}, got %+v", got)
	}
}

func TestBuildInjectionScriptIncludesPixelCompanions(t *testing.T) {
	script := BuildInjectionScript()
	for _, forbidden := range []string{
		"agy-companions-settings-popover",
	} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("expected injection script NOT to contain removed %q", forbidden)
		}
		if strings.Contains(cssText, forbidden) {
			t.Fatalf("expected composer-ui.css NOT to contain removed %q", forbidden)
		}
	}
	for _, needle := range []string{
		"__agyPixelCompanions",
		"agy-pixel-companions-host",
		"agy-companions-settings-page",
		"agy-companions-settings-nav-group",
		"settings-nav-item-agy-companions",
		"agy-companion-bubble",
		"agy-prop-hitbox",
		"resolveTimeOfDay",
		"getPetEffect",
		"computeStackDetach",
		"clampSavedState",
		"agy-companions-gear",
		"pushCompanionChat",
		"onCompanionTestResult",
	} {
		if !strings.Contains(script, needle) {
			t.Fatalf("expected injection script to contain %q", needle)
		}
	}
	for _, cssNeedle := range []string{
		".agy-companions-host",
		".agy-companion-hitbox",
		".agy-prop-hitbox",
		".agy-companion-bubble",
		".agy-settings-page",
		".agy-settings-nav-group",
		".agy-companions-gear",
	} {
		if !strings.Contains(cssText, cssNeedle) {
			t.Fatalf("expected composer-ui.css to contain %q", cssNeedle)
		}
	}

	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}

	harness := `
const fs = require('fs');
const vm = require('vm');
const noop = () => {};
const makeEl = () => ({
  style: {},
  attributes: {},
  children: [],
  setAttribute(k, v) { this.attributes[k] = String(v); },
  getAttribute(k) { return this.attributes[k] ?? null; },
  hasAttribute(k) { return k in this.attributes; },
  removeAttribute(k) { delete this.attributes[k]; },
  appendChild(c) { this.children.push(c); return c; },
  insertBefore(c) { this.children.unshift(c); return c; },
  remove: noop,
  addEventListener: noop,
  removeEventListener: noop,
  querySelector: () => null,
  querySelectorAll: () => [],
  getBoundingClientRect: () => ({ left: 0, top: 200, width: 600, height: 100 }),
  classList: { add: noop, remove: noop, toggle: noop, contains: () => false },
});
const doc = {
  documentElement: makeEl(),
  head: makeEl(),
  body: makeEl(),
  hidden: false,
  createElement: () => makeEl(),
  createElementNS: () => makeEl(),
  getElementById: () => null,
  querySelector: () => null,
  querySelectorAll: () => [],
  addEventListener: noop,
  removeEventListener: noop,
};
const notified = [];
let rafCalls = 0;
let resizeCb = null;
const sandbox = {
  window: null,
  document: doc,
  __agyNotify: (p) => notified.push(p),
  ResizeObserver: function(cb) { resizeCb = cb; return { observe: noop, disconnect: noop }; },
  addEventListener: noop,
  removeEventListener: noop,
  setTimeout,
  clearTimeout,
  requestAnimationFrame: () => ++rafCalls,
  cancelAnimationFrame: noop,
  performance: { now: () => 1000 },
  console,
  URL,
  CSS: {},
};
sandbox.window = sandbox;
vm.runInNewContext(fs.readFileSync(0, 'utf8'), sandbox);

const pc = sandbox.window.__agyPixelCompanions;
if (!pc || !pc._debug) throw new Error('missing __agyPixelCompanions._debug');
const comp = sandbox.window.__agyComposer;
if (!comp || typeof comp.pushCompanionChat !== 'function' || typeof comp.onCompanionTestResult !== 'function' || typeof comp.applyCompanionDecision !== 'function') {
  throw new Error('missing __agyComposer companion hooks');
}
comp.pushCompanionChat([{ pet: 'cat', text: 'Meow!', durationMs: 3000 }]);
comp.applyCompanionDecision({ buildTower: true, shouldChat: false, actions: { cat: 'trick', shiba: 'dance' }, source: 'gemini-decision-1' });
comp.updateCompanionUsage({ today: { requests: 2, inputTokens: 800, outputTokens: 120, estCostUsd: 0.00012 }, total: { requests: 2, inputTokens: 800, outputTokens: 120, estCostUsd: 0.00012 }, chat: { requests: 1, inputTokens: 500, outputTokens: 120, estCostUsd: 0.00009 }, decision: { requests: 1, inputTokens: 300, outputTokens: 0, estCostUsd: 0.00003 }, keys: [] });
comp.onCompanionTestResult({ ok: true, source: 'offline' });
const dbg = pc._debug;

// Verify ResizeObserver starts loop after composer expands from 0 width, and generating event carries isGenerating:true.
let boxWidth = 0;
const mockBox = makeEl();
mockBox.isConnected = true;
mockBox.getBoundingClientRect = () => ({ left: 0, top: 200, width: boxWidth, height: 100 });
pc.sync({ composerBox: mockBox, theme: 'dark', enabled: true, isGenerating: false, telemetry: { percent: 10, tokPerSec: 0 }, config: { chatEnabled: true } });
const rafBeforeExpand = rafCalls;
boxWidth = 600;
if (resizeCb) resizeCb();
const rafAfterExpand = rafCalls;

pc.sync({ composerBox: mockBox, theme: 'dark', enabled: true, isGenerating: true, telemetry: { percent: 10, tokPerSec: 80 }, config: { chatEnabled: true } });
const genPayloadStr = notified.find((s) => s.startsWith('companions:chat:') && s.includes('"generating"')) || '';
const genPayload = genPayloadStr ? JSON.parse(genPayloadStr.slice('companions:chat:'.length)) : null;

const out = {
  todAutoDay: dbg.resolveTimeOfDay('auto', 10),
  todAutoNight: dbg.resolveTimeOfDay('auto', 20),
  todForceDay: dbg.resolveTimeOfDay('day', 23),
  todForceNight: dbg.resolveTimeOfDay('night', 9),
  catCape5: dbg.getPetEffect({ id: 'cat', x: 100, depth: 4, chainLen: 5, hasChild: false }, { isNight: false, mode: 'awake', width: 600 })?.id || '',
  shibaFire: dbg.getPetEffect({ id: 'shiba', x: 310, depth: 0, chainLen: 1, hasChild: false }, { isNight: true, mode: 'awake', width: 600 })?.id || '',
  frogDay: dbg.getPetEffect({ id: 'frog', x: 100, depth: 0, chainLen: 1, hasChild: false }, { isNight: false, mode: 'awake', width: 600 })?.id || '',
  owlNight: dbg.getPetEffect({ id: 'owl', x: 100, depth: 0, chainLen: 1, hasChild: false }, { isNight: true, mode: 'awake', width: 600 })?.id || '',
  bunnyCloud: dbg.getPetEffect({ id: 'bunny', x: 100, depth: 0, chainLen: 1, hasChild: false }, { isNight: true, mode: 'dozing', width: 600 })?.id || '',
  bunnyCrown: dbg.getPetEffect({ id: 'bunny', x: 100, depth: 0, chainLen: 1, hasChild: false }, { isNight: false, mode: 'awake', width: 600 })?.id || '',
  detach: dbg.computeStackDetach([
    { id: 'shiba', parentId: null },
    { id: 'frog', parentId: 'shiba' },
    { id: 'cat', parentId: 'frog' },
  ], 'frog'),
  clampedCorrupt: dbg.clampSavedState('{bad json', 600),
  clampedOutOfBounds: dbg.clampSavedState(JSON.stringify({ pets: { cat: { fx: 9.5, parentId: 'cat' }, shiba: { fx: -2, parentId: null } } }), 600),
  snowLiftNone: dbg.computeSnowLift({ top: 200, width: 600 }, [], false),
  snowLiftBtn: dbg.computeSnowLift({ top: 200, width: 600 }, [], true),
  snowLiftCap: dbg.computeSnowLift({ top: 200, width: 600 }, [{ top: 191, bottom: 202, width: 580, height: 11 }], true),
  anchorExisting: dbg.pickAnchorRect(
    { left: 100, top: 600, bottom: 700, width: 600, height: 100 },
    [{ rect: { left: 0, top: 0, bottom: 800, width: 900, height: 800 }, hasHeaderOrChrome: true }],
  ).rect.top,
  anchorNewSession: dbg.pickAnchorRect(
    { left: 100, top: 600, bottom: 700, width: 600, height: 100 },
    [{ rect: { left: 96, top: 562, bottom: 704, width: 608, height: 142 }, hasHeaderOrChrome: true }],
  ).rect.top,
  tricks: ['cat', 'shiba', 'frog', 'owl', 'bunny'].map((s) => dbg.pickSpeciesTrick(s)),
  actTall: dbg.chooseNextAction({ species: 'cat' }, { chainLen: 5, isGenerating: false }, 0.8),
  actZoomies: dbg.chooseNextAction({ species: 'shiba' }, { chainLen: 1, isGenerating: false }, 0.30),
  actDance: dbg.chooseNextAction({ species: 'bunny' }, { chainLen: 1, isGenerating: false }, 0.45),
  actBackflip: dbg.chooseNextAction({ species: 'frog' }, { chainLen: 1, isGenerating: false }, 0.70),
  tossBounce: (() => {
    const p = { x: 4, y: 120, vx: -6, vy: 5, dir: -1, squash: 0 };
    const r = dbg.applyTossPhysics(p, 600, 142);
    return { bounced: r.bounced, vxPos: p.vx > 0, x: p.x };
  })(),
  climbPlan5: dbg.pickStackClimbPlan([
    { id: 'shiba', parentId: null, action: 'stand', stayUntil: 0 },
    { id: 'frog', parentId: 'shiba', action: 'stand', stayUntil: 0 },
    { id: 'owl', parentId: 'frog', action: 'stand', stayUntil: 0 },
    { id: 'bunny', parentId: 'owl', action: 'stand', stayUntil: 0 },
    { id: 'cat', parentId: null, action: 'stand', stayUntil: 0 },
  ], 5000),
  climbPlan3: dbg.pickStackClimbPlan([
    { id: 'shiba', parentId: null, action: 'stand', stayUntil: 0 },
    { id: 'frog', parentId: 'shiba', action: 'stand', stayUntil: 0 },
    { id: 'cat', parentId: null, action: 'stand', stayUntil: 0 },
    { id: 'bunny', parentId: null, action: 'stand', stayUntil: 0 },
  ], 5000),
  rafBeforeExpand,
  rafAfterExpand,
  genPayload,
};
pc.triggerParty();
pc.stackFive();
comp.destroy();
if (sandbox.window.__agyPixelCompanions) throw new Error('destroy did not clean up __agyPixelCompanions');
console.log(JSON.stringify(out));
`
	cmd := exec.Command(nodeBin, "-e", harness)
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node harness failed: %v\n%s", err, string(out))
	}

	var res struct {
		TodAutoDay         string `json:"todAutoDay"`
		TodAutoNight       string `json:"todAutoNight"`
		TodForceDay        string `json:"todForceDay"`
		TodForceNight      string `json:"todForceNight"`
		CatCape5           string `json:"catCape5"`
		ShibaFire          string `json:"shibaFire"`
		FrogDay            string `json:"frogDay"`
		OwlNight           string `json:"owlNight"`
		BunnyCloud         string `json:"bunnyCloud"`
		BunnyCrown         string `json:"bunnyCrown"`
		Detach             []struct {
			ID       string  `json:"id"`
			ParentID *string `json:"parentId"`
		} `json:"detach"`
		ClampedCorrupt     any `json:"clampedCorrupt"`
		ClampedOutOfBounds map[string]struct {
			FX       float64 `json:"fx"`
			ParentID *string `json:"parentId"`
		} `json:"clampedOutOfBounds"`
		SnowLiftNone    int `json:"snowLiftNone"`
		SnowLiftBtn     int `json:"snowLiftBtn"`
		SnowLiftCap      int      `json:"snowLiftCap"`
		AnchorExisting   int      `json:"anchorExisting"`
		AnchorNewSession int      `json:"anchorNewSession"`
		Tricks           []string `json:"tricks"`
		ActTall         string   `json:"actTall"`
		ActZoomies      string   `json:"actZoomies"`
		ActDance        string   `json:"actDance"`
		ActBackflip     string   `json:"actBackflip"`
		TossBounce struct {
			Bounced bool    `json:"bounced"`
			VxPos   bool    `json:"vxPos"`
			X       float64 `json:"x"`
		} `json:"tossBounce"`
		ClimbPlan5 *struct {
			ClimberID  string `json:"climberId"`
			RootID     string `json:"rootId"`
			NextHeight int    `json:"nextHeight"`
		} `json:"climbPlan5"`
		ClimbPlan3 *struct {
			ClimberID  string `json:"climberId"`
			RootID     string `json:"rootId"`
			NextHeight int    `json:"nextHeight"`
		} `json:"climbPlan3"`
		RafBeforeExpand int `json:"rafBeforeExpand"`
		RafAfterExpand  int `json:"rafAfterExpand"`
		GenPayload      *struct {
			Event         string   `json:"event"`
			IsGenerating  bool     `json:"isGenerating"`
			ActiveEffects []string `json:"activeEffects"`
		} `json:"genPayload"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("unmarshal pixel companions harness output: %v\n%s", err, string(out))
	}
	if res.TodAutoDay != "day" || res.TodAutoNight != "night" || res.TodForceDay != "day" || res.TodForceNight != "night" {
		t.Fatalf("unexpected timeOfDay results: %+v", res)
	}
	if res.CatCape5 != "cape" || res.ShibaFire != "scarf" || res.FrogDay != "lotus" || res.OwlNight != "wizard" || res.BunnyCloud != "cloud" || res.BunnyCrown != "crown" {
		t.Fatalf("unexpected pet effects: %+v", res)
	}
	// After detaching frog from shiba->frog->cat, cat must re-parent onto shiba and frog has null parent.
	parentByID := map[string]string{}
	for _, p := range res.Detach {
		if p.ParentID != nil {
			parentByID[p.ID] = *p.ParentID
		}
	}
	if parentByID["cat"] != "shiba" || parentByID["frog"] != "" {
		t.Fatalf("unexpected detach parents: %+v", parentByID)
	}
	if res.ClampedCorrupt != nil {
		t.Fatalf("expected corrupt saved state to return null, got %+v", res.ClampedCorrupt)
	}
	if got := res.ClampedOutOfBounds["cat"]; got.FX > 0.96 || got.ParentID != nil {
		t.Fatalf("expected self-parent cleared and fx clamped, got %+v", got)
	}
	if got := res.ClampedOutOfBounds["shiba"]; got.FX < 0.04 {
		t.Fatalf("expected negative fx clamped, got %+v", got)
	}
	if res.SnowLiftNone != 0 || res.SnowLiftBtn != 6 || res.SnowLiftCap != 7 {
		t.Fatalf("unexpected snow lift values: none=%d btn=%d cap=%d", res.SnowLiftNone, res.SnowLiftBtn, res.SnowLiftCap)
	}
	if res.AnchorExisting != 600 || res.AnchorNewSession != 562 {
		t.Fatalf("unexpected anchor rect top: existing=%d newSession=%d", res.AnchorExisting, res.AnchorNewSession)
	}
	wantTricks := []string{"aurora_blink", "shiba_spin", "frog_leap", "owl_hover", "bunny_hops"}
	if strings.Join(res.Tricks, ",") != strings.Join(wantTricks, ",") {
		t.Fatalf("unexpected species tricks: got %v want %v", res.Tricks, wantTricks)
	}
	if res.ActTall != "stand" || res.ActZoomies != "zoomies" || res.ActDance != "dance" || res.ActBackflip != "backflip" {
		t.Fatalf("unexpected action choices: tall=%q zoomies=%q dance=%q backflip=%q", res.ActTall, res.ActZoomies, res.ActDance, res.ActBackflip)
	}
	if !res.TossBounce.Bounced || !res.TossBounce.VxPos || res.TossBounce.X < 8 {
		t.Fatalf("unexpected toss bounce physics: %+v", res.TossBounce)
	}
	if res.ClimbPlan5 == nil || res.ClimbPlan5.ClimberID != "cat" || res.ClimbPlan5.NextHeight != 5 {
		t.Fatalf("expected cat to claim 5th spot, got %+v", res.ClimbPlan5)
	}
	if res.ClimbPlan3 == nil || res.ClimbPlan3.ClimberID != "bunny" || res.ClimbPlan3.NextHeight != 3 {
		t.Fatalf("expected non-cat bunny to climb to 3rd spot first, got %+v", res.ClimbPlan3)
	}
	if res.RafBeforeExpand != 0 || res.RafAfterExpand == 0 {
		t.Fatalf("expected ResizeObserver to start loop after expanding from 0 width: before=%d after=%d", res.RafBeforeExpand, res.RafAfterExpand)
	}
	if res.GenPayload == nil || !res.GenPayload.IsGenerating {
		t.Fatalf("expected generating chat payload to have isGenerating=true, got %+v", res.GenPayload)
	}
	hasCape := false
	for _, fx := range res.GenPayload.ActiveEffects {
		if fx == "cat:cape" {
			hasCape = true
		}
	}
	if !hasCape {
		t.Fatalf("expected generating chat payload to include cat:cape, got %+v", res.GenPayload.ActiveEffects)
	}
}

func TestSoftAuroraBorderCSS(t *testing.T) {
	for _, want := range []string{
		"rgba(192, 132, 252, 0.90)",
		"rgba(244, 114, 182, 0.84)",
		"rgba(94, 234, 212, 0.76)",
		"agy-border-spin 2.8s linear infinite",
		"agy-aurora-shimmer 2.0s ease-in-out infinite",
		"--agy-spin-angle: 140deg;",
	} {
		if !strings.Contains(cssText, want) {
			t.Fatalf("expected composer-ui.css to contain Soft Aurora rule %q", want)
		}
	}
	if strings.Contains(cssText, "agy-border-spin 1.4s") {
		t.Fatalf("expected legacy 1.4s sidebar border spin to be replaced with 2.8s")
	}
}

func TestHabitatBackgroundBundled(t *testing.T) {
	script := BuildInjectionScript()
	for _, want := range []string{
		"drawHabitatBackground",
		"drawRadialGlowOn",
		"drawPixelGroundOn",
		"propsCacheTheme",
		"destination-in",
		"rgba(253, 224, 71, 0.24)",
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("expected pixel-companions injection script to contain %q", want)
		}
	}
}

func TestUserMessageCodeBlockWithAutolinkURLs(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}

	script := BuildInjectionScript()
	harness := `
const fs = require('fs');
const vm = require('vm');
const noop = () => {};

function makeText(v) {
  return { nodeType: 3, nodeValue: String(v), textContent: String(v) };
}

function makeEl(tag, opts = {}) {
  const el = {
    nodeType: 1,
    tagName: String(tag || 'DIV').toUpperCase(),
    className: opts.className || '',
    attributes: { ...(opts.attrs || {}) },
    childNodes: [],
    style: {},
    parentElement: null,
    get children() { return this.childNodes.filter((n) => n.nodeType === 1); },
    get textContent() { return this.childNodes.map((n) => n.textContent || '').join(''); },
    set textContent(v) { this.childNodes = v ? [makeText(v)] : []; },
    setAttribute(k, v) { this.attributes[k] = String(v); },
    getAttribute(k) { return k in this.attributes ? this.attributes[k] : null; },
    hasAttribute(k) { return k in this.attributes; },
    removeAttribute(k) { delete this.attributes[k]; },
    appendChild(c) {
      c.parentElement = this;
      this.childNodes.push(c);
      return c;
    },
    insertBefore(c) {
      c.parentElement = this;
      this.childNodes.unshift(c);
      return c;
    },
    remove() {
      if (!this.parentElement) return;
      const idx = this.parentElement.childNodes.indexOf(this);
      if (idx >= 0) this.parentElement.childNodes.splice(idx, 1);
      this.parentElement = null;
    },
    cloneNode(deep) {
      const copy = makeEl(this.tagName, { className: this.className, attrs: this.attributes });
      if (deep) {
        for (const ch of this.childNodes) {
          copy.appendChild(ch.nodeType === 3 ? makeText(ch.nodeValue) : ch.cloneNode(true));
        }
      }
      return copy;
    },
    addEventListener: noop,
    removeEventListener: noop,
    classList: {
      contains(cls) { return String(el.className || '').split(/\s+/).includes(cls); },
      add(cls) { el.className = (el.className ? el.className + ' ' : '') + cls; },
      remove: noop,
    },
    querySelector(sel) {
      const all = this.querySelectorAll(sel);
      return all[0] || null;
    },
    querySelectorAll(sel) {
      const out = [];
      const walk = (n) => {
        for (const c of n.children) {
          if (sel.includes('user-message-content') && c.getAttribute('data-testid') === 'user-message-content') out.push(c);
          if (sel.includes('agy-user-code-rendered') && c.classList.contains('agy-user-code-rendered')) out.push(c);
          if (sel.includes('agy-user-code-card') && c.classList.contains('agy-user-code-card')) out.push(c);
          if (sel.includes('agy-user-inline-code') && c.classList.contains('agy-user-inline-code')) out.push(c);
          walk(c);
        }
      };
      walk(this);
      return out;
    },
  };
  return el;
}

function makeAutolinkSpan(url) {
  const wrap = makeEl('span', { className: 'inline' });
  const a = makeEl('a', { className: 'text-link', attrs: { href: url } });
  a.appendChild(makeText(url.slice(0, -1)));
  const nowrap = makeEl('span', { className: 'whitespace-nowrap' });
  nowrap.appendChild(makeText(url.slice(-1)));
  const iconWrap = makeEl('span', { attrs: { 'aria-hidden': 'true' } });
  iconWrap.appendChild(makeEl('svg'));
  nowrap.appendChild(iconWrap);
  a.appendChild(nowrap);
  const sr = makeEl('span', { className: 'sr-only select-none', attrs: { 'data-find-ignore': 'true' } });
  sr.appendChild(makeText(' (opens in external browser)'));
  a.appendChild(sr);
  wrap.appendChild(a);
  return wrap;
}

const body = makeEl('body');
const umc = makeEl('div', { attrs: { 'data-testid': 'user-message-content' } });
const src = makeEl('div', { attrs: { 'data-quotable': 'true' } });
const bt = String.fromCharCode(96);
const fence = bt + bt + bt;
src.appendChild(makeText("see "));
src.appendChild(makeAutolinkSpan("https://docs.example.com"));
src.appendChild(makeText(" and " + bt));
src.appendChild(makeAutolinkSpan("https://inline.example.com"));
src.appendChild(makeText(bt + "\n" + fence + "\ngit push\nUsername for '"));
src.appendChild(makeAutolinkSpan("https://github.com"));
src.appendChild(makeText("': ngochung04\nfatal: '"));
src.appendChild(makeAutolinkSpan("https://github.com/ngochung04/agy-tools.git/"));
src.appendChild(makeText("': 403\n" + fence));
umc.appendChild(src);
body.appendChild(umc);

const doc = {
  documentElement: makeEl('html'),
  head: makeEl('head'),
  body,
  createElement: (tag) => makeEl(tag),
  createTextNode: (t) => makeText(t),
  getElementById: () => null,
  querySelector: (s) => body.querySelector(s),
  querySelectorAll: (s) => body.querySelectorAll(s),
  addEventListener: noop,
  removeEventListener: noop,
};

const win = {
  document: doc,
  navigator: {},
  addEventListener: noop,
  removeEventListener: noop,
  setTimeout: () => 1,
  clearTimeout: noop,
  setInterval: () => 1,
  clearInterval: noop,
  requestAnimationFrame: () => 1,
  cancelAnimationFrame: noop,
  getComputedStyle: () => ({}),
};
win.window = win;
const ctx = { window: win, document: doc, navigator: win.navigator, console, setTimeout: win.setTimeout, clearTimeout: noop, setInterval: win.setInterval, clearInterval: noop, URL, Map, Set };
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(0, 'utf8'), ctx);

const rendered = umc.querySelector('.agy-user-code-rendered');
const card = umc.querySelector('.agy-user-code-card');
const inlineCode = umc.querySelector('.agy-user-inline-code');
const preservedLink = rendered ? rendered.querySelectorAll('a') : [];
console.log(JSON.stringify({
  dataUserCode: umc.getAttribute('data-agy-user-code'),
  hasCard: Boolean(card),
  cardText: card ? card.textContent : '',
  inlineText: inlineCode ? inlineCode.textContent : '',
  renderedText: rendered ? rendered.textContent : '',
  hasExternalLinkOutsideCode: Boolean(rendered && rendered.childNodes[0] && rendered.childNodes[0].children.some((c) => c.className === 'inline')),
}));
`
	cmd := exec.Command(nodeBin, "-e", harness)
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node harness failed: %v\n%s", err, string(out))
	}

	var res struct {
		DataUserCode               string `json:"dataUserCode"`
		HasCard                    bool   `json:"hasCard"`
		CardText                   string `json:"cardText"`
		InlineText                 string `json:"inlineText"`
		RenderedText               string `json:"renderedText"`
		HasExternalLinkOutsideCode bool   `json:"hasExternalLinkOutsideCode"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("unmarshal harness output: %v\n%s", err, string(out))
	}
	if res.DataUserCode != "1" || !res.HasCard {
		t.Fatalf("expected fenced code block with autolinked URLs to render, got %+v", res)
	}
	if strings.Contains(res.CardText, "opens in external browser") {
		t.Fatalf("expected sr-only text to be stripped from code card, got %q", res.CardText)
	}
	if !strings.Contains(res.CardText, "https://github.com/ngochung04/agy-tools.git/") {
		t.Fatalf("expected clean URL inside code card, got %q", res.CardText)
	}
	if res.InlineText != "https://inline.example.com" {
		t.Fatalf("expected inline code URL to render cleanly, got %q", res.InlineText)
	}
	if !res.HasExternalLinkOutsideCode {
		t.Fatalf("expected autolinked URL outside code blocks to remain preserved, got %+v", res)
	}
}

func TestUserMessageModeDetectionAndChipStyling(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}
	script := BuildInjectionScript()
	harness := `
const fs = require('fs');
const vm = require('vm');
const noop = () => {};
function makeEl(tag) {
  const el = {
    tagName: String(tag || 'div').toUpperCase(),
    nodeType: 1,
    className: '',
    attrs: {},
    style: {},
    children: [],
    childNodes: [],
    parentElement: null,
    isConnected: true,
    _text: '',
    get firstChild() { return this.children[0] || null; },
    get textContent() {
      if (this.children.length === 0) return this._text;
      return this.children.map((c) => c.textContent || '').join('');
    },
    set textContent(v) { this._text = String(v ?? ''); this.children = []; this.childNodes = []; },
    getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k) ? this.attrs[k] : null; },
    setAttribute(k, v) { this.attrs[k] = String(v); },
    hasAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k); },
    removeAttribute(k) { delete this.attrs[k]; },
    addEventListener: noop,
    removeEventListener: noop,
    appendChild(child) { child.parentElement = this; this.children.push(child); this.childNodes.push(child); return child; },
    insertBefore(child, ref) {
      child.parentElement = this;
      const idx = ref ? this.children.indexOf(ref) : -1;
      if (idx >= 0) { this.children.splice(idx, 0, child); this.childNodes.splice(idx, 0, child); }
      else { this.children.push(child); this.childNodes.push(child); }
      return child;
    },
    remove() {
      if (this.parentElement) {
        this.parentElement.children = this.parentElement.children.filter((c) => c !== this);
        this.parentElement.childNodes = this.parentElement.childNodes.filter((c) => c !== this);
      }
      this.parentElement = null;
    },
    matches(sel) {
      if (sel.startsWith('.')) return (' ' + this.className + ' ').includes(' ' + sel.slice(1) + ' ');
      const m = /^\[([a-zA-Z0-9_-]+)(?:="([^"]*)")?\]$/.exec(sel);
      if (m) return m[2] === undefined ? this.hasAttribute(m[1]) : this.getAttribute(m[1]) === m[2];
      return false;
    },
    querySelectorAll(sel) {
      const parts = sel.split(',').map((s) => s.trim()).filter(Boolean);
      const out = [];
      const walk = (n) => {
        for (const c of n.children) {
          if (parts.some((p) => c.matches(p))) out.push(c);
          walk(c);
        }
      };
      walk(this);
      return out;
    },
    querySelector(sel) { return this.querySelectorAll(sel)[0] || null; },
  };
  return el;
}

const body = makeEl('body');
const mkMsg = (text) => {
  const frame = makeEl('div');
  frame.className = 'agy-user-bubble-frame';
  const bubble = makeEl('div');
  bubble.setAttribute('data-testid', 'user-message-bubble');
  const content = makeEl('div');
  content.setAttribute('data-testid', 'user-message-content');
  content.textContent = text;
  bubble.appendChild(content);
  frame.appendChild(bubble);
  body.appendChild(frame);
  return { frame, bubble };
};

const mNormal = mkMsg('Normal prompt without slash command');
const mCodeOnly = mkMsg('Check this snippet:\n' + String.fromCharCode(96,96,96) + '\n/swarm fake inside code\n' + String.fromCharCode(96,96,96));
const mSwarm = mkMsg('/swarm split work into 3 parallel agents');
const mTeam = mkMsg('/teamwork audit auth refresh flow');
const mBtw = mkMsg('/btw explain css @property inherits');

// Native Antigravity <bdi class="context-scope-mention"> pills strip the leading "/"
const mkMentionMsg = (pillText, restText, insideSideChat) => {
  const host = insideSideChat ? makeEl('div') : body;
  if (insideSideChat) {
    const scComp = makeEl('div');
    scComp.setAttribute('data-testid', 'side-question-tab-composer');
    host.appendChild(scComp);
    body.appendChild(host);
  }
  const frame = makeEl('div');
  frame.className = 'agy-user-bubble-frame';
  const bubble = makeEl('div');
  bubble.setAttribute('data-testid', 'user-message-bubble');
  const content = makeEl('div');
  content.setAttribute('data-testid', 'user-message-content');
  if (pillText) {
    const bdi = makeEl('bdi');
    bdi.className = 'context-scope-mention';
    bdi.textContent = pillText;
    content.appendChild(bdi);
  }
  const span = makeEl('span');
  span.textContent = restText;
  content.appendChild(span);
  bubble.appendChild(content);
  frame.appendChild(bubble);
  host.appendChild(frame);
  return { frame, bubble };
};

const mPillSwarm = mkMentionMsg('swarm', ' build feature in parallel', false);
const mPillTeam = mkMentionMsg('teamwork', ' review the diff thoroughly', false);
const mSideChatPlain = mkMentionMsg('', 'explain this error quickly', true);

const doc = {
  documentElement: makeEl('html'),
  head: makeEl('head'),
  body,
  createElement: (tag) => makeEl(tag),
  createElementNS: (_ns, tag) => makeEl(tag),
  getElementById: () => null,
  querySelector: (s) => body.querySelector(s),
  querySelectorAll: (s) => body.querySelectorAll(s),
  addEventListener: noop,
  removeEventListener: noop,
};
const CONV = '11111111-1111-1111-1111-111111111111';
const win = {
  document: doc,
  location: { href: 'https://antigravity.local/conversation/' + CONV },
  navigator: {},
  addEventListener: noop,
  removeEventListener: noop,
  setTimeout: () => 1,
  clearTimeout: noop,
  setInterval: () => 1,
  clearInterval: noop,
  requestAnimationFrame: () => 1,
  cancelAnimationFrame: noop,
  getComputedStyle: () => ({}),
};
win.window = win;
const ctx = { window: win, document: doc, navigator: win.navigator, console, setTimeout: win.setTimeout, clearTimeout: noop, setInterval: win.setInterval, clearInterval: noop, URL, Map, Set };
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(0, 'utf8'), ctx);

const dbg = win.__agyComposer._debugSidebar;
dbg.renderUserMessageModeStyles(true, {
  mainConvId: CONV,
  swarmMap: { [CONV]: { total: 2, running: 0 } },
  teamworkMap: { [CONV]: { total: 3, running: 2 } },
  sideRunningSet: new Set(),
});

console.log(JSON.stringify({
  normalMode: mNormal.bubble.getAttribute('data-agy-msg-mode'),
  codeOnlyMode: mCodeOnly.bubble.getAttribute('data-agy-msg-mode'),
  swarmMode: mSwarm.bubble.getAttribute('data-agy-msg-mode'),
  swarmRunning: mSwarm.bubble.getAttribute('data-agy-msg-running'),
  swarmChip: mSwarm.bubble.querySelector('.agy-msg-mode-chip')?.textContent || '',
  teamMode: mTeam.bubble.getAttribute('data-agy-msg-mode'),
  teamRunning: mTeam.bubble.getAttribute('data-agy-msg-running'),
  teamFrame: mTeam.frame.getAttribute('data-agy-msg-frame-mode'),
  teamChip: mTeam.bubble.querySelector('.agy-msg-mode-chip')?.textContent || '',
  btwMode: mBtw.bubble.getAttribute('data-agy-msg-mode'),
  btwChip: mBtw.bubble.querySelector('.agy-msg-mode-chip')?.textContent || '',
  pillSwarmMode: mPillSwarm.bubble.getAttribute('data-agy-msg-mode'),
  pillTeamMode: mPillTeam.bubble.getAttribute('data-agy-msg-mode'),
  pillTeamRunning: mPillTeam.bubble.getAttribute('data-agy-msg-running'),
  sideChatPlainMode: mSideChatPlain.bubble.getAttribute('data-agy-msg-mode'),
}));
`
	cmd := exec.Command(nodeBin, "-e", harness)
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node harness failed: %v\n%s", err, string(out))
	}
	var res struct {
		NormalMode   string `json:"normalMode"`
		CodeOnlyMode string `json:"codeOnlyMode"`
		SwarmMode    string `json:"swarmMode"`
		SwarmRunning string `json:"swarmRunning"`
		SwarmChip    string `json:"swarmChip"`
		TeamMode     string `json:"teamMode"`
		TeamRunning  string `json:"teamRunning"`
		TeamFrame    string `json:"teamFrame"`
		TeamChip     string `json:"teamChip"`
		BtwMode           string `json:"btwMode"`
		BtwChip           string `json:"btwChip"`
		PillSwarmMode     string `json:"pillSwarmMode"`
		PillTeamMode      string `json:"pillTeamMode"`
		PillTeamRunning   string `json:"pillTeamRunning"`
		SideChatPlainMode string `json:"sideChatPlainMode"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("unmarshal harness output: %v\n%s", err, string(out))
	}
	if res.NormalMode != "" || res.CodeOnlyMode != "" {
		t.Fatalf("expected normal & code-only messages to have no mode, got %+v", res)
	}
	if res.SwarmMode != "swarm" || res.SwarmRunning != "" || res.SwarmChip != "Swarm" {
		t.Fatalf("unexpected swarm bubble result: %+v", res)
	}
	if res.TeamMode != "teamwork" || res.TeamRunning != "" || res.TeamFrame != "teamwork" || res.TeamChip != "Teamwork" {
		t.Fatalf("unexpected teamwork bubble result: %+v", res)
	}
	if res.PillSwarmMode != "swarm" || res.PillTeamMode != "teamwork" || res.PillTeamRunning != "1" {
		t.Fatalf("expected native slash-command pills without leading / to match, got %+v", res)
	}
	if res.SideChatPlainMode != "btw" {
		t.Fatalf("expected plain message inside side-question-tab-composer pane to get btw mode, got %+v", res)
	}
	if res.BtwMode != "btw" || res.BtwChip != "Side Chat" {
		t.Fatalf("unexpected btw bubble result: %+v", res)
	}
}

func TestSideChatUnreadTrackerAndHybridUI(t *testing.T) {
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available in PATH")
	}
	script := BuildInjectionScript()
	harness := `
const fs = require('fs');
const vm = require('vm');
const noop = () => {};
const storageMap = new Map();

function makeEl(tag) {
  const el = {
    tagName: String(tag || 'div').toUpperCase(),
    className: '',
    id: '',
    attrs: {},
    dataset: {},
    style: {},
    listeners: {},
    children: [],
    parentElement: null,
    isConnected: true,
    _text: '',
    get firstChild() { return this.children[0] || null; },
    get firstElementChild() { return this.children[0] || null; },
    get textContent() {
      if (this.children.length === 0) return this._text;
      return this.children.map((c) => c.textContent || '').join('');
    },
    set textContent(v) {
      this._text = String(v ?? '');
      this.children = [];
    },
    set innerHTML(v) {
      if (v === '') { this.children = []; this._text = ''; }
    },
    getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k) ? this.attrs[k] : null; },
    setAttribute(k, v) { this.attrs[k] = String(v); },
    hasAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k); },
    removeAttribute(k) { delete this.attrs[k]; },
    addEventListener(ev, fn) { (this.listeners[ev] ||= []).push(fn); },
    removeEventListener: noop,
    click() {
      for (const fn of (this.listeners.click || [])) {
        fn({ preventDefault: noop, stopPropagation: noop });
      }
    },
    getBoundingClientRect() { return { top: 11, bottom: 39, left: 1756, right: 1784, width: 28, height: 28 }; },
    appendChild(child) {
      child.parentElement = this;
      child.isConnected = true;
      this.children.push(child);
      return child;
    },
    insertBefore(child, ref) {
      child.parentElement = this;
      child.isConnected = true;
      const idx = ref ? this.children.indexOf(ref) : -1;
      if (idx >= 0) this.children.splice(idx, 0, child);
      else this.children.push(child);
      return child;
    },
    remove() {
      if (this.parentElement) {
        const idx = this.parentElement.children.indexOf(this);
        if (idx >= 0) this.parentElement.children.splice(idx, 1);
      }
      this.parentElement = null;
      this.isConnected = false;
    },
    contains(other) {
      let cur = other;
      while (cur) { if (cur === this) return true; cur = cur.parentElement; }
      return false;
    },
    matches(sel) {
      if (sel.startsWith('.')) return (' ' + this.className + ' ').includes(' ' + sel.slice(1) + ' ');
      const m = /^\[([a-zA-Z0-9_-]+)(?:="([^"]*)")?\]$/.exec(sel);
      if (m) return m[2] === undefined ? this.hasAttribute(m[1]) : this.getAttribute(m[1]) === m[2];
      return false;
    },
    querySelectorAll(sel) {
      const parts = sel.split(',').map((s) => s.trim()).filter(Boolean);
      const out = [];
      const walk = (n) => {
        for (const c of n.children) {
          if (parts.some((p) => c.matches(p))) out.push(c);
          walk(c);
        }
      };
      walk(this);
      return out;
    },
    querySelector(sel) { return this.querySelectorAll(sel)[0] || null; },
    closest(sel) {
      let cur = this;
      while (cur) { if (cur.matches(sel)) return cur; cur = cur.parentElement; }
      return null;
    },
  };
  return el;
}

const body = makeEl('body');
const root = makeEl('div');
root.id = 'root';
body.appendChild(root);

const ACTIVE_CONV = '11111111-1111-1111-1111-111111111111';
const OTHER_CONV = '22222222-2222-2222-2222-222222222222';
const dispatched = [];
const storeState = {
  trajectorySummaries: { summaries: {}, externalSummaries: {} },
  sidePanelV2: {
    conversationPanes: {},
    overviewPanelOpen: { [ACTIVE_CONV]: false },
  },
  sidePanel: {},
  multiConvoLayout: { rootNode: { type: 'pane', id: 'pane-1', cascadeId: ACTIVE_CONV } },
};
const fakeStore = {
  getState: () => storeState,
  subscribe: () => noop,
  dispatch: (act) => dispatched.push(act),
};
root['__reactContainer$test'] = { current: { memoizedProps: { value: { store: fakeStore } } } };

// Toggle buttons for Overview and Right Side Panel
const ovBtn = makeEl('button');
ovBtn.setAttribute('data-testid', 'toggle-overview-panel');
ovBtn.setAttribute('aria-pressed', 'false');
body.appendChild(ovBtn);

const auxBtn = makeEl('button');
auxBtn.setAttribute('data-testid', 'toggle-aux-sidebar');
auxBtn.setAttribute('aria-expanded', 'false');
body.appendChild(auxBtn);

// Sidebar row for active conv
const sbRow = makeEl('div');
sbRow.setAttribute('data-testid', 'conversation-row-sidebar');
sbRow.setAttribute('data-cascade-id', ACTIVE_CONV);
const sbStatus = makeEl('div');
sbStatus.className = 'agy-row-status';
sbRow.appendChild(sbStatus);
body.appendChild(sbRow);

// Native Overview Side Questions section (initially hidden via aria-pressed=false, rows still testable when toggled)
const ovSection = makeEl('div');
const ovHeader = makeEl('div');
ovHeader.textContent = 'Side Questions';
ovSection.appendChild(ovHeader);
const ovList = makeEl('div');
const ovRow1 = makeEl('div');
ovRow1.setAttribute('data-testid', 'side-question-row');
ovRow1.setAttribute('data-cascade-id', 'sq-1');
ovList.appendChild(ovRow1);
ovSection.appendChild(ovList);
body.appendChild(ovSection);

const doc = {
  documentElement: makeEl('html'),
  head: makeEl('head'),
  body,
  createElement: (tag) => makeEl(tag),
  createElementNS: (_ns, tag) => makeEl(tag),
  getElementById: (id) => (id === 'root' ? root : null),
  querySelector: (s) => body.querySelector(s),
  querySelectorAll: (s) => body.querySelectorAll(s),
  addEventListener: noop,
  removeEventListener: noop,
};

const win = {
  document: doc,
  location: { href: 'https://antigravity.local/conversation/' + ACTIVE_CONV },
  localStorage: {
    getItem: (k) => (storageMap.has(k) ? storageMap.get(k) : null),
    setItem: (k, v) => storageMap.set(k, String(v)),
    removeItem: (k) => storageMap.delete(k),
  },
  navigator: {},
  addEventListener: noop,
  removeEventListener: noop,
  setTimeout: () => 1,
  clearTimeout: noop,
  setInterval: () => 1,
  clearInterval: noop,
  requestAnimationFrame: () => 1,
  cancelAnimationFrame: noop,
  getComputedStyle: () => ({}),
};
win.window = win;
const ctx = { window: win, document: doc, navigator: win.navigator, console, setTimeout: win.setTimeout, clearTimeout: noop, setInterval: win.setInterval, clearInterval: noop, URL, Map, Set, Date };
vm.createContext(ctx);
vm.runInContext(fs.readFileSync(0, 'utf8'), ctx);

const api = win.__agyComposer;
const dbg = api._debugSideChatUnread;
const basePayload = (sqMap) => ({
  config: { features: { sidebar: true, glow: true } },
  sideHasParentIds: [ACTIVE_CONV, OTHER_CONV],
  sideRunningParentIds: [],
  sideQuestionsByParent: sqMap,
});

// 1. Initial baseline: historical idle side chat must NOT be marked unread
api.update(basePayload({
  [ACTIVE_CONV]: [{ id: 'sq-old', summary: 'Old question', running: false, stepCount: 2, lastModifiedTime: '2026-12-10T01:00:00Z' }],
}));
const afterBaseline = Object.keys(dbg.getUnreadMap()).length;

// 2. Running -> Idle transition marks sq-1 unread (Overview closed, Side Panel closed -> floating card visible)
api.update(basePayload({
  [ACTIVE_CONV]: [
    { id: 'sq-old', summary: 'Old question', running: false, stepCount: 2, lastModifiedTime: '2026-12-10T01:00:00Z' },
    { id: 'sq-1', summary: 'Check Redux store', running: true, stepCount: 1, lastModifiedTime: '2026-12-10T02:00:00Z' },
  ],
}));
api.update(basePayload({
  [ACTIVE_CONV]: [
    { id: 'sq-old', summary: 'Old question', running: false, stepCount: 2, lastModifiedTime: '2026-12-10T01:00:00Z' },
    { id: 'sq-1', summary: 'Check Redux store', running: false, stepCount: 3, lastModifiedTime: '2026-12-10T02:01:00Z' },
  ],
  [OTHER_CONV]: [
    { id: 'sq-other', summary: 'Fast finish in other conv', running: false, stepCount: 2, lastModifiedTime: '2026-12-10T02:01:30Z' },
  ],
}));

const sidebarUnreadAttr = sbRow.getAttribute('data-agy-side-unread');
const sidebarBadgeText = sbStatus.querySelector('.agy-sidebar-side-count')?.textContent || '';
const cardWhenClosed = Boolean(body.querySelector('[data-testid="agy-sidechat-unread-card"]'));
const cardItemCount = body.querySelectorAll('.agy-scu-item').length; // only ACTIVE_CONV (1), not OTHER_CONV

// 3. Open Overview -> floating card hides; native Overview row gets data-agy-side-unread="1" & header pill
ovBtn.setAttribute('aria-pressed', 'true');
api.update(basePayload({
  [ACTIVE_CONV]: [
    { id: 'sq-old', summary: 'Old question', running: false, stepCount: 2, lastModifiedTime: '2026-12-10T01:00:00Z' },
    { id: 'sq-1', summary: 'Check Redux store', running: false, stepCount: 3, lastModifiedTime: '2026-12-10T02:01:00Z' },
  ],
  [OTHER_CONV]: [
    { id: 'sq-other', summary: 'Fast finish in other conv', running: false, stepCount: 2, lastModifiedTime: '2026-12-10T02:01:30Z' },
  ],
}));
const cardWhenOverviewOpen = Boolean(body.querySelector('[data-testid="agy-sidechat-unread-card"]'));
const ovRowUnread = ovRow1.getAttribute('data-agy-side-unread');
const ovHeaderPill = ovHeader.querySelector('.agy-overview-side-unread-pill')?.textContent || '';

// 4. Close Overview -> floating card reappears; clicking item dispatches sidePanelV2/setContent + marks read
ovBtn.setAttribute('aria-pressed', 'false');
api.update(basePayload({
  [ACTIVE_CONV]: [
    { id: 'sq-old', summary: 'Old question', running: false, stepCount: 2, lastModifiedTime: '2026-12-10T01:00:00Z' },
    { id: 'sq-1', summary: 'Check Redux store', running: false, stepCount: 3, lastModifiedTime: '2026-12-10T02:01:00Z' },
  ],
  [OTHER_CONV]: [
    { id: 'sq-other', summary: 'Fast finish in other conv', running: false, stepCount: 2, lastModifiedTime: '2026-12-10T02:01:30Z' },
  ],
}));
const itemEl = body.querySelector('.agy-scu-item');
itemEl.click();
const unreadAfterClick = dbg.getUnreadCountByParent()[ACTIVE_CONV] || 0;
const otherStillUnread = dbg.getUnreadCountByParent()[OTHER_CONV] || 0;
const cardAfterClick = Boolean(body.querySelector('[data-testid="agy-sidechat-unread-card"]'));

// 5. Auto-read when Side Panel is open on that exact side chat tab
auxBtn.setAttribute('aria-expanded', 'true');
storeState.sidePanelV2.conversationPanes[ACTIVE_CONV] = { activeTabId: 'side_question__sq-live' };
api.update(basePayload({
  [ACTIVE_CONV]: [
    { id: 'sq-live', summary: 'Active tab side chat', running: false, stepCount: 4, lastModifiedTime: '2026-12-10T02:05:00Z' },
  ],
}));
const liveTabUnread = Boolean(dbg.getUnreadMap()['sq-live']);

console.log(JSON.stringify({
  afterBaseline,
  sidebarUnreadAttr,
  sidebarBadgeText,
  cardWhenClosed,
  cardItemCount,
  cardWhenOverviewOpen,
  ovRowUnread,
  ovHeaderPill,
  unreadAfterClick,
  otherStillUnread,
  cardAfterClick,
  dispatchedTypes: dispatched.map((a) => a.type),
  liveTabUnread,
}));
`
	cmd := exec.Command(nodeBin, "-e", harness)
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node harness failed: %v\n%s", err, string(out))
	}
	var res struct {
		AfterBaseline        int      `json:"afterBaseline"`
		SidebarUnreadAttr    string   `json:"sidebarUnreadAttr"`
		SidebarBadgeText     string   `json:"sidebarBadgeText"`
		CardWhenClosed       bool     `json:"cardWhenClosed"`
		CardItemCount        int      `json:"cardItemCount"`
		CardWhenOverviewOpen bool     `json:"cardWhenOverviewOpen"`
		OvRowUnread          string   `json:"ovRowUnread"`
		OvHeaderPill         string   `json:"ovHeaderPill"`
		UnreadAfterClick     int      `json:"unreadAfterClick"`
		OtherStillUnread     int      `json:"otherStillUnread"`
		CardAfterClick       bool     `json:"cardAfterClick"`
		DispatchedTypes      []string `json:"dispatchedTypes"`
		LiveTabUnread        bool     `json:"liveTabUnread"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("unmarshal harness output: %v\n%s", err, string(out))
	}
	if res.AfterBaseline != 0 {
		t.Fatalf("historical side chat should not be marked unread on baseline, got %+v", res)
	}
	if res.SidebarUnreadAttr != "1" || res.SidebarBadgeText != "1" {
		t.Fatalf("expected sidebar unread badge 1, got %+v", res)
	}
	if !res.CardWhenClosed || res.CardItemCount != 1 {
		t.Fatalf("expected floating card with 1 active-conv item when Overview & Side Panel closed, got %+v", res)
	}
	if res.CardWhenOverviewOpen {
		t.Fatalf("expected floating card to hide when Overview is open, got %+v", res)
	}
	if res.OvRowUnread != "1" || res.OvHeaderPill != "1 new" {
		t.Fatalf("expected native Overview side-question-row highlight & header pill, got %+v", res)
	}
	if res.UnreadAfterClick != 0 || res.OtherStillUnread != 1 || res.CardAfterClick {
		t.Fatalf("expected clicking item to mark active conv read while keeping other conv unread, got %+v", res)
	}
	if len(res.DispatchedTypes) < 2 || res.DispatchedTypes[0] != "sidePanelV2/setContent" || res.DispatchedTypes[1] != "sidePanel/setSidePanelOpen" {
		t.Fatalf("expected Redux setContent + setSidePanelOpen dispatch, got %v", res.DispatchedTypes)
	}
	if res.LiveTabUnread {
		t.Fatalf("side chat actively viewed in open Side Panel must not be marked unread, got %+v", res)
	}
	for _, cssNeedle := range []string{
		"@keyframes agy-stardust-rise-1",
		"@keyframes agy-stardust-rise-2",
		"@keyframes agy-star-twinkle",
		`--agy-sd-prun`,
		`--agy-spin-c1`,
		`from var(--agy-spin-angle)`,
		`[data-agy-teamwork-running="1"]`,
		`.agy-sidebar-teamwork`,
		`[data-agy-msg-mode="swarm"]`,
		`[data-agy-msg-mode="teamwork"]`,
		`[data-agy-msg-mode="btw"]`,
		`.agy-msg-mode-chip`,
		`:is([data-selected="true"], [data-agy-side-unread="1"], :has([data-testid="status-unread-dot"]))`,
		`status-unread-dot`,
		".agy-sidechat-unread-card",
		".agy-sidebar-side-count",
		".agy-overview-side-unread-pill",
	} {
		if !strings.Contains(cssText, cssNeedle) {
			t.Fatalf("expected composer-ui.css to contain %q", cssNeedle)
		}
	}
}

func runInjectedNodeHarness(t *testing.T, harness string) []byte {
	t.Helper()
	nodeBin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	script := BuildInjectionScript()
	cmd := exec.Command(nodeBin, "-e", harness)
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node harness failed: %v\n%s", err, string(out))
	}
	return out
}

const companionsNodeMockPrefix = `
const fs = require('fs');
const vm = require('vm');
const noop = () => {};

function makeEl(tag = 'div') {
  const classSet = new Set();
  const el = {
    tagName: String(tag || 'div').toUpperCase(),
    id: '',
    value: '',
    type: '',
    checked: false,
    hidden: false,
    scrollTop: 0,
    attrs: {},
    style: {},
    listeners: {},
    children: [],
    parentElement: null,
    get parentNode() { return this.parentElement; },
    isConnected: true,
    _text: '',
    textWrites: 0,
    get className() { return Array.from(classSet).join(' '); },
    set className(v) {
      classSet.clear();
      for (const tok of String(v || '').split(/\s+/).filter(Boolean)) classSet.add(tok);
    },
    classList: {
      add: (...cls) => cls.forEach((c) => c && classSet.add(c)),
      remove: (...cls) => cls.forEach((c) => classSet.delete(c)),
      toggle: (c, force) => {
        if (force === undefined) {
          if (classSet.has(c)) classSet.delete(c);
          else classSet.add(c);
        } else if (force) classSet.add(c);
        else classSet.delete(c);
      },
      contains: (c) => classSet.has(c),
    },
    get firstChild() { return this.children[0] || null; },
    get firstElementChild() { return this.children[0] || null; },
    get nextSibling() {
      if (!this.parentElement) return null;
      const idx = this.parentElement.children.indexOf(this);
      return idx >= 0 ? (this.parentElement.children[idx + 1] || null) : null;
    },
    get textContent() {
      if (this.children.length === 0) return this._text;
      return this.children.map((c) => c.textContent || '').join('');
    },
    set textContent(v) {
      this.textWrites++;
      this._text = String(v ?? '');
      this.children = [];
    },
    getAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k) ? this.attrs[k] : null; },
    setAttribute(k, v) {
      if (k === 'class') this.className = v;
      else this.attrs[k] = String(v);
    },
    hasAttribute(k) { return Object.prototype.hasOwnProperty.call(this.attrs, k); },
    removeAttribute(k) { delete this.attrs[k]; },
    addEventListener(ev, fn) { (this.listeners[ev] ||= []).push(fn); },
    removeEventListener(ev, fn) {
      if (!this.listeners[ev]) return;
      this.listeners[ev] = this.listeners[ev].filter((f) => f !== fn);
    },
    click() {
      const ev = { target: this, preventDefault: noop, stopPropagation: noop };
      let cur = this;
      while (cur) {
        for (const fn of (cur.listeners.click || [])) fn(ev);
        cur = cur.parentElement;
      }
    },
    dispatchEvent(ev) {
      const e = ev || { target: this, preventDefault: noop, stopPropagation: noop };
      if (!e.target) e.target = this;
      e.preventDefault ||= noop;
      e.stopPropagation ||= noop;
      for (const fn of (this.listeners[e.type] || [])) fn(e);
    },
    getBoundingClientRect() { return { left: 100, top: 300, right: 700, bottom: 400, width: 600, height: 100 }; },
    appendChild(child) {
      if (child.parentElement) {
        const idx = child.parentElement.children.indexOf(child);
        if (idx >= 0) child.parentElement.children.splice(idx, 1);
      }
      child.parentElement = this;
      child.isConnected = true;
      this.children.push(child);
      return child;
    },
    insertBefore(child, ref) {
      if (child.parentElement) {
        const oldIdx = child.parentElement.children.indexOf(child);
        if (oldIdx >= 0) child.parentElement.children.splice(oldIdx, 1);
      }
      child.parentElement = this;
      child.isConnected = true;
      const idx = ref ? this.children.indexOf(ref) : -1;
      if (idx >= 0) this.children.splice(idx, 0, child);
      else this.children.push(child);
      return child;
    },
    remove() {
      if (this.parentElement) {
        const idx = this.parentElement.children.indexOf(this);
        if (idx >= 0) this.parentElement.children.splice(idx, 1);
      }
      this.parentElement = null;
      this.isConnected = false;
    },
    contains(other) {
      let cur = other;
      while (cur) { if (cur === this) return true; cur = cur.parentElement; }
      return false;
    },
    matches(sel) {
      const parts = sel.split(',').map((s) => s.trim()).filter(Boolean);
      if (parts.length > 1) return parts.some((p) => this.matches(p));
      let s = sel.trim();
      if (!s) return false;
      const notRe = /:not\(([^)]+)\)/g;
      let mNot;
      while ((mNot = notRe.exec(s)) !== null) {
        if (this.matches(mNot[1])) return false;
      }
      s = s.replace(notRe, '').trim();
      if (!s) return true;
      const tagM = /^[a-zA-Z0-9_-]+/.exec(s);
      if (tagM) {
        if (this.tagName !== tagM[0].toUpperCase()) return false;
        s = s.slice(tagM[0].length);
      }
      const tokens = s.match(/(\.[a-zA-Z0-9_-]+|#[a-zA-Z0-9_-]+|\[[^\]]+\])/g) || [];
      if (tokens.join('') !== s) return false;
      for (const tok of tokens) {
        if (tok.startsWith('.')) {
          if (!classSet.has(tok.slice(1))) return false;
        } else if (tok.startsWith('#')) {
          if (this.id !== tok.slice(1)) return false;
        } else if (tok.startsWith('[')) {
          const am = /^\[([a-zA-Z0-9_-]+)(\^=|\*=|=)?(?:"([^"]*)"\s*(i)?)?\]$/.exec(tok);
          if (!am) return false;
          const val = this.getAttribute(am[1]);
          if (!am[2]) { if (val === null) return false; }
          else if (am[2] === '=') {
            if (val === null) return false;
            if (am[4] === 'i') { if (val.toLowerCase() !== (am[3] || '').toLowerCase()) return false; }
            else if (val !== (am[3] || '')) return false;
          } else if (am[2] === '^=') {
            if (val === null || !val.startsWith(am[3] || '')) return false;
          } else if (am[2] === '*=') {
            if (val === null) return false;
            if (am[4] === 'i') { if (!val.toLowerCase().includes((am[3] || '').toLowerCase())) return false; }
            else if (!val.includes(am[3] || '')) return false;
          }
        }
      }
      return true;
    },
    querySelectorAll(sel) {
      const out = [];
      const walk = (n) => {
        for (const c of n.children) {
          if (c.matches(sel)) out.push(c);
          walk(c);
        }
      };
      walk(this);
      return out;
    },
    querySelector(sel) { return this.querySelectorAll(sel)[0] || null; },
    closest(sel) {
      let cur = this;
      while (cur) { if (cur.matches(sel)) return cur; cur = cur.parentElement; }
      return null;
    },
  };
  return el;
}
`

func TestPixelCompanionsSettingsPageNavigation(t *testing.T) {
	harness := companionsNodeMockPrefix + `
const body = makeEl('body');
const doc = {
  documentElement: makeEl('html'),
  head: makeEl('head'),
  body,
  hidden: false,
  hasFocus: () => true,
  createElement: (tag) => makeEl(tag),
  createElementNS: (_ns, tag) => makeEl(tag),
  getElementById: (id) => body.querySelector('#' + id),
  querySelector: (s) => body.querySelector(s),
  querySelectorAll: (s) => body.querySelectorAll(s),
  addEventListener: noop,
  removeEventListener: noop,
};
const sandbox = {
  window: null,
  document: doc,
  __agyNotify: noop,
  addEventListener: noop,
  removeEventListener: noop,
  setTimeout,
  clearTimeout,
  requestAnimationFrame: () => 1,
  cancelAnimationFrame: noop,
  performance: { now: () => 1000 },
  console,
  URL,
  CSS: {},
};
sandbox.window = sandbox;
vm.runInNewContext(fs.readFileSync(0, 'utf8'), sandbox);

const pc = sandbox.window.__agyPixelCompanions;
const comp = sandbox.window.__agyComposer;
const composerBox = makeEl('div');
body.appendChild(composerBox);
pc.sync({ composerBox, theme: 'dark', enabled: true, isGenerating: false, telemetry: { percent: 10, tokPerSec: 0 }, config: {} });

let settingsBtnClicked = false;
const settingsBtn = makeEl('button');
settingsBtn.setAttribute('data-testid', 'settings-button');
settingsBtn.addEventListener('click', () => {
  settingsBtnClicked = true;
  const sidebar = makeEl('div');
  sidebar.setAttribute('data-testid', 'settings-sidebar');

  const searchWrap = makeEl('div');
  const searchInp = makeEl('input');
  searchInp.className = 'flex-1';
  searchInp.setAttribute('data-testid', 'settings-search-input');
  searchWrap.appendChild(searchInp);
  sidebar.appendChild(searchWrap);

  const searchRes = makeEl('div');
  searchRes.setAttribute('data-testid', 'settings-search-results');
  searchRes.className = 'hidden';
  sidebar.appendChild(searchRes);

  const convBtn = makeEl('button');
  convBtn.setAttribute('data-testid', 'settings-nav-item-Conversations');
  convBtn.textContent = 'Conversations';
  sidebar.appendChild(convBtn);

  const spacer = makeEl('div');
  spacer.className = 'flex-1';
  sidebar.appendChild(spacer);

  const fbBtn = makeEl('button');
  fbBtn.setAttribute('data-testid', 'settings-nav-item-Provide Feedback');
  fbBtn.textContent = 'Give Feedback';
  sidebar.appendChild(fbBtn);

  const scroller = makeEl('div');
  scroller.setAttribute('data-testid', 'settings-main-scroller');
  const nativePane = makeEl('div');
  nativePane.id = 'native-general-pane';
  scroller.appendChild(nativePane);

  body.appendChild(sidebar);
  body.appendChild(scroller);
});
body.appendChild(settingsBtn);

const gearBtn = body.querySelector('.agy-companions-gear');
gearBtn.click();
// Simulate MutationObserver firing after Antigravity mounts Settings
pc.syncSettingsPage();

const sidebar = body.querySelector('[data-testid="settings-sidebar"]');
const scroller = body.querySelector('[data-testid="settings-main-scroller"]');
const navGroup = body.querySelector('#agy-companions-settings-nav-group');
const navIdx = sidebar.children.indexOf(navGroup);
const convIdx = sidebar.children.indexOf(sidebar.querySelector('[data-testid="settings-nav-item-Conversations"]'));
const fbIdx = sidebar.children.indexOf(sidebar.querySelector('[data-testid="settings-nav-item-Provide Feedback"]'));
const openAttrAfterGear = scroller.getAttribute('data-agy-companions-page');
const suppressedAfterGear = sidebar.classList.contains('agy-settings-nav-suppressed');
const pageMounted = Boolean(scroller.querySelector('#agy-companions-settings-page'));

// Search hides nav group, clearing restores it (Tailwind class="hidden" keeps it visible)
const displayWithHiddenClass = navGroup.style.display;
const searchInp = sidebar.querySelector('[data-testid="settings-search-input"]');
searchInp.value = 'font';
pc.syncSettingsPage();
const displayDuringSearch = navGroup.style.display;
searchInp.value = '';
pc.syncSettingsPage();
const displayAfterClear = navGroup.style.display;

// Clicking a native nav item restores native settings view
sidebar.querySelector('[data-testid="settings-nav-item-Conversations"]').click();
const openAttrAfterNative = scroller.getAttribute('data-agy-companions-page');
const suppressedAfterNative = sidebar.classList.contains('agy-settings-nav-suppressed');
const pageDisplayAfterNative = scroller.querySelector('#agy-companions-settings-page').style.display;

// Re-open via nav item, then test narrow overlay fallback (no scroller) & destroy cleanup
sidebar.querySelector('[data-testid="settings-nav-item-agy-companions"]').click();
const reopenedAttr = scroller.getAttribute('data-agy-companions-page');
scroller.remove();
pc.openSettings();
const overlayMounted = Boolean(body.querySelector('#agy-companions-settings-page.agy-settings-page-overlay'));
comp.destroy();
const afterDestroyPage = body.querySelector('#agy-companions-settings-page');
const afterDestroyNav = body.querySelector('#agy-companions-settings-nav-group');

console.log(JSON.stringify({
  settingsBtnClicked,
  hasOldPopover: Boolean(body.querySelector('#agy-companions-settings-popover')),
  navBetweenConvAndFeedback: navIdx > convIdx && navIdx < fbIdx,
  openAttrAfterGear,
  suppressedAfterGear,
  pageMounted,
  displayWithHiddenClass,
  displayDuringSearch,
  displayAfterClear,
  openAttrAfterNative,
  suppressedAfterNative,
  pageDisplayAfterNative,
  reopenedAttr,
  overlayMounted,
  cleanedUp: !afterDestroyPage && !afterDestroyNav && !sidebar.classList.contains('agy-settings-nav-suppressed'),
}));
`
	out := runInjectedNodeHarness(t, harness)
	var res struct {
		SettingsBtnClicked        bool   `json:"settingsBtnClicked"`
		HasOldPopover             bool   `json:"hasOldPopover"`
		NavBetweenConvAndFeedback bool   `json:"navBetweenConvAndFeedback"`
		OpenAttrAfterGear         string `json:"openAttrAfterGear"`
		SuppressedAfterGear       bool   `json:"suppressedAfterGear"`
		PageMounted               bool   `json:"pageMounted"`
		DisplayWithHiddenClass    string `json:"displayWithHiddenClass"`
		DisplayDuringSearch       string `json:"displayDuringSearch"`
		DisplayAfterClear         string `json:"displayAfterClear"`
		OpenAttrAfterNative       any    `json:"openAttrAfterNative"`
		SuppressedAfterNative     bool   `json:"suppressedAfterNative"`
		PageDisplayAfterNative    string `json:"pageDisplayAfterNative"`
		ReopenedAttr              string `json:"reopenedAttr"`
		OverlayMounted            bool   `json:"overlayMounted"`
		CleanedUp                 bool   `json:"cleanedUp"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("unmarshal navigation output: %v\n%s", err, string(out))
	}
	if !res.SettingsBtnClicked || res.HasOldPopover || !res.NavBetweenConvAndFeedback ||
		res.OpenAttrAfterGear != "open" || !res.SuppressedAfterGear || !res.PageMounted ||
		res.DisplayWithHiddenClass != "" || res.DisplayDuringSearch != "none" || res.DisplayAfterClear != "" ||
		res.OpenAttrAfterNative != nil || res.SuppressedAfterNative || res.PageDisplayAfterNative != "none" ||
		res.ReopenedAttr != "open" || !res.OverlayMounted || !res.CleanedUp {
		t.Fatalf("unexpected Settings navigation result: %+v", res)
	}
}

func TestPixelCompanionsR2Optimizations(t *testing.T) {
	harness := companionsNodeMockPrefix + `
const body = makeEl('body');
const doc = {
  documentElement: makeEl('html'),
  head: makeEl('head'),
  body,
  hidden: false,
  hasFocus: () => true,
  createElement: (tag) => {
    const el = makeEl(tag);
    if (String(tag).toLowerCase() === 'canvas') {
      el.width = 0;
      el.height = 0;
      el.getContext = () => ({
        imageSmoothingEnabled: false,
        globalAlpha: 1,
        globalCompositeOperation: 'source-over',
        fillStyle: '',
        strokeStyle: '',
        lineWidth: 1,
        font: '',
        clearRect: noop,
        fillRect: noop,
        strokeRect: noop,
        fillText: noop,
        save: noop,
        restore: noop,
        translate: noop,
        scale: noop,
        rotate: noop,
        beginPath: noop,
        moveTo: noop,
        lineTo: noop,
        bezierCurveTo: noop,
        closePath: noop,
        arc: noop,
        fill: noop,
        stroke: noop,
        setLineDash: noop,
        drawImage: noop,
        setTransform: noop,
        createLinearGradient: () => ({ addColorStop: noop }),
        createRadialGradient: () => {
          sandbox.__radialGradCount++;
          return { addColorStop: noop };
        },
      });
    }
    return el;
  },
  createElementNS: (_ns, tag) => makeEl(tag),
  getElementById: (id) => body.querySelector('#' + id),
  querySelector: (s) => body.querySelector(s),
  querySelectorAll: (s) => body.querySelectorAll(s),
  addEventListener: noop,
  removeEventListener: noop,
};
let audioCreations = 0;
let audioOscCount = 0;
function FakeAudioContext() {
  audioCreations++;
  return {
    currentTime: 0,
    state: 'running',
    destination: {},
    createOscillator: () => {
      audioOscCount++;
      return { type: 'square', frequency: { setValueAtTime: noop }, connect: noop, start: noop, stop: noop };
    },
    createGain: () => ({
      gain: { setValueAtTime: noop, exponentialRampToValueAtTime: noop },
      connect: noop,
    }),
  };
}
const notified = [];
const sandbox = {
  window: null,
  document: doc,
  __radialGradCount: 0,
  __agyNotify: (p) => notified.push(p),
  AudioContext: FakeAudioContext,
  addEventListener: noop,
  removeEventListener: noop,
  setTimeout,
  clearTimeout,
  requestAnimationFrame: () => 1,
  cancelAnimationFrame: noop,
  performance: { now: () => 1000 },
  console,
  URL,
  CSS: {},
};
sandbox.window = sandbox;
vm.runInNewContext(fs.readFileSync(0, 'utf8'), sandbox);

const pc = sandbox.window.__agyPixelCompanions;
const dbg = pc._debug;
const composerBox = makeEl('div');
body.appendChild(composerBox);

// Mount Settings DOM and sync with chatEnabled:false, soundEnabled:false, decisionEnabled:true
const sidebar = makeEl('div');
sidebar.setAttribute('data-testid', 'settings-sidebar');
const scroller = makeEl('div');
scroller.setAttribute('data-testid', 'settings-main-scroller');
body.appendChild(sidebar);
body.appendChild(scroller);

pc.sync({
  composerBox,
  theme: 'dark',
  enabled: true,
  isGenerating: false,
  telemetry: { percent: 10, tokPerSec: 0, compactionCount: 0, errorCount: 0, boostCount: 0 },
  config: {
    dayNightMode: 'night',
    chatEnabled: false,
    decisionEnabled: true,
    hasDecisionKey: true,
    soundEnabled: false,
    provider: '',
    baseUrl: '',
    model: 'gemini-2.5-flash-lite',
  },
});

// 1. Chat Now emits force:true even when chatEnabled=false
pc.openSettings();
const page = scroller.querySelector('#agy-companions-settings-page');
const chatNowBtn = page.querySelectorAll('button').find((b) => b.textContent.includes('Chat Now'));
notified.length = 0;
chatNowBtn.click();
const chatNowPayload = JSON.parse((notified.find((s) => s.startsWith('companions:chat:')) || 'companions:chat:{}').slice('companions:chat:'.length));

// 2. Provider=openai + custom baseUrl persists in Save patch, and empty model stays ""
const provSel = page.querySelector('[data-agy-field="provider"]');
const baseUrlInp = page.querySelector('[data-agy-field="baseUrl"]');
const modelInp = page.querySelector('[data-agy-field="model"]');
provSel.value = 'openai';
baseUrlInp.value = 'http://localhost:11434/v1';
modelInp.value = '';
const saveBtn = page.querySelectorAll('button').find((b) => b.textContent === 'Save');
notified.length = 0;
saveBtn.click();
const saveOpenAIEmptyModel = JSON.parse((notified.find((s) => s.startsWith('companions:save:')) || 'companions:save:{}').slice('companions:save:'.length));

modelInp.value = 'llama3.2';
notified.length = 0;
saveBtn.click();
const saveOpenAI = JSON.parse((notified.find((s) => s.startsWith('companions:save:')) || 'companions:save:{}').slice('companions:save:'.length));

// Switching back to Offline ("") preserves baseUrl
provSel.value = '';
notified.length = 0;
saveBtn.click();
const saveOffline = JSON.parse((notified.find((s) => s.startsWith('companions:save:')) || 'companions:save:{}').slice('companions:save:'.length));

// 3. Single-dispatch & Decision throttling:
// With chatEnabled=true & decisionEnabled=true, generating emits ONLY 1 call (chat), never both!
notified.length = 0;
pc.sync({
  composerBox,
  theme: 'dark',
  enabled: true,
  isGenerating: true,
  telemetry: { percent: 20, tokPerSec: 40, compactionCount: 0, errorCount: 0, boostCount: 0 },
  config: { chatEnabled: true, decisionEnabled: true, hasDecisionKey: true, soundEnabled: false },
});
const callsOnSingleTransition = notified.length;

// applyDecision({shouldChat:true, actions:{cat:'trick', owl:'trick'}}) must NOT emit ANY companions:chat: or companions:decide:
notified.length = 0;
pc.applyDecision({ shouldChat: true, actions: { cat: 'trick', owl: 'trick' } });
const chatsFromDecision = notified.filter((s) => s.startsWith('companions:chat:')).length;
const decidesFromDecision = notified.filter((s) => s.startsWith('companions:decide:')).length;
const catActionAfterDecision = dbg.getPets().find((p) => p.id === 'cat').action;
const owlActionAfterDecision = dbg.getPets().find((p) => p.id === 'owl').action;

// Decision pauses when unfocused or hidden or unchanged state signature
notified.length = 0;
dbg.setWindowFocused(false);
dbg.requestCompanionDecision('coding');
const decUnfocused = notified.length;
dbg.setWindowFocused(true);
doc.hidden = true;
dbg.requestCompanionDecision('coding');
const decHidden = notified.length;
doc.hidden = false;
dbg.requestCompanionDecision('unique_state_1');
const decFirstSig = notified.length;
dbg.requestCompanionDecision('unique_state_1');
const decRepeatSig = notified.length;

// 4. Web Audio SFX silent when soundEnabled=false, active when soundEnabled=true
const audioCreationsDisabled = audioCreations;
pc.sync({
  composerBox,
  theme: 'dark',
  enabled: true,
  isGenerating: false,
  telemetry: { percent: 20, tokPerSec: 0, compactionCount: 0, errorCount: 0, boostCount: 0 },
  config: { soundEnabled: true },
});
const oscAfterDone = audioOscCount;

// 5. dt-normalized applyTossPhysics
const p1 = { x: 100, y: 50, vx: 4, vy: 2, dir: 1, squash: 0 };
const p2 = { x: 100, y: 50, vx: 4, vy: 2, dir: 1, squash: 0 };
dbg.applyTossPhysics(p1, 600, 142, 1);
dbg.applyTossPhysics(p2, 600, 142, 2);

// 6. Night glow caching: after warmup renderFrame, subsequent renderFrames add 0 createRadialGradient calls
sandbox.__radialGradCount = 0;
dbg.renderFrame();
const gradsWarmup = sandbox.__radialGradCount;
const glowCacheSize = dbg.getGlowCacheSize();
dbg.renderFrame();
dbg.renderFrame();
const gradsAfterWarmup = sandbox.__radialGradCount;

// 7. Tooltip DOM write caching
const tooltipEl = body.querySelector('.agy-companion-tooltip');
dbg.setHoveredPet('cat');
dbg.updateTooltip();
const writesFirst = tooltipEl.textWrites;
dbg.updateTooltip();
dbg.updateTooltip();
const writesCached = tooltipEl.textWrites;

console.log(JSON.stringify({
  chatNowForce: chatNowPayload.force === true,
  saveOpenAIEmptyModel: saveOpenAIEmptyModel.llm,
  saveOpenAI: saveOpenAI.llm,
  saveOffline: saveOffline.llm,
  callsOnSingleTransition,
  chatsFromDecision,
  decidesFromDecision,
  catActionAfterDecision,
  owlActionAfterDecision,
  decUnfocused,
  decHidden,
  decFirstSig,
  decRepeatSig,
  audioCreationsDisabled,
  oscAfterDone,
  dtDxRatio: (p2.x - 100) / (p1.x - 100),
  gradsWarmup,
  glowCacheSize,
  gradsAfterWarmup,
  writesFirst,
  writesCached,
}));
`
	out := runInjectedNodeHarness(t, harness)
	var res struct {
		ChatNowForce bool `json:"chatNowForce"`
		SaveOpenAIEmptyModel struct {
			Provider string `json:"provider"`
			BaseURL  string `json:"baseUrl"`
			Model    string `json:"model"`
		} `json:"saveOpenAIEmptyModel"`
		SaveOpenAI struct {
			Provider string `json:"provider"`
			BaseURL  string `json:"baseUrl"`
			Model    string `json:"model"`
		} `json:"saveOpenAI"`
		SaveOffline struct {
			Provider string `json:"provider"`
			BaseURL  string `json:"baseUrl"`
		} `json:"saveOffline"`
		CallsOnSingleTransition int     `json:"callsOnSingleTransition"`
		ChatsFromDecision       int     `json:"chatsFromDecision"`
		DecidesFromDecision     int     `json:"decidesFromDecision"`
		CatActionAfterDecision  string  `json:"catActionAfterDecision"`
		OwlActionAfterDecision  string  `json:"owlActionAfterDecision"`
		DecUnfocused            int     `json:"decUnfocused"`
		DecHidden               int     `json:"decHidden"`
		DecFirstSig             int     `json:"decFirstSig"`
		DecRepeatSig            int     `json:"decRepeatSig"`
		AudioCreationsDisabled  int     `json:"audioCreationsDisabled"`
		OscAfterDone            int     `json:"oscAfterDone"`
		DtDxRatio               float64 `json:"dtDxRatio"`
		GradsWarmup             int     `json:"gradsWarmup"`
		GlowCacheSize           int     `json:"glowCacheSize"`
		GradsAfterWarmup        int     `json:"gradsAfterWarmup"`
		WritesFirst             int     `json:"writesFirst"`
		WritesCached            int     `json:"writesCached"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("unmarshal R2 output: %v\n%s", err, string(out))
	}
	if !res.ChatNowForce {
		t.Fatalf("expected Chat Now to send force:true, got %+v", res)
	}
	if res.SaveOpenAIEmptyModel.Provider != "openai" || res.SaveOpenAIEmptyModel.BaseURL != "http://localhost:11434/v1" || res.SaveOpenAIEmptyModel.Model != "" {
		t.Fatalf("expected empty model to remain empty string in buildPatch, got %+v", res.SaveOpenAIEmptyModel)
	}
	if res.SaveOpenAI.Provider != "openai" || res.SaveOpenAI.BaseURL != "http://localhost:11434/v1" || res.SaveOpenAI.Model != "llama3.2" {
		t.Fatalf("expected configured OpenAI provider/baseUrl/model, got %+v", res.SaveOpenAI)
	}
	if res.SaveOffline.Provider != "" || res.SaveOffline.BaseURL != "http://localhost:11434/v1" {
		t.Fatalf("expected offline provider to preserve baseUrl, got %+v", res.SaveOffline)
	}
	if res.CallsOnSingleTransition != 1 || res.ChatsFromDecision != 0 || res.DecidesFromDecision != 0 {
		t.Fatalf("expected single-dispatch and zero chat/decide calls from applyDecision, got %+v", res)
	}
	if res.CatActionAfterDecision != "aurora_blink" || res.OwlActionAfterDecision != "owl_hover" {
		t.Fatalf("expected applyDecision tricks to run visually, got cat=%q owl=%q", res.CatActionAfterDecision, res.OwlActionAfterDecision)
	}
	if res.DecUnfocused != 0 || res.DecHidden != 0 || res.DecFirstSig != 1 || res.DecRepeatSig != 1 {
		t.Fatalf("unexpected decision focus/hidden/signature throttling: %+v", res)
	}
	if res.AudioCreationsDisabled != 0 || res.OscAfterDone == 0 {
		t.Fatalf("unexpected Web Audio SFX behavior: %+v", res)
	}
	if res.DtDxRatio != 2 {
		t.Fatalf("expected dtScale=2 displacement ratio 2, got %v", res.DtDxRatio)
	}
	if res.GlowCacheSize == 0 || res.GradsAfterWarmup != res.GradsWarmup {
		t.Fatalf("expected night glow sprite caching with 0 per-frame createRadialGradient after warmup: %+v", res)
	}
	if res.WritesFirst == 0 || res.WritesCached != res.WritesFirst {
		t.Fatalf("expected tooltip DOM writes to be skipped when unchanged: first=%d cached=%d", res.WritesFirst, res.WritesCached)
	}
}

func TestPixelCompanionsR3AndR4Features(t *testing.T) {
	harness := companionsNodeMockPrefix + `
const body = makeEl('body');
const doc = {
  documentElement: makeEl('html'),
  head: makeEl('head'),
  body,
  hidden: false,
  hasFocus: () => true,
  createElement: (tag) => {
    const el = makeEl(tag);
    if (String(tag).toLowerCase() === 'canvas') {
      el.width = 0;
      el.height = 0;
      el.getContext = () => ({
        imageSmoothingEnabled: false,
        globalAlpha: 1,
        globalCompositeOperation: 'source-over',
        fillStyle: '',
        strokeStyle: '',
        lineWidth: 1,
        font: '',
        clearRect: noop,
        fillRect: noop,
        strokeRect: noop,
        fillText: noop,
        save: noop,
        restore: noop,
        translate: noop,
        scale: noop,
        rotate: noop,
        beginPath: noop,
        moveTo: noop,
        lineTo: noop,
        bezierCurveTo: noop,
        closePath: noop,
        arc: noop,
        fill: noop,
        stroke: noop,
        setLineDash: noop,
        drawImage: noop,
        setTransform: noop,
        createLinearGradient: () => ({ addColorStop: noop }),
        createRadialGradient: () => ({ addColorStop: noop }),
      });
    }
    return el;
  },
  createElementNS: (_ns, tag) => makeEl(tag),
  getElementById: (id) => body.querySelector('#' + id),
  querySelector: (s) => body.querySelector(s),
  querySelectorAll: (s) => body.querySelectorAll(s),
  addEventListener: noop,
  removeEventListener: noop,
};
let simNow = 10000;
const notified = [];
const winListeners = {};
const sandbox = {
  window: null,
  document: doc,
  __agyNotify: (p) => notified.push(p),
  addEventListener: (ev, fn) => { (winListeners[ev] ||= []).push(fn); },
  removeEventListener: (ev, fn) => {
    if (winListeners[ev]) winListeners[ev] = winListeners[ev].filter((f) => f !== fn);
  },
  setTimeout,
  clearTimeout,
  requestAnimationFrame: () => 1,
  cancelAnimationFrame: noop,
  performance: { now: () => simNow },
  console,
  URL,
  CSS: {},
};
sandbox.window = sandbox;
vm.runInNewContext(fs.readFileSync(0, 'utf8'), sandbox);

const pc = sandbox.window.__agyPixelCompanions;
const dbg = pc._debug;
const composerBox = makeEl('div');
body.appendChild(composerBox);

pc.sync({
  composerBox,
  theme: 'dark',
  enabled: true,
  isGenerating: false,
  telemetry: { percent: 15, tokPerSec: 0, errorCount: 0, activeTool: 'grep_search' },
  config: {
    dayNightMode: 'dawn',
    weatherMode: 'clear',
    scale: 'compact',
    cursorWatch: true,
    chatEnabled: true,
    healthBuddyEnabled: true,
    healthIntervalMin: 5,
    roster: { cat: true, shiba: true, frog: false, owl: true, bunny: true },
  },
});

// 1. 4 times of day + 11 props + compact scale hitboxes
const todChecks = {
  dawnAuto: dbg.resolveTimeOfDay('auto', 9.25),
  dayAuto: dbg.resolveTimeOfDay('auto', 9.5),
  duskAuto: dbg.resolveTimeOfDay('auto', 13.5),
  nightAuto: dbg.resolveTimeOfDay('auto', 15),
  explicitDawn: dbg.resolveTimeOfDay('dawn', 12),
  explicitDusk: dbg.resolveTimeOfDay('dusk', 12),
};
const propHitboxes = dbg.getPropHitboxes();
const propBoundsOk = propHitboxes.length === 11 && propHitboxes.every((p) => {
  const top = parseInt(p.top, 10);
  const h = parseInt(p.height, 10);
  return Number(p.zIndex) < 10 && top >= 0 && (top + h) <= 126;
});

// Cursor watch pointermove updates cursorPos.inside & idle pet facing dir (tested while pets are standing)
for (const fn of (winListeners.pointermove || [])) {
  fn({ clientX: 680, clientY: 240 });
}
const cursorWatchRight = dbg.getCursorPos();
simNow += 34;
dbg.updatePhysics(simNow, 34);
const catDirRight = dbg.getPets().find((p) => p.id === 'cat').dir;
for (const fn of (winListeners.pointermove || [])) {
  fn({ clientX: 105, clientY: 240 });
}
simNow += 34;
dbg.updatePhysics(simNow, 34);
const catDirLeft = dbg.getPets().find((p) => p.id === 'cat').dir;

const propResults = ['sky-orb', 'sky-env', 'cottage', 'tree', 'lantern', 'sprout', 'bench', 'campfire', 'mug', 'scope', 'pond'].map((id) => dbg.clickProp(id));
const skyOrbDay = propResults[0].dayNightMode; // dawn -> day
const skyEnvRain = propResults[1].weatherMode; // clear -> rain
const allPropsDistinctOk =
  propResults[2].lit === true &&
  typeof propResults[3].night === 'boolean' &&
  propResults[4].boosted === true &&
  propResults[5].glowing === true &&
  Boolean(propResults[6].actor) &&
  Boolean(propResults[7].actor) &&
  Boolean(propResults[8].actor) &&
  Boolean(propResults[9].actor) &&
  Boolean(propResults[10].actor);

// 2. All 4 weather modes render cleanly (including shooting stars in 'stars' mode)
const weatherCounts = {};
let starsEmitted = 0;
for (const w of ['rain', 'snow', 'stars', 'clear']) {
  pc.sync({ composerBox, enabled: true, config: { weatherMode: w } });
  const steps = w === 'stars' ? 46 : 4;
  for (let i = 0; i < steps; i++) {
    simNow += 34;
    dbg.updatePhysics(simNow, 34);
    dbg.renderFrame();
    if (w === 'stars') starsEmitted = Math.max(starsEmitted, dbg.getShootingStars());
  }
  weatherCounts[w] = dbg.getWeatherParticles();
}

// 3. Ball toy + favorite treats + roster hide
dbg.spawnBall();
const ballBefore = dbg.getBallState();
simNow += 50;
dbg.updatePhysics(simNow, 50);
const ballAfter = dbg.getBallState();
dbg.dropTreat('cat');
const treatCountAfterDrop = dbg.getTreats().length;
const frogHitboxHidden = body.querySelector('.agy-companion-hitbox[data-agy-pet="frog"]').style.display === 'none';

// 4. R4: history, activeTool, sessionDurationSec, error_recovered, typing cadence, Health Buddy
pc.pushChat([{ pet: 'cat', text: 'Previous test line!', durationMs: 3000 }]);
simNow += 5000;
pc.sync({
  composerBox,
  enabled: true,
  isGenerating: true,
  telemetry: { percent: 25, tokPerSec: 40, errorCount: 1, activeTool: 'run_command' },
  config: { chatEnabled: true },
});
notified.length = 0;
// Clean completion after step_error -> error_recovered (with history + activeTool + sessionDurationSec)
pc.sync({
  composerBox,
  enabled: true,
  isGenerating: false,
  telemetry: { percent: 25, tokPerSec: 0, errorCount: 1, activeTool: 'run_command' },
  config: { chatEnabled: true },
});
const recStr = notified.find((s) => s.startsWith('companions:chat:')) || 'companions:chat:{}';
const recPayload = JSON.parse(recStr.slice('companions:chat:'.length));

// Simultaneous error increase + !isGenerating must NOT emit done or error_recovered
pc.sync({ composerBox, enabled: true, isGenerating: true, telemetry: { errorCount: 1 } });
notified.length = 0;
pc.sync({ composerBox, enabled: true, isGenerating: false, telemetry: { errorCount: 2 } });
const eventsOnSimultaneousErr = notified
  .filter((s) => s.startsWith('companions:chat:'))
  .map((s) => JSON.parse(s.slice('companions:chat:'.length)).event);

// Typing cadence reactivity
dbg.onComposerActivity();
const bobAfterTyping = dbg.getPets().find((p) => p.id === 'cat').typingBobOffset;

// Health Buddy triggers after 5 minutes (300000ms) of continuous coding
for (let i = 0; i < 6; i++) {
  simNow += 60000;
  dbg.onComposerActivity();
  dbg.updatePhysics(simNow, 60000);
}
const healthEmote = dbg.getPets().some((p) => p.emote === '💧');
sandbox.window.__agyComposer.destroy();

console.log(JSON.stringify({
  todChecks,
  stageHCompact: dbg.getStageH(),
  propBoundsOk,
  allPropsDistinctOk,
  skyOrbDay,
  skyEnvRain,
  weatherCounts,
  starsEmitted,
  cursorWatchInside: cursorWatchRight.inside,
  catDirRight,
  catDirLeft,
  ballActive: ballBefore.active,
  ballMoved: ballAfter.x !== ballBefore.x || ballAfter.y !== ballBefore.y,
  treatCountAfterDrop,
  frogHitboxHidden,
  recPayload,
  eventsOnSimultaneousErr,
  bobAfterTyping,
  healthEmote,
}));
`
	out := runInjectedNodeHarness(t, harness)
	var res struct {
		TodChecks     map[string]string `json:"todChecks"`
		StageHCompact int               `json:"stageHCompact"`
		PropBoundsOk       bool              `json:"propBoundsOk"`
		AllPropsDistinctOk bool              `json:"allPropsDistinctOk"`
		SkyOrbDay          string            `json:"skyOrbDay"`
		SkyEnvRain         string            `json:"skyEnvRain"`
		WeatherCounts      map[string]int    `json:"weatherCounts"`
		StarsEmitted       int               `json:"starsEmitted"`
		CursorWatchInside  bool              `json:"cursorWatchInside"`
		CatDirRight        int               `json:"catDirRight"`
		CatDirLeft         int               `json:"catDirLeft"`
		BallActive    bool              `json:"ballActive"`
		BallMoved     bool              `json:"ballMoved"`
		TreatCount    int               `json:"treatCountAfterDrop"`
		FrogHidden    bool              `json:"frogHitboxHidden"`
		RecPayload    struct {
			Event              string   `json:"event"`
			History            []string `json:"history"`
			ActiveTool         string   `json:"activeTool"`
			SessionDurationSec int      `json:"sessionDurationSec"`
		} `json:"recPayload"`
		EventsOnSimultaneousErr []string `json:"eventsOnSimultaneousErr"`
		BobAfterTyping          float64  `json:"bobAfterTyping"`
		HealthEmote             bool     `json:"healthEmote"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("unmarshal R3/R4 output: %v\n%s", err, string(out))
	}
	if res.TodChecks["dawnAuto"] != "dawn" || res.TodChecks["dayAuto"] != "day" ||
		res.TodChecks["duskAuto"] != "dusk" || res.TodChecks["nightAuto"] != "night" ||
		res.TodChecks["explicitDawn"] != "dawn" || res.TodChecks["explicitDusk"] != "dusk" {
		t.Fatalf("unexpected 4-state time-of-day results: %+v", res.TodChecks)
	}
	if res.StageHCompact != 126 || !res.PropBoundsOk || !res.AllPropsDistinctOk || res.SkyOrbDay != "day" || res.SkyEnvRain != "rain" {
		t.Fatalf("unexpected prop/compact results: %+v", res)
	}
	if res.WeatherCounts["rain"] <= 0 || res.WeatherCounts["rain"] > 24 ||
		res.WeatherCounts["snow"] <= 0 || res.WeatherCounts["snow"] > 24 ||
		res.StarsEmitted <= 0 ||
		res.WeatherCounts["clear"] != 0 {
		t.Fatalf("unexpected weather particle counts: %+v stars=%d", res.WeatherCounts, res.StarsEmitted)
	}
	if !res.CursorWatchInside || res.CatDirRight != 1 || res.CatDirLeft != -1 {
		t.Fatalf("unexpected cursorWatch pointermove facing behavior: inside=%v right=%d left=%d", res.CursorWatchInside, res.CatDirRight, res.CatDirLeft)
	}
	if !res.BallActive || !res.BallMoved || res.TreatCount != 1 || !res.FrogHidden {
		t.Fatalf("unexpected ball/treat/roster results: %+v", res)
	}
	if res.RecPayload.Event != "error_recovered" || len(res.RecPayload.History) == 0 ||
		res.RecPayload.ActiveTool != "run_command" || res.RecPayload.SessionDurationSec <= 0 {
		t.Fatalf("unexpected error_recovered / dev-aware payload: %+v", res.RecPayload)
	}
	if len(res.EventsOnSimultaneousErr) != 1 || res.EventsOnSimultaneousErr[0] != "step_error" {
		t.Fatalf("expected only step_error on simultaneous error+stop, got %v", res.EventsOnSimultaneousErr)
	}
	if res.BobAfterTyping <= 0 || !res.HealthEmote {
		t.Fatalf("expected typing bob > 0 and health buddy emote, got bob=%v health=%v", res.BobAfterTyping, res.HealthEmote)
	}
}
