package transcript

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agy-composer/internal/config"
)

func writeTranscript(t *testing.T, brainDir, convID string, lines []string) string {
	t.Helper()
	dir := filepath.Join(brainDir, convID, ".system_generated", "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "transcript.jsonl")
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestStreamingParserLargeLinesAndCompactions(t *testing.T) {
	brainDir := t.TempDir()
	// Include a huge >100KB GENERIC tool line and a >50KB PLANNER_RESPONSE line to verify 32KB streaming!
	hugeToolPayload := strings.Repeat("x", 120*1024)
	hugeThinking := strings.Repeat("y", 60*1024)
	lines := []string{
		fmt.Sprintf(`{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-04T04:00:00Z","model":"gemini-4-neon-high","input_tokens":2000,"cache_read_tokens":150000,"output_tokens":180,"thinking":"%s"}`, hugeThinking),
		fmt.Sprintf(`{"step_index":2,"type":"GENERIC","status":"DONE","created_at":"2026-12-04T04:00:06Z","content":"%s"}`, hugeToolPayload),
		`{"step_index":3,"type":"CHECKPOINT","status":"IN_PROGRESS","created_at":"2026-12-04T04:01:00Z"}`,
		`{"step_index":3,"type":"CHECKPOINT","status":"DONE","created_at":"2026-12-04T04:01:05Z","input_tokens":7500,"cache_read_tokens":520000,"content":"# Resuming from a compaction"}`,
	}
	filePath := writeTranscript(t, brainDir, "conv-stream", lines)

	w := NewWatcher(brainDir, filepath.Join(brainDir, "missing.db"), config.DefaultConfig(), nil)
	defer w.Close()

	snap := w.SetConversation("conv-stream", "", false)
	if !snap.HasData || snap.CurrentContext != 152_000 || snap.CompactionCount != 1 {
		t.Fatalf("unexpected snap: %+v", snap)
	}
	if snap.TokPerSec == nil || math.Abs(*snap.TokPerSec-30.0) > 0.1 {
		t.Fatalf("expected ~30 tok/s, got %v", snap.TokPerSec)
	}

	// Truncation resets state cleanly
	if err := os.WriteFile(filePath, []byte(`{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-04T04:05:00Z","model":"gemini-4-neon-high","input_tokens":12000,"output_tokens":50}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap2 := w.Refresh()
	if snap2.CurrentContext != 12_000 || snap2.CompactionCount != 0 {
		t.Fatalf("truncation reset failed: %+v", snap2)
	}
}

func TestAppContextUsageOverridesBuiltinLimitAndTokens(t *testing.T) {
	st := State{
		ConversationID:  "conv-app",
		Model:           "gemini-4-neon-high",
		InputTokens:     5_000,
		CacheReadTokens: 55_000,
		HasData:         true,
	}
	cfg := config.DefaultConfig()
	snap := ComputeTelemetryWithApp(st, "Gemini 4 Neon High", cfg, &AppContextUsage{
		UsedTokens: 64_000,
		MaxTokens:  512_000,
	})
	if snap.Limit != 512_000 || snap.CurrentContext != 64_000 || snap.IsEstimated {
		t.Fatalf("unexpected app telemetry: %+v", snap)
	}
	if math.Abs(snap.Percent-12.5) > 0.01 {
		t.Fatalf("expected 12.5%%, got %.2f%%", snap.Percent)
	}
	// Cache hit rate stays based on transcript tokens (55k / 60k)
	if math.Abs(snap.CacheHitRate-(55000.0/60000.0*100)) > 0.1 {
		t.Fatalf("unexpected cacheHitRate: %.2f", snap.CacheHitRate)
	}
	// Explicit user override still wins over app MaxTokens
	cfg.ModelLimits = map[string]int{"gemini-4-*": 256_000}
	snapOvr := ComputeTelemetryWithApp(st, "Gemini 4 Neon High", cfg, &AppContextUsage{
		UsedTokens: 64_000,
		MaxTokens:  512_000,
	})
	if snapOvr.Limit != 256_000 || math.Abs(snapOvr.Percent-25.0) > 0.01 {
		t.Fatalf("expected user override 256k / 25%%, got %+v", snapOvr)
	}
}

func TestDBHelpersMissingProjectsAndChildLookup(t *testing.T) {
	if _, err := exec.LookPath("sqlite3"); err != nil {
		t.Skip("sqlite3 CLI not available")
	}
	root := t.TempDir()
	brainDir := filepath.Join(root, "brain")
	dbPath := filepath.Join(root, "conversation_summaries.db")
	existsDir := filepath.Join(root, "exists-proj")
	deletedDir := filepath.Join(root, "deleted-proj")
	if err := os.MkdirAll(existsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	parentID := "11111111-1111-1111-1111-111111111111"
	childOld := "22222222-2222-2222-2222-222222222222"
	childNew := "33333333-3333-3333-3333-333333333333"
	fOld := writeTranscript(t, brainDir, childOld, []string{`{"step_index":1,"type":"USER_INPUT","content":"staged rồi mà nhỉ"}`})
	fNew := writeTranscript(t, brainDir, childNew, []string{`{"step_index":1,"type":"USER_INPUT","content":"other question"}`})
	_ = os.Chtimes(fOld, time.Now().Add(-time.Hour), time.Now().Add(-time.Hour))
	_ = os.Chtimes(fNew, time.Now(), time.Now())

	sql := fmt.Sprintf(`
CREATE TABLE conversation_summaries (conversation_id text PRIMARY KEY, parent_conversation_id text NOT NULL DEFAULT "", project_id text NOT NULL DEFAULT "", workspace_uris text NOT NULL DEFAULT "");
CREATE TABLE conversation_parents (conversation_id TEXT PRIMARY KEY, parent_id TEXT NOT NULL) WITHOUT ROWID;
INSERT INTO conversation_summaries VALUES ('%s', '', 'proj-ok', '["file://%s"]');
INSERT INTO conversation_summaries VALUES ('c-del', '', 'proj-del', '["file://%s"]');
INSERT INTO conversation_parents VALUES ('%s', '%s');
INSERT INTO conversation_parents VALUES ('%s', '%s');
`, parentID, existsDir, deletedDir, childOld, parentID, childNew, parentID)
	if out, err := exec.Command("sqlite3", dbPath, sql).CombinedOutput(); err != nil {
		t.Fatalf("sqlite3 init failed: %v %s", err, string(out))
	}

	if got := FindLatestChildConversation(parentID, brainDir, dbPath, ""); got != childNew {
		t.Fatalf("expected newest child %s, got %s", childNew, got)
	}
	if got := FindLatestChildConversation(parentID, brainDir, dbPath, "staged rồi mà nhỉ"); got != childOld {
		t.Fatalf("expected hint-matched child %s, got %s", childOld, got)
	}

	missing := FindMissingProjectIDs(dbPath)
	mset := map[string]bool{}
	for _, id := range missing {
		mset[id] = true
	}
	if mset["proj-ok"] || !mset["proj-del"] || !mset["file://"+deletedDir] {
		t.Fatalf("unexpected missing projects: %v", missing)
	}
}

func TestActiveToolExtractionAndReset(t *testing.T) {
	brainDir := t.TempDir()
	hugePayload := strings.Repeat("z", 48*1024)

	lines := []string{
		`{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-10T04:00:00Z","model":"gemini-4-neon-high","input_tokens":1000,"output_tokens":20,"tool_calls":[{"name":"run_command"}]}`,
	}
	filePath := writeTranscript(t, brainDir, "conv-tool", lines)

	w := NewWatcher(brainDir, filepath.Join(brainDir, "missing.db"), config.DefaultConfig(), nil)
	defer w.Close()

	snap := w.SetConversation("conv-tool", "", false)
	if snap.ActiveTool != "run_command" {
		t.Fatalf("expected ActiveTool run_command from PLANNER_RESPONSE, got %q", snap.ActiveTool)
	}

	// Append >32KB TOOL_CALL line with tool_name in prefix to verify prefix path.
	f, err := os.OpenFile(filePath, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(fmt.Sprintf(`{"step_index":2,"type":"TOOL_CALL","status":"RUNNING","tool_name":"read_file","content":"%s"}`+"\n", hugePayload))
	_ = f.Close()

	snap = w.Refresh()
	if snap.ActiveTool != "read_file" {
		t.Fatalf("expected ActiveTool read_file from >32KB TOOL_CALL prefix, got %q", snap.ActiveTool)
	}

	// CHECKPOINT clears ActiveTool.
	f, _ = os.OpenFile(filePath, os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f.WriteString(`{"step_index":3,"type":"CHECKPOINT","status":"DONE","created_at":"2026-12-10T04:00:10Z"}` + "\n")
	_ = f.Close()
	snap = w.Refresh()
	if snap.ActiveTool != "" {
		t.Fatalf("expected ActiveTool cleared on CHECKPOINT, got %q", snap.ActiveTool)
	}

	// >32KB PLANNER_RESPONSE tool_calls[0].name in prefix, then USER_INPUT clears it.
	f, _ = os.OpenFile(filePath, os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f.WriteString(fmt.Sprintf(`{"step_index":4,"type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":"grep_search"}],"thinking":"%s"}`+"\n", hugePayload))
	_ = f.Close()
	snap = w.Refresh()
	if snap.ActiveTool != "grep_search" {
		t.Fatalf("expected ActiveTool grep_search from >32KB PLANNER_RESPONSE prefix, got %q", snap.ActiveTool)
	}

	f, _ = os.OpenFile(filePath, os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f.WriteString(`{"step_index":5,"type":"USER_INPUT","content":"next step"}` + "\n")
	_ = f.Close()
	snap = w.Refresh()
	if snap.ActiveTool != "" {
		t.Fatalf("expected ActiveTool cleared on USER_INPUT, got %q", snap.ActiveTool)
	}
}
