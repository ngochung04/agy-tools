package daemon

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"agy-composer/internal/cdp"
	"agy-composer/internal/config"
)

func TestPatchMainJSBundleAllThreePatches(t *testing.T) {
	src := `function uSc(a){var {onlyShowFirstFewConvos:n}=a,J=[],W=!1,R=a.r,Q=!0,U=a.u,ba=!1;` +
		`L=R.pinnedIds.length+R.items.length;L=Math.max(0,5-R.pinnedIds.length);P=Q?R.items.slice(0,L):R.items;` +
		`if(U.id==="standalone")ba||(U.items.length===0&&U.emptyLabel?J.push({type:"empty-placeholder"}):` +
		`U.items.forEach(da=>{J.push({type:"row",id:da.cascadeId,cascadeId:da.cascadeId,isIndented:!1,groupId:U.id})}));` +
		`if(W)for(;J.length>0&&J[J.length-1].type==="spacer";)J.pop();return J}`

	patched, count := PatchMainJSBundle(src, PatchOptions{
		PinnedQuota:             true,
		UnpinnedLimit:           6,
		HideMissingProjects:     true,
		StandaloneShowMore:      true,
		InitialHiddenProjectIDs: []string{"file:///deleted/chrome-toolkit"},
	})
	if count != 3 {
		t.Fatalf("expected 3 patches applied, got %d", count)
	}
	if !strings.Contains(patched, `L=R.pinnedIds.length+R.items.length;L=6;P=Q?`) {
		t.Fatalf("pinned quota patch missing: %s", patched)
	}
	if !strings.Contains(patched, `show-more-${U.id}`) || !strings.Contains(patched, `_s.forEach(da=>`) {
		t.Fatalf("standalone show-more patch missing: %s", patched)
	}
	if !strings.Contains(patched, `window.__agyFilterSidebarItems(J)`) || !strings.Contains(patched, `file:///deleted/chrome-toolkit`) {
		t.Fatalf("sidebar filter hook missing: %s", patched)
	}
}

type mockSession struct {
	mu        sync.Mutex
	open      bool
	hostState any
	sent      []string
	evals     []string
	updates   []updatePayload
	destroyed bool
	listeners map[string][]func(json.RawMessage)
	onClose   []func()
	sendHook  func(method string, params any) (json.RawMessage, error)
}

func newMockSession(hs any) *mockSession {
	return &mockSession{
		hostState: hs,
		listeners: map[string][]func(json.RawMessage){},
	}
}

func (m *mockSession) Connect(_ string) error {
	m.mu.Lock()
	m.open = true
	m.mu.Unlock()
	return nil
}

func (m *mockSession) IsOpen() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.open
}

func (m *mockSession) Send(method string, params any, _ time.Duration) (json.RawMessage, error) {
	m.mu.Lock()
	m.sent = append(m.sent, method)
	hook := m.sendHook
	m.mu.Unlock()
	if hook != nil {
		return hook(method, params)
	}
	return json.RawMessage(`{}`), nil
}

func (m *mockSession) Evaluate(expr string, _ bool) (json.RawMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.evals = append(m.evals, expr)
	if strings.Contains(expr, "getHostState") {
		b, _ := json.Marshal(m.hostState)
		return b, nil
	}
	if strings.Contains(expr, ".update(") {
		start := strings.Index(expr, ".update(") + len(".update(")
		end := strings.LastIndex(expr, ")")
		if end > start {
			var up updatePayload
			if json.Unmarshal([]byte(expr[start:end]), &up) == nil {
				m.updates = append(m.updates, up)
			}
		}
		return json.RawMessage(`true`), nil
	}
	if strings.Contains(expr, ".destroy()") {
		m.destroyed = true
	}
	return json.RawMessage(`true`), nil
}

func (m *mockSession) OnEvent(method string, handler func(json.RawMessage)) {
	m.mu.Lock()
	m.listeners[method] = append(m.listeners[method], handler)
	m.mu.Unlock()
}

func (m *mockSession) OnClose(handler func()) {
	m.mu.Lock()
	m.onClose = append(m.onClose, handler)
	m.mu.Unlock()
}

func (m *mockSession) Close() {
	m.mu.Lock()
	m.open = false
	cbs := append([]func(){}, m.onClose...)
	m.mu.Unlock()
	for _, fn := range cbs {
		fn()
	}
}

func (m *mockSession) emit(method string, payload any) {
	b, _ := json.Marshal(payload)
	m.mu.Lock()
	hs := append([]func(json.RawMessage){}, m.listeners[method]...)
	m.mu.Unlock()
	for _, fn := range hs {
		fn(b)
	}
}

func seedTranscript(t *testing.T, brainDir, convID string, tokens int) {
	t.Helper()
	dir := filepath.Join(brainDir, convID, ".system_generated", "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-04T04:00:10Z","model":"gemini-4-neon-high","input_tokens":` +
		jsonNumber(tokens) + `,"output_tokens":100}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "transcript.jsonl"), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
}

func jsonNumber(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestDaemonEventDrivenBindingAndFetchPatch(t *testing.T) {
	root := t.TempDir()
	brainDir := filepath.Join(root, "brain")
	cfgDir := filepath.Join(root, "cfg")
	convA := "11111111-1111-1111-1111-111111111111"
	convB := "22222222-2222-2222-2222-222222222222"
	seedTranscript(t, brainDir, convA, 120_000)
	seedTranscript(t, brainDir, convB, 340_000)

	hs := &hostState{
		ConversationID: convA,
		ModelLabel:     "Gemini 4 Neon High",
		Mounted:        true,
	}

	var sess *mockSession
	fulfilledBody := make(chan string, 1)
	d := New(Options{
		ConfigDir:       cfgDir,
		BrainDir:        brainDir,
		SummariesDBPath: filepath.Join(root, "missing.db"),
		PollInterval:    time.Hour,
		SyncInterval:    time.Hour,
		DiscoverTargets: func(_ string, _ int, _ time.Duration) ([]cdp.Target, error) {
			return []cdp.Target{{ID: "t1", Type: "page", URL: "https://127.0.0.1:34111/c/" + convA, WebSocketDebuggerURL: "ws://127.0.0.1:9229/1"}}, nil
		},
		CreateSession: func(_ cdp.Target) cdp.Session {
			sess = newMockSession(hs)
			sess.sendHook = func(method string, params any) (json.RawMessage, error) {
				if method == "Fetch.getResponseBody" {
					sample := `L=Math.max(0,5-R.pinnedIds.length);`
					b, _ := json.Marshal(map[string]any{
						"body":          base64.StdEncoding.EncodeToString([]byte(sample)),
						"base64Encoded": true,
					})
					return b, nil
				}
				if method == "Fetch.fulfillRequest" {
					if m, ok := params.(map[string]any); ok {
						if b64, ok := m["body"].(string); ok {
							dec, _ := base64.StdEncoding.DecodeString(b64)
							fulfilledBody <- string(dec)
						}
					}
				}
				return json.RawMessage(`{}`), nil
			}
			return sess
		},
		InjectionScript: "/* mock */",
	})

	d.Start()
	defer d.Stop()

	sess.mu.Lock()
	if len(sess.updates) == 0 || sess.updates[len(sess.updates)-1].Telemetry.CurrentContext != 120_000 {
		t.Fatalf("unexpected initial updates: %+v", sess.updates)
	}
	sess.mu.Unlock()

	// Switch conversation and trigger __agyNotify event
	sess.mu.Lock()
	hs.ConversationID = convB
	sess.mu.Unlock()
	sess.emit("Runtime.bindingCalled", map[string]string{"name": "__agyNotify"})

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		sess.mu.Lock()
		last := sess.updates[len(sess.updates)-1].Telemetry.CurrentContext
		sess.mu.Unlock()
		if last == 340_000 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	sess.mu.Lock()
	if sess.updates[len(sess.updates)-1].Telemetry.CurrentContext != 340_000 {
		t.Fatalf("event-driven switch did not update to 340000: %+v", sess.updates[len(sess.updates)-1].Telemetry)
	}
	sess.mu.Unlock()

	// Verify Fetch.requestPaused response patching
	code := 200
	sess.emit("Fetch.requestPaused", map[string]any{
		"requestId":          "r1",
		"responseStatusCode": code,
		"responseHeaders": []map[string]string{
			{"name": "content-type", "value": "text/javascript"},
			{"name": "content-encoding", "value": "gzip"},
		},
	})
	select {
	case got := <-fulfilledBody:
		if !strings.Contains(got, "L=6;") || !strings.Contains(got, "__agyMainPatched=true") {
			t.Fatalf("expected patched L=6; + __agyMainPatched, got %q", got)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for Fetch.fulfillRequest")
	}
}

func TestAutoReloadTriggeredOnceWhenUnpatchedAndIdle(t *testing.T) {
	root := t.TempDir()
	reloaded := make(chan bool, 1)
	var sess *mockSession
	d := New(Options{
		ConfigDir:       filepath.Join(root, "cfg"),
		BrainDir:        filepath.Join(root, "brain"),
		SummariesDBPath: filepath.Join(root, "missing.db"),
		PollInterval:    time.Hour,
		SyncInterval:    time.Hour,
		DiscoverTargets: func(_ string, _ int, _ time.Duration) ([]cdp.Target, error) {
			return []cdp.Target{{ID: "t1", Type: "page", URL: "https://127.0.0.1:34111/c/1", WebSocketDebuggerURL: "ws://127.0.0.1:9229/1"}}, nil
		},
		CreateSession: func(_ cdp.Target) cdp.Session {
			sess = newMockSession(&hostState{Mounted: true})
			sess.sendHook = func(method string, _ any) (json.RawMessage, error) {
				if method == "Page.reload" {
					reloaded <- true
				}
				return json.RawMessage(`{}`), nil
			}
			// Simulate unpatched idle page verdict
			return &reloadVerdictSession{mockSession: sess, verdict: `"reload"`}
		},
		InjectionScript: "/* mock */",
	})
	d.Start()
	defer d.Stop()

	select {
	case <-reloaded:
	case <-time.After(time.Second):
		t.Fatal("expected Page.reload when page is unpatched and idle")
	}
}

type reloadVerdictSession struct {
	*mockSession
	verdict string
}

func (r *reloadVerdictSession) Evaluate(expr string, returnByValue bool) (json.RawMessage, error) {
	if strings.Contains(expr, "__agy_auto_reloaded") {
		return json.RawMessage(r.verdict), nil
	}
	return r.mockSession.Evaluate(expr, returnByValue)
}

func TestParseRunningSideParentIDs(t *testing.T) {
	raw := []byte(`{
		"trajectorySummaries": {
			"parent-1": {
				"status": "CASCADE_RUN_STATUS_IDLE",
				"trajectoryType": "CORTEX_TRAJECTORY_TYPE_CASCADE",
				"annotations": { "sideQuestionCascadeIds": ["side-run", "side-idle"] }
			},
			"parent-2": {
				"status": "CASCADE_RUN_STATUS_RUNNING",
				"trajectoryType": "CORTEX_TRAJECTORY_TYPE_CASCADE",
				"annotations": { "sideQuestionCascadeIds": ["side-busy"] }
			},
			"side-run": {
				"status": "CASCADE_RUN_STATUS_RUNNING",
				"trajectoryType": "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION"
			},
			"side-idle": {
				"status": "CASCADE_RUN_STATUS_IDLE",
				"trajectoryType": "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION"
			},
			"side-busy": {
				"status": "CASCADE_RUN_STATUS_BUSY",
				"trajectoryType": "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION"
			}
		}
	}`)
	got := parseRunningSideParentIDs(raw, "")
	if len(got) != 2 || got[0] != "parent-1" || got[1] != "parent-2" {
		t.Fatalf("expected [parent-1 parent-2], got %v", got)
	}
}

func TestParseSidebarActivitySideAndSwarm(t *testing.T) {
	raw := []byte(`{
		"trajectorySummaries": {
			"p-side-idle": {
				"status": "CASCADE_RUN_STATUS_IDLE",
				"annotations": { "sideQuestionCascadeIds": ["sq-idle", "sq-newer"] }
			},
			"sq-idle": {
				"summary": "Explain store subscribe",
				"stepCount": 4,
				"lastModifiedTime": "2026-12-10T02:00:00Z",
				"status": "CASCADE_RUN_STATUS_IDLE",
				"trajectoryType": "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION"
			},
			"sq-newer": {
				"summary": "Check notification API",
				"stepCount": 6,
				"lastModifiedTime": "2026-12-10T03:00:00Z",
				"status": "CASCADE_RUN_STATUS_IDLE",
				"trajectoryType": "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION"
			},
			"p-swarm-run": {
				"status": "CASCADE_RUN_STATUS_IDLE"
			},
			"w-1": {
				"status": "CASCADE_RUN_STATUS_RUNNING",
				"trajectoryMetadata": {
					"parentConversationId": "p-swarm-run",
					"rootConversationId": "p-swarm-run",
					"subagentSpec": { "typeName": "worker", "role": "Swarm Worker (be-worker)" }
				}
			},
			"w-2": {
				"status": "CASCADE_RUN_STATUS_IDLE",
				"notFullyIdle": true,
				"trajectoryMetadata": {
					"parentConversationId": "w-1",
					"rootConversationId": "p-swarm-run",
					"subagentSpec": { "typeName": "worker", "role": "Swarm Worker (helper)" }
				}
			},
			"w-3": {
				"status": "CASCADE_RUN_STATUS_IDLE",
				"killed": true,
				"trajectoryMetadata": {
					"parentConversationId": "p-swarm-run",
					"rootConversationId": "p-swarm-run",
					"subagentSpec": { "typeName": "worker", "role": "Swarm Worker (done)" }
				}
			},
			"p-swarm-idle": {
				"status": "CASCADE_RUN_STATUS_IDLE"
			},
			"w-idle": {
				"status": "CASCADE_RUN_STATUS_IDLE",
				"killed": true,
				"trajectoryMetadata": {
					"parentConversationId": "p-swarm-idle",
					"subagentSpec": { "typeName": "worker", "role": "Swarm Worker (verifier)" }
				}
			},
			"p-regular-sub": {
				"status": "CASCADE_RUN_STATUS_IDLE"
			},
			"sub-research": {
				"status": "CASCADE_RUN_STATUS_RUNNING",
				"trajectoryMetadata": {
					"parentConversationId": "p-regular-sub",
					"subagentSpec": { "typeName": "research", "role": "Codebase Researcher" }
				}
			},
			"p-teamwork-run": {
				"status": "CASCADE_RUN_STATUS_IDLE"
			},
			"tw-1": {
				"status": "CASCADE_RUN_STATUS_RUNNING",
				"trajectoryMetadata": {
					"rootConversationId": "p-teamwork-run",
					"subagentSpec": { "typeName": "teamwork_preview_reviewer", "role": "Code Reviewer 1" }
				}
			},
			"tw-2": {
				"status": "CASCADE_RUN_STATUS_IDLE",
				"trajectoryMetadata": {
					"rootConversationId": "p-teamwork-run",
					"subagentSpec": { "typeName": "teamwork_worker", "role": "Implementation Worker" }
				}
			}
		}
	}`)
	act := parseSidebarActivity(raw, "")
	if len(act.SideHasParentIDs) != 1 || act.SideHasParentIDs[0] != "p-side-idle" {
		t.Fatalf("expected sideHas [p-side-idle], got %v", act.SideHasParentIDs)
	}
	if len(act.SideRunningParentIDs) != 0 {
		t.Fatalf("expected no running side chats, got %v", act.SideRunningParentIDs)
	}
	sqList := act.SideQuestionsByParent["p-side-idle"]
	if len(sqList) != 2 {
		t.Fatalf("expected 2 side question summaries for p-side-idle, got %+v", sqList)
	}
	if sqList[0].ID != "sq-newer" || sqList[0].Summary != "Check notification API" || sqList[0].StepCount != 6 || sqList[0].Running {
		t.Fatalf("expected newest side question first, got %+v", sqList[0])
	}
	if sqList[1].ID != "sq-idle" || sqList[1].Summary != "Explain store subscribe" || sqList[1].StepCount != 4 {
		t.Fatalf("expected older side question second, got %+v", sqList[1])
	}
	actCopy := act
	actCopy.SideQuestionsByParent = map[string][]SideQuestionSummary{
		"p-side-idle": {
			{ID: "sq-newer", Summary: "Check notification API", StepCount: 7, LastModifiedTime: "2026-12-10T03:00:00Z"},
			sqList[1],
		},
	}
	if sidebarActivityEqual(act, actCopy) {
		t.Fatalf("expected sidebarActivityEqual to detect stepCount change in SideQuestionsByParent")
	}
	if got := act.SwarmByParent["p-swarm-run"]; got != (SwarmSummary{Total: 3, Running: 2}) {
		t.Fatalf("expected p-swarm-run {3 2}, got %+v", got)
	}
	if got := act.SwarmByParent["p-swarm-idle"]; got != (SwarmSummary{Total: 1, Running: 0}) {
		t.Fatalf("expected p-swarm-idle {1 0}, got %+v", got)
	}
	if _, exists := act.SwarmByParent["p-regular-sub"]; exists {
		t.Fatalf("regular research subagent should not appear in SwarmByParent: %+v", act.SwarmByParent)
	}
	if _, exists := act.SwarmByParent["p-teamwork-run"]; exists {
		t.Fatalf("teamwork agents should be separated into TeamworkByParent, not SwarmByParent: %+v", act.SwarmByParent)
	}
	if got := act.TeamworkByParent["p-teamwork-run"]; got != (SwarmSummary{Total: 2, Running: 1}) {
		t.Fatalf("expected p-teamwork-run {2 1}, got %+v", got)
	}
}

func TestParseQuotaGroups(t *testing.T) {
	raw := []byte(`{
		"response": {
			"groups": [
				{
					"displayName": "Gemini Models",
					"description": "Models within this group: Gemini 4 Neon, Gemini 4 Hydrogen",
					"buckets": [
						{ "window": "weekly", "remainingFraction": 0.802, "resetTime": "2026-12-13T03:00:18Z" },
						{ "window": "5h", "remainingFraction": 0.86, "resetTime": "2026-12-08T06:04:38Z" }
					]
				}
			]
		}
	}`)
	groups, ok := parseQuotaGroups(raw)
	if !ok || len(groups) != 1 || len(groups[0].Buckets) != 2 {
		t.Fatalf("expected 1 group with 2 buckets, got ok=%v groups=%+v", ok, groups)
	}
	if groups[0].Buckets[0].Window != "weekly" || *groups[0].Buckets[0].RemainingFraction != 0.802 {
		t.Fatalf("unexpected weekly bucket: %+v", groups[0].Buckets[0])
	}
	if groups[0].Buckets[1].Window != "5h" || *groups[0].Buckets[1].RemainingFraction != 0.86 {
		t.Fatalf("unexpected 5h bucket: %+v", groups[0].Buckets[1])
	}
	if _, ok := parseQuotaGroups([]byte(`not json`)); ok {
		t.Fatalf("expected invalid json to return ok=false")
	}
}

func TestCompanionBindingRoutesSaveChatAndTestWithoutLeakingAPIKey(t *testing.T) {
	root := t.TempDir()
	brainDir := filepath.Join(root, "brain")
	cfgDir := filepath.Join(root, "cfg")
	convA := "11111111-1111-1111-1111-111111111111"
	seedTranscript(t, brainDir, convA, 120_000)

	hs := &hostState{
		ConversationID: convA,
		ModelLabel:     "Gemini 4 Neon High",
		Mounted:        true,
	}

	var sess *mockSession
	d := New(Options{
		ConfigDir:       cfgDir,
		BrainDir:        brainDir,
		SummariesDBPath: filepath.Join(root, "missing.db"),
		PollInterval:    time.Hour,
		SyncInterval:    time.Hour,
		DiscoverTargets: func(_ string, _ int, _ time.Duration) ([]cdp.Target, error) {
			return []cdp.Target{{ID: "t1", Type: "page", URL: "https://127.0.0.1:34111/c/" + convA, WebSocketDebuggerURL: "ws://127.0.0.1:9229/1"}}, nil
		},
		CreateSession: func(_ cdp.Target) cdp.Session {
			sess = newMockSession(hs)
			return sess
		},
		InjectionScript: "/* mock */",
	})

	d.Start()
	defer d.Stop()

	evalCount := func() int {
		sess.mu.Lock()
		defer sess.mu.Unlock()
		return len(sess.evals)
	}
	waitEvalSince := func(since int, substr string) bool {
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			sess.mu.Lock()
			for i := since; i < len(sess.evals); i++ {
				if strings.Contains(sess.evals[i], substr) {
					sess.mu.Unlock()
					return true
				}
			}
			sess.mu.Unlock()
			time.Sleep(15 * time.Millisecond)
		}
		return false
	}

	// 1. Save companion settings including an API key via __agyNotify
	c1 := evalCount()
	save1 := `companions:save:{"pixelCompanions":true,"dayNightMode":"day","idleMinutes":5,"chatEnabled":true,"chatIntervalSec":60,"language":"en","llm":{"provider":"openai","baseUrl":"http://127.0.0.1:11434/v1","model":"qwen2.5:1.5b","apiKey":"secret-123"}}`
	sess.emit("Runtime.bindingCalled", map[string]string{"name": "__agyNotify", "payload": save1})

	if !waitEvalSince(c1, `"hasApiKey":true`) {
		t.Fatalf("expected sanitized updatePayload with hasApiKey:true")
	}

	saved := config.Load(cfgDir)
	if saved.Companions.LLM.APIKey != "secret-123" || saved.Companions.DayNightMode != "day" || saved.Companions.Language != "en" {
		t.Fatalf("saved config mismatch: %+v", saved.Companions)
	}

	// Verify API key NEVER appeared in any browser Evaluate call
	sess.mu.Lock()
	for _, ex := range sess.evals {
		if strings.Contains(ex, "secret-123") {
			sess.mu.Unlock()
			t.Fatalf("API key leaked into browser Evaluate call: %s", ex)
		}
	}
	sess.mu.Unlock()

	// 2. Partial save with empty apiKey & clearApiKey=false preserves saved key
	c2 := evalCount()
	save2 := `companions:save:{"pixelCompanions":true,"dayNightMode":"night","idleMinutes":2,"chatEnabled":true,"chatIntervalSec":90,"language":"vi","llm":{"provider":"openai","baseUrl":"http://127.0.0.1:11434/v1","model":"qwen2.5:1.5b","apiKey":"","clearApiKey":false}}`
	sess.emit("Runtime.bindingCalled", map[string]string{"name": "__agyNotify", "payload": save2})
	if !waitEvalSince(c2, `"dayNightMode":"night"`) {
		t.Fatalf("expected second save to push dayNightMode:night")
	}
	saved2 := config.Load(cfgDir)
	if saved2.Companions.LLM.APIKey != "secret-123" {
		t.Fatalf("expected empty apiKey save to preserve existing key, got %q", saved2.Companions.LLM.APIKey)
	}

	// 3. Save with clearApiKey=true clears saved key & provider offline
	c3 := evalCount()
	save3 := `companions:save:{"pixelCompanions":true,"dayNightMode":"auto","idleMinutes":2,"chatEnabled":true,"chatIntervalSec":90,"language":"vi","llm":{"provider":"","baseUrl":"","model":"","apiKey":"","clearApiKey":true}}`
	sess.emit("Runtime.bindingCalled", map[string]string{"name": "__agyNotify", "payload": save3})
	if !waitEvalSince(c3, `"hasApiKey":false`) {
		t.Fatalf("expected clearApiKey save to push hasApiKey:false")
	}
	saved3 := config.Load(cfgDir)
	if saved3.Companions.LLM.APIKey != "" {
		t.Fatalf("expected clearApiKey to wipe saved key, got %q", saved3.Companions.LLM.APIKey)
	}

	// 4. Companion chat trigger pushes pushCompanionChat(...)
	c4 := evalCount()
	sess.emit("Runtime.bindingCalled", map[string]string{
		"name":    "__agyNotify",
		"payload": `companions:chat:{"event":"stack5","stackHeight":5,"timeOfDay":"night"}`,
	})
	if !waitEvalSince(c4, "pushCompanionChat(") {
		t.Fatalf("expected pushCompanionChat evaluation after companions:chat binding")
	}

	// 5. Companion test trigger pushes onCompanionTestResult(...)
	c5 := evalCount()
	sess.emit("Runtime.bindingCalled", map[string]string{
		"name":    "__agyNotify",
		"payload": "companions:test",
	})
	if !waitEvalSince(c5, "onCompanionTestResult(") {
		t.Fatalf("expected onCompanionTestResult evaluation after companions:test binding")
	}

	// 6. Companion test with candidate JSON patch tests in-memory without mutating config.json
	c6 := evalCount()
	sess.emit("Runtime.bindingCalled", map[string]string{
		"name":    "__agyNotify",
		"payload": `companions:test:{"llm":{"provider":"gemini","model":"gemini-2.5-flash-lite","apiKey":""}}`,
	})
	if !waitEvalSince(c6, "onCompanionTestResult(") {
		t.Fatalf("expected onCompanionTestResult evaluation for candidate test patch")
	}
	afterTest := config.Load(cfgDir)
	if afterTest.Companions.LLM.Provider != "" {
		t.Fatalf("companions:test:<json> must not mutate persisted config.json, got provider=%q", afterTest.Companions.LLM.Provider)
	}

	// 7. Decision Brain test with candidate patch does not mutate config.json and reports via onCompanionTestResult
	c7 := evalCount()
	sess.emit("Runtime.bindingCalled", map[string]string{
		"name":    "__agyNotify",
		"payload": `companions:test-decision:{"decisionEnabled":true,"decisionApiKey":""}`,
	})
	if !waitEvalSince(c7, "onCompanionTestResult(") {
		t.Fatalf("expected onCompanionTestResult for companions:test-decision")
	}
	afterDecTest := config.Load(cfgDir)
	if afterDecTest.Companions.DecisionEnabled {
		t.Fatalf("companions:test-decision must not mutate persisted config.json")
	}

	// 8. Append new keys without wiping existing ones, skip duplicates, and remove by index.
	c8 := evalCount()
	sess.emit("Runtime.bindingCalled", map[string]string{
		"name":    "__agyNotify",
		"payload": `companions:save:{"llm":{"provider":"gemini","apiKey":"AIzaSyKeyOne1111\nAIzaSyKeyTwo2222","appendApiKeys":true}}`,
	})
	if !waitEvalSince(c8, `"apiKeyCount":2`) {
		t.Fatalf("expected apiKeyCount:2 after initial append")
	}
	c9 := evalCount()
	sess.emit("Runtime.bindingCalled", map[string]string{
		"name":    "__agyNotify",
		"payload": `companions:save:{"llm":{"provider":"gemini","apiKey":"AIzaSyKeyTwo2222, AIzaSyKeyThr3333","appendApiKeys":true}}`,
	})
	if !waitEvalSince(c9, `"apiKeyCount":3`) {
		t.Fatalf("expected apiKeyCount:3 after deduped append")
	}
	c10 := evalCount()
	sess.emit("Runtime.bindingCalled", map[string]string{
		"name":    "__agyNotify",
		"payload": `companions:save:{"llm":{"provider":"gemini","removeKeyIndices":[1],"appendApiKeys":true}}`,
	})
	if !waitEvalSince(c10, `"apiKeyCount":2`) {
		t.Fatalf("expected apiKeyCount:2 after removing index 1")
	}
	afterRm := config.Load(cfgDir)
	if afterRm.Companions.LLM.APIKey != "AIzaSyKeyOne1111\nAIzaSyKeyThr3333" {
		t.Fatalf("unexpected keys after append+remove: %q", afterRm.Companions.LLM.APIKey)
	}

	// 9. Extended fields save & chat with force=true when chatEnabled=false.
	c11 := evalCount()
	saveExt := `companions:save:{"dayNightMode":"dusk","chatEnabled":false,"chatIntervalSec":120,"dailyMaxRequests":50,"dailyMaxVnd":10000,"soundEnabled":true,"weatherMode":"rain","scale":"compact","cursorWatch":true,"roster":{"frog":false},"healthBuddyEnabled":true,"healthIntervalMin":25}`
	sess.emit("Runtime.bindingCalled", map[string]string{"name": "__agyNotify", "payload": saveExt})
	if !waitEvalSince(c11, `"weatherMode":"rain"`) {
		t.Fatalf("expected extended fields update payload with weatherMode:rain")
	}
	savedExt := config.Load(cfgDir)
	if savedExt.Companions.DayNightMode != "dusk" ||
		savedExt.Companions.DailyMaxRequests != 50 ||
		savedExt.Companions.DailyMaxVND != 10000 ||
		!savedExt.Companions.SoundEnabled ||
		savedExt.Companions.WeatherMode != "rain" ||
		savedExt.Companions.Scale != "compact" ||
		!savedExt.Companions.CursorWatch ||
		savedExt.Companions.Roster["frog"] ||
		!savedExt.Companions.Roster["cat"] ||
		!savedExt.Companions.HealthBuddyEnabled ||
		savedExt.Companions.HealthIntervalMin != 25 {
		t.Fatalf("saved extended companion fields mismatch: %+v", savedExt.Companions)
	}

	// Regular periodic chat is skipped when chatEnabled=false, whereas force=true succeeds even back-to-back.
	c12 := evalCount()
	sess.emit("Runtime.bindingCalled", map[string]string{
		"name":    "__agyNotify",
		"payload": `companions:chat:{"event":"periodic","force":true,"timeOfDay":"dusk"}`,
	})
	if !waitEvalSince(c12, "pushCompanionChat(") {
		t.Fatalf("expected force=true chat to succeed even when chatEnabled=false")
	}
	c13 := evalCount()
	sess.emit("Runtime.bindingCalled", map[string]string{
		"name":    "__agyNotify",
		"payload": `companions:chat:{"event":"periodic","force":true,"timeOfDay":"dusk"}`,
	})
	if !waitEvalSince(c13, "pushCompanionChat(") {
		t.Fatalf("expected second immediate force=true chat to bypass cooldown")
	}
}
