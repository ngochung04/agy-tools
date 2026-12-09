package companions

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"agy-composer/internal/config"
)

func TestParseAPIKeys(t *testing.T) {
	got := ParseAPIKeys("  k1, k2\nk3 ; k1 \r\n , k4 ")
	want := []string{"k1", "k2", "k3", "k4"}
	if len(got) != len(want) {
		t.Fatalf("ParseAPIKeys len=%d want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("idx %d got %q want %q", i, got[i], want[i])
		}
	}
	if m := MaskAPIKey("AIzaSyAbCdEfGhIjKlMn1234"); m != "AIzaSy••••1234" {
		t.Fatalf("unexpected masked key: %q", m)
	}
	if m := MaskAPIKey("shortkey"); m != "sh••••ey" {
		t.Fatalf("unexpected short masked key: %q", m)
	}
	merged := MergeAPIKeys("k1\nk2", "k2, k3")
	if merged != "k1\nk2\nk3" {
		t.Fatalf("unexpected MergeAPIKeys: %q", merged)
	}
	removed := RemoveAPIKeyAt("k1\nk2\nk3", []int{1})
	if removed != "k1\nk3" {
		t.Fatalf("unexpected RemoveAPIKeyAt: %q", removed)
	}
}

func TestMultiKeyRoundRobinAnd429Failover(t *testing.T) {
	var mu sync.Mutex
	seenKeys := []string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("x-goog-api-key")
		mu.Lock()
		seenKeys = append(seenKeys, key)
		mu.Unlock()

		// Simulate key-1 hitting 429 quota exceeded.
		if key == "key-1" {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte("RESOURCE_EXHAUSTED"))
			return
		}
		resp := map[string]any{
			"candidates": []map[string]any{
				{
					"content": map[string]any{
						"parts": []map[string]any{
							{"text": `[{"pet":"cat","text":"Đổi key mượt mà quá!"}]`},
						},
					},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	eng := NewEngine(srv.Client())
	eng.nowFn = func() time.Time { return now }

	cfg := config.DefaultConfig().Companions
	cfg.LLM = config.CompanionLLMConfig{
		Provider: "gemini",
		BaseURL:  srv.URL + "/v1beta",
		Model:    "gemini-2.5-flash-lite",
		APIKey:   "key-1, key-2\nkey-3",
	}

	// Call 1: starts with key-1 -> 429 -> immediately fails over to key-2 and succeeds!
	r1 := eng.Generate(context.Background(), cfg, ChatRequest{Event: "periodic"}, true)
	if r1.Source != "gemini" || len(r1.Lines) != 1 {
		t.Fatalf("expected failover to succeed on gemini, got %+v", r1)
	}

	// Call 2: key-1 is in cooldown, round-robin rotates to key-3 (or key-2) without retrying key-1.
	r2 := eng.Generate(context.Background(), cfg, ChatRequest{Event: "periodic"}, true)
	if r2.Source != "gemini" {
		t.Fatalf("expected second call to succeed on gemini, got %+v", r2)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(seenKeys) != 3 || seenKeys[0] != "key-1" || seenKeys[1] != "key-2" {
		t.Fatalf("expected [key-1, key-2, key-2/3], got %v", seenKeys)
	}
	if seenKeys[2] == "key-1" {
		t.Fatalf("expected cooled-down key-1 to be skipped on call 2, got %v", seenKeys)
	}
}

func TestDecisionsMultiKeyFailover(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("x-goog-api-key")
		seen = append(seen, key)
		if key == "dkey-1" {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte("quota exceeded"))
			return
		}
		resp := map[string]any{
			"answers": map[string]any{
				"build_tower": map[string]any{"type": "noul", "noul": 0.9, "confidence": 0.9},
				"should_chat": map[string]any{"type": "noul", "noul": 0.2, "confidence": 0.9},
				"cat_action":  map[string]any{"type": "choice", "choice": "dance", "confidence": 0.9},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	eng := NewEngine(srv.Client())
	cfg := config.DefaultConfig().Companions
	cfg.LLM = config.CompanionLLMConfig{
		Provider: "gemini",
		BaseURL:  srv.URL + "/v1beta",
		APIKey:   "dkey-1,dkey-2",
	}

	plan := eng.TestDecision(context.Background(), cfg)
	if plan.Err != "" || !plan.BuildTower || plan.Actions["cat"] != "dance" {
		t.Fatalf("expected Decisions failover to succeed, got %+v", plan)
	}
	if len(seen) != 2 || seen[0] != "dkey-1" || seen[1] != "dkey-2" {
		t.Fatalf("expected [dkey-1, dkey-2], got %v", seen)
	}
}
