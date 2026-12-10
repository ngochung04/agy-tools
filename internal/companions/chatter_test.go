package companions

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"agy-composer/internal/config"
)

func TestGenerateOfflineFallbackAndNoImmediateRepeats(t *testing.T) {
	eng := NewEngine(nil)
	cfg := config.DefaultConfig().Companions

	events := []string{"stack5", "cape", "generating", "high_context", "self_stack", "dismount", "highfive", "zoomies", "periodic"}
	for _, lang := range []string{"vi", "en"} {
		cfg.Language = lang
		for _, ev := range events {
			res := eng.Generate(context.Background(), cfg, ChatRequest{
				Event:       ev,
				StackHeight: 5,
				TimeOfDay:   "night",
				ContextPct:  88,
			}, true)
			if res.Source != "offline" {
				t.Fatalf("lang=%s event=%s expected offline source, got %q", lang, ev, res.Source)
			}
			if len(res.Lines) < 2 || len(res.Lines) > 3 {
				t.Fatalf("lang=%s event=%s expected 2..3 lines, got %d", lang, ev, len(res.Lines))
			}
			for _, ln := range res.Lines {
				if !isValidPet(ln.Pet) {
					t.Fatalf("invalid pet %q in %+v", ln.Pet, ln)
				}
				if strings.TrimSpace(ln.Text) == "" {
					t.Fatalf("empty text in %+v", ln)
				}
				if ln.DurationMs < 2800 || ln.DurationMs > 4500 {
					t.Fatalf("duration out of range: %d", ln.DurationMs)
				}
			}
		}
		// Actor-specific trick lines start with the acting companion.
		for _, actor := range []string{"cat", "shiba", "frog", "owl", "bunny"} {
			tr := eng.Generate(context.Background(), cfg, ChatRequest{Event: "trick", Actor: actor}, true)
			if len(tr.Lines) == 0 || tr.Lines[0].Pet != actor {
				t.Fatalf("lang=%s actor=%s expected first trick line from actor, got %+v", lang, actor, tr.Lines)
			}
		}
	}

	// Consecutive periodic calls should avoid immediate repeat.
	cfg.Language = "vi"
	r1 := eng.Generate(context.Background(), cfg, ChatRequest{Event: "periodic", TimeOfDay: "day"}, true)
	r2 := eng.Generate(context.Background(), cfg, ChatRequest{Event: "periodic", TimeOfDay: "day"}, true)
	if len(r1.Lines) > 0 && len(r2.Lines) > 0 && r1.Lines[0].Text == r2.Lines[0].Text {
		t.Fatalf("expected consecutive periodic offline chats to differ, both started with %q", r1.Lines[0].Text)
	}
}

func TestGenerateOpenAICompatible(t *testing.T) {
	var gotPath, gotAuth string
	longLine := strings.Repeat("a", 120)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		resp := map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": "```json\n" +
							`[{"pet":"cat","text":"Áo choàng đẹp quá!"},` +
							`{"pet":"dragon","text":"should be dropped"},` +
							`{"pet":"shiba","text":"` + longLine + `"},` +
							`{"pet":"frog","text":"Ồ đỉnh thật"},` +
							`{"pet":"owl","text":"extra 4th line dropped"}]` +
							"\n```",
					},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	eng := NewEngine(srv.Client())
	cfg := config.DefaultConfig().Companions
	cfg.LLM = config.CompanionLLMConfig{
		Provider: "openai",
		BaseURL:  srv.URL + "/v1",
		Model:    "qwen2.5:1.5b",
		APIKey:   "sk-demo",
	}

	res := eng.Generate(context.Background(), cfg, ChatRequest{
		Event:       "stack5",
		StackHeight: 5,
		TimeOfDay:   "night",
	}, true)

	if gotPath != "/v1/chat/completions" {
		t.Fatalf("unexpected path: %q", gotPath)
	}
	if gotAuth != "Bearer sk-demo" {
		t.Fatalf("unexpected auth header: %q", gotAuth)
	}
	if res.Source != "openai" {
		t.Fatalf("expected source openai, got %q (err=%s)", res.Source, res.Err)
	}
	if len(res.Lines) != 3 {
		t.Fatalf("expected 3 sanitized lines, got %d: %+v", len(res.Lines), res.Lines)
	}
	if res.Lines[0].Pet != "cat" || res.Lines[1].Pet != "shiba" || res.Lines[2].Pet != "frog" {
		t.Fatalf("unexpected pets: %+v", res.Lines)
	}
	if utf8.RuneCountInString(res.Lines[1].Text) > 80 {
		t.Fatalf("expected line truncated to <=80 runes, got %d", utf8.RuneCountInString(res.Lines[1].Text))
	}
}

func TestGenerateGemini(t *testing.T) {
	var gotPath, gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-goog-api-key")
		resp := map[string]any{
			"candidates": []map[string]any{
				{
					"content": map[string]any{
						"parts": []map[string]any{
							{"text": `[{"pet":"owl","text":"Trăng đêm nay sáng ghê."},{"pet":"cat","text":"Sáng hơn cả code chạy 1 phát ăn luôn."}]`},
						},
					},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	eng := NewEngine(srv.Client())
	cfg := config.DefaultConfig().Companions
	cfg.LLM = config.CompanionLLMConfig{
		Provider: "gemini",
		BaseURL:  srv.URL + "/v1beta",
		Model:    "gemini-2.5-flash-lite",
		APIKey:   "AIza-test",
	}

	res := eng.Generate(context.Background(), cfg, ChatRequest{Event: "day_night", TimeOfDay: "night"}, true)
	if gotPath != "/v1beta/models/gemini-2.5-flash-lite:generateContent" {
		t.Fatalf("unexpected gemini path: %q", gotPath)
	}
	if gotKey != "AIza-test" {
		t.Fatalf("unexpected gemini key header: %q", gotKey)
	}
	if res.Source != "gemini" || len(res.Lines) != 2 {
		t.Fatalf("unexpected gemini result: %+v", res)
	}

	// Gemini thinking model: parts[0] has thought=true, parts[1] has JSON answer.
	srvThink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]any{
			"candidates": []map[string]any{
				{
					"content": map[string]any{
						"parts": []map[string]any{
							{"text": "thinking about witty cat banter...", "thought": true},
							{"text": `[{"pet":"cat","text":"Mèo đang suy nghĩ sâu sắc."}]`},
						},
					},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srvThink.Close()
	cfg.LLM.BaseURL = srvThink.URL + "/v1beta"
	resThink := eng.Generate(context.Background(), cfg, ChatRequest{Event: "periodic"}, true)
	if resThink.Source != "gemini" || len(resThink.Lines) != 1 || resThink.Lines[0].Pet != "cat" {
		t.Fatalf("expected thinking part skipped, got %+v", resThink)
	}
}

func TestGenerateFallsBackOnHTTPErrorOrMalformedJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	}))
	defer srv.Close()

	eng := NewEngine(srv.Client())
	cfg := config.DefaultConfig().Companions
	cfg.LLM = config.CompanionLLMConfig{
		Provider: "openai",
		BaseURL:  srv.URL + "/v1",
		Model:    "test-model",
	}

	// Normal Generate falls back silently to offline bank.
	res := eng.Generate(context.Background(), cfg, ChatRequest{Event: "generating", IsGenerating: true}, true)
	if res.Source != "offline" || len(res.Lines) == 0 {
		t.Fatalf("expected offline fallback on HTTP 500, got %+v", res)
	}

	// TestLLM reports the actual error for the Settings UI.
	testRes := eng.TestLLM(context.Background(), cfg)
	if testRes.Err == "" {
		t.Fatalf("expected TestLLM to return error on HTTP 500, got %+v", testRes)
	}

	// Malformed JSON output also falls back cleanly on Generate and errors on TestLLM.
	srvBad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": "not json at all"}}},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srvBad.Close()
	cfg.LLM.BaseURL = srvBad.URL + "/v1"
	resBad := eng.Generate(context.Background(), cfg, ChatRequest{Event: "periodic"}, true)
	if resBad.Source != "offline" || len(resBad.Lines) == 0 {
		t.Fatalf("expected offline fallback on malformed JSON, got %+v", resBad)
	}
	testBad := eng.TestLLM(context.Background(), cfg)
	if testBad.Err == "" {
		t.Fatalf("expected TestLLM error on malformed JSON, got %+v", testBad)
	}
}

func TestGenerateCooldownAndBypass(t *testing.T) {
	now := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	eng := NewEngine(nil)
	eng.nowFn = func() time.Time { return now }

	cfg := config.DefaultConfig().Companions
	cfg.ChatIntervalSec = 60

	first := eng.Generate(context.Background(), cfg, ChatRequest{Event: "periodic"}, false)
	if len(first.Lines) == 0 {
		t.Fatalf("expected first periodic chat to succeed")
	}

	// Within 60s, periodic should be skipped.
	now = now.Add(20 * time.Second)
	second := eng.Generate(context.Background(), cfg, ChatRequest{Event: "periodic"}, false)
	if len(second.Lines) != 0 {
		t.Fatalf("expected periodic call inside cooldown to be skipped, got %+v", second)
	}

	// Interactive event after 15s floor should fire.
	ev := eng.Generate(context.Background(), cfg, ChatRequest{Event: "stack5", StackHeight: 5}, false)
	if len(ev.Lines) == 0 {
		t.Fatalf("expected interactive stack5 event after 20s to fire")
	}

	// Immediate interactive event (<15s) should be throttled unless bypassCooldown=true.
	now = now.Add(5 * time.Second)
	throttled := eng.Generate(context.Background(), cfg, ChatRequest{Event: "cape"}, false)
	if len(throttled.Lines) != 0 {
		t.Fatalf("expected rapid event within 15s to be throttled, got %+v", throttled)
	}
	bypassed := eng.Generate(context.Background(), cfg, ChatRequest{Event: "cape"}, true)
	if len(bypassed.Lines) == 0 {
		t.Fatalf("expected bypassCooldown=true to generate lines")
	}

	// req.Force=true also bypasses the 45s periodic cooldown within 5s.
	forced := eng.Generate(context.Background(), cfg, ChatRequest{Event: "periodic", Force: true}, false)
	if len(forced.Lines) == 0 {
		t.Fatalf("expected req.Force=true to bypass periodic cooldown")
	}
}

func TestOfflineProviderWithBaseURLAndBudgetCapAndDevContext(t *testing.T) {
	calls := 0
	var gotUserPrompt string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		for _, m := range body.Messages {
			if m.Role == "user" {
				gotUserPrompt = m.Content
			}
		}
		resp := map[string]any{
			"choices": []map[string]any{
				{"message": map[string]any{"content": `[{"pet":"owl","text":"Checking grep results!"}]`}},
			},
			"usage": map[string]any{"prompt_tokens": 100, "completion_tokens": 50},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	eng := NewEngine(srv.Client())
	cfg := config.DefaultConfig().Companions

	// 1. Provider="" or "offline" with non-empty BaseURL must stay offline and never hit HTTP.
	cfg.LLM = config.CompanionLLMConfig{
		Provider: "",
		BaseURL:  srv.URL + "/v1",
		Model:    "qwen2.5:1.5b",
	}
	offRes := eng.Generate(context.Background(), cfg, ChatRequest{Event: "periodic"}, true)
	if offRes.Source != "offline" || calls != 0 {
		t.Fatalf("expected provider='' with non-empty BaseURL to stay offline, got source=%q calls=%d", offRes.Source, calls)
	}
	cfg.LLM.Provider = "offline"
	offRes2 := eng.Generate(context.Background(), cfg, ChatRequest{Event: "periodic"}, true)
	if offRes2.Source != "offline" || calls != 0 {
		t.Fatalf("expected provider='offline' with non-empty BaseURL to stay offline, got source=%q calls=%d", offRes2.Source, calls)
	}

	// 2. OpenAI provider includes activeTool, sessionDuration, and history in user prompt.
	cfg.LLM.Provider = "openai"
	res := eng.Generate(context.Background(), cfg, ChatRequest{
		Event:              "tool_running",
		ActiveTool:         "grep_search",
		SessionDurationSec: 1500,
		History:            []string{"Old line one", "Old line two"},
	}, true)
	if res.Source != "openai" || calls != 1 {
		t.Fatalf("expected 1 openai call, got source=%q calls=%d", res.Source, calls)
	}
	if !strings.Contains(gotUserPrompt, "activeTool=grep_search") ||
		!strings.Contains(gotUserPrompt, "sessionDuration=25m") ||
		!strings.Contains(gotUserPrompt, "Old line one") ||
		!strings.Contains(gotUserPrompt, "Old line two") {
		t.Fatalf("expected prompt enrichment with activeTool/sessionDuration/history, got: %s", gotUserPrompt)
	}

	// 3. Budget cap skips HTTP call and falls back to offline, while TestLLM still works.
	cfg.DailyMaxRequests = 1
	budgetRes := eng.Generate(context.Background(), cfg, ChatRequest{Event: "error_recovered"}, true)
	if budgetRes.Source != "offline" || calls != 1 || len(budgetRes.Lines) == 0 {
		t.Fatalf("expected budget cap to skip HTTP (calls=%d) and return offline fallback, got %+v", calls, budgetRes)
	}
	testRes := eng.TestLLM(context.Background(), cfg)
	if testRes.Err != "" || testRes.Source != "openai" || calls != 2 {
		t.Fatalf("expected TestLLM to bypass budget cap, got %+v calls=%d", testRes, calls)
	}

	// VND cap check.
	cfg.DailyMaxRequests = 0
	cfg.DailyMaxVND = 0.01 // 2 requests already used > 0.01 VND
	vndRes := eng.Generate(context.Background(), cfg, ChatRequest{Event: "health_break"}, true)
	if vndRes.Source != "offline" || calls != 2 {
		t.Fatalf("expected DailyMaxVND cap to fall back to offline, got %+v calls=%d", vndRes, calls)
	}

	// 4. Offline bank has distinct lines for error_recovered and health_break in vi & en.
	cfg.LLM.Provider = ""
	for _, lang := range []string{"vi", "en"} {
		cfg.Language = lang
		for _, ev := range []string{"error_recovered", "health_break"} {
			r := eng.Generate(context.Background(), cfg, ChatRequest{Event: ev}, true)
			if r.Source != "offline" || len(r.Lines) < 2 {
				t.Fatalf("expected offline lines for %s/%s, got %+v", lang, ev, r)
			}
		}
	}
}
