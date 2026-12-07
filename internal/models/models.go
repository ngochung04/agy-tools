package models

import (
	"math"
	"regexp"
	"sort"
	"strings"
)

type LimitResolution struct {
	Limit          int
	IsEstimated    bool
	MatchedPattern string
	Source         string // "override", "builtin", "fallback"
}

type builtinRule struct {
	pattern string
	limit   int
	re      *regexp.Regexp
}

const FallbackLimit = 1_000_000

var builtinRules = compileBuiltins([]struct {
	pattern string
	limit   int
}{
	{"gemini-4-*", 512_000},
	{"*gemini 4*", 512_000},
	{"gemini-pro-orchestrator*", 512_000},
	{"*orchestrator*", 512_000},
	{"gemini-flash-worker*", 512_000},
	{"gemini-3-*", 1_000_000},
	{"gemini-2.5-*", 1_000_000},
	{"gemini-2.0-*", 1_000_000},
	{"*gemini 3*", 1_000_000},
	{"*gemini 2.5*", 1_000_000},
	{"*gemini 2.0*", 1_000_000},
	{"claude-*1m*", 1_000_000},
	{"*claude*1m*", 1_000_000},
	{"claude-*", 200_000},
	{"*claude*", 200_000},
	{"gpt-5*", 200_000},
	{"*gpt-5*", 200_000},
	{"o3*", 200_000},
	{"o4*", 200_000},
})

func wildcardToRegexp(pattern string) *regexp.Regexp {
	escaped := regexp.QuoteMeta(pattern)
	expr := "^" + strings.ReplaceAll(escaped, `\*`, ".*") + "$"
	return regexp.MustCompile("(?i)" + expr)
}

func compileBuiltins(raw []struct {
	pattern string
	limit   int
}) []builtinRule {
	out := make([]builtinRule, len(raw))
	for i, r := range raw {
		out[i] = builtinRule{
			pattern: r.pattern,
			limit:   r.limit,
			re:      wildcardToRegexp(r.pattern),
		}
	}
	return out
}

func ResolveLimit(modelOrLabel string, userOverrides map[string]int) LimitResolution {
	input := strings.TrimSpace(modelOrLabel)
	if input != "" && len(userOverrides) > 0 {
		// Deterministic iteration order
		keys := make([]string, 0, len(userOverrides))
		for k := range userOverrides {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, pattern := range keys {
			limit := userOverrides[pattern]
			if limit > 0 && wildcardToRegexp(pattern).MatchString(input) {
				return LimitResolution{
					Limit:          limit,
					IsEstimated:    false,
					MatchedPattern: pattern,
					Source:         "override",
				}
			}
		}
	}
	if input != "" {
		for _, r := range builtinRules {
			if r.re.MatchString(input) {
				return LimitResolution{
					Limit:          r.limit,
					IsEstimated:    false,
					MatchedPattern: r.pattern,
					Source:         "builtin",
				}
			}
		}
	}
	return LimitResolution{
		Limit:       FallbackLimit,
		IsEstimated: true,
		Source:      "fallback",
	}
}

func ThresholdLevel(pct, warn, critical float64) string {
	if warn <= 0 {
		warn = 70
	}
	if critical <= 0 {
		critical = 85
	}
	if math.IsNaN(pct) || math.IsInf(pct, 0) {
		pct = 0
	}
	if pct >= critical {
		return "critical"
	}
	if pct >= warn {
		return "warn"
	}
	return "normal"
}

var openaiShortRe = regexp.MustCompile(`\bo[34]\b`)

func Family(name string) string {
	s := strings.ToLower(name)
	if strings.Contains(s, "claude") {
		return "claude"
	}
	if strings.Contains(s, "gemini") {
		return "gemini"
	}
	if strings.Contains(s, "gpt") || openaiShortRe.MatchString(s) {
		return "openai"
	}
	return ""
}
