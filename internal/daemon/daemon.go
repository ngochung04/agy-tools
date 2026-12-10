package daemon

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"

	"agy-composer/internal/cdp"
	"agy-composer/internal/companions"
	"agy-composer/internal/config"
	"agy-composer/internal/injected"
	"agy-composer/internal/transcript"
)

const fallbackConvTTL = 5 * time.Second

var fetchMainJSPatterns = []map[string]string{
	{"urlPattern": "*/main.js", "requestStage": "Request"},
	{"urlPattern": "*/main.js", "requestStage": "Response"},
}

type Options struct {
	ConfigDir       string
	BrainDir        string
	SummariesDBPath string
	PollInterval    time.Duration
	SyncInterval    time.Duration
	DiscoverTargets func(host string, port int, timeout time.Duration) ([]cdp.Target, error)
	CreateSession   func(target cdp.Target) cdp.Session
	InjectionScript string
}

type hostComposer struct {
	Slot           string                      `json:"slot"`
	ConversationID string                      `json:"conversationId"`
	ModelLabel     string                      `json:"modelLabel"`
	IsGenerating   bool                        `json:"isGenerating"`
	HasMessages    bool                        `json:"hasMessages"`
	HintText       string                      `json:"hintText"`
	AppContext     *transcript.AppContextUsage `json:"appContext,omitempty"`
}

type hostState struct {
	ConversationID string                      `json:"conversationId"`
	ModelLabel     string                      `json:"modelLabel"`
	IsGenerating   bool                        `json:"isGenerating"`
	Mounted        bool                        `json:"mounted"`
	AppContext     *transcript.AppContextUsage `json:"appContext,omitempty"`
	Composers      []hostComposer              `json:"composers"`
}

type sideWatcherEntry struct {
	slot           string
	watcher        *transcript.Watcher
	conversationID string
	wasGenerating  bool
	lastSnapshot   *transcript.Telemetry
}

type targetEntry struct {
	mu                     sync.Mutex
	id                     string
	session                cdp.Session
	watcher                *transcript.Watcher
	sideWatchers           map[string]*sideWatcherEntry
	conversationID         string
	wasGenerating          bool
	lastHiddenProjectIDs   []string
	domSideHasParentID     string
	domSideRunningParentID string
	lastSentJSON           string
	lastSnapshot           *transcript.Telemetry
	syncing                bool
	resyncRequested        bool
}

type Status struct {
	Running         bool `json:"running"`
	CDPPort         int  `json:"cdpPort"`
	AttachedTargets int  `json:"attachedTargets"`
}

type Daemon struct {
	configDir       string
	brainDir        string
	summariesDBPath string
	lsAddr          string
	lsCSRF          string
	pollInterval    time.Duration
	syncInterval    time.Duration
	discoverTargets func(host string, port int, timeout time.Duration) ([]cdp.Target, error)
	createSession   func(target cdp.Target) cdp.Session
	injectionScript string
	chatter         *companions.Engine

	mu                sync.Mutex
	cfg               config.Config
	configMtimeNs     int64
	running           bool
	ticking           bool
	syncing           bool
	stopCh            chan struct{}
	targets           map[string]*targetEntry
	attaching         map[string]struct{}
	fallbackConvID    string
	fallbackConvAt    time.Time
	missingProjSig      string
	missingProjIDs      []string
	missingProjInited   bool
	lastSidebarActivity SidebarActivity
	sidePollAt          time.Time
	sidePollDone        bool
	lastQuotaGroups     []QuotaGroup
	quotaPollAt         time.Time
	quotaPolling        bool
}

func New(opts Options) *Daemon {
	cfgDir := opts.ConfigDir
	if cfgDir == "" {
		cfgDir = config.DefaultDir()
	}
	brainDir := opts.BrainDir
	if brainDir == "" {
		brainDir = transcript.DefaultBrainDir()
	}
	dbPath := opts.SummariesDBPath
	if dbPath == "" {
		dbPath = transcript.DefaultSummariesDBPath()
	}
	pollInt := opts.PollInterval
	if pollInt <= 0 {
		pollInt = 2 * time.Second
	}
	syncInt := opts.SyncInterval
	if syncInt <= 0 {
		syncInt = 15 * time.Second
	}
	discFn := opts.DiscoverTargets
	if discFn == nil {
		discFn = cdp.DiscoverTargets
	}
	sessFn := opts.CreateSession
	if sessFn == nil {
		sessFn = func(_ cdp.Target) cdp.Session { return cdp.NewSession(5 * time.Second) }
	}
	cfg := config.Load(cfgDir)
	eng := companions.NewEngine(nil)
	eng.SetUsagePath(filepath.Join(cfgDir, "companions-usage.json"))
	return &Daemon{
		configDir:       cfgDir,
		brainDir:        brainDir,
		summariesDBPath: dbPath,
		lsAddr:          strings.TrimSpace(os.Getenv("ANTIGRAVITY_LS_ADDRESS")),
		lsCSRF:          strings.TrimSpace(os.Getenv("ANTIGRAVITY_CSRF_TOKEN")),
		pollInterval:    pollInt,
		syncInterval:    syncInt,
		discoverTargets: discFn,
		createSession:   sessFn,
		injectionScript: opts.InjectionScript,
		chatter:         eng,
		cfg:             cfg,
		targets:         map[string]*targetEntry{},
		attaching:       map[string]struct{}{},
	}
}

func (d *Daemon) getInjectionScript() string {
	if d.injectionScript != "" {
		return d.injectionScript
	}
	return injected.BuildInjectionScript()
}

func (d *Daemon) Start() {
	d.mu.Lock()
	if d.running {
		d.mu.Unlock()
		return
	}
	d.running = true
	stopCh := make(chan struct{})
	d.stopCh = stopCh
	d.mu.Unlock()

	d.TickOnce()

	go func() {
		pollTicker := time.NewTicker(d.pollInterval)
		syncTicker := time.NewTicker(d.syncInterval)
		defer pollTicker.Stop()
		defer syncTicker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-pollTicker.C:
				d.TickOnce()
			case <-syncTicker.C:
				d.SyncOnce()
			}
		}
	}()
}

func (d *Daemon) Stop() {
	d.mu.Lock()
	if !d.running {
		d.mu.Unlock()
		return
	}
	d.running = false
	if d.stopCh != nil {
		close(d.stopCh)
		d.stopCh = nil
	}
	entries := make([]*targetEntry, 0, len(d.targets))
	for _, e := range d.targets {
		entries = append(entries, e)
	}
	d.targets = map[string]*targetEntry{}
	d.mu.Unlock()

	var wg sync.WaitGroup
	for _, entry := range entries {
		wg.Add(1)
		go func(e *targetEntry) {
			defer wg.Done()
			e.watcher.Close()
			e.mu.Lock()
			for _, sw := range e.sideWatchers {
				sw.watcher.Close()
			}
			e.sideWatchers = map[string]*sideWatcherEntry{}
			e.mu.Unlock()
			if e.session.IsOpen() {
				_, _ = e.session.Evaluate("window.__agyComposer?.destroy()", false)
			}
			e.session.Close()
		}(entry)
	}
	wg.Wait()
	if d.chatter != nil {
		d.chatter.FlushUsage()
	}
}

func (d *Daemon) Status() Status {
	d.mu.Lock()
	defer d.mu.Unlock()
	return Status{
		Running:         d.running,
		CDPPort:         d.cfg.CDPPort,
		AttachedTargets: len(d.targets),
	}
}

func (d *Daemon) isRunning() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.running
}

func (d *Daemon) getConfig() config.Config {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.cfg
}

func (d *Daemon) needsMainJSFetch(cfg config.Config) bool {
	return cfg.Features.PinnedQuota || cfg.Features.HideMissingProjects || cfg.Features.StandaloneShowMore
}

func (d *Daemon) TickOnce() {
	d.mu.Lock()
	if !d.running || d.ticking {
		d.mu.Unlock()
		return
	}
	d.ticking = true
	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		d.ticking = false
		d.mu.Unlock()
	}()

	d.reloadConfigIfChanged()
	cfg := d.getConfig()

	discovered, err := d.discoverTargets("127.0.0.1", cfg.CDPPort, 2*time.Second)
	if err != nil {
		discovered = nil
	}
	if !d.isRunning() {
		return
	}

	activeIDs := make(map[string]struct{}, len(discovered))
	for _, t := range discovered {
		activeIDs[t.ID] = struct{}{}
	}

	d.mu.Lock()
	var toDetach []string
	for id, entry := range d.targets {
		if _, ok := activeIDs[id]; !ok || !entry.session.IsOpen() {
			toDetach = append(toDetach, id)
		}
	}
	d.mu.Unlock()
	for _, id := range toDetach {
		d.detachTarget(id)
	}

	for _, t := range discovered {
		if !d.isRunning() {
			return
		}
		d.mu.Lock()
		_, attached := d.targets[t.ID]
		_, attaching := d.attaching[t.ID]
		if !attached && !attaching {
			d.attaching[t.ID] = struct{}{}
		}
		d.mu.Unlock()
		if attached || attaching {
			continue
		}
		d.attachTarget(t)
	}

	d.pollRunningSideChats()
	d.pollModelQuotas()
}

func strSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func swarmMapsEqual(a, b map[string]SwarmSummary) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

func sideQuestionsMapsEqual(a, b map[string][]SideQuestionSummary) bool {
	if len(a) != len(b) {
		return false
	}
	for k, al := range a {
		bl, ok := b[k]
		if !ok || len(al) != len(bl) {
			return false
		}
		for i := range al {
			if al[i] != bl[i] {
				return false
			}
		}
	}
	return true
}

func sidebarActivityEqual(a, b SidebarActivity) bool {
	return strSlicesEqual(a.SideHasParentIDs, b.SideHasParentIDs) &&
		strSlicesEqual(a.SideRunningParentIDs, b.SideRunningParentIDs) &&
		sideQuestionsMapsEqual(a.SideQuestionsByParent, b.SideQuestionsByParent) &&
		swarmMapsEqual(a.SwarmByParent, b.SwarmByParent) &&
		swarmMapsEqual(a.TeamworkByParent, b.TeamworkByParent)
}

func quotaGroupsEqual(a, b []QuotaGroup) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].DisplayName != b[i].DisplayName || a[i].Description != b[i].Description || len(a[i].Buckets) != len(b[i].Buckets) {
			return false
		}
		for j := range a[i].Buckets {
			ab, bb := a[i].Buckets[j], b[i].Buckets[j]
			if ab.Window != bb.Window || ab.ResetTime != bb.ResetTime {
				return false
			}
			if (ab.RemainingFraction == nil) != (bb.RemainingFraction == nil) {
				return false
			}
			if ab.RemainingFraction != nil && *ab.RemainingFraction != *bb.RemainingFraction {
				return false
			}
		}
	}
	return true
}

func hasRunningSwarm(m map[string]SwarmSummary) bool {
	for _, st := range m {
		if st.Running > 0 {
			return true
		}
	}
	return false
}

func (d *Daemon) pollRunningSideChats() {
	if d.lsAddr == "" {
		return
	}
	d.mu.Lock()
	if !d.running || len(d.targets) == 0 {
		d.mu.Unlock()
		return
	}
	// Adaptive LS poll interval: 2s when a side chat, swarm, or teamwork is open/running; 15s when idle
	hasActiveOrOpen := len(d.lastSidebarActivity.SideRunningParentIDs) > 0 ||
		hasRunningSwarm(d.lastSidebarActivity.SwarmByParent) ||
		hasRunningSwarm(d.lastSidebarActivity.TeamworkByParent)
	entries := make([]*targetEntry, 0, len(d.targets))
	for _, e := range d.targets {
		entries = append(entries, e)
		if !hasActiveOrOpen {
			e.mu.Lock()
			if len(e.sideWatchers) > 0 || e.domSideRunningParentID != "" {
				hasActiveOrOpen = true
			}
			e.mu.Unlock()
		}
	}
	interval := 15 * time.Second
	if hasActiveOrOpen {
		interval = 2 * time.Second
	}
	now := time.Now()
	if !d.sidePollAt.IsZero() && now.Sub(d.sidePollAt) < interval {
		d.mu.Unlock()
		return
	}
	d.sidePollAt = now
	d.mu.Unlock()

	next := QuerySidebarActivity(d.lsAddr, d.lsCSRF, d.summariesDBPath)
	d.mu.Lock()
	firstPoll := !d.sidePollDone
	d.sidePollDone = true
	changed := firstPoll || !sidebarActivityEqual(d.lastSidebarActivity, next)
	if changed {
		d.lastSidebarActivity = next
	}
	d.mu.Unlock()

	if !changed {
		return
	}
	for _, entry := range entries {
		entry.mu.Lock()
		snap := entry.lastSnapshot
		wasGen := entry.wasGenerating
		entry.mu.Unlock()
		if snap != nil {
			d.pushUpdate(entry, *snap, wasGen)
		}
	}
}

func (d *Daemon) pollModelQuotas() {
	if d.lsAddr == "" {
		return
	}
	d.mu.Lock()
	if !d.running || len(d.targets) == 0 || !d.cfg.Features.TitlebarQuota || d.quotaPolling {
		d.mu.Unlock()
		return
	}
	now := time.Now()
	if !d.quotaPollAt.IsZero() && now.Sub(d.quotaPollAt) < 60*time.Second {
		d.mu.Unlock()
		return
	}
	d.quotaPollAt = now
	d.quotaPolling = true
	d.mu.Unlock()

	go func() {
		defer func() {
			d.mu.Lock()
			d.quotaPolling = false
			d.mu.Unlock()
		}()
		next, ok := QueryQuotaGroups(d.lsAddr, d.lsCSRF)
		if !ok {
			return
		}
		d.mu.Lock()
		changed := !quotaGroupsEqual(d.lastQuotaGroups, next)
		if changed {
			d.lastQuotaGroups = next
		}
		entries := make([]*targetEntry, 0, len(d.targets))
		if d.running && changed {
			for _, e := range d.targets {
				entries = append(entries, e)
			}
		}
		d.mu.Unlock()

		for _, entry := range entries {
			entry.mu.Lock()
			snap := entry.lastSnapshot
			wasGen := entry.wasGenerating
			entry.mu.Unlock()
			if snap != nil {
				d.pushUpdate(entry, *snap, wasGen)
			}
		}
	}()
}

func (d *Daemon) SyncOnce() {
	d.mu.Lock()
	if !d.running || d.syncing {
		d.mu.Unlock()
		return
	}
	d.syncing = true
	entries := make([]*targetEntry, 0, len(d.targets))
	for _, e := range d.targets {
		entries = append(entries, e)
	}
	d.mu.Unlock()
	defer func() {
		d.mu.Lock()
		d.syncing = false
		d.mu.Unlock()
	}()

	d.reloadConfigIfChanged()
	for _, entry := range entries {
		if !d.isRunning() {
			return
		}
		if !entry.session.IsOpen() {
			d.detachTarget(entry.id)
			continue
		}
		d.syncTarget(entry)
	}
}

func (d *Daemon) attachTarget(target cdp.Target) {
	session := d.createSession(target)
	defer func() {
		d.mu.Lock()
		delete(d.attaching, target.ID)
		d.mu.Unlock()
	}()

	if err := session.Connect(target.WebSocketDebuggerURL); err != nil {
		session.Close()
		return
	}
	if !d.isRunning() {
		session.Close()
		return
	}

	_, _ = session.Send("Page.enable", nil, 0)
	_, _ = session.Send("Runtime.enable", nil, 0)
	_, _ = session.Send("Runtime.addBinding", map[string]any{"name": "__agyNotify"}, 0)

	fetchEnabled := false
	if d.needsMainJSFetch(d.getConfig()) {
		if _, err := session.Send("Fetch.enable", map[string]any{"patterns": fetchMainJSPatterns}, 0); err == nil {
			fetchEnabled = true
		}
	}

	entry := &targetEntry{
		id:           target.ID,
		session:      session,
		sideWatchers: map[string]*sideWatcherEntry{},
	}

	entry.watcher = transcript.NewWatcher(d.brainDir, d.summariesDBPath, d.getConfig(), func(snap transcript.Telemetry) {
		entry.mu.Lock()
		wasGen := entry.wasGenerating
		entry.mu.Unlock()
		d.pushUpdate(entry, snap, wasGen)
	})

	session.OnEvent("Fetch.requestPaused", func(params json.RawMessage) {
		go d.handleFetchPaused(session, params)
	})

	session.OnEvent("Runtime.bindingCalled", func(params json.RawMessage) {
		var p struct {
			Name    string `json:"name"`
			Payload string `json:"payload"`
		}
		if json.Unmarshal(params, &p) == nil && p.Name == "__agyNotify" && d.isRunning() && session.IsOpen() {
			switch {
			case strings.HasPrefix(p.Payload, "companions:chat:"):
				go d.handleCompanionChat(entry, strings.TrimPrefix(p.Payload, "companions:chat:"))
			case strings.HasPrefix(p.Payload, "companions:decide:"):
				go d.handleCompanionDecide(entry, strings.TrimPrefix(p.Payload, "companions:decide:"))
			case strings.HasPrefix(p.Payload, "companions:save:"):
				go d.handleCompanionSave(entry, strings.TrimPrefix(p.Payload, "companions:save:"))
			case p.Payload == "companions:test":
				go d.handleCompanionTest(entry, "")
			case strings.HasPrefix(p.Payload, "companions:test:"):
				go d.handleCompanionTest(entry, strings.TrimPrefix(p.Payload, "companions:test:"))
			case p.Payload == "companions:test-decision":
				go d.handleCompanionTestDecision(entry, "")
			case strings.HasPrefix(p.Payload, "companions:test-decision:"):
				go d.handleCompanionTestDecision(entry, strings.TrimPrefix(p.Payload, "companions:test-decision:"))
			case p.Payload == "companions:reset-usage":
				go d.handleCompanionResetUsage(entry)
			default:
				go d.syncTarget(entry)
			}
		}
	})

	session.OnEvent("Page.loadEventFired", func(_ json.RawMessage) {
		if !d.isRunning() || !session.IsOpen() {
			return
		}
		go func() {
			entry.mu.Lock()
			entry.lastSentJSON = ""
			entry.mu.Unlock()
			_, _ = session.Send("Runtime.addBinding", map[string]any{"name": "__agyNotify"}, 0)
			if _, err := session.Evaluate(d.getInjectionScript(), false); err == nil {
				if d.injectionScript == "" {
					debug.FreeOSMemory()
				}
				d.syncTarget(entry)
			}
		}()
	})

	session.OnClose(func() {
		d.detachTarget(target.ID)
	})

	d.mu.Lock()
	d.targets[target.ID] = entry
	d.mu.Unlock()

	// If sidecar attached after main.js already loaded, perform a single safe reload
	// (only when idle and guarded by sessionStorage so it can never loop).
	if fetchEnabled && d.shouldAutoReloadTarget(session) {
		_, _ = session.Send("Page.reload", map[string]any{"ignoreCache": false}, 0)
		return
	}

	if _, err := session.Evaluate(d.getInjectionScript(), false); err != nil {
		d.detachTarget(target.ID)
		return
	}
	if d.injectionScript == "" {
		debug.FreeOSMemory()
	}
	if !d.isRunning() {
		_, _ = session.Evaluate("window.__agyComposer?.destroy()", false)
		d.detachTarget(target.ID)
		return
	}

	d.syncTarget(entry)
}

func (d *Daemon) shouldAutoReloadTarget(session cdp.Session) bool {
	const checkExpr = `(() => {
		if (window.__agyMainPatched || typeof window.__agyFilterSidebarItems === 'function') return 'patched';
		try {
			if (window.sessionStorage && window.sessionStorage.getItem('__agy_auto_reloaded') === '1') return 'done';
		} catch {}
		const btns = document.querySelectorAll('button, [role="button"]');
		for (const b of btns) {
			const lbl = (b.getAttribute('aria-label') || '') + ' ' + (b.getAttribute('title') || '') + ' ' + (b.textContent || '');
			if (/\b(stop|cancel|abort)\b|停止|取消/i.test(lbl)) return 'busy';
		}
		try {
			if (window.sessionStorage) window.sessionStorage.setItem('__agy_auto_reloaded', '1');
		} catch {}
		return 'reload';
	})()`
	raw, err := session.Evaluate(checkExpr, true)
	if err != nil {
		return false
	}
	var verdict string
	if json.Unmarshal(raw, &verdict) != nil {
		return false
	}
	return verdict == "reload"
}

func (d *Daemon) detachTarget(targetID string) {
	d.mu.Lock()
	entry, ok := d.targets[targetID]
	if ok {
		delete(d.targets, targetID)
	}
	d.mu.Unlock()
	if !ok {
		return
	}
	entry.watcher.Close()
	entry.mu.Lock()
	for _, sw := range entry.sideWatchers {
		sw.watcher.Close()
	}
	entry.sideWatchers = map[string]*sideWatcherEntry{}
	entry.mu.Unlock()
	entry.session.Close()
}

func (d *Daemon) getFallbackConversationID() string {
	d.mu.Lock()
	if time.Since(d.fallbackConvAt) < fallbackConvTTL && d.fallbackConvID != "" {
		id := d.fallbackConvID
		d.mu.Unlock()
		return id
	}
	d.mu.Unlock()

	id := transcript.FindLatestTopLevelConversation(d.brainDir, d.summariesDBPath)
	d.mu.Lock()
	d.fallbackConvID = id
	d.fallbackConvAt = time.Now()
	d.mu.Unlock()
	return id
}

func (d *Daemon) getMissingProjectIDs(forceRefresh bool) []string {
	cfg := d.getConfig()
	if !cfg.Features.HideMissingProjects {
		return nil
	}
	sig := transcript.GetDBSignature(d.summariesDBPath)
	d.mu.Lock()
	if !forceRefresh && d.missingProjInited && sig == d.missingProjSig {
		ids := d.missingProjIDs
		d.mu.Unlock()
		return ids
	}
	d.mu.Unlock()

	ids := transcript.FindMissingProjectIDs(d.summariesDBPath)
	d.mu.Lock()
	d.missingProjSig = sig
	d.missingProjIDs = ids
	d.missingProjInited = true
	d.mu.Unlock()
	return ids
}

func (d *Daemon) syncTarget(entry *targetEntry) {
	if !d.isRunning() || !entry.session.IsOpen() {
		return
	}
	entry.mu.Lock()
	if entry.syncing {
		entry.resyncRequested = true
		entry.mu.Unlock()
		return
	}
	entry.syncing = true
	entry.mu.Unlock()

	for {
		d.syncTargetInner(entry)
		entry.mu.Lock()
		if !entry.resyncRequested || !d.isRunning() || !entry.session.IsOpen() {
			entry.syncing = false
			entry.resyncRequested = false
			entry.mu.Unlock()
			return
		}
		entry.resyncRequested = false
		entry.mu.Unlock()
	}
}

func (d *Daemon) syncTargetInner(entry *targetEntry) {
	if !d.isRunning() || !entry.session.IsOpen() {
		return
	}
	raw, err := entry.session.Evaluate("window.__agyComposer?.getHostState() ?? null", true)
	if err != nil {
		return
	}
	if len(raw) == 0 || string(raw) == "null" {
		if _, err := entry.session.Evaluate(d.getInjectionScript(), false); err != nil {
			return
		}
		if d.injectionScript == "" {
			debug.FreeOSMemory()
		}
		raw, err = entry.session.Evaluate("window.__agyComposer?.getHostState() ?? null", true)
		if err != nil || len(raw) == 0 || string(raw) == "null" {
			return
		}
	}

	var hs hostState
	if err := json.Unmarshal(raw, &hs); err != nil {
		return
	}

	convID := hs.ConversationID
	if convID == "" {
		convID = d.getFallbackConversationID()
	}

	entry.mu.Lock()
	entry.conversationID = convID
	wasGen := entry.wasGenerating
	entry.mu.Unlock()

	entry.watcher.SetConversation(convID, hs.ModelLabel, true)
	if hs.AppContext != nil {
		entry.watcher.SetAppContext(hs.AppContext)
	}
	if hs.IsGenerating && !wasGen {
		entry.watcher.MarkGeneratingStart(time.Now().UnixMilli())
	}
	snap := entry.watcher.Refresh()
	if !hs.IsGenerating && wasGen {
		entry.watcher.ClearGeneratingStart()
	}

	// Sync secondary / side chat composers
	activeSide := map[string]hostComposer{}
	for _, c := range hs.Composers {
		if c.Slot != "" && c.Slot != "main" {
			activeSide[c.Slot] = c
		}
	}

	entry.mu.Lock()
	entry.wasGenerating = hs.IsGenerating
	for slot, sw := range entry.sideWatchers {
		if _, ok := activeSide[slot]; !ok {
			sw.watcher.Close()
			delete(entry.sideWatchers, slot)
		}
	}
	entry.mu.Unlock()

	domSideHasParent := ""
	domSideParent := ""
	cfg := d.getConfig()
	for slot, side := range activeSide {
		if convID != "" && (side.HasMessages || side.ConversationID != "" || side.IsGenerating) {
			domSideHasParent = convID
		}
		if side.IsGenerating && convID != "" {
			domSideParent = convID
		}
		entry.mu.Lock()
		sw, ok := entry.sideWatchers[slot]
		if !ok {
			sw = &sideWatcherEntry{slot: slot}
			sw.watcher = transcript.NewWatcher(d.brainDir, d.summariesDBPath, cfg, func(sideSnap transcript.Telemetry) {
				entry.mu.Lock()
				s := sideSnap
				sw.lastSnapshot = &s
				mainSnap := entry.lastSnapshot
				mainGen := entry.wasGenerating
				entry.mu.Unlock()
				if mainSnap != nil {
					d.pushUpdate(entry, *mainSnap, mainGen)
				}
			})
			entry.sideWatchers[slot] = sw
		}
		prevSideGen := sw.wasGenerating
		entry.mu.Unlock()

		sideConvID := side.ConversationID
		if sideConvID == "" && side.HasMessages && convID != "" {
			sideConvID = transcript.FindLatestChildConversation(convID, d.brainDir, d.summariesDBPath, side.HintText)
		}
		sw.watcher.SetConversation(sideConvID, side.ModelLabel, true)
		if side.AppContext != nil {
			sw.watcher.SetAppContext(side.AppContext)
		}
		if side.IsGenerating && !prevSideGen {
			sw.watcher.MarkGeneratingStart(time.Now().UnixMilli())
		}
		sideSnap := sw.watcher.Refresh()
		if !side.IsGenerating && prevSideGen {
			sw.watcher.ClearGeneratingStart()
		}

		entry.mu.Lock()
		sw.conversationID = sideConvID
		sw.wasGenerating = side.IsGenerating
		sCopy := sideSnap
		sw.lastSnapshot = &sCopy
		entry.mu.Unlock()
	}

	hiddenIDs := d.getMissingProjectIDs(false)
	entry.mu.Lock()
	entry.lastHiddenProjectIDs = hiddenIDs
	entry.domSideHasParentID = domSideHasParent
	entry.domSideRunningParentID = domSideParent
	entry.mu.Unlock()

	d.pushUpdate(entry, snap, hs.IsGenerating)
}

type slotPayload struct {
	Telemetry    transcript.Telemetry `json:"telemetry"`
	IsGenerating bool                 `json:"isGenerating"`
}

type uiCompanionConfig struct {
	DayNightMode       string                   `json:"dayNightMode"`
	IdleMinutes        float64                  `json:"idleMinutes"`
	ChatEnabled        bool                     `json:"chatEnabled"`
	ChatIntervalSec    int                      `json:"chatIntervalSec"`
	Language           string                   `json:"language"`
	DecisionEnabled    bool                     `json:"decisionEnabled"`
	DecisionModel      string                   `json:"decisionModel"`
	HasDecisionKey     bool                     `json:"hasDecisionKey"`
	DecisionKeyCount   int                      `json:"decisionKeyCount"`
	Provider           string                   `json:"provider"`
	BaseURL            string                   `json:"baseUrl"`
	Model              string                   `json:"model"`
	HasAPIKey          bool                     `json:"hasApiKey"`
	APIKeyCount        int                      `json:"apiKeyCount"`
	MaskedAPIKeys      []string                 `json:"maskedApiKeys,omitempty"`
	LLMConfigured      bool                     `json:"llmConfigured"`
	DailyMaxRequests   int                      `json:"dailyMaxRequests"`
	DailyMaxVND        float64                  `json:"dailyMaxVnd"`
	SoundEnabled       bool                     `json:"soundEnabled"`
	WeatherMode        string                   `json:"weatherMode"`
	Scale              string                   `json:"scale"`
	CursorWatch        bool                     `json:"cursorWatch"`
	Roster             map[string]bool          `json:"roster,omitempty"`
	HealthBuddyEnabled bool                     `json:"healthBuddyEnabled"`
	HealthIntervalMin  int                      `json:"healthIntervalMin"`
	BudgetExceeded     bool                     `json:"budgetExceeded"`
	Usage              companions.UsageSnapshot `json:"usage"`
}

func (d *Daemon) buildUICompanionConfig(c config.CompanionConfig) uiCompanionConfig {
	apiKeys := companions.ResolveAPIKeys(c.LLM)
	decKeys := companions.ResolveDecisionAPIKeys(c)
	var usage companions.UsageSnapshot
	budgetExceeded := false
	if d.chatter != nil {
		usage = d.chatter.UsageSnapshot(c)
		budgetExceeded = d.chatter.IsBudgetExceeded(c)
	}
	rosterCopy := config.DefaultCompanionRoster()
	for k, v := range c.Roster {
		if _, ok := rosterCopy[k]; ok {
			rosterCopy[k] = v
		}
	}
	return uiCompanionConfig{
		DayNightMode:       c.DayNightMode,
		IdleMinutes:        c.IdleMinutes,
		ChatEnabled:        c.ChatEnabled,
		ChatIntervalSec:    c.ChatIntervalSec,
		Language:           c.Language,
		DecisionEnabled:    c.DecisionEnabled,
		DecisionModel:      c.DecisionModel,
		HasDecisionKey:     len(decKeys) > 0,
		DecisionKeyCount:   len(decKeys),
		Provider:           c.LLM.Provider,
		BaseURL:            c.LLM.BaseURL,
		Model:              c.LLM.Model,
		HasAPIKey:          len(apiKeys) > 0,
		APIKeyCount:        len(apiKeys),
		MaskedAPIKeys:      companions.MaskAPIKeys(apiKeys),
		LLMConfigured:      companions.IsLLMConfigured(c.LLM),
		DailyMaxRequests:   c.DailyMaxRequests,
		DailyMaxVND:        c.DailyMaxVND,
		SoundEnabled:       c.SoundEnabled,
		WeatherMode:        c.WeatherMode,
		Scale:              c.Scale,
		CursorWatch:        c.CursorWatch,
		Roster:             rosterCopy,
		HealthBuddyEnabled: c.HealthBuddyEnabled,
		HealthIntervalMin:  c.HealthIntervalMin,
		BudgetExceeded:     budgetExceeded,
		Usage:              usage,
	}
}

type uiConfigPayload struct {
	Features       config.Features   `json:"features"`
	GlowMode       string            `json:"glowMode"`
	ShowExactOnBar bool              `json:"showExactOnBar"`
	Companions     uiCompanionConfig `json:"companions"`
}

type updatePayload struct {
	Telemetry             transcript.Telemetry             `json:"telemetry"`
	Slots                 map[string]slotPayload           `json:"slots"`
	HiddenProjectIDs      []string                         `json:"hiddenProjectIds"`
	SideHasParentIDs      []string                         `json:"sideHasParentIds"`
	SideRunningParentIDs  []string                         `json:"sideRunningParentIds"`
	SideQuestionsByParent map[string][]SideQuestionSummary `json:"sideQuestionsByParent,omitempty"`
	SwarmByParent         map[string]SwarmSummary          `json:"swarmByParent"`
	TeamworkByParent      map[string]SwarmSummary          `json:"teamworkByParent,omitempty"`
	QuotaGroups           []QuotaGroup                     `json:"quotaGroups,omitempty"`
	Config                uiConfigPayload                  `json:"config"`
	IsGenerating          bool                             `json:"isGenerating"`
}

func (d *Daemon) pushUpdate(entry *targetEntry, snap transcript.Telemetry, isGenerating bool) {
	if !entry.session.IsOpen() {
		return
	}
	cfg := d.getConfig()

	d.mu.Lock()
	rpcSideHas := append([]string(nil), d.lastSidebarActivity.SideHasParentIDs...)
	rpcSideParents := append([]string(nil), d.lastSidebarActivity.SideRunningParentIDs...)
	var sideQuestionsCopy map[string][]SideQuestionSummary
	if d.sidePollDone {
		sideQuestionsCopy = make(map[string][]SideQuestionSummary, len(d.lastSidebarActivity.SideQuestionsByParent))
		for k, v := range d.lastSidebarActivity.SideQuestionsByParent {
			sideQuestionsCopy[k] = append([]SideQuestionSummary(nil), v...)
		}
	}
	swarmCopy := make(map[string]SwarmSummary, len(d.lastSidebarActivity.SwarmByParent))
	for k, v := range d.lastSidebarActivity.SwarmByParent {
		swarmCopy[k] = v
	}
	var teamworkCopy map[string]SwarmSummary
	if len(d.lastSidebarActivity.TeamworkByParent) > 0 {
		teamworkCopy = make(map[string]SwarmSummary, len(d.lastSidebarActivity.TeamworkByParent))
		for k, v := range d.lastSidebarActivity.TeamworkByParent {
			teamworkCopy[k] = v
		}
	}
	var quotasCopy []QuotaGroup
	if cfg.Features.TitlebarQuota && len(d.lastQuotaGroups) > 0 {
		quotasCopy = append([]QuotaGroup(nil), d.lastQuotaGroups...)
	}
	d.mu.Unlock()

	entry.mu.Lock()
	sCopy := snap
	entry.lastSnapshot = &sCopy
	slots := make(map[string]slotPayload, len(entry.sideWatchers))
	for slot, sw := range entry.sideWatchers {
		if sw.lastSnapshot != nil {
			slots[slot] = slotPayload{
				Telemetry:    *sw.lastSnapshot,
				IsGenerating: sw.wasGenerating,
			}
		}
	}
	hidden := entry.lastHiddenProjectIDs
	if hidden == nil {
		hidden = []string{}
	}
	sideHasSet := map[string]struct{}{}
	for _, pid := range rpcSideHas {
		if pid != "" {
			sideHasSet[pid] = struct{}{}
		}
	}
	if entry.domSideHasParentID != "" {
		sideHasSet[entry.domSideHasParentID] = struct{}{}
	}
	sideRunningSet := map[string]struct{}{}
	for _, pid := range rpcSideParents {
		if pid != "" {
			sideRunningSet[pid] = struct{}{}
			sideHasSet[pid] = struct{}{}
		}
	}
	if entry.domSideRunningParentID != "" {
		sideRunningSet[entry.domSideRunningParentID] = struct{}{}
		sideHasSet[entry.domSideRunningParentID] = struct{}{}
	}
	sideHas := make([]string, 0, len(sideHasSet))
	for pid := range sideHasSet {
		sideHas = append(sideHas, pid)
	}
	sort.Strings(sideHas)
	sideRunning := make([]string, 0, len(sideRunningSet))
	for pid := range sideRunningSet {
		sideRunning = append(sideRunning, pid)
	}
	sort.Strings(sideRunning)
	payload := updatePayload{
		Telemetry:            snap,
		Slots:                slots,
		HiddenProjectIDs:     hidden,
		SideHasParentIDs:      sideHas,
		SideRunningParentIDs:  sideRunning,
		SideQuestionsByParent: sideQuestionsCopy,
		SwarmByParent:         swarmCopy,
		TeamworkByParent:      teamworkCopy,
		QuotaGroups:           quotasCopy,
		Config: uiConfigPayload{
			Features:       cfg.Features,
			GlowMode:       cfg.GlowMode,
			ShowExactOnBar: cfg.ShowExactOnBar,
			Companions:     d.buildUICompanionConfig(cfg.Companions),
		},
		IsGenerating: isGenerating,
	}
	rawJSON, err := json.Marshal(payload)
	if err != nil {
		entry.mu.Unlock()
		return
	}
	jsonStr := string(rawJSON)
	if jsonStr == entry.lastSentJSON {
		entry.mu.Unlock()
		return
	}
	entry.lastSentJSON = jsonStr
	entry.mu.Unlock()

	_, _ = entry.session.Evaluate("window.__agyComposer?.update("+jsonStr+")", false)
}

type companionSavePatch struct {
	PixelCompanions    *bool           `json:"pixelCompanions,omitempty"`
	DayNightMode       *string         `json:"dayNightMode,omitempty"`
	IdleMinutes        *float64        `json:"idleMinutes,omitempty"`
	ChatEnabled        *bool           `json:"chatEnabled,omitempty"`
	ChatIntervalSec    *int            `json:"chatIntervalSec,omitempty"`
	Language           *string         `json:"language,omitempty"`
	DecisionEnabled    *bool           `json:"decisionEnabled,omitempty"`
	DecisionModel      *string         `json:"decisionModel,omitempty"`
	DecisionAPIKey     *string         `json:"decisionApiKey,omitempty"`
	ClearDecisionKey   bool            `json:"clearDecisionKey,omitempty"`
	DailyMaxRequests   *int            `json:"dailyMaxRequests,omitempty"`
	DailyMaxVND        *float64        `json:"dailyMaxVnd,omitempty"`
	SoundEnabled       *bool           `json:"soundEnabled,omitempty"`
	WeatherMode        *string         `json:"weatherMode,omitempty"`
	Scale              *string         `json:"scale,omitempty"`
	CursorWatch        *bool           `json:"cursorWatch,omitempty"`
	Roster             map[string]bool `json:"roster,omitempty"`
	HealthBuddyEnabled *bool           `json:"healthBuddyEnabled,omitempty"`
	HealthIntervalMin  *int            `json:"healthIntervalMin,omitempty"`
	LLM                *struct {
		Provider         *string `json:"provider,omitempty"`
		BaseURL          *string `json:"baseUrl,omitempty"`
		Model            *string `json:"model,omitempty"`
		APIKey           *string `json:"apiKey,omitempty"`
		AppendAPIKeys    bool    `json:"appendApiKeys,omitempty"`
		RemoveKeyIndices []int   `json:"removeKeyIndices,omitempty"`
		ClearAPIKey      bool    `json:"clearApiKey,omitempty"`
	} `json:"llm,omitempty"`
}

func (d *Daemon) handleCompanionChat(entry *targetEntry, raw string) {
	if !entry.session.IsOpen() || d.chatter == nil {
		return
	}
	var req companions.ChatRequest
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		return
	}
	cfg := d.getConfig()
	if !cfg.Features.PixelCompanions || (!cfg.Companions.ChatEnabled && !req.Force) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res := d.chatter.Generate(ctx, cfg.Companions, req, req.Force)
	d.pushCompanionUsage(entry, cfg.Companions)
	if len(res.Lines) == 0 || !entry.session.IsOpen() {
		return
	}
	b, err := json.Marshal(res.Lines)
	if err != nil {
		return
	}
	_, _ = entry.session.Evaluate("window.__agyComposer?.pushCompanionChat("+string(b)+")", false)
}

func applyCompanionPatch(cfg config.Config, patch companionSavePatch) config.Config {
	if patch.PixelCompanions != nil {
		cfg.Features.PixelCompanions = *patch.PixelCompanions
	}
	if patch.DayNightMode != nil {
		v := strings.ToLower(strings.TrimSpace(*patch.DayNightMode))
		if v == "auto" || v == "dawn" || v == "day" || v == "dusk" || v == "night" {
			cfg.Companions.DayNightMode = v
		}
	}
	if patch.IdleMinutes != nil && *patch.IdleMinutes >= 0.1 && *patch.IdleMinutes <= 120 {
		cfg.Companions.IdleMinutes = *patch.IdleMinutes
	}
	if patch.ChatEnabled != nil {
		cfg.Companions.ChatEnabled = *patch.ChatEnabled
	}
	if patch.ChatIntervalSec != nil && *patch.ChatIntervalSec >= 15 && *patch.ChatIntervalSec <= 3600 {
		cfg.Companions.ChatIntervalSec = *patch.ChatIntervalSec
	}
	if patch.Language != nil {
		v := strings.ToLower(strings.TrimSpace(*patch.Language))
		if v == "vi" || v == "en" {
			cfg.Companions.Language = v
		}
	}
	if patch.DecisionEnabled != nil {
		cfg.Companions.DecisionEnabled = *patch.DecisionEnabled
	}
	if patch.DecisionModel != nil {
		if m := strings.TrimSpace(*patch.DecisionModel); m != "" {
			cfg.Companions.DecisionModel = m
		} else {
			cfg.Companions.DecisionModel = "gemini-decision-1"
		}
	}
	if patch.ClearDecisionKey {
		cfg.Companions.DecisionAPIKey = ""
	} else if patch.DecisionAPIKey != nil {
		if k := strings.TrimSpace(*patch.DecisionAPIKey); k != "" {
			cfg.Companions.DecisionAPIKey = k
		}
	}
	if patch.LLM != nil {
		if patch.LLM.Provider != nil {
			v := strings.ToLower(strings.TrimSpace(*patch.LLM.Provider))
			if v == "offline" {
				v = ""
			}
			if v == "" || v == "openai" || v == "gemini" {
				cfg.Companions.LLM.Provider = v
			}
		}
		if patch.LLM.BaseURL != nil {
			cfg.Companions.LLM.BaseURL = strings.TrimSpace(*patch.LLM.BaseURL)
		}
		if patch.LLM.Model != nil {
			cfg.Companions.LLM.Model = strings.TrimSpace(*patch.LLM.Model)
		}
		if patch.LLM.ClearAPIKey {
			cfg.Companions.LLM.APIKey = ""
		} else {
			if len(patch.LLM.RemoveKeyIndices) > 0 {
				cfg.Companions.LLM.APIKey = companions.RemoveAPIKeyAt(cfg.Companions.LLM.APIKey, patch.LLM.RemoveKeyIndices)
			}
			if patch.LLM.APIKey != nil {
				if k := strings.TrimSpace(*patch.LLM.APIKey); k != "" {
					if patch.LLM.AppendAPIKeys {
						cfg.Companions.LLM.APIKey = companions.MergeAPIKeys(cfg.Companions.LLM.APIKey, k)
					} else {
						cfg.Companions.LLM.APIKey = k
					}
				}
			}
		}
	}
	if patch.DailyMaxRequests != nil {
		n := *patch.DailyMaxRequests
		if n < 0 {
			n = 0
		} else if n > 100000 {
			n = 100000
		}
		cfg.Companions.DailyMaxRequests = n
	}
	if patch.DailyMaxVND != nil {
		f := *patch.DailyMaxVND
		if f < 0 {
			f = 0
		} else if f > 100000000 {
			f = 100000000
		}
		cfg.Companions.DailyMaxVND = f
	}
	if patch.SoundEnabled != nil {
		cfg.Companions.SoundEnabled = *patch.SoundEnabled
	}
	if patch.WeatherMode != nil {
		v := strings.ToLower(strings.TrimSpace(*patch.WeatherMode))
		if v == "auto" || v == "clear" || v == "rain" || v == "snow" || v == "stars" {
			cfg.Companions.WeatherMode = v
		}
	}
	if patch.Scale != nil {
		v := strings.ToLower(strings.TrimSpace(*patch.Scale))
		if v == "normal" || v == "compact" {
			cfg.Companions.Scale = v
		}
	}
	if patch.CursorWatch != nil {
		cfg.Companions.CursorWatch = *patch.CursorWatch
	}
	if len(patch.Roster) > 0 {
		roster := config.DefaultCompanionRoster()
		for k, v := range cfg.Companions.Roster {
			if _, ok := roster[k]; ok {
				roster[k] = v
			}
		}
		for k, v := range patch.Roster {
			if _, ok := roster[k]; ok {
				roster[k] = v
			}
		}
		cfg.Companions.Roster = roster
	}
	if patch.HealthBuddyEnabled != nil {
		cfg.Companions.HealthBuddyEnabled = *patch.HealthBuddyEnabled
	}
	if patch.HealthIntervalMin != nil && *patch.HealthIntervalMin >= 5 && *patch.HealthIntervalMin <= 180 {
		cfg.Companions.HealthIntervalMin = *patch.HealthIntervalMin
	}
	return cfg
}

func (d *Daemon) handleCompanionTest(entry *targetEntry, rawPatch string) {
	if !entry.session.IsOpen() || d.chatter == nil {
		return
	}
	cfg := d.getConfig()
	if strings.TrimSpace(rawPatch) != "" {
		var patch companionSavePatch
		if err := json.Unmarshal([]byte(rawPatch), &patch); err == nil {
			cfg = applyCompanionPatch(cfg, patch)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res := d.chatter.TestLLM(ctx, cfg.Companions)
	d.pushCompanionUsage(entry, cfg.Companions)
	if !entry.session.IsOpen() {
		return
	}
	status := map[string]any{
		"ok":     res.Err == "",
		"source": res.Source,
		"error":  res.Err,
	}
	if b, err := json.Marshal(status); err == nil {
		_, _ = entry.session.Evaluate("window.__agyComposer?.onCompanionTestResult("+string(b)+")", false)
	}
	if res.Err == "" && len(res.Lines) > 0 {
		if lb, err := json.Marshal(res.Lines); err == nil {
			_, _ = entry.session.Evaluate("window.__agyComposer?.pushCompanionChat("+string(lb)+")", false)
		}
	}
}

func (d *Daemon) handleCompanionDecide(entry *targetEntry, raw string) {
	if !entry.session.IsOpen() || d.chatter == nil {
		return
	}
	cfg := d.getConfig()
	if !cfg.Features.PixelCompanions || !cfg.Companions.DecisionEnabled {
		return
	}
	var req companions.DecisionRequest
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	plan := d.chatter.Decide(ctx, cfg.Companions, req, false)
	d.pushCompanionUsage(entry, cfg.Companions)
	if plan.Err != "" || plan.Source == "skipped" || !entry.session.IsOpen() {
		return
	}
	if b, err := json.Marshal(plan); err == nil {
		_, _ = entry.session.Evaluate("window.__agyComposer?.applyCompanionDecision("+string(b)+")", false)
	}
}

func (d *Daemon) handleCompanionTestDecision(entry *targetEntry, rawPatch string) {
	if !entry.session.IsOpen() || d.chatter == nil {
		return
	}
	cfg := d.getConfig()
	if strings.TrimSpace(rawPatch) != "" {
		var patch companionSavePatch
		if err := json.Unmarshal([]byte(rawPatch), &patch); err == nil {
			cfg = applyCompanionPatch(cfg, patch)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	plan := d.chatter.TestDecision(ctx, cfg.Companions)
	d.pushCompanionUsage(entry, cfg.Companions)
	if !entry.session.IsOpen() {
		return
	}
	status := map[string]any{
		"ok":     plan.Err == "",
		"source": plan.Source,
		"error":  plan.Err,
	}
	if b, err := json.Marshal(status); err == nil {
		_, _ = entry.session.Evaluate("window.__agyComposer?.onCompanionTestResult("+string(b)+")", false)
	}
	if plan.Err == "" {
		if pb, err := json.Marshal(plan); err == nil {
			_, _ = entry.session.Evaluate("window.__agyComposer?.applyCompanionDecision("+string(pb)+")", false)
		}
	}
}

func (d *Daemon) pushCompanionUsage(entry *targetEntry, cfg config.CompanionConfig) {
	if !entry.session.IsOpen() || d.chatter == nil {
		return
	}
	snap := d.chatter.UsageSnapshot(cfg)
	if b, err := json.Marshal(snap); err == nil {
		_, _ = entry.session.Evaluate("window.__agyComposer?.updateCompanionUsage("+string(b)+")", false)
	}
}

func (d *Daemon) handleCompanionResetUsage(entry *targetEntry) {
	if d.chatter == nil {
		return
	}
	d.chatter.ResetUsage()
	cfg := d.getConfig()
	d.mu.Lock()
	entries := make([]*targetEntry, 0, len(d.targets))
	for _, e := range d.targets {
		entries = append(entries, e)
	}
	d.mu.Unlock()
	for _, te := range entries {
		d.pushCompanionUsage(te, cfg.Companions)
	}
}

func (d *Daemon) handleCompanionSave(entry *targetEntry, raw string) {
	var patch companionSavePatch
	if err := json.Unmarshal([]byte(raw), &patch); err != nil {
		return
	}

	d.mu.Lock()
	cfg := applyCompanionPatch(config.Load(d.configDir), patch)

	savedCfg, err := config.Save(cfg, d.configDir)
	if err != nil {
		d.mu.Unlock()
		return
	}
	d.cfg = savedCfg
	if st, statErr := os.Stat(config.Path(d.configDir)); statErr == nil {
		d.configMtimeNs = st.ModTime().UnixNano()
	}
	entries := make([]*targetEntry, 0, len(d.targets))
	for _, e := range d.targets {
		entries = append(entries, e)
	}
	d.mu.Unlock()

	for _, te := range entries {
		te.mu.Lock()
		te.lastSentJSON = ""
		snap := transcript.Telemetry{}
		if te.lastSnapshot != nil {
			snap = *te.lastSnapshot
		}
		wasGen := te.wasGenerating
		te.mu.Unlock()
		d.pushUpdate(te, snap, wasGen)
	}
}

func (d *Daemon) reloadConfigIfChanged() {
	st, err := os.Stat(config.Path(d.configDir))
	if err != nil {
		return
	}
	mtime := st.ModTime().UnixNano()

	d.mu.Lock()
	if mtime == d.configMtimeNs {
		d.mu.Unlock()
		return
	}
	d.configMtimeNs = mtime
	prevFetch := d.needsMainJSFetch(d.cfg)
	newCfg := config.Load(d.configDir)
	d.cfg = newCfg
	nextFetch := d.needsMainJSFetch(newCfg)
	d.missingProjInited = false
	entries := make([]*targetEntry, 0, len(d.targets))
	for _, e := range d.targets {
		entries = append(entries, e)
	}
	d.mu.Unlock()

	for _, entry := range entries {
		entry.watcher.UpdateConfig(newCfg)
		entry.mu.Lock()
		for _, sw := range entry.sideWatchers {
			sw.watcher.UpdateConfig(newCfg)
		}
		entry.lastSentJSON = ""
		entry.mu.Unlock()
		if prevFetch != nextFetch && entry.session.IsOpen() {
			if nextFetch {
				_, _ = entry.session.Send("Fetch.enable", map[string]any{"patterns": fetchMainJSPatterns}, 0)
			} else {
				_, _ = entry.session.Send("Fetch.disable", nil, 0)
			}
		}
	}
}

func (d *Daemon) handleFetchPaused(session cdp.Session, rawParams json.RawMessage) {
	if !session.IsOpen() {
		return
	}
	var params struct {
		RequestID          string `json:"requestId"`
		ResponseStatusCode *int   `json:"responseStatusCode"`
		ResponseHeaders    []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"responseHeaders"`
		Request *struct {
			Headers map[string]string `json:"headers"`
		} `json:"request"`
	}
	if err := json.Unmarshal(rawParams, &params); err != nil || params.RequestID == "" {
		return
	}

	isResponseStage := params.ResponseStatusCode != nil || params.ResponseHeaders != nil
	if !isResponseStage {
		headers := make([]map[string]string, 0)
		if params.Request != nil {
			for name, value := range params.Request.Headers {
				lower := strings.ToLower(name)
				if lower == "if-none-match" || lower == "if-modified-since" {
					continue
				}
				headers = append(headers, map[string]string{"name": name, "value": value})
			}
		}
		if _, err := session.Send("Fetch.continueRequest", map[string]any{
			"requestId": params.RequestID,
			"headers":   headers,
		}, 0); err != nil {
			_, _ = session.Send("Fetch.continueRequest", map[string]any{"requestId": params.RequestID}, 0)
		}
		return
	}

	cfg := d.getConfig()
	if !d.needsMainJSFetch(cfg) {
		_, _ = session.Send("Fetch.continueResponse", map[string]any{"requestId": params.RequestID}, 0)
		return
	}

	// Return large transient main.js buffers straight back to OS after fulfilling
	defer debug.FreeOSMemory()

	bodyRaw, err := session.Send("Fetch.getResponseBody", map[string]any{"requestId": params.RequestID}, 15*time.Second)
	if err == nil {
		var bodyRes struct {
			Body          string `json:"body"`
			Base64Encoded bool   `json:"base64Encoded"`
		}
		if json.Unmarshal(bodyRaw, &bodyRes) == nil {
			rawText := bodyRes.Body
			if bodyRes.Base64Encoded {
				if decoded, derr := base64.StdEncoding.DecodeString(bodyRes.Body); derr == nil {
					rawText = string(decoded)
				}
			}
			bodyRes.Body = ""

			patched, count := PatchMainJSBundle(rawText, PatchOptions{
				PinnedQuota:             cfg.Features.PinnedQuota,
				UnpinnedLimit:           SidebarUnpinnedLimit,
				HideMissingProjects:     cfg.Features.HideMissingProjects,
				StandaloneShowMore:      cfg.Features.StandaloneShowMore,
				InitialHiddenProjectIDs: d.getMissingProjectIDs(true),
			})
			rawText = ""

			if count > 0 {
				respHeaders := make([]map[string]string, 0, len(params.ResponseHeaders))
				for _, h := range params.ResponseHeaders {
					lower := strings.ToLower(h.Name)
					if lower == "content-length" || lower == "content-encoding" {
						continue
					}
					respHeaders = append(respHeaders, map[string]string{"name": h.Name, "value": h.Value})
				}
				code := 200
				if params.ResponseStatusCode != nil && *params.ResponseStatusCode > 0 {
					code = *params.ResponseStatusCode
				}
				b64 := base64.StdEncoding.EncodeToString([]byte(patched))
				patched = ""
				if _, ferr := session.Send("Fetch.fulfillRequest", map[string]any{
					"requestId":       params.RequestID,
					"responseCode":    code,
					"responseHeaders": respHeaders,
					"body":            b64,
				}, 15*time.Second); ferr == nil {
					return
				}
			}
		}
	}

	_, _ = session.Send("Fetch.continueResponse", map[string]any{"requestId": params.RequestID}, 0)
}
