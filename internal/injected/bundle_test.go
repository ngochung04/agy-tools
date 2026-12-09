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
			SideHasIds     []string `json:"sideHasIds"`
			SideRunningIds []string `json:"sideRunningIds"`
			SwarmByParent  map[string]struct {
				Total   int `json:"total"`
				Running int `json:"running"`
			} `json:"swarmByParent"`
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
	if got := res.Act.SwarmByParent["p-swarm-run"]; got.Total != 2 || got.Running != 2 {
		t.Fatalf("expected p-swarm-run {2,2}, got %+v", got)
	}
	if _, ok := res.Act.SwarmByParent["p-regular"]; ok {
		t.Fatalf("regular research subagent must not be counted as swarm: %+v", res.Act.SwarmByParent)
	}
	if got := res.Merged["p-swarm-run"]; got.Total != 2 || got.Running != 2 {
		t.Fatalf("expected merged p-swarm-run {2,2}, got %+v", got)
	}
	if got := res.Merged["p-rpc-only"]; got.Total != 2 || got.Running != 1 {
		t.Fatalf("expected merged p-rpc-only {2,1}, got %+v", got)
	}
}

func TestBuildInjectionScriptIncludesPixelCompanions(t *testing.T) {
	script := BuildInjectionScript()
	for _, needle := range []string{
		"__agyPixelCompanions",
		"agy-pixel-companions-host",
		"agy-companions-settings-popover",
		"agy-companion-bubble",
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
		".agy-companion-bubble",
		".agy-companions-settings-popover",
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
