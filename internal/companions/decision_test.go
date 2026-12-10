package companions

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"agy-composer/internal/config"
)

func TestDecideGeminiDecisionsAPI(t *testing.T) {
	var gotPath, gotKey, gotModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-goog-api-key")
		var body struct {
			Model     string         `json:"model"`
			Input     string         `json:"input"`
			Questions map[string]any `json:"questions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
		}
		gotModel = body.Model

		resp := map[string]any{
			"answers": map[string]any{
				"build_tower":  map[string]any{"type": "noul", "noul": 0.88, "confidence": 0.92},
				"should_chat":  map[string]any{"type": "noul", "noul": 0.74, "confidence": 0.85},
				"cat_action":   map[string]any{"type": "choice", "choice": "trick", "confidence": 0.91},
				"shiba_action": map[string]any{"type": "choice", "choice": "zoomies", "confidence": 0.87},
				"frog_action":  map[string]any{"type": "choice", "choice": "prop_chill", "confidence": 0.82},
				"owl_action":   map[string]any{"type": "choice", "choice": "dance", "confidence": 0.79},
				"bunny_action": map[string]any{"type": "choice", "choice": "climb", "confidence": 0.84},
			},
			"usageMetadata": map[string]any{"promptTokenCount": 120, "candidatesTokenCount": 0, "totalTokenCount": 120},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 9, 9, 55, 0, 0, time.UTC)
	eng := NewEngine(srv.Client())
	eng.nowFn = func() time.Time { return now }

	cfg := config.DefaultConfig().Companions
	cfg.DecisionEnabled = true
	cfg.LLM = config.CompanionLLMConfig{
		Provider: "gemini",
		BaseURL:  srv.URL + "/v1beta",
		APIKey:   "AIza-decision-test",
	}

	plan := eng.Decide(context.Background(), cfg, DecisionRequest{
		TimeOfDay:      "night",
		Hour:           22,
		IsGenerating:   true,
		ContextPct:     65,
		SpeedTokPerSec: 90,
		StackHeight:    2,
		RecentEvent:    "generating",
	}, false)

	if gotPath != "/v1beta/decisions" {
		t.Fatalf("unexpected path: %q", gotPath)
	}
	if gotKey != "AIza-decision-test" {
		t.Fatalf("unexpected x-goog-api-key: %q", gotKey)
	}
	if gotModel != "gemini-decision-1" {
		t.Fatalf("unexpected model: %q", gotModel)
	}
	if plan.Err != "" || plan.Source != "gemini-decision-1" {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	if !plan.BuildTower || !plan.ShouldChat {
		t.Fatalf("expected BuildTower=true and ShouldChat=true, got %+v", plan)
	}
	if plan.Actions["cat"] != "trick" || plan.Actions["shiba"] != "zoomies" || plan.Actions["frog"] != "prop_chill" || plan.Actions["owl"] != "dance" || plan.Actions["bunny"] != "climb" {
		t.Fatalf("unexpected actions map: %+v", plan.Actions)
	}

	// Cooldown skips immediate second call unless bypassed.
	skipped := eng.Decide(context.Background(), cfg, DecisionRequest{TimeOfDay: "night"}, false)
	if skipped.Source != "skipped" {
		t.Fatalf("expected second immediate decision to be skipped, got %+v", skipped)
	}

	// Custom decisionModel is sent in request body and reported in Source.
	cfg.DecisionModel = "gemini-decision-custom"
	customPlan := eng.Decide(context.Background(), cfg, DecisionRequest{TimeOfDay: "day"}, true)
	if gotModel != "gemini-decision-custom" || customPlan.Source != "gemini-decision-custom" {
		t.Fatalf("expected custom decision model, gotModel=%q source=%q", gotModel, customPlan.Source)
	}
	if snap := eng.UsageSnapshot(cfg); snap.Decision.InputTokens == 0 || snap.Decision.EstCostUSD <= 0 {
		t.Fatalf("expected non-zero decision token usage and est cost, got %+v", snap.Decision)
	}
}

func TestDecideHTTPErrorReturnsError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("invalid key"))
	}))
	defer srv.Close()

	eng := NewEngine(srv.Client())
	cfg := config.DefaultConfig().Companions
	cfg.LLM = config.CompanionLLMConfig{Provider: "gemini", BaseURL: srv.URL + "/v1beta"}
	cfg.DecisionAPIKey = "bad-key"

	plan := eng.TestDecision(context.Background(), cfg)
	if plan.Err == "" {
		t.Fatalf("expected HTTP 401 error in TestDecision, got %+v", plan)
	}
}

func TestDecideBudgetCapSkipsHTTPAndTestDecisionBypasses(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		resp := map[string]any{
			"answers": map[string]any{
				"build_tower": map[string]any{"type": "noul", "noul": 0.2, "confidence": 0.9},
				"should_chat": map[string]any{"type": "noul", "noul": 0.1, "confidence": 0.9},
				"cat_action":  map[string]any{"type": "choice", "choice": "stand", "confidence": 0.9},
			},
			"usageMetadata": map[string]any{"promptTokenCount": 100, "totalTokenCount": 100},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	eng := NewEngine(srv.Client())
	cfg := config.DefaultConfig().Companions
	cfg.DecisionEnabled = true
	cfg.DailyMaxRequests = 1
	cfg.LLM = config.CompanionLLMConfig{Provider: "gemini", BaseURL: srv.URL + "/v1beta", APIKey: "AIza-budget"}

	first := eng.Decide(context.Background(), cfg, DecisionRequest{TimeOfDay: "day"}, true)
	if first.Err != "" || calls != 1 {
		t.Fatalf("expected first Decide to succeed, got %+v calls=%d", first, calls)
	}

	second := eng.Decide(context.Background(), cfg, DecisionRequest{TimeOfDay: "day"}, true)
	if second.Source != "budget_exceeded" || second.Err == "" || calls != 1 {
		t.Fatalf("expected second Decide to hit budget cap without HTTP call, got %+v calls=%d", second, calls)
	}

	// TestDecision bypasses daily budget cap.
	manual := eng.TestDecision(context.Background(), cfg)
	if manual.Err != "" || calls != 2 {
		t.Fatalf("expected TestDecision to bypass budget cap, got %+v calls=%d", manual, calls)
	}
}
