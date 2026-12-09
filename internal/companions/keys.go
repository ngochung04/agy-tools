package companions

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"agy-composer/internal/config"
)

const (
	rateLimitCooldown  = 60 * time.Second
	invalidKeyCooldown = 5 * time.Minute
)

// ParseAPIKeys splits a comma-, semicolon-, or newline-separated key string
// into unique non-empty trimmed keys while preserving order.
func ParseAPIKeys(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	})
	seen := make(map[string]struct{}, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		k := strings.TrimSpace(p)
		if k == "" {
			continue
		}
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, k)
	}
	return out
}

// MergeAPIKeys appends any keys in addedRaw that do not already exist in existingRaw.
func MergeAPIKeys(existingRaw, addedRaw string) string {
	existing := ParseAPIKeys(existingRaw)
	added := ParseAPIKeys(addedRaw)
	seen := make(map[string]struct{}, len(existing)+len(added))
	out := make([]string, 0, len(existing)+len(added))
	for _, k := range existing {
		seen[k] = struct{}{}
		out = append(out, k)
	}
	for _, k := range added {
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, k)
	}
	return strings.Join(out, "\n")
}

// RemoveAPIKeyAt removes keys at the given 0-based indices from existingRaw.
func RemoveAPIKeyAt(existingRaw string, removeIndices []int) string {
	existing := ParseAPIKeys(existingRaw)
	if len(existing) == 0 || len(removeIndices) == 0 {
		return strings.Join(existing, "\n")
	}
	drop := make(map[int]struct{}, len(removeIndices))
	for _, idx := range removeIndices {
		drop[idx] = struct{}{}
	}
	out := make([]string, 0, len(existing))
	for i, k := range existing {
		if _, rm := drop[i]; rm {
			continue
		}
		out = append(out, k)
	}
	return strings.Join(out, "\n")
}

// ResolveAPIKeys returns all configured API keys for the LLM provider.
func ResolveAPIKeys(cfg config.CompanionLLMConfig) []string {
	return ParseAPIKeys(ResolveAPIKey(cfg))
}

// ResolveDecisionAPIKeys returns all configured Gemini API keys for Decisions API.
func ResolveDecisionAPIKeys(cfg config.CompanionConfig) []string {
	return ParseAPIKeys(ResolveDecisionAPIKey(cfg))
}

// MaskAPIKey masks only the middle portion of an API key (e.g. "AIzaSy••••1234").
func MaskAPIKey(key string) string {
	k := strings.TrimSpace(key)
	runes := []rune(k)
	n := len(runes)
	if n == 0 {
		return ""
	}
	if n <= 4 {
		return "••••"
	}
	if n <= 10 {
		return string(runes[:2]) + "••••" + string(runes[n-2:])
	}
	return string(runes[:6]) + "••••" + string(runes[n-4:])
}

// MaskAPIKeys returns middle-masked representations of a slice of API keys.
func MaskAPIKeys(keys []string) []string {
	if len(keys) == 0 {
		return nil
	}
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		if m := MaskAPIKey(k); m != "" {
			out = append(out, m)
		}
	}
	return out
}

type keyRotator struct {
	mu       sync.Mutex
	nextIdx  map[string]int
	cooldown map[string]time.Time
}

func newKeyRotator() *keyRotator {
	return &keyRotator{
		nextIdx:  map[string]int{},
		cooldown: map[string]time.Time{},
	}
}

// orderedCandidates returns keys starting from the round-robin cursor,
// prioritizing keys not currently in cooldown.
func (kr *keyRotator) orderedCandidates(scope string, keys []string, now time.Time) []string {
	if len(keys) <= 1 {
		return append([]string(nil), keys...)
	}
	kr.mu.Lock()
	start := kr.nextIdx[scope] % len(keys)
	kr.nextIdx[scope] = (start + 1) % len(keys)

	healthy := make([]string, 0, len(keys))
	cooling := make([]string, 0, len(keys))
	for i := 0; i < len(keys); i++ {
		k := keys[(start+i)%len(keys)]
		if until, ok := kr.cooldown[k]; ok && now.Before(until) {
			cooling = append(cooling, k)
		} else {
			healthy = append(healthy, k)
		}
	}
	kr.mu.Unlock()

	if len(healthy) > 0 {
		return healthy
	}
	// If all keys are cooling down, still try starting from cursor as last resort.
	return cooling
}

func (kr *keyRotator) markFailure(key string, statusCode int, now time.Time) {
	if key == "" {
		return
	}
	var dur time.Duration
	switch statusCode {
	case http.StatusTooManyRequests, http.StatusForbidden:
		dur = rateLimitCooldown
	case http.StatusUnauthorized:
		dur = invalidKeyCooldown
	default:
		return
	}
	kr.mu.Lock()
	kr.cooldown[key] = now.Add(dur)
	kr.mu.Unlock()
}

func (kr *keyRotator) cooldownRemainingSec(key string, now time.Time) int {
	if key == "" {
		return 0
	}
	kr.mu.Lock()
	until, ok := kr.cooldown[key]
	kr.mu.Unlock()
	if !ok || !now.Before(until) {
		return 0
	}
	sec := int(until.Sub(now).Seconds())
	if sec < 1 {
		return 1
	}
	return sec
}

func isRetryableKeyStatus(code int) bool {
	return code == http.StatusTooManyRequests || code == http.StatusUnauthorized || code == http.StatusForbidden
}
