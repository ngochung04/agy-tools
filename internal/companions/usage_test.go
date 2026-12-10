package companions

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"agy-composer/internal/config"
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

	// Flush before reloading from disk on next day -> Today resets, Total persists.
	tr.Flush()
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

func TestUsageTrackerDebouncedPersistenceSetPathAndReset(t *testing.T) {
	dir := t.TempDir()
	path1 := filepath.Join(dir, "usage1.json")
	path2 := filepath.Join(dir, "usage2.json")
	now := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)

	tr := newUsageTracker(path1, func() time.Time { return now })
	tr.saveDebounce = 80 * time.Millisecond

	// Rapid record() calls coalesce and do not write synchronously.
	tr.record("chat", "gemini-2.5-flash-lite", "AIzaSyKeyOne1111", 100, 50, false)
	tr.record("chat", "gemini-2.5-flash-lite", "AIzaSyKeyOne1111", 200, 50, false)
	if _, err := os.Stat(path1); !os.IsNotExist(err) {
		t.Fatalf("expected debounced record not to write synchronously, stat err=%v", err)
	}

	// setPath() cancels pending saveTimer for path1 and switches cleanly to path2.
	tr.setPath(path2)
	time.Sleep(120 * time.Millisecond)
	if _, err := os.Stat(path1); !os.IsNotExist(err) {
		t.Fatalf("expected setPath to cancel pending saveTimer on path1, stat err=%v", err)
	}

	// Record on path2 and verify debounce eventually writes it.
	tr.record("chat", "gemini-2.5-flash-lite", "AIzaSyKeyOne1111", 300, 100, false)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path2); err == nil {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if _, err := os.Stat(path2); err != nil {
		t.Fatalf("expected debounced timer to persist path2: %v", err)
	}

	// Flush() writes immediately without waiting for debounce.
	tr.saveDebounce = 10 * time.Second
	tr.record("decision", "gemini-decision-1", "AIzaSyKeyTwo2222", 500, 0, false)
	tr.Flush()
	reloaded := newUsageTracker(path2, func() time.Time { return now })
	if snap := reloaded.snapshot(nil, nil); snap.Total.Requests != 4 {
		t.Fatalf("expected Flush() to persist 4 requests immediately, got %+v", snap.Total)
	}

	// reset() cancels pending timer and persists zeroed state immediately.
	tr.record("chat", "gemini-2.5-flash-lite", "AIzaSyKeyOne1111", 100, 20, false)
	tr.reset()
	reloaded2 := newUsageTracker(path2, func() time.Time { return now })
	if snap := reloaded2.snapshot(nil, nil); snap.Total.Requests != 0 {
		t.Fatalf("expected reset() to persist 0 requests immediately, got %+v", snap.Total)
	}

	// Budget cap checks.
	tr.record("chat", "gemini-2.5-flash-lite", "AIzaSyKeyOne1111", 1_000_000, 0, false) // $0.10 = 2550 VND
	cfg := config.DefaultConfig().Companions
	cfg.DailyMaxRequests = 1
	if !tr.isBudgetExceeded(cfg) {
		t.Fatalf("expected DailyMaxRequests=1 to mark budget exceeded")
	}
	cfg.DailyMaxRequests = 0
	cfg.DailyMaxVND = 2500
	if !tr.isBudgetExceeded(cfg) {
		t.Fatalf("expected DailyMaxVND=2500 to mark budget exceeded")
	}
	cfg.DailyMaxVND = 5000
	if tr.isBudgetExceeded(cfg) {
		t.Fatalf("expected DailyMaxVND=5000 not to be exceeded yet")
	}
}
