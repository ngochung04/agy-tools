package companions

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"agy-composer/internal/config"
)

const (
	defaultHTTPTimeout    = 8 * time.Second
	minEventCooldown      = 15 * time.Second
	maxLinesPerDialogue   = 3
	maxRunesPerLine       = 80
	defaultOpenAIModel    = "qwen2.5:1.5b"
	defaultOpenAIBaseURL  = "http://127.0.0.1:11434/v1"
	defaultGeminiModel    = "gemini-2.5-flash-lite"
	defaultGeminiBaseURL  = "https://generativelanguage.googleapis.com/v1beta"
)

type ChatRequest struct {
	Event              string   `json:"event"`
	Force              bool     `json:"force,omitempty"`
	Actor              string   `json:"actor,omitempty"`
	Detail             string   `json:"detail,omitempty"`
	StackHeight        int      `json:"stackHeight"`
	TimeOfDay          string   `json:"timeOfDay"`
	IsGenerating       bool     `json:"isGenerating"`
	ActiveEffects      []string `json:"activeEffects,omitempty"`
	ContextPct         float64  `json:"contextPct"`
	SpeedTokPerSec     float64  `json:"speedTokPerSec"`
	History            []string `json:"history,omitempty"`
	ActiveTool         string   `json:"activeTool,omitempty"`
	SessionDurationSec int      `json:"sessionDurationSec,omitempty"`
}

type ChatLine struct {
	Pet        string `json:"pet"`
	Text       string `json:"text"`
	DurationMs int    `json:"durationMs"`
}

type ChatResult struct {
	Lines  []ChatLine `json:"lines,omitempty"`
	Source string     `json:"source"`
	Err    string     `json:"error,omitempty"`
}

type Engine struct {
	client   *http.Client
	fallback *fallbackPicker
	keys     *keyRotator
	usage    *usageTracker
	nowFn    func() time.Time

	mu               sync.Mutex
	inFlight         bool
	lastChatAt       time.Time
	lastEventAt      time.Time
	decisionInFlight bool
	lastDecisionAt   time.Time
}

func NewEngine(client *http.Client) *Engine {
	if client == nil {
		tr := &http.Transport{
			MaxIdleConns:        2,
			MaxIdleConnsPerHost: 2,
			IdleConnTimeout:     30 * time.Second,
		}
		client = &http.Client{Timeout: defaultHTTPTimeout, Transport: tr}
	}
	return &Engine{
		client:   client,
		fallback: newFallbackPicker(),
		keys:     newKeyRotator(),
		usage:    newUsageTracker("", time.Now),
		nowFn:    time.Now,
	}
}

func (e *Engine) SetUsagePath(path string) {
	if e.usage != nil {
		e.usage.setPath(path)
	}
}

func (e *Engine) UsageSnapshot(cfg config.CompanionConfig) UsageSnapshot {
	if e.usage == nil {
		return UsageSnapshot{}
	}
	keys := ResolveAPIKeys(cfg.LLM)
	if len(keys) == 0 {
		keys = ResolveDecisionAPIKeys(cfg)
	}
	return e.usage.snapshot(keys, e.keys)
}

func (e *Engine) ResetUsage() {
	if e.usage != nil {
		e.usage.reset()
	}
}

func (e *Engine) FlushUsage() {
	if e.usage != nil {
		e.usage.Flush()
	}
}

func (e *Engine) IsBudgetExceeded(cfg config.CompanionConfig) bool {
	if e.usage == nil {
		return false
	}
	return e.usage.isBudgetExceeded(cfg)
}

func isValidPet(pet string) bool {
	switch pet {
	case "cat", "shiba", "frog", "owl", "bunny":
		return true
	default:
		return false
	}
}

func computeDurationMs(text string) int {
	n := utf8.RuneCountInString(text)
	ms := 2600 + n*32
	if ms < 2800 {
		return 2800
	}
	if ms > 4500 {
		return 4500
	}
	return ms
}

func ResolveAPIKey(cfg config.CompanionLLMConfig) string {
	if k := strings.TrimSpace(cfg.APIKey); k != "" {
		return k
	}
	if k := strings.TrimSpace(os.Getenv("AGY_COMPANION_API_KEY")); k != "" {
		return k
	}
	switch resolvedProvider(cfg) {
	case "gemini":
		return strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	case "openai":
		return strings.TrimSpace(os.Getenv("OPENAI_API_KEY"))
	default:
		return ""
	}
}

func resolvedProvider(cfg config.CompanionLLMConfig) string {
	p := strings.ToLower(strings.TrimSpace(cfg.Provider))
	if p == "openai" || p == "gemini" {
		return p
	}
	return ""
}

func IsLLMConfigured(cfg config.CompanionLLMConfig) bool {
	p := resolvedProvider(cfg)
	switch p {
	case "gemini":
		return ResolveAPIKey(cfg) != ""
	case "openai":
		return strings.TrimSpace(cfg.BaseURL) != "" || ResolveAPIKey(cfg) != ""
	default:
		return false
	}
}

func (e *Engine) Generate(ctx context.Context, cfg config.CompanionConfig, req ChatRequest, bypassCooldown bool) ChatResult {
	lang := cfg.Language
	if lang != "en" {
		lang = "vi"
	}
	event := strings.TrimSpace(req.Event)
	if event == "" {
		event = "periodic"
	}
	req.Event = event

	now := e.nowFn()
	interval := time.Duration(cfg.ChatIntervalSec) * time.Second
	if interval < minEventCooldown {
		interval = minEventCooldown
	}

	bypass := bypassCooldown || req.Force

	e.mu.Lock()
	if e.inFlight {
		e.mu.Unlock()
		return ChatResult{Source: "skipped"}
	}
	if !bypass {
		if event == "periodic" {
			if !e.lastChatAt.IsZero() && now.Sub(e.lastChatAt) < interval {
				e.mu.Unlock()
				return ChatResult{Source: "skipped"}
			}
		} else {
			if !e.lastEventAt.IsZero() && now.Sub(e.lastEventAt) < minEventCooldown {
				e.mu.Unlock()
				return ChatResult{Source: "skipped"}
			}
		}
	}
	e.inFlight = true
	e.mu.Unlock()

	defer func() {
		e.mu.Lock()
		e.inFlight = false
		t := e.nowFn()
		e.lastChatAt = t
		if event != "periodic" {
			e.lastEventAt = t
		}
		e.mu.Unlock()
	}()

	if e.usage != nil && e.usage.isBudgetExceeded(cfg) {
		return ChatResult{
			Lines:  e.fallback.pick(lang, event, req.Actor),
			Source: "offline",
		}
	}

	if IsLLMConfigured(cfg.LLM) {
		lines, source, err := e.callLLM(ctx, cfg, req, lang)
		if err == nil && len(lines) > 0 {
			return ChatResult{Lines: lines, Source: source}
		}
	}

	return ChatResult{
		Lines:  e.fallback.pick(lang, event, req.Actor),
		Source: "offline",
	}
}

func (e *Engine) TestLLM(ctx context.Context, cfg config.CompanionConfig) ChatResult {
	lang := cfg.Language
	if lang != "en" {
		lang = "vi"
	}
	req := ChatRequest{
		Event:         "stack5",
		Actor:         "cat",
		StackHeight:   5,
		TimeOfDay:     "night",
		ActiveEffects: []string{"cat:cape", "owl:wizard"},
	}
	if !IsLLMConfigured(cfg.LLM) {
		return ChatResult{
			Lines:  e.fallback.pick(lang, "periodic", ""),
			Source: "offline",
		}
	}
	lines, source, err := e.callLLM(ctx, cfg, req, lang)
	if err != nil {
		return ChatResult{Source: source, Err: err.Error()}
	}
	return ChatResult{Lines: lines, Source: source}
}

func buildPrompts(req ChatRequest, lang string) (string, string) {
	langInstr := "Write playful, witty, very short lines in natural Vietnamese (max 12 words per line)."
	if lang == "en" {
		langInstr = "Write playful, witty, very short lines in natural English (max 12 words per line)."
	}
	system := "You script tiny 2-to-3 line in-character banter between 5 pixel desktop pets perched above a code editor composer:\n" +
		"- cat (Mochi): dramatic, proud purple cat obsessed with standing on the 5th-floor aurora throne in its rainbow cape.\n" +
		"- shiba (Yuzu): boundless hype-man cheerleader who loves sprinting and volunteering as the tower base.\n" +
		"- frog (Kero): deadpan, chill pond philosopher who makes dry jokes about naps and carrying everyone.\n" +
		"- owl (Poko): observant nocturnal stargazer who spots bugs from high perches.\n" +
		"- bunny (Mimi): sweet, cozy daydreamer who loves soft spots, tea, and sakura petals.\n" +
		langInstr + " Return ONLY a raw JSON array of 2 or 3 objects with keys \"pet\" (one of cat,shiba,frog,owl,bunny) and \"text\"."

	effects := "none"
	if len(req.ActiveEffects) > 0 {
		effects = strings.Join(req.ActiveEffects, ", ")
	}
	actor := req.Actor
	if actor == "" {
		actor = "any"
	}
	detail := req.Detail
	if detail == "" {
		detail = "none"
	}
	user := fmt.Sprintf(
		"Scene state: event=%s, actor=%s, detail=%s, timeOfDay=%s, stackHeight=%d, isGenerating=%v, activeEffects=[%s], contextPct=%.0f%%, speed=%.0f tok/s",
		req.Event, actor, detail, req.TimeOfDay, req.StackHeight, req.IsGenerating, effects, req.ContextPct, req.SpeedTokPerSec,
	)
	if tool := sanitizePromptSnippet(req.ActiveTool, 64); tool != "" {
		user += fmt.Sprintf(", activeTool=%s", tool)
	}
	if req.SessionDurationSec > 0 {
		user += fmt.Sprintf(", sessionDuration=%s", formatSessionDuration(req.SessionDurationSec))
	}
	user += "."
	if len(req.History) > 0 {
		limit := len(req.History)
		if limit > 5 {
			limit = 5
		}
		recent := make([]string, 0, limit)
		for _, h := range req.History[len(req.History)-limit:] {
			if clean := sanitizePromptSnippet(h, 100); clean != "" {
				recent = append(recent, clean)
			}
		}
		if len(recent) > 0 {
			user += " Recent lines (do NOT repeat or closely paraphrase them): [" + strings.Join(recent, " | ") + "]."
		}
	}
	user += " Write a fun, in-character 2-3 line reaction."
	return system, user
}

func formatSessionDuration(sec int) string {
	if sec < 60 {
		return fmt.Sprintf("%ds", sec)
	}
	mins := sec / 60
	if mins < 60 {
		return fmt.Sprintf("%dm", mins)
	}
	hours := mins / 60
	rem := mins % 60
	if rem == 0 {
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%dh%dm", hours, rem)
}

func sanitizePromptSnippet(s string, max int) string {
	var b strings.Builder
	b.Grow(len(s))
	prevSpace := false
	for _, r := range strings.TrimSpace(s) {
		if unicode.IsControl(r) || unicode.IsSpace(r) {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		b.WriteRune(r)
		prevSpace = false
	}
	return truncateRunes(strings.TrimSpace(b.String()), max)
}

func (e *Engine) callLLM(ctx context.Context, cfg config.CompanionConfig, req ChatRequest, lang string) ([]ChatLine, string, error) {
	provider := resolvedProvider(cfg.LLM)
	switch provider {
	case "openai":
		lines, err := e.callOpenAI(ctx, cfg.LLM, req, lang)
		return lines, "openai", err
	case "gemini":
		lines, err := e.callGemini(ctx, cfg.LLM, req, lang)
		return lines, "gemini", err
	default:
		return nil, "offline", fmt.Errorf("no LLM provider configured")
	}
}

func (e *Engine) callOpenAI(ctx context.Context, llm config.CompanionLLMConfig, req ChatRequest, lang string) ([]ChatLine, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(llm.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultOpenAIBaseURL
	}
	model := strings.TrimSpace(llm.Model)
	if model == "" {
		model = defaultOpenAIModel
	}
	endpoint := baseURL + "/chat/completions"
	if strings.HasSuffix(baseURL, "/chat/completions") {
		endpoint = baseURL
	}

	sysPrompt, userPrompt := buildPrompts(req, lang)
	bodyObj := map[string]any{
		"model":       model,
		"temperature": 0.9,
		"max_tokens":  180,
		"messages": []map[string]string{
			{"role": "system", "content": sysPrompt},
			{"role": "user", "content": userPrompt},
		},
	}
	rawBody, err := json.Marshal(bodyObj)
	if err != nil {
		return nil, err
	}

	keys := e.keys.orderedCandidates("openai", ResolveAPIKeys(llm), e.nowFn())
	if len(keys) == 0 {
		keys = []string{""} // local Ollama/LM Studio without auth key
	}

	var lastErr error
	for _, key := range keys {
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawBody))
		if err != nil {
			return nil, err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		if key != "" {
			httpReq.Header.Set("Authorization", "Bearer "+key)
		}

		resp, err := e.client.Do(httpReq)
		if err != nil {
			lastErr = err
			continue
		}
		respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncateRunes(strings.TrimSpace(string(respBytes)), 120))
			if e.usage != nil && key != "" {
				e.usage.record("chat", model, key, 0, 0, true)
			}
			if isRetryableKeyStatus(resp.StatusCode) && key != "" {
				e.keys.markFailure(key, resp.StatusCode, e.nowFn())
				continue
			}
			return nil, lastErr
		}

		var parsed struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
			Usage struct {
				PromptTokens     int64 `json:"prompt_tokens"`
				CompletionTokens int64 `json:"completion_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal(respBytes, &parsed); err != nil {
			return nil, fmt.Errorf("invalid OpenAI response JSON: %w", err)
		}
		if len(parsed.Choices) == 0 {
			return nil, fmt.Errorf("empty OpenAI choices")
		}
		if e.usage != nil {
			e.usage.record("chat", model, key, parsed.Usage.PromptTokens, parsed.Usage.CompletionTokens, false)
		}
		return parseAndSanitizeLines(parsed.Choices[0].Message.Content)
	}
	return nil, lastErr
}

func (e *Engine) callGemini(ctx context.Context, llm config.CompanionLLMConfig, req ChatRequest, lang string) ([]ChatLine, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(llm.BaseURL), "/")
	if baseURL == "" {
		baseURL = defaultGeminiBaseURL
	}
	model := strings.TrimSpace(llm.Model)
	if model == "" {
		model = defaultGeminiModel
	}
	allKeys := ResolveAPIKeys(llm)
	if len(allKeys) == 0 {
		return nil, fmt.Errorf("missing Gemini API key")
	}
	keys := e.keys.orderedCandidates("gemini", allKeys, e.nowFn())
	endpoint := fmt.Sprintf("%s/models/%s:generateContent", baseURL, model)

	sysPrompt, userPrompt := buildPrompts(req, lang)
	bodyObj := map[string]any{
		"systemInstruction": map[string]any{
			"parts": []map[string]string{{"text": sysPrompt}},
		},
		"contents": []map[string]any{
			{
				"role":  "user",
				"parts": []map[string]string{{"text": userPrompt}},
			},
		},
		"generationConfig": map[string]any{
			"responseMimeType": "application/json",
			"temperature":      0.9,
			"maxOutputTokens":  200,
		},
	}
	rawBody, err := json.Marshal(bodyObj)
	if err != nil {
		return nil, err
	}

	var lastErr error
	for _, key := range keys {
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawBody))
		if err != nil {
			return nil, err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("x-goog-api-key", key)

		resp, err := e.client.Do(httpReq)
		if err != nil {
			lastErr = err
			continue
		}
		respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncateRunes(strings.TrimSpace(string(respBytes)), 120))
			if e.usage != nil {
				e.usage.record("chat", model, key, 0, 0, true)
			}
			if isRetryableKeyStatus(resp.StatusCode) {
				e.keys.markFailure(key, resp.StatusCode, e.nowFn())
				continue
			}
			return nil, lastErr
		}

		var parsed struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text    string `json:"text"`
						Thought bool   `json:"thought"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
			UsageMetadata struct {
				PromptTokenCount     int64 `json:"promptTokenCount"`
				CandidatesTokenCount int64 `json:"candidatesTokenCount"`
				ThoughtsTokenCount   int64 `json:"thoughtsTokenCount"`
			} `json:"usageMetadata"`
		}
		if err := json.Unmarshal(respBytes, &parsed); err != nil {
			return nil, fmt.Errorf("invalid Gemini response JSON: %w", err)
		}
		if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
			return nil, fmt.Errorf("empty Gemini candidates")
		}
		if e.usage != nil {
			outTok := parsed.UsageMetadata.CandidatesTokenCount + parsed.UsageMetadata.ThoughtsTokenCount
			e.usage.record("chat", model, key, parsed.UsageMetadata.PromptTokenCount, outTok, false)
		}
		var textParts []string
		for _, pt := range parsed.Candidates[0].Content.Parts {
			if pt.Thought || strings.TrimSpace(pt.Text) == "" {
				continue
			}
			textParts = append(textParts, pt.Text)
		}
		if len(textParts) == 0 {
			textParts = append(textParts, parsed.Candidates[0].Content.Parts[0].Text)
		}
		return parseAndSanitizeLines(strings.Join(textParts, "\n"))
	}
	return nil, lastErr
}

func parseAndSanitizeLines(raw string) ([]ChatLine, error) {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx >= 0 {
			s = s[idx+1:]
		}
		if end := strings.LastIndex(s, "```"); end >= 0 {
			s = s[:end]
		}
		s = strings.TrimSpace(s)
	}
	start := strings.IndexByte(s, '[')
	end := strings.LastIndexByte(s, ']')
	if start >= 0 && end > start {
		s = s[start : end+1]
	}

	var rawLines []struct {
		Pet  string `json:"pet"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal([]byte(s), &rawLines); err != nil {
		return nil, fmt.Errorf("could not parse dialogue JSON array: %w", err)
	}

	out := make([]ChatLine, 0, maxLinesPerDialogue)
	for _, item := range rawLines {
		pet := strings.ToLower(strings.TrimSpace(item.Pet))
		if !isValidPet(pet) {
			continue
		}
		text := sanitizeLine(item.Text)
		if text == "" {
			continue
		}
		out = append(out, ChatLine{
			Pet:        pet,
			Text:       text,
			DurationMs: computeDurationMs(text),
		})
		if len(out) >= maxLinesPerDialogue {
			break
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no valid companion lines in response")
	}
	return out, nil
}

func sanitizeLine(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	prevSpace := false
	for _, r := range strings.TrimSpace(s) {
		if unicode.IsControl(r) {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		if unicode.IsSpace(r) {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		b.WriteRune(r)
		prevSpace = false
	}
	return truncateRunes(strings.TrimSpace(b.String()), maxRunesPerLine)
}

func truncateRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	if max <= 1 {
		return string(runes[:max])
	}
	return strings.TrimSpace(string(runes[:max-1])) + "…"
}
