package daemon

import (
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
	"agy-composer/internal/config"
	"agy-composer/internal/injected"
	"agy-composer/internal/transcript"
)

const (
	fallbackConvTTL        = 5 * time.Second
	runningRefreshInterval = 2 * time.Second
)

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
	ConversationID    string                                `json:"conversationId"`
	ModelLabel        string                                `json:"modelLabel"`
	IsGenerating      bool                                  `json:"isGenerating"`
	Mounted           bool                                  `json:"mounted"`
	AppContext        *transcript.AppContextUsage           `json:"appContext,omitempty"`
	AppContexts       map[string]transcript.AppContextUsage `json:"appContexts,omitempty"`
	Composers         []hostComposer                        `json:"composers"`
	SidebarIDs        []string                              `json:"sidebarIds"`
	RunningSidebarIDs []string                              `json:"runningSidebarIds"`
}

type sideWatcherEntry struct {
	slot           string
	watcher        *transcript.Watcher
	conversationID string
	wasGenerating  bool
	lastSnapshot   *transcript.Telemetry
}

type targetEntry struct {
	mu                   sync.Mutex
	id                   string
	session              cdp.Session
	watcher              *transcript.Watcher
	sideWatchers         map[string]*sideWatcherEntry
	conversationID       string
	wasGenerating        bool
	lastSidebarIDs       []string
	runningSidebarIDs    map[string]struct{}
	runningStopCh        chan struct{}
	lastSidebarMap         map[string]transcript.SidebarSummary
	lastHiddenProjectIDs   []string
	domSideRunningParentID string
	lastSentJSON           string
	lastSnapshot         *transcript.Telemetry
	syncing              bool
	resyncRequested      bool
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
	missingProjSig           string
	missingProjIDs           []string
	missingProjInited        bool
	lastSideRunningParentIDs []string
	sidePollAt               time.Time
	sidebarCache             *transcript.SidebarSummaryCache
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
	script := opts.InjectionScript
	if script == "" {
		script = injected.BuildInjectionScript()
	}

	cfg := config.Load(cfgDir)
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
		injectionScript: script,
		cfg:             cfg,
		targets:         map[string]*targetEntry{},
		attaching:       map[string]struct{}{},
		sidebarCache: transcript.NewSidebarSummaryCache(
			brainDir,
			cfg,
			filepath.Join(cfgDir, "sidebar-cache.json"),
			500,
		),
	}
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
			d.stopRunningTimer(e)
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
	d.sidebarCache.Close()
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

func (d *Daemon) pollRunningSideChats() {
	if d.lsAddr == "" {
		return
	}
	d.mu.Lock()
	if !d.running || len(d.targets) == 0 {
		d.mu.Unlock()
		return
	}
	// Adaptive LS poll interval: 2s when a side chat is open or running; 15s when idle
	hasActiveOrOpenSide := len(d.lastSideRunningParentIDs) > 0
	entries := make([]*targetEntry, 0, len(d.targets))
	for _, e := range d.targets {
		entries = append(entries, e)
		if !hasActiveOrOpenSide {
			e.mu.Lock()
			if len(e.sideWatchers) > 0 || e.domSideRunningParentID != "" {
				hasActiveOrOpenSide = true
			}
			e.mu.Unlock()
		}
	}
	interval := 15 * time.Second
	if hasActiveOrOpenSide {
		interval = 2 * time.Second
	}
	now := time.Now()
	if !d.sidePollAt.IsZero() && now.Sub(d.sidePollAt) < interval {
		d.mu.Unlock()
		return
	}
	d.sidePollAt = now
	d.mu.Unlock()

	next := QueryRunningSideParentIDs(d.lsAddr, d.lsCSRF, d.summariesDBPath)
	d.mu.Lock()
	changed := !strSlicesEqual(d.lastSideRunningParentIDs, next)
	if changed {
		d.lastSideRunningParentIDs = next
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
		id:                target.ID,
		session:           session,
		sideWatchers:      map[string]*sideWatcherEntry{},
		runningSidebarIDs: map[string]struct{}{},
		lastSidebarMap:    map[string]transcript.SidebarSummary{},
	}

	entry.watcher = transcript.NewWatcher(d.brainDir, d.summariesDBPath, d.getConfig(), func(snap transcript.Telemetry) {
		entry.mu.Lock()
		convID := entry.conversationID
		wasGen := entry.wasGenerating
		if convID != "" {
			d.sidebarCache.SetFromTelemetry(convID, snap)
			if d.getConfig().Features.Sidebar && containsStr(entry.lastSidebarIDs, convID) && (snap.HasData || snap.CompactionCount > 0) {
				nextMap := make(map[string]transcript.SidebarSummary, len(entry.lastSidebarMap)+1)
				for k, v := range entry.lastSidebarMap {
					nextMap[k] = v
				}
				nextMap[convID] = transcript.SidebarSummary{
					Percent:         round1(snap.Percent),
					Level:           snap.Level,
					CompactionCount: snap.CompactionCount,
				}
				entry.lastSidebarMap = nextMap
			}
		}
		entry.mu.Unlock()
		d.pushUpdate(entry, snap, wasGen)
	})

	session.OnEvent("Fetch.requestPaused", func(params json.RawMessage) {
		go d.handleFetchPaused(session, params)
	})

	session.OnEvent("Runtime.bindingCalled", func(params json.RawMessage) {
		var p struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(params, &p) == nil && p.Name == "__agyNotify" && d.isRunning() && session.IsOpen() {
			go d.syncTarget(entry)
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
			if _, err := session.Evaluate(d.injectionScript, false); err == nil {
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

	if _, err := session.Evaluate(d.injectionScript, false); err != nil {
		d.detachTarget(target.ID)
		return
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
	d.stopRunningTimer(entry)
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
		if _, err := entry.session.Evaluate(d.injectionScript, false); err != nil {
			return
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
	} else if ac, ok := hs.AppContexts[convID]; ok {
		entry.watcher.SetAppContext(&ac)
	}
	if hs.IsGenerating && !wasGen {
		entry.watcher.MarkGeneratingStart(time.Now().UnixMilli())
	}
	snap := entry.watcher.Refresh()
	if convID != "" {
		d.sidebarCache.SetFromTelemetry(convID, snap)
	}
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

	domSideParent := ""
	cfg := d.getConfig()
	for slot, side := range activeSide {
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
				if sw.conversationID != "" {
					d.sidebarCache.SetFromTelemetry(sw.conversationID, sideSnap)
				}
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
		} else if ac, ok := hs.AppContexts[sideConvID]; ok {
			sw.watcher.SetAppContext(&ac)
		}
		if side.IsGenerating && !prevSideGen {
			sw.watcher.MarkGeneratingStart(time.Now().UnixMilli())
		}
		sideSnap := sw.watcher.Refresh()
		if sideConvID != "" {
			d.sidebarCache.SetFromTelemetry(sideConvID, sideSnap)
		}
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

	// Only refresh unseen sidebar IDs, background running sessions, or just-finished sessions
	nextRunning := make(map[string]struct{}, len(hs.RunningSidebarIDs))
	for _, id := range hs.RunningSidebarIDs {
		if id != "" {
			nextRunning[id] = struct{}{}
		}
	}
	refreshIDs := map[string]struct{}{}
	for id := range nextRunning {
		if id != convID {
			refreshIDs[id] = struct{}{}
		}
	}
	entry.mu.Lock()
	for prevID := range entry.runningSidebarIDs {
		if _, still := nextRunning[prevID]; !still && prevID != convID {
			refreshIDs[prevID] = struct{}{}
		}
	}
	entry.lastSidebarIDs = hs.SidebarIDs
	entry.runningSidebarIDs = nextRunning
	entry.mu.Unlock()

	d.updateRunningTimer(entry)

	sidebarMap := map[string]transcript.SidebarSummary{}
	if cfg.Features.Sidebar && len(hs.SidebarIDs) > 0 {
		sidebarMap = d.sidebarCache.GetSummariesWithApp(hs.SidebarIDs, refreshIDs, hs.AppContexts)
		if convID != "" && containsStr(hs.SidebarIDs, convID) && (snap.HasData || snap.CompactionCount > 0) {
			sidebarMap[convID] = transcript.SidebarSummary{
				Percent:         round1(snap.Percent),
				Level:           snap.Level,
				CompactionCount: snap.CompactionCount,
			}
		}
	}

	hiddenIDs := d.getMissingProjectIDs(false)
	entry.mu.Lock()
	entry.lastSidebarMap = sidebarMap
	entry.lastHiddenProjectIDs = hiddenIDs
	entry.domSideRunningParentID = domSideParent
	entry.mu.Unlock()

	d.pushUpdate(entry, snap, hs.IsGenerating)
}

func (d *Daemon) updateRunningTimer(entry *targetEntry) {
	entry.mu.Lock()
	hasBg := false
	for id := range entry.runningSidebarIDs {
		if id != entry.conversationID {
			hasBg = true
			break
		}
	}
	if hasBg && entry.runningStopCh == nil {
		stopCh := make(chan struct{})
		entry.runningStopCh = stopCh
		entry.mu.Unlock()
		go func() {
			ticker := time.NewTicker(runningRefreshInterval)
			defer ticker.Stop()
			for {
				select {
				case <-stopCh:
					return
				case <-ticker.C:
					if !d.isRunning() || !entry.session.IsOpen() {
						return
					}
					entry.mu.Lock()
					bgIDs := map[string]struct{}{}
					for id := range entry.runningSidebarIDs {
						if id != entry.conversationID {
							bgIDs[id] = struct{}{}
						}
					}
					sbIDs := append([]string(nil), entry.lastSidebarIDs...)
					mainSnap := entry.lastSnapshot
					mainGen := entry.wasGenerating
					entry.mu.Unlock()

					if len(bgIDs) == 0 {
						d.stopRunningTimer(entry)
						return
					}
					if d.getConfig().Features.Sidebar && len(sbIDs) > 0 {
						updated := d.sidebarCache.GetSummaries(sbIDs, bgIDs)
						entry.mu.Lock()
						entry.lastSidebarMap = updated
						entry.mu.Unlock()
						if mainSnap != nil {
							d.pushUpdate(entry, *mainSnap, mainGen)
						}
					}
				}
			}
		}()
		return
	}
	if !hasBg && entry.runningStopCh != nil {
		close(entry.runningStopCh)
		entry.runningStopCh = nil
	}
	entry.mu.Unlock()
}

func (d *Daemon) stopRunningTimer(entry *targetEntry) {
	entry.mu.Lock()
	if entry.runningStopCh != nil {
		close(entry.runningStopCh)
		entry.runningStopCh = nil
	}
	entry.mu.Unlock()
}

type slotPayload struct {
	Telemetry    transcript.Telemetry `json:"telemetry"`
	IsGenerating bool                 `json:"isGenerating"`
}

type uiConfigPayload struct {
	Features       config.Features `json:"features"`
	GlowMode       string          `json:"glowMode"`
	ShowExactOnBar bool            `json:"showExactOnBar"`
}

type updatePayload struct {
	Telemetry            transcript.Telemetry                 `json:"telemetry"`
	Slots                map[string]slotPayload               `json:"slots"`
	Sidebar              map[string]transcript.SidebarSummary `json:"sidebar"`
	HiddenProjectIDs     []string                             `json:"hiddenProjectIds"`
	SideRunningParentIDs []string                             `json:"sideRunningParentIds"`
	Config               uiConfigPayload                      `json:"config"`
	IsGenerating         bool                                 `json:"isGenerating"`
}

func (d *Daemon) pushUpdate(entry *targetEntry, snap transcript.Telemetry, isGenerating bool) {
	if !entry.session.IsOpen() {
		return
	}
	cfg := d.getConfig()

	d.mu.Lock()
	rpcSideParents := append([]string(nil), d.lastSideRunningParentIDs...)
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
	sb := entry.lastSidebarMap
	if sb == nil {
		sb = map[string]transcript.SidebarSummary{}
	}
	hidden := entry.lastHiddenProjectIDs
	if hidden == nil {
		hidden = []string{}
	}
	sideRunningSet := map[string]struct{}{}
	for _, pid := range rpcSideParents {
		if pid != "" {
			sideRunningSet[pid] = struct{}{}
		}
	}
	if entry.domSideRunningParentID != "" {
		sideRunningSet[entry.domSideRunningParentID] = struct{}{}
	}
	sideRunning := make([]string, 0, len(sideRunningSet))
	for pid := range sideRunningSet {
		sideRunning = append(sideRunning, pid)
	}
	sort.Strings(sideRunning)
	payload := updatePayload{
		Telemetry:            snap,
		Slots:                slots,
		Sidebar:              sb,
		HiddenProjectIDs:     hidden,
		SideRunningParentIDs: sideRunning,
		Config: uiConfigPayload{
			Features:       cfg.Features,
			GlowMode:       cfg.GlowMode,
			ShowExactOnBar: cfg.ShowExactOnBar,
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

	d.sidebarCache.UpdateConfig(newCfg)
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

func containsStr(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10.0
}
