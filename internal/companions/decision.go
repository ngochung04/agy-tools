package companions

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"strings"
	"time"

	"agy-composer/internal/config"
)

const (
	defaultDecisionModel     = "gemini-decision-1"
	minDecisionInterval      = 20 * time.Second
	minDecisionEventCooldown = 8 * time.Second
	decisionTowerThreshold   = 0.78
	decisionChatThreshold    = 0.60
)

type DecisionRequest struct {
	TimeOfDay       string  `json:"timeOfDay"`
	Hour            int     `json:"hour"`
	IsGenerating    bool    `json:"isGenerating"`
	ContextPct      float64 `json:"contextPct"`
	SpeedTokPerSec  float64 `json:"speedTokPerSec"`
	CompactionCount int     `json:"compactionCount"`
	StackHeight     int     `json:"stackHeight"`
	RecentEvent     string  `json:"recentEvent"`
	IdleSec         int     `json:"idleSec"`
}

type DecisionPlan struct {
	BuildTower bool              `json:"buildTower"`
	ShouldChat bool              `json:"shouldChat"`
	Actions    map[string]string `json:"actions,omitempty"`
	Source     string            `json:"source"`
	Err        string            `json:"error,omitempty"`
}

func ResolveDecisionAPIKey(cfg config.CompanionConfig) string {
	if k := strings.TrimSpace(cfg.DecisionAPIKey); k != "" {
		return k
	}
	if strings.EqualFold(strings.TrimSpace(cfg.LLM.Provider), "gemini") {
		if k := strings.TrimSpace(cfg.LLM.APIKey); k != "" {
			return k
		}
	}
	if k := strings.TrimSpace(os.Getenv("AGY_COMPANION_API_KEY")); k != "" {
		return k
	}
	return strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
}

func isValidDecisionAction(a string) bool {
	switch a {
	case "climb", "trick", "dance", "zoomies", "prop_chill", "stand":
		return true
	default:
		return false
	}
}

func (e *Engine) Decide(ctx context.Context, cfg config.CompanionConfig, req DecisionRequest, bypassCooldown bool) DecisionPlan {
	return e.decide(ctx, cfg, req, bypassCooldown, false)
}

func (e *Engine) TestDecision(ctx context.Context, cfg config.CompanionConfig) DecisionPlan {
	req := DecisionRequest{
		TimeOfDay:      "night",
		Hour:           21,
		IsGenerating:   true,
		ContextPct:     42,
		SpeedTokPerSec: 84,
		StackHeight:    2,
		RecentEvent:    "generating",
		IdleSec:        0,
	}
	return e.decide(ctx, cfg, req, true, true)
}

func (e *Engine) decide(ctx context.Context, cfg config.CompanionConfig, req DecisionRequest, bypassCooldown, bypassBudget bool) DecisionPlan {
	allKeys := ResolveDecisionAPIKeys(cfg)
	if len(allKeys) == 0 {
		return DecisionPlan{Source: "skipped", Err: "missing Gemini API key"}
	}
	if !bypassBudget && e.usage != nil && e.usage.isBudgetExceeded(cfg) {
		return DecisionPlan{Source: "budget_exceeded", Err: "daily budget cap reached"}
	}

	cooldown := minDecisionInterval
	if req.RecentEvent != "" && req.RecentEvent != "coding" && req.RecentEvent != "periodic" {
		cooldown = minDecisionEventCooldown
	}
	now := e.nowFn()
	e.mu.Lock()
	if e.decisionInFlight {
		e.mu.Unlock()
		return DecisionPlan{Source: "skipped"}
	}
	if !bypassCooldown && !e.lastDecisionAt.IsZero() && now.Sub(e.lastDecisionAt) < cooldown {
		e.mu.Unlock()
		return DecisionPlan{Source: "skipped"}
	}
	e.decisionInFlight = true
	e.mu.Unlock()

	defer func() {
		e.mu.Lock()
		e.decisionInFlight = false
		e.lastDecisionAt = e.nowFn()
		e.mu.Unlock()
	}()

	keys := e.keys.orderedCandidates("decisions", allKeys, now)
	return e.callDecisionsAPI(ctx, cfg, req, keys)
}

func buildDecisionPayload(req DecisionRequest, model string) map[string]any {
	if strings.TrimSpace(model) == "" {
		model = defaultDecisionModel
	}
	tod := req.TimeOfDay
	if tod == "" {
		tod = "day"
	}
	recent := req.RecentEvent
	if recent == "" {
		recent = "coding"
	}
	scene := fmt.Sprintf(
		"Desktop pixel companions above an AI code editor composer. "+
			"Time: %s (hour %d:00). Model generating: %v (speed %.0f tok/s). "+
			"Context window used: %.0f%% (compactions: %d). Current pet tower height: %d/5. "+
			"Recent event: %s. User idle seconds: %d.",
		tod, req.Hour, req.IsGenerating, req.SpeedTokPerSec,
		req.ContextPct, req.CompactionCount, req.StackHeight, recent, req.IdleSec,
	)

	makePetQuestion := func(persona string) map[string]any {
		return map[string]any{
			"type":         "choice",
			"instructions": persona + " Pick the most fitting next action right now.",
			"criteria": map[string]string{
				"climb":      "Walk over and jump onto another companion to build a taller stack.",
				"dance":      "Bounce and dance happily with music notes to celebrate or cheer.",
				"prop_chill": "Relax peacefully near a favorite habitat prop (campfire, pond, teacup, telescope, bench).",
				"stand":      "Stay calm and watch the user code quietly.",
				"trick":      "Perform signature special trick (aurora blink, spin, frog leap, owl hover, bunny hops).",
				"zoomies":    "Sprint energetically across the composer ledge leaving dust trails.",
			},
		}
	}

	return map[string]any{
		"model": model,
		"input": scene,
		"questions": map[string]any{
			"build_tower": map[string]any{
				"type":         "noul",
				"instructions": "Is this a rare celebratory moment (like finishing a big task, compaction, or high speed) where all 5 companions should rally into a 5-high tower? Answer No during normal routine coding so they roam freely.",
			},
			"should_chat": map[string]any{
				"type":         "noul",
				"instructions": "Should the companions share a short witty 2-line banter right now based on the coding session state?",
			},
			"cat_action":   makePetQuestion("Mochi is a proud purple cat who loves the 5th-floor aurora cape throne and dramatic tricks."),
			"shiba_action": makePetQuestion("Yuzu is an energetic shiba cheerleader who loves zoomies, dancing during generation, and building towers."),
			"frog_action":  makePetQuestion("Kero is a chill pond frog who loves relaxing near the pond or doing occasional big leaps."),
			"owl_action":   makePetQuestion("Poko is a nocturnal stargazing owl who loves hovering at night and watching high context windows."),
			"bunny_action": makePetQuestion("Mimi is a sweet cozy bunny who loves gentle hops, dancing, or chilling when things are calm."),
		},
	}
}

type decisionAnswer struct {
	Type          string             `json:"type"`
	Noul          float64            `json:"noul"`
	Choice        string             `json:"choice"`
	Probabilities map[string]float64 `json:"probabilities"`
	Confidence    float64            `json:"confidence"`
}

func pickActionFromAnswer(ans decisionAnswer) string {
	if ans.Confidence >= 0.6 && isValidDecisionAction(ans.Choice) {
		return ans.Choice
	}
	if len(ans.Probabilities) > 0 {
		total := 0.0
		for k, p := range ans.Probabilities {
			if isValidDecisionAction(k) && p > 0 {
				total += p
			}
		}
		if total > 0 {
			r := rand.Float64() * total
			acc := 0.0
			for k, p := range ans.Probabilities {
				if !isValidDecisionAction(k) || p <= 0 {
					continue
				}
				acc += p
				if r <= acc {
					return k
				}
			}
		}
	}
	if isValidDecisionAction(ans.Choice) {
		return ans.Choice
	}
	return "stand"
}

func (e *Engine) callDecisionsAPI(ctx context.Context, cfg config.CompanionConfig, req DecisionRequest, keys []string) DecisionPlan {
	baseURL := defaultGeminiBaseURL
	if strings.EqualFold(strings.TrimSpace(cfg.LLM.Provider), "gemini") && strings.TrimSpace(cfg.LLM.BaseURL) != "" {
		baseURL = strings.TrimRight(strings.TrimSpace(cfg.LLM.BaseURL), "/")
	}
	model := strings.TrimSpace(cfg.DecisionModel)
	if model == "" {
		model = defaultDecisionModel
	}
	endpoint := baseURL + "/decisions"

	rawBody, err := json.Marshal(buildDecisionPayload(req, model))
	if err != nil {
		return DecisionPlan{Source: model, Err: err.Error()}
	}

	var lastErr string
	for _, key := range keys {
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawBody))
		if err != nil {
			return DecisionPlan{Source: model, Err: err.Error()}
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("x-goog-api-key", key)

		resp, err := e.client.Do(httpReq)
		if err != nil {
			lastErr = err.Error()
			continue
		}
		respBytes, readErr := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr.Error()
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, truncateRunes(strings.TrimSpace(string(respBytes)), 120))
			if e.usage != nil {
				e.usage.record("decision", model, key, 0, 0, true)
			}
			if isRetryableKeyStatus(resp.StatusCode) {
				e.keys.markFailure(key, resp.StatusCode, e.nowFn())
				continue
			}
			return DecisionPlan{Source: model, Err: lastErr}
		}

		var parsed struct {
			Answers       map[string]decisionAnswer `json:"answers"`
			UsageMetadata struct {
				PromptTokenCount     int64 `json:"promptTokenCount"`
				InputTokenCount      int64 `json:"inputTokenCount"`
				TotalTokenCount      int64 `json:"totalTokenCount"`
				CandidatesTokenCount int64 `json:"candidatesTokenCount"`
			} `json:"usageMetadata"`
			UsageSnake struct {
				PromptTokenCount     int64 `json:"prompt_token_count"`
				InputTokens          int64 `json:"input_tokens"`
				TotalTokenCount      int64 `json:"total_token_count"`
				CandidatesTokenCount int64 `json:"candidates_token_count"`
			} `json:"usage_metadata"`
			Usage struct {
				PromptTokens int64 `json:"promptTokens"`
				InputTokens  int64 `json:"inputTokens"`
				TotalTokens  int64 `json:"totalTokens"`
				PromptSnake  int64 `json:"prompt_tokens"`
				InputSnake   int64 `json:"input_tokens"`
				TotalSnake   int64 `json:"total_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal(respBytes, &parsed); err != nil {
			return DecisionPlan{Source: model, Err: fmt.Sprintf("invalid Decisions API JSON: %v", err)}
		}
		if len(parsed.Answers) == 0 {
			return DecisionPlan{Source: model, Err: "empty Decisions API answers"}
		}
		if e.usage != nil {
			inTok := parsed.UsageMetadata.PromptTokenCount
			if inTok == 0 {
				inTok = parsed.UsageMetadata.InputTokenCount
			}
			if inTok == 0 {
				inTok = parsed.UsageMetadata.TotalTokenCount
			}
			if inTok == 0 {
				inTok = parsed.UsageSnake.PromptTokenCount
			}
			if inTok == 0 {
				inTok = parsed.UsageSnake.InputTokens
			}
			if inTok == 0 {
				inTok = parsed.UsageSnake.TotalTokenCount
			}
			if inTok == 0 {
				inTok = parsed.Usage.PromptTokens
			}
			if inTok == 0 {
				inTok = parsed.Usage.InputTokens
			}
			if inTok == 0 {
				inTok = parsed.Usage.TotalTokens
			}
			if inTok == 0 {
				inTok = parsed.Usage.PromptSnake
			}
			if inTok == 0 {
				inTok = parsed.Usage.InputSnake
			}
			if inTok == 0 {
				inTok = parsed.Usage.TotalSnake
			}
			if inTok == 0 && len(rawBody) > 0 {
				// Fallback token estimate (~4 chars/token) when Decisions API omits usageMetadata.
				inTok = int64(len(rawBody) / 4)
			}
			outTok := parsed.UsageMetadata.CandidatesTokenCount
			if outTok == 0 {
				outTok = parsed.UsageSnake.CandidatesTokenCount
			}
			e.usage.record("decision", model, key, inTok, outTok, false)
		}

		actions := map[string]string{}
		for _, pair := range [][2]string{
			{"cat", "cat_action"},
			{"shiba", "shiba_action"},
			{"frog", "frog_action"},
			{"owl", "owl_action"},
			{"bunny", "bunny_action"},
		} {
			if ans, ok := parsed.Answers[pair[1]]; ok {
				actions[pair[0]] = pickActionFromAnswer(ans)
			}
		}

		return DecisionPlan{
			BuildTower: parsed.Answers["build_tower"].Noul >= decisionTowerThreshold,
			ShouldChat: parsed.Answers["should_chat"].Noul >= decisionChatThreshold,
			Actions:    actions,
			Source:     model,
		}
	}
	return DecisionPlan{Source: model, Err: lastErr}
}
