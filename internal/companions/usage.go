package companions

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"agy-composer/internal/config"
)

const (
	VNDPerUSD                = 25500.0
	defaultUsageSaveDebounce = 5 * time.Second
)

type UsageBucket struct {
	Requests     int     `json:"requests"`
	InputTokens  int64   `json:"inputTokens"`
	OutputTokens int64   `json:"outputTokens"`
	EstCostUSD   float64 `json:"estCostUsd"`
}

type KeyUsageSummary struct {
	MaskedKey   string `json:"maskedKey"`
	Requests    int    `json:"requests"`
	Errors      int    `json:"errors"`
	CooldownSec int    `json:"cooldownSec"`
}

type UsageSnapshot struct {
	TodayDate string            `json:"todayDate"`
	Today     UsageBucket       `json:"today"`
	Total     UsageBucket       `json:"total"`
	Chat      UsageBucket       `json:"chat"`
	Decision  UsageBucket       `json:"decision"`
	Keys      []KeyUsageSummary `json:"keys,omitempty"`
}

type persistedKeyStats struct {
	Requests int `json:"requests"`
	Errors   int `json:"errors"`
}

type persistedUsage struct {
	TodayDate string                       `json:"todayDate"`
	Today     UsageBucket                  `json:"today"`
	Total     UsageBucket                  `json:"total"`
	Chat      UsageBucket                  `json:"chat"`
	Decision  UsageBucket                  `json:"decision"`
	ByKey     map[string]persistedKeyStats `json:"byKey,omitempty"`
}

// EstimateCostUSD returns an estimated USD cost based on public Gemini API rates.
func EstimateCostUSD(model string, inputTokens, outputTokens int64) float64 {
	m := strings.ToLower(strings.TrimSpace(model))
	var inPerM, outPerM float64
	switch {
	case strings.Contains(m, "decision"):
		inPerM, outPerM = 0.10, 0.0
	case strings.Contains(m, "flash-lite"):
		inPerM, outPerM = 0.10, 0.40
	case strings.Contains(m, "flash"):
		inPerM, outPerM = 0.30, 2.50
	case strings.Contains(m, "pro"):
		inPerM, outPerM = 1.25, 10.00
	default:
		inPerM, outPerM = 0.10, 0.40
	}
	return (float64(inputTokens)*inPerM + float64(outputTokens)*outPerM) / 1_000_000.0
}

type usageTracker struct {
	mu           sync.Mutex
	path         string
	nowFn        func() time.Time
	saveDebounce time.Duration
	saveTimer    *time.Timer
	dirty        bool
	data         persistedUsage
}

func newUsageTracker(path string, nowFn func() time.Time) *usageTracker {
	if nowFn == nil {
		nowFn = time.Now
	}
	u := &usageTracker{
		path:         path,
		nowFn:        nowFn,
		saveDebounce: defaultUsageSaveDebounce,
		data: persistedUsage{
			TodayDate: nowFn().Format("2006-01-02"),
			ByKey:     map[string]persistedKeyStats{},
		},
	}
	u.loadLocked()
	return u
}

func (u *usageTracker) setPath(path string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.saveTimer != nil {
		u.saveTimer.Stop()
		u.saveTimer = nil
	}
	u.dirty = false
	u.path = path
	u.loadLocked()
}

func (u *usageTracker) Flush() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.saveTimer != nil {
		u.saveTimer.Stop()
		u.saveTimer = nil
	}
	if !u.dirty || u.path == "" {
		u.dirty = false
		return
	}
	u.saveLocked()
	u.dirty = false
}

func (u *usageTracker) isBudgetExceeded(cfg config.CompanionConfig) bool {
	u.mu.Lock()
	u.rolloverLocked(u.nowFn())
	reqs := u.data.Today.Requests
	costUSD := u.data.Today.EstCostUSD
	u.mu.Unlock()
	if cfg.DailyMaxRequests > 0 && reqs >= cfg.DailyMaxRequests {
		return true
	}
	if cfg.DailyMaxVND > 0 && costUSD*VNDPerUSD >= cfg.DailyMaxVND {
		return true
	}
	return false
}

func (u *usageTracker) loadLocked() {
	if u.path == "" {
		return
	}
	raw, err := os.ReadFile(u.path)
	if err != nil {
		return
	}
	var p persistedUsage
	if err := json.Unmarshal(raw, &p); err != nil {
		return
	}
	if p.ByKey == nil {
		p.ByKey = map[string]persistedKeyStats{}
	}
	u.data = p
	u.rolloverLocked(u.nowFn())
}

func (u *usageTracker) rolloverLocked(now time.Time) {
	today := now.Format("2006-01-02")
	if u.data.TodayDate != today {
		u.data.TodayDate = today
		u.data.Today = UsageBucket{}
	}
}

func (u *usageTracker) saveLocked() {
	if u.path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(u.path), 0o755); err != nil {
		return
	}
	b, err := json.MarshalIndent(u.data, "", "  ")
	if err != nil {
		return
	}
	b = append(b, '\n')
	tmp := fmt.Sprintf("%s.%d.tmp", u.path, os.Getpid())
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return
	}
	if err := os.Rename(tmp, u.path); err != nil {
		_ = os.Remove(tmp)
	}
}

func addBucket(b *UsageBucket, inTok, outTok int64, cost float64) {
	b.Requests++
	b.InputTokens += inTok
	b.OutputTokens += outTok
	b.EstCostUSD += cost
}

func (u *usageTracker) record(kind, model, rawKey string, inTok, outTok int64, isErr bool) {
	now := u.nowFn()
	cost := EstimateCostUSD(model, inTok, outTok)
	masked := MaskAPIKey(rawKey)

	u.mu.Lock()
	u.rolloverLocked(now)
	if !isErr {
		addBucket(&u.data.Today, inTok, outTok, cost)
		addBucket(&u.data.Total, inTok, outTok, cost)
		if kind == "decision" {
			addBucket(&u.data.Decision, inTok, outTok, cost)
		} else {
			addBucket(&u.data.Chat, inTok, outTok, cost)
		}
	}
	if masked != "" {
		ks := u.data.ByKey[masked]
		if isErr {
			ks.Errors++
		} else {
			ks.Requests++
		}
		u.data.ByKey[masked] = ks
	}
	u.dirty = true
	if u.path != "" {
		if u.saveDebounce <= 0 {
			u.saveLocked()
			u.dirty = false
		} else if u.saveTimer == nil {
			u.saveTimer = time.AfterFunc(u.saveDebounce, func() {
				u.Flush()
			})
		}
	}
	u.mu.Unlock()
}

func (u *usageTracker) reset() {
	now := u.nowFn()
	u.mu.Lock()
	if u.saveTimer != nil {
		u.saveTimer.Stop()
		u.saveTimer = nil
	}
	u.dirty = false
	u.data = persistedUsage{
		TodayDate: now.Format("2006-01-02"),
		ByKey:     map[string]persistedKeyStats{},
	}
	u.saveLocked()
	u.mu.Unlock()
}

func (u *usageTracker) snapshot(activeKeys []string, kr *keyRotator) UsageSnapshot {
	now := u.nowFn()
	u.mu.Lock()
	u.rolloverLocked(now)
	snap := UsageSnapshot{
		TodayDate: u.data.TodayDate,
		Today:     u.data.Today,
		Total:     u.data.Total,
		Chat:      u.data.Chat,
		Decision:  u.data.Decision,
	}
	byKeyCopy := make(map[string]persistedKeyStats, len(u.data.ByKey))
	for k, v := range u.data.ByKey {
		byKeyCopy[k] = v
	}
	u.mu.Unlock()

	if len(activeKeys) > 0 {
		snap.Keys = make([]KeyUsageSummary, 0, len(activeKeys))
		for _, rk := range activeKeys {
			mk := MaskAPIKey(rk)
			if mk == "" {
				continue
			}
			ks := byKeyCopy[mk]
			cdSec := 0
			if kr != nil {
				cdSec = kr.cooldownRemainingSec(rk, now)
			}
			snap.Keys = append(snap.Keys, KeyUsageSummary{
				MaskedKey:   mk,
				Requests:    ks.Requests,
				Errors:      ks.Errors,
				CooldownSec: cdSec,
			})
		}
	}
	return snap
}
