package transcript

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"agy-composer/internal/config"
	"agy-composer/internal/models"
)

const (
	minOutputTokensForSpeed = 5
	minElapsedSec           = 0.2
	maxElapsedSec           = 120.0
	streamBufSize           = 32 * 1024 // 32 KB fixed streaming buffer (zero full-file RAM loading)
)

var (
	uuidExactRe = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	fileUriRe   = regexp.MustCompile(`file://[^"\]\s,]+`)
)

func DefaultBrainDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".gemini/antigravity/brain"
	}
	return filepath.Join(home, ".gemini", "antigravity", "brain")
}

func DefaultSummariesDBPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".gemini/antigravity/conversation_summaries.db"
	}
	return filepath.Join(home, ".gemini", "antigravity", "conversation_summaries.db")
}

type PendingPlanner struct {
	TsMs         int64
	OutputTokens int
}

type State struct {
	ConversationID      string
	Model               string
	InputTokens         int
	CacheReadTokens     int
	CacheCreationTokens int
	OutputTokens        int
	TokPerSec           *float64
	LastElapsedSec      *float64
	HasData             bool
	CompactionCount     int
	PrevStepTsMs        *int64
	PrevStepType        string
	PendingPlanner      *PendingPlanner
	UpdatedAtMs         int64
}

type Telemetry struct {
	ConversationID      *string  `json:"conversationId"`
	Model               *string  `json:"model"`
	Limit               int      `json:"limit"`
	IsEstimated         bool     `json:"isEstimated"`
	InputTokens         int      `json:"inputTokens"`
	CacheReadTokens     int      `json:"cacheReadTokens"`
	CacheCreationTokens int      `json:"cacheCreationTokens"`
	OutputTokens        int      `json:"outputTokens"`
	CurrentContext      int      `json:"currentContext"`
	Remaining           int      `json:"remaining"`
	Percent             float64  `json:"percent"`
	CacheHitRate        float64  `json:"cacheHitRate"`
	TokPerSec           *float64 `json:"tokPerSec"`
	LastElapsedSec      *float64 `json:"lastElapsedSec"`
	Level               string   `json:"level"`
	CompactionCount     int      `json:"compactionCount"`
	HasData             bool     `json:"hasData"`
	UpdatedAt           int64    `json:"updatedAt"`
}

type SidebarSummary struct {
	Percent         float64 `json:"percent"`
	Level           string  `json:"level"`
	CompactionCount int     `json:"compactionCount"`
}

// AppContextUsage holds live ground-truth context window metrics reported directly
// by Antigravity Desktop's TrajectoriesContextProvider (contextWindowUsage).
type AppContextUsage struct {
	UsedTokens               int  `json:"usedTokens"`
	MaxTokens                int  `json:"maxTokens"`
	EstimatedAfterCompaction bool `json:"estimatedAfterCompaction,omitempty"`
}

type stepMeta struct {
	Type                string `json:"type"`
	Status              string `json:"status"`
	CreatedAt           string `json:"created_at"`
	Model               string `json:"model"`
	InputTokens         *int   `json:"input_tokens"`
	CacheReadTokens     *int   `json:"cache_read_tokens"`
	CacheCreationTokens *int   `json:"cache_creation_tokens"`
	OutputTokens        *int   `json:"output_tokens"`
}

func NewEmptyState(convID string) State {
	return State{ConversationID: convID}
}

func parseTimestampMs(iso string) (int64, bool) {
	if iso == "" {
		return 0, false
	}
	if t, err := time.Parse(time.RFC3339Nano, iso); err == nil {
		return t.UnixMilli(), true
	}
	if t, err := time.Parse(time.RFC3339, iso); err == nil {
		return t.UnixMilli(), true
	}
	return 0, false
}

// extractFastStringField pulls a JSON string value like `"type":"PLANNER_RESPONSE"`
// directly from a byte prefix without allocating or parsing huge tool payloads.
func extractFastStringField(b []byte, key string) (string, bool) {
	needle := `"` + key + `":`
	idx := bytes.Index(b, []byte(needle))
	if idx < 0 {
		return "", false
	}
	rest := bytes.TrimLeft(b[idx+len(needle):], " \t")
	if len(rest) == 0 || rest[0] != '"' {
		return "", false
	}
	rest = rest[1:]
	for i := 0; i < len(rest); i++ {
		if rest[i] == '\\' {
			i++
			continue
		}
		if rest[i] == '"' {
			return string(rest[:i]), true
		}
	}
	return "", false
}

// extractFastIntField pulls a non-negative integer JSON field like `"input_tokens":2282`.
func extractFastIntField(b []byte, key string) (int, bool) {
	needle := `"` + key + `":`
	idx := bytes.Index(b, []byte(needle))
	if idx < 0 {
		return 0, false
	}
	rest := bytes.TrimLeft(b[idx+len(needle):], " \t")
	if len(rest) == 0 {
		return 0, false
	}
	end := 0
	for end < len(rest) && rest[end] >= '0' && rest[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0, false
	}
	n, err := strconv.Atoi(string(rest[:end]))
	if err != nil {
		return 0, false
	}
	return n, true
}

func parseStepMetaFromPrefix(line []byte) (stepMeta, bool) {
	var m stepMeta
	typ, ok := extractFastStringField(line, "type")
	if !ok {
		return m, false
	}
	m.Type = typ
	if v, ok := extractFastStringField(line, "status"); ok {
		m.Status = v
	}
	if v, ok := extractFastStringField(line, "created_at"); ok {
		m.CreatedAt = v
	}
	if v, ok := extractFastStringField(line, "model"); ok {
		m.Model = v
	}
	if v, ok := extractFastIntField(line, "input_tokens"); ok {
		m.InputTokens = &v
	}
	if v, ok := extractFastIntField(line, "cache_read_tokens"); ok {
		m.CacheReadTokens = &v
	}
	if v, ok := extractFastIntField(line, "cache_creation_tokens"); ok {
		m.CacheCreationTokens = &v
	}
	if v, ok := extractFastIntField(line, "output_tokens"); ok {
		m.OutputTokens = &v
	}
	return m, true
}

func applyStepMeta(state *State, obj *stepMeta, nowMs int64, liveStartMs *int64, isLiveUpdate bool, consumedLiveStart *bool) {
	curTsMs, hasTs := parseTimestampMs(obj.CreatedAt)
	stepType := obj.Type
	isPlanner := stepType == "PLANNER_RESPONSE"
	isCheckpoint := stepType == "CHECKPOINT" && (obj.Status == "" || obj.Status == "DONE")
	isAutoToolStep := stepType == "GENERIC" || strings.HasPrefix(stepType, "TOOL")

	if isCheckpoint {
		state.CompactionCount++
	}

	// Historical duration: created_at is step start time, so planner duration = next tool start - planner start
	if state.PendingPlanner != nil && hasTs {
		if isAutoToolStep && curTsMs > state.PendingPlanner.TsMs {
			histElapsedSec := float64(curTsMs-state.PendingPlanner.TsMs) / 1000.0
			if state.PendingPlanner.OutputTokens >= minOutputTokensForSpeed &&
				histElapsedSec >= minElapsedSec && histElapsedSec <= maxElapsedSec {
				tps := math.Round((float64(state.PendingPlanner.OutputTokens)/histElapsedSec)*10) / 10
				el := math.Round(histElapsedSec*10) / 10
				state.TokPerSec = &tps
				state.LastElapsedSec = &el
			}
		}
		state.PendingPlanner = nil
	}

	hasTokens := obj.InputTokens != nil || obj.CacheReadTokens != nil || obj.OutputTokens != nil
	if isPlanner && hasTokens {
		inTok := 0
		if obj.InputTokens != nil && *obj.InputTokens > 0 {
			inTok = *obj.InputTokens
		}
		crTok := 0
		if obj.CacheReadTokens != nil && *obj.CacheReadTokens > 0 {
			crTok = *obj.CacheReadTokens
		}
		ccTok := 0
		if obj.CacheCreationTokens != nil && *obj.CacheCreationTokens > 0 {
			ccTok = *obj.CacheCreationTokens
		}
		outTok := 0
		if obj.OutputTokens != nil && *obj.OutputTokens > 0 {
			outTok = *obj.OutputTokens
		}

		if m := strings.TrimSpace(obj.Model); m != "" {
			state.Model = m
		}
		state.InputTokens = inTok
		state.CacheReadTokens = crTok
		state.CacheCreationTokens = ccTok
		state.OutputTokens = outTok
		state.HasData = true
		state.UpdatedAtMs = nowMs

		var liveElapsedSec *float64
		if !*consumedLiveStart && liveStartMs != nil && nowMs > *liveStartMs {
			v := float64(nowMs-*liveStartMs) / 1000.0
			liveElapsedSec = &v
			*consumedLiveStart = true
		} else if isLiveUpdate && hasTs && nowMs > curTsMs {
			v := float64(nowMs-curTsMs) / 1000.0
			liveElapsedSec = &v
		}

		if outTok >= minOutputTokensForSpeed && liveElapsedSec != nil &&
			*liveElapsedSec >= minElapsedSec && *liveElapsedSec <= maxElapsedSec {
			tps := math.Round((float64(outTok)/(*liveElapsedSec))*10) / 10
			el := math.Round((*liveElapsedSec)*10) / 10
			state.TokPerSec = &tps
			state.LastElapsedSec = &el
			state.PendingPlanner = nil
		} else if hasTs {
			state.PendingPlanner = &PendingPlanner{TsMs: curTsMs, OutputTokens: outTok}
		}
	}

	if hasTs {
		ts := curTsMs
		state.PrevStepTsMs = &ts
		state.PrevStepType = stepType
	}
}

// streamParseFile streams complete newline-terminated lines from offset using a fixed 32 KB buffer.
// Huge lines (>32 KB, e.g. large tool outputs or thinking blocks) are parsed from their header prefix
// and the trailing bytes are discarded without allocating full-line slices.
func streamParseFile(filePath string, offset int64, state *State, nowMs int64, liveStartMs *int64, isLiveUpdate bool, summaryOnly bool) (int64, bool, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return offset, false, err
	}
	defer f.Close()

	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return offset, false, err
		}
	}

	reader := bufio.NewReaderSize(f, streamBufSize)
	consumed := int64(0)
	consumedLiveStart := false
	anyLines := false

	for {
		frag, rerr := reader.ReadSlice('\n')
		if rerr == nil {
			// Complete line within 32 KB buffer — zero extra allocation!
			consumed += int64(len(frag))
			anyLines = true
			processLineBytes(frag, true, state, nowMs, liveStartMs, isLiveUpdate, &consumedLiveStart, summaryOnly)
			continue
		}
		if errors.Is(rerr, bufio.ErrBufferFull) {
			// Line exceeds 32 KB: copy prefix (first 32 KB) only if it might be relevant,
			// then drain the remainder of the line until '\n' using zero heap growth.
			lineBytes := int64(len(frag))
			var prefix []byte
			if isRelevantLine(frag, summaryOnly) {
				prefix = make([]byte, len(frag))
				copy(prefix, frag)
			}
			foundNL := false
			for {
				more, merr := reader.ReadSlice('\n')
				lineBytes += int64(len(more))
				if merr == nil {
					foundNL = true
					break
				}
				if errors.Is(merr, bufio.ErrBufferFull) {
					continue
				}
				// EOF before newline: incomplete line at tail of file, do NOT advance offset.
				break
			}
			if !foundNL {
				break
			}
			consumed += lineBytes
			anyLines = true
			if len(prefix) > 0 {
				processLineBytes(prefix, false, state, nowMs, liveStartMs, isLiveUpdate, &consumedLiveStart, summaryOnly)
			}
			continue
		}
		// io.EOF (possibly with partial trailing bytes without '\n') — stop without consuming partial tail
		break
	}

	return offset + consumed, anyLines, nil
}

func isRelevantLine(b []byte, summaryOnly bool) bool {
	if bytes.Contains(b, []byte(`"PLANNER_RESPONSE"`)) || bytes.Contains(b, []byte(`"CHECKPOINT"`)) {
		return true
	}
	if summaryOnly {
		return false
	}
	return bytes.Contains(b, []byte(`"GENERIC"`)) || bytes.Contains(b, []byte(`"TOOL`))
}

func processLineBytes(b []byte, isComplete bool, state *State, nowMs int64, liveStartMs *int64, isLiveUpdate bool, consumedLiveStart *bool, summaryOnly bool) {
	if !isRelevantLine(b, summaryOnly) {
		return
	}
	if isComplete {
		var obj stepMeta
		if err := json.Unmarshal(bytes.TrimSpace(b), &obj); err == nil && obj.Type != "" {
			applyStepMeta(state, &obj, nowMs, liveStartMs, isLiveUpdate, consumedLiveStart)
			return
		}
	}
	if obj, ok := parseStepMetaFromPrefix(b); ok {
		applyStepMeta(state, &obj, nowMs, liveStartMs, isLiveUpdate, consumedLiveStart)
	}
}

// ParseChunk parses an in-memory chunk of JSONL lines (used primarily by unit tests).
func ParseChunk(prev State, chunk string, nowMs int64, liveStartMs *int64, isLiveUpdate bool) State {
	st := prev
	consumedLiveStart := false
	for _, line := range strings.Split(chunk, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		var obj stepMeta
		if err := json.Unmarshal([]byte(trimmed), &obj); err != nil || obj.Type == "" {
			continue
		}
		applyStepMeta(&st, &obj, nowMs, liveStartMs, isLiveUpdate, &consumedLiveStart)
	}
	return st
}

func ComputeTelemetry(state State, uiModelLabel string, cfg config.Config) Telemetry {
	return ComputeTelemetryWithApp(state, uiModelLabel, cfg, nil)
}

func ComputeTelemetryWithApp(state State, uiModelLabel string, cfg config.Config, appCtx *AppContextUsage) Telemetry {
	effectiveModel := state.Model
	if effectiveModel == "" {
		effectiveModel = uiModelLabel
	}
	resolved := models.ResolveLimit(effectiveModel, cfg.ModelLimits)

	if uiModelLabel != "" && state.Model != "" {
		uiRes := models.ResolveLimit(uiModelLabel, cfg.ModelLimits)
		transcriptFamily := models.Family(state.Model)
		uiFamily := models.Family(uiModelLabel)
		familyChanged := uiFamily != "" && transcriptFamily != "" && uiFamily != transcriptFamily
		overrideProtected := resolved.Source == "override" && uiRes.Source == "builtin" && !familyChanged
		if !uiRes.IsEstimated && !overrideProtected && (familyChanged || uiRes.Limit != resolved.Limit) {
			effectiveModel = uiModelLabel
			resolved = uiRes
		}
	} else if !state.HasData && uiModelLabel != "" {
		effectiveModel = uiModelLabel
		resolved = models.ResolveLimit(uiModelLabel, cfg.ModelLimits)
	}

	if appCtx != nil && appCtx.MaxTokens > 0 && resolved.Source != "override" {
		resolved = models.LimitResolution{
			Limit:       appCtx.MaxTokens,
			IsEstimated: false,
			Source:      "app",
		}
	}

	transcriptContext := state.InputTokens + state.CacheReadTokens + state.CacheCreationTokens
	currentContext := transcriptContext
	hasData := state.HasData
	if appCtx != nil && appCtx.UsedTokens > 0 {
		currentContext = appCtx.UsedTokens
		hasData = true
	}

	remaining := resolved.Limit - currentContext
	if remaining < 0 {
		remaining = 0
	}
	percent := 0.0
	if resolved.Limit > 0 {
		percent = (float64(currentContext) / float64(resolved.Limit)) * 100.0
	}
	cacheHitRate := 0.0
	if transcriptContext > 0 {
		cacheHitRate = (float64(state.CacheReadTokens) / float64(transcriptContext)) * 100.0
	}

	var convPtr *string
	if state.ConversationID != "" {
		c := state.ConversationID
		convPtr = &c
	}
	var modelPtr *string
	if effectiveModel != "" {
		m := effectiveModel
		modelPtr = &m
	}

	return Telemetry{
		ConversationID:      convPtr,
		Model:               modelPtr,
		Limit:               resolved.Limit,
		IsEstimated:         resolved.IsEstimated,
		InputTokens:         state.InputTokens,
		CacheReadTokens:     state.CacheReadTokens,
		CacheCreationTokens: state.CacheCreationTokens,
		OutputTokens:        state.OutputTokens,
		CurrentContext:      currentContext,
		Remaining:           remaining,
		Percent:             percent,
		CacheHitRate:        cacheHitRate,
		TokPerSec:           state.TokPerSec,
		LastElapsedSec:      state.LastElapsedSec,
		Level:               models.ThresholdLevel(percent, cfg.Thresholds.Warn, cfg.Thresholds.Critical),
		CompactionCount:     state.CompactionCount,
		HasData:             hasData,
		UpdatedAt:           state.UpdatedAtMs,
	}
}

// --- SQLite read-only helpers with DB-signature caching ---

var (
	dbCacheMu     sync.Mutex
	childIDsCache = map[string]struct {
		sig string
		ids map[string]struct{}
	}{}
	childrenByParentCache = map[string]struct {
		sig      string
		byParent map[string][]string
	}{}
	parentByChildCache = map[string]struct {
		sig     string
		byChild map[string]string
	}{}
	projectPathsCache = map[string]struct {
		sig   string
		byKey map[string]map[string]struct{}
	}{}
)

func GetDBSignature(dbPath string) string {
	if dbPath == "" {
		return ""
	}
	st, err := os.Stat(dbPath)
	if err != nil {
		return ""
	}
	sig := fmt.Sprintf("%d:%d", st.ModTime().UnixNano(), st.Size())
	if wal, err := os.Stat(dbPath + "-wal"); err == nil {
		sig += fmt.Sprintf("|%d:%d", wal.ModTime().UnixNano(), wal.Size())
	} else {
		sig += "|no-wal"
	}
	return sig
}

func runSQLiteReadOnly(dbPath, sqlQuery string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	uri := "file:" + url.PathEscape(dbPath) + "?mode=ro"
	// Keep slashes unescaped for sqlite URI path
	uri = strings.ReplaceAll(uri, "%2F", "/")
	cmd := exec.CommandContext(ctx, "sqlite3", "-readonly", "-cmd", ".timeout 500", uri, sqlQuery)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func queryChildConversationIDs(summariesDBPath string) map[string]struct{} {
	sig := GetDBSignature(summariesDBPath)
	if sig == "" {
		return nil
	}
	dbCacheMu.Lock()
	if cached, ok := childIDsCache[summariesDBPath]; ok && cached.sig == sig {
		dbCacheMu.Unlock()
		return cached.ids
	}
	dbCacheMu.Unlock()

	ids := map[string]struct{}{}
	for _, sql := range []string{
		"SELECT conversation_id FROM conversation_summaries WHERE parent_conversation_id != '';",
		"SELECT conversation_id FROM conversation_parents WHERE parent_id != '';",
	} {
		if out, err := runSQLiteReadOnly(summariesDBPath, sql); err == nil {
			for _, line := range strings.Split(out, "\n") {
				if v := strings.TrimSpace(line); v != "" {
					ids[v] = struct{}{}
				}
			}
		}
	}

	dbCacheMu.Lock()
	childIDsCache[summariesDBPath] = struct {
		sig string
		ids map[string]struct{}
	}{sig: sig, ids: ids}
	dbCacheMu.Unlock()
	return ids
}

func FindLatestTopLevelConversation(brainDir, summariesDBPath string) string {
	if brainDir == "" {
		brainDir = DefaultBrainDir()
	}
	entries, err := os.ReadDir(brainDir)
	if err != nil {
		return ""
	}

	type cand struct {
		id    string
		mtime int64
	}
	var cands []cand
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		p := filepath.Join(brainDir, ent.Name(), ".system_generated", "logs", "transcript.jsonl")
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			cands = append(cands, cand{id: ent.Name(), mtime: st.ModTime().UnixNano()})
		}
	}
	if len(cands) == 0 {
		return ""
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].mtime > cands[j].mtime })

	childIDs := queryChildConversationIDs(summariesDBPath)
	for _, c := range cands {
		if _, isChild := childIDs[c.id]; !isChild {
			return c.id
		}
	}
	return cands[0].id
}

func queryChildrenOfParent(parentID, summariesDBPath string) []string {
	if !uuidExactRe.MatchString(parentID) {
		return nil
	}
	sig := GetDBSignature(summariesDBPath)
	if sig == "" {
		return nil
	}
	dbCacheMu.Lock()
	if cached, ok := childrenByParentCache[summariesDBPath]; ok && cached.sig == sig {
		if list, ok2 := cached.byParent[parentID]; ok2 {
			dbCacheMu.Unlock()
			return list
		}
	}
	dbCacheMu.Unlock()

	seen := map[string]struct{}{}
	for _, sql := range []string{
		fmt.Sprintf("SELECT conversation_id FROM conversation_parents WHERE parent_id = '%s';", parentID),
		fmt.Sprintf("SELECT conversation_id FROM conversation_summaries WHERE parent_conversation_id = '%s';", parentID),
	} {
		if out, err := runSQLiteReadOnly(summariesDBPath, sql); err == nil {
			for _, line := range strings.Split(out, "\n") {
				v := strings.TrimSpace(line)
				if uuidExactRe.MatchString(v) {
					seen[v] = struct{}{}
				}
			}
		}
	}
	list := make([]string, 0, len(seen))
	for id := range seen {
		list = append(list, id)
	}

	dbCacheMu.Lock()
	entry, ok := childrenByParentCache[summariesDBPath]
	if !ok || entry.sig != sig {
		entry = struct {
			sig      string
			byParent map[string][]string
		}{sig: sig, byParent: map[string][]string{}}
	}
	entry.byParent[parentID] = list
	childrenByParentCache[summariesDBPath] = entry
	dbCacheMu.Unlock()
	return list
}

func FindParentConversation(childID, summariesDBPath string) string {
	if !uuidExactRe.MatchString(childID) {
		return ""
	}
	sig := GetDBSignature(summariesDBPath)
	if sig == "" {
		return ""
	}
	dbCacheMu.Lock()
	if cached, ok := parentByChildCache[summariesDBPath]; ok && cached.sig == sig {
		if pid, ok2 := cached.byChild[childID]; ok2 {
			dbCacheMu.Unlock()
			return pid
		}
	}
	dbCacheMu.Unlock()

	pid := ""
	for _, sql := range []string{
		fmt.Sprintf("SELECT parent_id FROM conversation_parents WHERE conversation_id = '%s' LIMIT 1;", childID),
		fmt.Sprintf("SELECT parent_conversation_id FROM conversation_summaries WHERE conversation_id = '%s' AND parent_conversation_id != '' LIMIT 1;", childID),
	} {
		if out, err := runSQLiteReadOnly(summariesDBPath, sql); err == nil {
			if v := strings.TrimSpace(out); uuidExactRe.MatchString(v) {
				pid = v
				break
			}
		}
	}

	dbCacheMu.Lock()
	entry, ok := parentByChildCache[summariesDBPath]
	if !ok || entry.sig != sig {
		entry = struct {
			sig     string
			byChild map[string]string
		}{sig: sig, byChild: map[string]string{}}
	}
	entry.byChild[childID] = pid
	parentByChildCache[summariesDBPath] = entry
	dbCacheMu.Unlock()
	return pid
}

func transcriptMatchesHint(filePath, hintText string) bool {
	needle := strings.TrimSpace(hintText)
	if needle == "" {
		return false
	}
	if len(needle) > 60 {
		needle = needle[:60]
	}
	f, err := os.Open(filePath)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 64*1024)
	n, _ := f.Read(buf)
	if n <= 0 {
		return false
	}
	text := string(buf[:n])
	if strings.Contains(text, needle) {
		return true
	}
	esc, _ := json.Marshal(needle)
	if len(esc) >= 2 && strings.Contains(text, string(esc[1:len(esc)-1])) {
		return true
	}
	return false
}

func FindLatestChildConversation(parentID, brainDir, summariesDBPath, hintText string) string {
	if parentID == "" || brainDir == "" {
		return ""
	}
	childIDs := queryChildrenOfParent(parentID, summariesDBPath)
	if len(childIDs) == 0 {
		return ""
	}

	type cand struct {
		id    string
		path  string
		mtime int64
	}
	var cands []cand
	for _, id := range childIDs {
		p := filepath.Join(brainDir, id, ".system_generated", "logs", "transcript.jsonl")
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			cands = append(cands, cand{id: id, path: p, mtime: st.ModTime().UnixNano()})
		}
	}
	if len(cands) == 0 {
		return ""
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].mtime > cands[j].mtime })

	if strings.TrimSpace(hintText) != "" {
		for _, c := range cands {
			if transcriptMatchesHint(c.path, hintText) {
				return c.id
			}
		}
	}
	return cands[0].id
}

func fileURIToLocalPath(rawURI string) string {
	if !strings.HasPrefix(rawURI, "file://") {
		return ""
	}
	rawPath := strings.TrimPrefix(rawURI, "file://")
	if decoded, err := url.PathUnescape(rawPath); err == nil {
		return decoded
	}
	return rawPath
}

func queryProjectPathsFromDB(summariesDBPath string) map[string]map[string]struct{} {
	sig := GetDBSignature(summariesDBPath)
	if sig == "" {
		return nil
	}
	dbCacheMu.Lock()
	if cached, ok := projectPathsCache[summariesDBPath]; ok && cached.sig == sig {
		dbCacheMu.Unlock()
		return cached.byKey
	}
	dbCacheMu.Unlock()

	byKey := map[string]map[string]struct{}{}
	add := func(key, fileURI string) {
		p := fileURIToLocalPath(fileURI)
		if key == "" || p == "" {
			return
		}
		if byKey[key] == nil {
			byKey[key] = map[string]struct{}{}
		}
		byKey[key][p] = struct{}{}
	}

	sql := "SELECT DISTINCT project_id, workspace_uris FROM conversation_summaries WHERE workspace_uris LIKE '%file://%';"
	if out, err := runSQLiteReadOnly(summariesDBPath, sql); err == nil {
		for _, line := range strings.Split(out, "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			pid, urisRaw, _ := strings.Cut(line, "|")
			pid = strings.TrimSpace(pid)
			for _, m := range fileUriRe.FindAllString(urisRaw, -1) {
				add(m, m)
				if pid != "" {
					add(pid, m)
				}
			}
		}
	}

	dbCacheMu.Lock()
	projectPathsCache[summariesDBPath] = struct {
		sig   string
		byKey map[string]map[string]struct{}
	}{sig: sig, byKey: byKey}
	dbCacheMu.Unlock()
	return byKey
}

func FindMissingProjectIDs(summariesDBPath string) []string {
	byKey := queryProjectPathsFromDB(summariesDBPath)
	if len(byKey) == 0 {
		return nil
	}
	var missing []string
	for key, paths := range byKey {
		anyExists := false
		for p := range paths {
			if _, err := os.Stat(p); err == nil {
				anyExists = true
				break
			}
		}
		if !anyExists {
			missing = append(missing, key)
		}
	}
	sort.Strings(missing)
	return missing
}

// --- Incremental Streaming TranscriptWatcher with Linux inotify ---

type Watcher struct {
	mu              sync.Mutex
	brainDir        string
	summariesDBPath string
	cfg             config.Config
	onUpdate        func(Telemetry)

	conversationID string
	uiModelLabel   string
	appCtx         *AppContextUsage
	filePath       string
	offset         int64
	ino            uint64
	hasIno         bool
	state          State
	liveStartMs    *int64
	fsWatcher      *dirFileWatcher
}

func NewWatcher(brainDir, summariesDBPath string, cfg config.Config, onUpdate func(Telemetry)) *Watcher {
	if brainDir == "" {
		brainDir = DefaultBrainDir()
	}
	if summariesDBPath == "" {
		summariesDBPath = DefaultSummariesDBPath()
	}
	return &Watcher{
		brainDir:        brainDir,
		summariesDBPath: summariesDBPath,
		cfg:             cfg,
		onUpdate:        onUpdate,
		state:           NewEmptyState(""),
	}
}

func (w *Watcher) UpdateConfig(cfg config.Config) Telemetry {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.cfg = cfg
	return ComputeTelemetryWithApp(w.state, w.uiModelLabel, w.cfg, w.appCtx)
}

func (w *Watcher) SetAppContext(appCtx *AppContextUsage) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if appCtx == nil || (appCtx.MaxTokens <= 0 && appCtx.UsedTokens <= 0) {
		return
	}
	cp := *appCtx
	w.appCtx = &cp
}

func (w *Watcher) SetConversation(convID, uiModelLabel string, hasUILabel bool) Telemetry {
	w.mu.Lock()
	if hasUILabel {
		w.uiModelLabel = uiModelLabel
	}
	if convID != w.conversationID {
		oldWatcher := w.fsWatcher
		w.fsWatcher = nil
		w.conversationID = convID
		w.appCtx = nil
		if convID != "" {
			w.filePath = filepath.Join(w.brainDir, convID, ".system_generated", "logs", "transcript.jsonl")
		} else {
			w.filePath = ""
		}
		w.offset = 0
		w.ino = 0
		w.hasIno = false
		w.liveStartMs = nil
		w.state = NewEmptyState(convID)
		w.readIncrementalLocked(false)
		w.startWatchLocked()
		snap := ComputeTelemetryWithApp(w.state, w.uiModelLabel, w.cfg, w.appCtx)
		w.mu.Unlock()
		if oldWatcher != nil {
			oldWatcher.Close()
		}
		return snap
	}
	snap := ComputeTelemetryWithApp(w.state, w.uiModelLabel, w.cfg, w.appCtx)
	w.mu.Unlock()
	return snap
}

func (w *Watcher) MarkGeneratingStart(nowMs int64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	v := nowMs
	w.liveStartMs = &v
}

func (w *Watcher) ClearGeneratingStart() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.liveStartMs = nil
}

func (w *Watcher) Refresh() Telemetry {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.readIncrementalLocked(true)
	return ComputeTelemetryWithApp(w.state, w.uiModelLabel, w.cfg, w.appCtx)
}

func (w *Watcher) Snapshot() Telemetry {
	w.mu.Lock()
	defer w.mu.Unlock()
	return ComputeTelemetryWithApp(w.state, w.uiModelLabel, w.cfg, w.appCtx)
}

func (w *Watcher) Close() {
	w.mu.Lock()
	fw := w.fsWatcher
	w.fsWatcher = nil
	w.mu.Unlock()
	if fw != nil {
		fw.Close()
	}
}

func fileInode(st os.FileInfo) (uint64, bool) {
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		return sys.Ino, true
	}
	return 0, false
}

func (w *Watcher) readIncrementalLocked(allowLiveStart bool) bool {
	if w.filePath == "" {
		return false
	}
	st, err := os.Stat(w.filePath)
	if err != nil || st.IsDir() {
		return false
	}

	ino, okIno := fileInode(st)
	if w.hasIno && ((okIno && ino != w.ino) || st.Size() < w.offset) {
		w.offset = 0
		w.state = NewEmptyState(w.conversationID)
	}
	if okIno {
		w.ino = ino
		w.hasIno = true
	}
	if st.Size() <= w.offset {
		return false
	}

	prevUpdatedAt := w.state.UpdatedAtMs
	var liveStart *int64
	if allowLiveStart {
		liveStart = w.liveStartMs
	}
	newOff, anyLines, err := streamParseFile(w.filePath, w.offset, &w.state, time.Now().UnixMilli(), liveStart, allowLiveStart, false)
	if err != nil || !anyLines {
		return false
	}
	w.offset = newOff
	if allowLiveStart && w.state.UpdatedAtMs != prevUpdatedAt {
		w.liveStartMs = nil
		// Fresh PLANNER_RESPONSE arrived via inotify: keep authoritative MaxTokens from app
		// while letting the new transcript token count display immediately until next host sync.
		if w.appCtx != nil {
			w.appCtx = &AppContextUsage{MaxTokens: w.appCtx.MaxTokens}
		}
	}
	return true
}

func (w *Watcher) startWatchLocked() {
	if w.filePath == "" || w.conversationID == "" {
		return
	}
	logDir := filepath.Dir(w.filePath)
	if st, err := os.Stat(logDir); err != nil || !st.IsDir() {
		return
	}
	fw, err := newDirFileWatcher(logDir, "transcript.jsonl", func() {
		w.mu.Lock()
		changed := w.readIncrementalLocked(true)
		var snap Telemetry
		cb := w.onUpdate
		if changed {
			snap = ComputeTelemetryWithApp(w.state, w.uiModelLabel, w.cfg, w.appCtx)
		}
		w.mu.Unlock()
		if changed && cb != nil {
			cb(snap)
		}
	})
	if err == nil {
		w.fsWatcher = fw
	}
}

// --- Persistent Disk-Backed SidebarSummaryCache ---

type persistedSidebarEntry struct {
	Model         string `json:"m,omitempty"`
	Input         int    `json:"i,omitempty"`
	CacheRead     int    `json:"cr,omitempty"`
	CacheCreation int    `json:"cc,omitempty"`
	Compactions   int    `json:"cp,omitempty"`
	MaxTokens     int    `json:"max,omitempty"`
	HasData       bool   `json:"h,omitempty"`
	Ino           uint64 `json:"ino,omitempty"`
	Offset        int64  `json:"off,omitempty"`
	Size          int64  `json:"sz,omitempty"`
}

type SidebarSummaryCache struct {
	mu            sync.Mutex
	brainDir      string
	cfg           config.Config
	cacheFilePath string
	maxEntries    int
	entries       map[string]persistedSidebarEntry
	dirty         bool
	saveTimer     *time.Timer
}

func NewSidebarSummaryCache(brainDir string, cfg config.Config, cacheFilePath string, maxEntries int) *SidebarSummaryCache {
	if brainDir == "" {
		brainDir = DefaultBrainDir()
	}
	if maxEntries <= 0 {
		maxEntries = 500
	}
	c := &SidebarSummaryCache{
		brainDir:      brainDir,
		cfg:           cfg,
		cacheFilePath: cacheFilePath,
		maxEntries:    maxEntries,
		entries:       map[string]persistedSidebarEntry{},
	}
	c.loadFromDiskLocked()
	return c
}

func (c *SidebarSummaryCache) UpdateConfig(cfg config.Config) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cfg = cfg
}

func (c *SidebarSummaryCache) SetFromTelemetry(convID string, snap Telemetry) {
	id := strings.TrimSpace(convID)
	if id == "" || (!snap.HasData && snap.CompactionCount <= 0) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	prev, exists := c.entries[id]
	model := prev.Model
	if snap.Model != nil && *snap.Model != "" {
		model = *snap.Model
	}
	maxTok := prev.MaxTokens
	if snap.Limit > 0 && !snap.IsEstimated {
		maxTok = snap.Limit
	}
	next := persistedSidebarEntry{
		Model:         model,
		Input:         snap.InputTokens,
		CacheRead:     snap.CacheReadTokens,
		CacheCreation: snap.CacheCreationTokens,
		Compactions:   snap.CompactionCount,
		MaxTokens:     maxTok,
		HasData:       snap.HasData,
		Ino:           prev.Ino,
		Offset:        prev.Offset,
		Size:          prev.Size,
	}
	if !exists || prev != next {
		c.entries[id] = next
		c.evictIfNeededLocked()
		c.scheduleSaveLocked()
	}
}

func (c *SidebarSummaryCache) GetSummaries(convIDs []string, refreshIDs map[string]struct{}) map[string]SidebarSummary {
	return c.GetSummariesWithApp(convIDs, refreshIDs, nil)
}

func (c *SidebarSummaryCache) GetSummariesWithApp(convIDs []string, refreshIDs map[string]struct{}, appContexts map[string]AppContextUsage) map[string]SidebarSummary {
	out := map[string]SidebarSummary{}
	if c.brainDir == "" || len(convIDs) == 0 {
		return out
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	seen := make(map[string]struct{}, len(convIDs))
	for _, rawID := range convIDs {
		id := strings.TrimSpace(rawID)
		if id == "" || strings.ContainsAny(id, `/\`) || strings.Contains(id, "..") {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}

		entry, exists := c.entries[id]
		_, forceRefresh := refreshIDs[id]
		if !exists || forceRefresh {
			updated, ok, changed := c.readFromDiskLocked(id, entry, exists)
			if !ok {
				continue
			}
			entry = updated
			c.entries[id] = entry
			c.evictIfNeededLocked()
			if changed {
				c.scheduleSaveLocked()
			}
		}

		var appCtx *AppContextUsage
		if ac, ok := appContexts[id]; ok && (ac.MaxTokens > 0 || ac.UsedTokens > 0) {
			cp := ac
			appCtx = &cp
			if ac.MaxTokens > 0 && entry.MaxTokens != ac.MaxTokens {
				entry.MaxTokens = ac.MaxTokens
				c.entries[id] = entry
				c.scheduleSaveLocked()
			}
		} else if entry.MaxTokens > 0 {
			appCtx = &AppContextUsage{MaxTokens: entry.MaxTokens}
		}

		if entry.HasData || entry.Compactions > 0 || (appCtx != nil && appCtx.UsedTokens > 0) {
			st := State{
				ConversationID:      id,
				Model:               entry.Model,
				InputTokens:         entry.Input,
				CacheReadTokens:     entry.CacheRead,
				CacheCreationTokens: entry.CacheCreation,
				CompactionCount:     entry.Compactions,
				HasData:             entry.HasData,
			}
			snap := ComputeTelemetryWithApp(st, "", c.cfg, appCtx)
			out[id] = SidebarSummary{
				Percent:         math.Round(snap.Percent*10) / 10,
				Level:           snap.Level,
				CompactionCount: snap.CompactionCount,
			}
		}
	}
	return out
}

func (c *SidebarSummaryCache) readFromDiskLocked(id string, prev persistedSidebarEntry, hadPrev bool) (persistedSidebarEntry, bool, bool) {
	p := filepath.Join(c.brainDir, id, ".system_generated", "logs", "transcript.jsonl")
	st, err := os.Stat(p)
	if err != nil || st.IsDir() {
		delete(c.entries, id)
		return persistedSidebarEntry{}, false, false
	}

	ino, _ := fileInode(st)
	entry := prev
	if !hadPrev || entry.Ino == 0 || entry.Ino != ino || st.Size() < entry.Offset {
		entry = persistedSidebarEntry{Ino: ino}
	}

	changed := !hadPrev
	if st.Size() > entry.Offset {
		state := State{
			ConversationID:      id,
			Model:               entry.Model,
			InputTokens:         entry.Input,
			CacheReadTokens:     entry.CacheRead,
			CacheCreationTokens: entry.CacheCreation,
			CompactionCount:     entry.Compactions,
			HasData:             entry.HasData,
		}
		newOff, anyLines, err := streamParseFile(p, entry.Offset, &state, time.Now().UnixMilli(), nil, false, true)
		if err == nil && anyLines {
			entry.Offset = newOff
			entry.Model = state.Model
			entry.Input = state.InputTokens
			entry.CacheRead = state.CacheReadTokens
			entry.CacheCreation = state.CacheCreationTokens
			entry.Compactions = state.CompactionCount
			entry.HasData = state.HasData
			changed = true
		}
	}
	entry.Ino = ino
	entry.Size = st.Size()
	return entry, true, changed
}

func (c *SidebarSummaryCache) evictIfNeededLocked() {
	if len(c.entries) <= c.maxEntries {
		return
	}
	for k := range c.entries {
		delete(c.entries, k)
		if len(c.entries) <= c.maxEntries {
			break
		}
	}
}

func (c *SidebarSummaryCache) scheduleSaveLocked() {
	if c.cacheFilePath == "" {
		return
	}
	c.dirty = true
	if c.saveTimer != nil {
		c.saveTimer.Reset(15 * time.Second)
		return
	}
	c.saveTimer = time.AfterFunc(15*time.Second, func() {
		c.Flush()
	})
}

func (c *SidebarSummaryCache) Flush() {
	c.mu.Lock()
	if c.saveTimer != nil {
		c.saveTimer.Stop()
		c.saveTimer = nil
	}
	if !c.dirty || c.cacheFilePath == "" {
		c.mu.Unlock()
		return
	}
	c.dirty = false
	toSave := make(map[string]persistedSidebarEntry, len(c.entries))
	for id, e := range c.entries {
		if e.HasData || e.Compactions > 0 {
			toSave[id] = e
		}
	}
	path := c.cacheFilePath
	c.mu.Unlock()

	data, err := json.Marshal(toSave)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	tmp := fmt.Sprintf("%s.%d.tmp", path, os.Getpid())
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
	}
}

func (c *SidebarSummaryCache) Close() {
	c.Flush()
}

func (c *SidebarSummaryCache) loadFromDiskLocked() {
	if c.cacheFilePath == "" {
		return
	}
	data, err := os.ReadFile(c.cacheFilePath)
	if err != nil {
		return
	}
	var raw map[string]persistedSidebarEntry
	if err := json.Unmarshal(data, &raw); err != nil {
		return
	}
	for id, e := range raw {
		if e.HasData || e.Compactions > 0 {
			c.entries[id] = e
		}
	}
}
