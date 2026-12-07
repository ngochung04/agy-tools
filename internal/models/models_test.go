package models

import "testing"

func TestResolveLimitAndThresholds(t *testing.T) {
	if r := ResolveLimit("gemini-4-neon-high", nil); r.Limit != 512_000 || r.IsEstimated {
		t.Fatalf("unexpected gemini 4 limit: %+v", r)
	}
	if r := ResolveLimit("gemini-pro-orchestrator-neon", nil); r.Limit != 512_000 || r.IsEstimated {
		t.Fatalf("unexpected orchestrator limit: %+v", r)
	}
	if r := ResolveLimit("gemini-3-pro", nil); r.Limit != 1_000_000 || r.IsEstimated {
		t.Fatalf("unexpected gemini 3 limit: %+v", r)
	}
	if r := ResolveLimit("claude-sonnet-4-5", nil); r.Limit != 200_000 || r.Source != "builtin" {
		t.Fatalf("unexpected claude 200k limit: %+v", r)
	}
	if r := ResolveLimit("Claude Opus 4.6 1M", nil); r.Limit != 1_000_000 {
		t.Fatalf("unexpected claude 1m limit: %+v", r)
	}
	if r := ResolveLimit("unknown-model", nil); r.Limit != FallbackLimit || !r.IsEstimated {
		t.Fatalf("unexpected fallback: %+v", r)
	}
	if r := ResolveLimit("gemini-4-neon-high", map[string]int{"gemini-4-neon-*": 2_000_000}); r.Limit != 2_000_000 || r.Source != "override" {
		t.Fatalf("unexpected override: %+v", r)
	}
	if ThresholdLevel(69.9, 70, 85) != "normal" || ThresholdLevel(70, 70, 85) != "warn" || ThresholdLevel(85, 70, 85) != "critical" {
		t.Fatal("threshold classification failed")
	}
}
