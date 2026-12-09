package companions

import (
	"math"
	"path/filepath"
	"testing"
	"time"
)

func TestUsageTrackerRecordPersistRolloverAndReset(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "companions-usage.json")
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

	tr := newUsageTracker(path, func() time.Time { return now })
	kr := newKeyRotator()

	tr.record("chat", "gemini-2.5-flash-lite", "AIzaSyKeyOne1111", 1000, 200, false)
	tr.record("decision", "gemini-decision-1", "AIzaSyKeyTwo2222", 500, 0, false)
	kr.markFailure("AIzaSyKeyOne1111", 429, now)
	tr.record("chat", "gemini-2.5-flash-lite", "AIzaSyKeyOne1111", 0, 0, true)

	snap := tr.snapshot([]string{"AIzaSyKeyOne1111", "AIzaSyKeyTwo2222"}, kr)
	if snap.Today.Requests != 2 || snap.Total.Requests != 2 {
		t.Fatalf("expected 2 requests, got today=%+v total=%+v", snap.Today, snap.Total)
	}
	if snap.Chat.InputTokens != 1000 || snap.Chat.OutputTokens != 200 || snap.Decision.InputTokens != 500 || snap.Decision.OutputTokens != 0 {
		t.Fatalf("unexpected bucket tokens: chat=%+v decision=%+v", snap.Chat, snap.Decision)
	}
	// Expected cost: (1000*0.10 + 200*0.40)/1e6 + (500*0.10)/1e6 = 0.00018 + 0.00005 = 0.00023
	if math.Abs(snap.Total.EstCostUSD-0.00023) > 1e-9 {
		t.Fatalf("unexpected est cost: %.8f", snap.Total.EstCostUSD)
	}
	if len(snap.Keys) != 2 || snap.Keys[0].MaskedKey != "AIzaSy••••1111" || snap.Keys[0].Errors != 1 || snap.Keys[0].CooldownSec != 60 {
		t.Fatalf("unexpected key summaries: %+v", snap.Keys)
	}

	// Reload from disk on next day -> Today resets, Total persists.
	now = now.Add(24 * time.Hour)
	tr2 := newUsageTracker(path, func() time.Time { return now })
	snap2 := tr2.snapshot([]string{"AIzaSyKeyOne1111"}, kr)
	if snap2.Today.Requests != 0 || snap2.Total.Requests != 2 {
		t.Fatalf("expected daily rollover with total preserved, got today=%+v total=%+v", snap2.Today, snap2.Total)
	}

	// Reset wipes all counters.
	tr2.reset()
	snap3 := tr2.snapshot([]string{"AIzaSyKeyOne1111"}, kr)
	if snap3.Total.Requests != 0 || snap3.Chat.Requests != 0 || snap3.Decision.Requests != 0 {
		t.Fatalf("expected reset to zero all counters, got %+v", snap3)
	}
}
