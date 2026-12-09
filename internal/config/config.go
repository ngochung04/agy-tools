package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Features struct {
	Context             bool `json:"context"`
	Cache               bool `json:"cache"`
	Speed               bool `json:"speed"`
	Glow                bool `json:"glow"`
	Sidebar             bool `json:"sidebar"`
	PinnedQuota         bool `json:"pinnedQuota"`
	HideMissingProjects bool `json:"hideMissingProjects"`
	StandaloneShowMore  bool `json:"standaloneShowMore"`
	ModelPicker         bool `json:"modelPicker"`
	CodeBlock           bool `json:"codeBlock"`
	TitlebarQuota       bool `json:"titlebarQuota"`
	PixelCompanions     bool `json:"pixelCompanions"`
}

type CompanionLLMConfig struct {
	Provider string `json:"provider"`
	BaseURL  string `json:"baseUrl"`
	Model    string `json:"model"`
	APIKey   string `json:"apiKey"`
}

type CompanionConfig struct {
	DayNightMode    string             `json:"dayNightMode"`
	IdleMinutes     float64            `json:"idleMinutes"`
	ChatEnabled     bool               `json:"chatEnabled"`
	ChatIntervalSec int                `json:"chatIntervalSec"`
	Language        string             `json:"language"`
	DecisionEnabled bool               `json:"decisionEnabled"`
	DecisionModel   string             `json:"decisionModel"`
	DecisionAPIKey  string             `json:"decisionApiKey,omitempty"`
	LLM             CompanionLLMConfig `json:"llm"`
}

type Thresholds struct {
	Warn     float64 `json:"warn"`
	Critical float64 `json:"critical"`
}

type Config struct {
	CDPPort        int             `json:"cdpPort"`
	Features       Features        `json:"features"`
	GlowMode       string          `json:"glowMode"`
	ShowExactOnBar bool            `json:"showExactOnBar"`
	Thresholds     Thresholds      `json:"thresholds"`
	ModelLimits    map[string]int  `json:"modelLimits"`
	Companions     CompanionConfig `json:"companions"`
}

func DefaultConfig() Config {
	return Config{
		CDPPort: 9229,
		Features: Features{
			Context:             true,
			Cache:               true,
			Speed:               true,
			Glow:                true,
			Sidebar:             true,
			PinnedQuota:         true,
			HideMissingProjects: true,
			StandaloneShowMore:  true,
			ModelPicker:         true,
			CodeBlock:           true,
			TitlebarQuota:       true,
			PixelCompanions:     true,
		},
		GlowMode:       "always",
		ShowExactOnBar: false,
		Thresholds: Thresholds{
			Warn:     70,
			Critical: 85,
		},
		ModelLimits: map[string]int{},
		Companions: CompanionConfig{
			DayNightMode:    "auto",
			IdleMinutes:     2,
			ChatEnabled:     true,
			ChatIntervalSec: 45,
			Language:        "vi",
			DecisionModel:   "gemini-decision-1",
			LLM:             CompanionLLMConfig{},
		},
	}
}

func DefaultDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".config/agy-composer"
	}
	return filepath.Join(home, ".config", "agy-composer")
}

func Path(configDir string) string {
	if configDir == "" {
		configDir = DefaultDir()
	}
	return filepath.Join(configDir, "config.json")
}

func Load(configDir string) Config {
	cfg := DefaultConfig()
	data, err := os.ReadFile(Path(configDir))
	if err != nil {
		return cfg
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return cfg
	}

	if b, ok := raw["cdpPort"]; ok {
		var p int
		if json.Unmarshal(b, &p) == nil && p > 0 && p < 65536 {
			cfg.CDPPort = p
		}
	}
	if b, ok := raw["features"]; ok {
		var fm map[string]bool
		if json.Unmarshal(b, &fm) == nil {
			if v, ok := fm["context"]; ok {
				cfg.Features.Context = v
			}
			if v, ok := fm["cache"]; ok {
				cfg.Features.Cache = v
			}
			if v, ok := fm["speed"]; ok {
				cfg.Features.Speed = v
			}
			if v, ok := fm["glow"]; ok {
				cfg.Features.Glow = v
			}
			if v, ok := fm["sidebar"]; ok {
				cfg.Features.Sidebar = v
			}
			if v, ok := fm["pinnedQuota"]; ok {
				cfg.Features.PinnedQuota = v
			}
			if v, ok := fm["hideMissingProjects"]; ok {
				cfg.Features.HideMissingProjects = v
			}
			if v, ok := fm["standaloneShowMore"]; ok {
				cfg.Features.StandaloneShowMore = v
			}
			if v, ok := fm["modelPicker"]; ok {
				cfg.Features.ModelPicker = v
			}
			if v, ok := fm["codeBlock"]; ok {
				cfg.Features.CodeBlock = v
			}
			if v, ok := fm["titlebarQuota"]; ok {
				cfg.Features.TitlebarQuota = v
			}
			if v, ok := fm["pixelCompanions"]; ok {
				cfg.Features.PixelCompanions = v
			}
		}
	}
	if b, ok := raw["glowMode"]; ok {
		var gm string
		if json.Unmarshal(b, &gm) == nil && (gm == "always" || gm == "active" || gm == "off") {
			cfg.GlowMode = gm
		}
	}
	if b, ok := raw["showExactOnBar"]; ok {
		var v bool
		if json.Unmarshal(b, &v) == nil {
			cfg.ShowExactOnBar = v
		}
	}
	if b, ok := raw["thresholds"]; ok {
		var tm map[string]float64
		if json.Unmarshal(b, &tm) == nil {
			if v, ok := tm["warn"]; ok {
				cfg.Thresholds.Warn = v
			}
			if v, ok := tm["critical"]; ok {
				cfg.Thresholds.Critical = v
			}
		}
	}
	if b, ok := raw["modelLimits"]; ok {
		var ml map[string]int
		if json.Unmarshal(b, &ml) == nil {
			for k, v := range ml {
				if v > 0 {
					cfg.ModelLimits[k] = v
				}
			}
		}
	}
	if b, ok := raw["companions"]; ok {
		var cm map[string]json.RawMessage
		if json.Unmarshal(b, &cm) == nil {
			if v, ok := cm["dayNightMode"]; ok {
				var s string
				if json.Unmarshal(v, &s) == nil && (s == "auto" || s == "day" || s == "night") {
					cfg.Companions.DayNightMode = s
				}
			}
			if v, ok := cm["idleMinutes"]; ok {
				var f float64
				if json.Unmarshal(v, &f) == nil && f >= 0.1 && f <= 120 {
					cfg.Companions.IdleMinutes = f
				}
			}
			if v, ok := cm["chatEnabled"]; ok {
				var bv bool
				if json.Unmarshal(v, &bv) == nil {
					cfg.Companions.ChatEnabled = bv
				}
			}
			if v, ok := cm["chatIntervalSec"]; ok {
				var n int
				if json.Unmarshal(v, &n) == nil && n >= 15 && n <= 3600 {
					cfg.Companions.ChatIntervalSec = n
				}
			}
			if v, ok := cm["language"]; ok {
				var s string
				if json.Unmarshal(v, &s) == nil && (s == "vi" || s == "en") {
					cfg.Companions.Language = s
				}
			}
			if v, ok := cm["decisionEnabled"]; ok {
				var bv bool
				if json.Unmarshal(v, &bv) == nil {
					cfg.Companions.DecisionEnabled = bv
				}
			}
			if v, ok := cm["decisionModel"]; ok {
				var s string
				if json.Unmarshal(v, &s) == nil && strings.TrimSpace(s) != "" {
					cfg.Companions.DecisionModel = strings.TrimSpace(s)
				}
			}
			if v, ok := cm["decisionApiKey"]; ok {
				var s string
				if json.Unmarshal(v, &s) == nil {
					cfg.Companions.DecisionAPIKey = strings.TrimSpace(s)
				}
			}
			if v, ok := cm["llm"]; ok {
				var lm map[string]string
				if json.Unmarshal(v, &lm) == nil {
					if p, ok := lm["provider"]; ok && (p == "" || p == "openai" || p == "gemini") {
						cfg.Companions.LLM.Provider = p
					}
					if u, ok := lm["baseUrl"]; ok {
						cfg.Companions.LLM.BaseURL = strings.TrimSpace(u)
					}
					if m, ok := lm["model"]; ok {
						cfg.Companions.LLM.Model = strings.TrimSpace(m)
					}
					if k, ok := lm["apiKey"]; ok {
						cfg.Companions.LLM.APIKey = strings.TrimSpace(k)
					}
				}
			}
		}
	}

	return cfg
}

func Save(cfg Config, configDir string) (Config, error) {
	if cfg.CDPPort <= 0 || cfg.CDPPort >= 65536 {
		cfg.CDPPort = 9229
	}
	if cfg.GlowMode != "always" && cfg.GlowMode != "active" && cfg.GlowMode != "off" {
		cfg.GlowMode = "always"
	}
	if cfg.ModelLimits == nil {
		cfg.ModelLimits = map[string]int{}
	}
	if cfg.Companions.DayNightMode != "auto" && cfg.Companions.DayNightMode != "day" && cfg.Companions.DayNightMode != "night" {
		cfg.Companions.DayNightMode = "auto"
	}
	if cfg.Companions.IdleMinutes < 0.1 || cfg.Companions.IdleMinutes > 120 {
		cfg.Companions.IdleMinutes = 2
	}
	if cfg.Companions.ChatIntervalSec < 15 || cfg.Companions.ChatIntervalSec > 3600 {
		cfg.Companions.ChatIntervalSec = 45
	}
	if cfg.Companions.Language != "vi" && cfg.Companions.Language != "en" {
		cfg.Companions.Language = "vi"
	}
	if cfg.Companions.LLM.Provider != "" && cfg.Companions.LLM.Provider != "openai" && cfg.Companions.LLM.Provider != "gemini" {
		cfg.Companions.LLM.Provider = ""
	}
	cfg.Companions.DecisionModel = strings.TrimSpace(cfg.Companions.DecisionModel)
	if cfg.Companions.DecisionModel == "" {
		cfg.Companions.DecisionModel = "gemini-decision-1"
	}
	cfg.Companions.DecisionAPIKey = strings.TrimSpace(cfg.Companions.DecisionAPIKey)
	cfg.Companions.LLM.BaseURL = strings.TrimSpace(cfg.Companions.LLM.BaseURL)
	cfg.Companions.LLM.Model = strings.TrimSpace(cfg.Companions.LLM.Model)
	cfg.Companions.LLM.APIKey = strings.TrimSpace(cfg.Companions.LLM.APIKey)
	p := Path(configDir)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return cfg, err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return cfg, err
	}
	b = append(b, '\n')
	tmp := fmt.Sprintf("%s.%d.tmp", p, os.Getpid())
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return cfg, err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return cfg, err
	}
	return cfg, nil
}

func SetKey(cfg *Config, dottedKey string, rawVal string) error {
	key := strings.TrimSpace(dottedKey)
	if key == "" {
		return fmt.Errorf("config key must be a non-empty string")
	}
	if strings.HasPrefix(key, "modelLimits.") {
		pattern := strings.TrimPrefix(key, "modelLimits.")
		if pattern == "" {
			return fmt.Errorf("invalid modelLimits key: %s", key)
		}
		var n int
		if _, err := fmt.Sscanf(rawVal, "%d", &n); err != nil || n <= 0 {
			return fmt.Errorf("modelLimits value must be a positive integer, got %q", rawVal)
		}
		if cfg.ModelLimits == nil {
			cfg.ModelLimits = map[string]int{}
		}
		cfg.ModelLimits[pattern] = n
		return nil
	}

	parseBool := func(s string) (bool, error) {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "true", "1":
			return true, nil
		case "false", "0":
			return false, nil
		default:
			return false, fmt.Errorf("expected boolean (true/false), got %q", s)
		}
	}

	switch key {
	case "cdpPort":
		var p int
		if _, err := fmt.Sscanf(rawVal, "%d", &p); err != nil || p <= 0 || p >= 65536 {
			return fmt.Errorf("invalid cdpPort: %q", rawVal)
		}
		cfg.CDPPort = p
	case "glowMode":
		if rawVal != "always" && rawVal != "active" && rawVal != "off" {
			return fmt.Errorf("glowMode must be always, active, or off; got %q", rawVal)
		}
		cfg.GlowMode = rawVal
	case "showExactOnBar":
		v, err := parseBool(rawVal)
		if err != nil {
			return err
		}
		cfg.ShowExactOnBar = v
	case "features.context":
		v, err := parseBool(rawVal)
		if err != nil {
			return err
		}
		cfg.Features.Context = v
	case "features.cache":
		v, err := parseBool(rawVal)
		if err != nil {
			return err
		}
		cfg.Features.Cache = v
	case "features.speed":
		v, err := parseBool(rawVal)
		if err != nil {
			return err
		}
		cfg.Features.Speed = v
	case "features.glow":
		v, err := parseBool(rawVal)
		if err != nil {
			return err
		}
		cfg.Features.Glow = v
	case "features.sidebar":
		v, err := parseBool(rawVal)
		if err != nil {
			return err
		}
		cfg.Features.Sidebar = v
	case "features.pinnedQuota":
		v, err := parseBool(rawVal)
		if err != nil {
			return err
		}
		cfg.Features.PinnedQuota = v
	case "features.hideMissingProjects":
		v, err := parseBool(rawVal)
		if err != nil {
			return err
		}
		cfg.Features.HideMissingProjects = v
	case "features.standaloneShowMore":
		v, err := parseBool(rawVal)
		if err != nil {
			return err
		}
		cfg.Features.StandaloneShowMore = v
	case "features.modelPicker":
		v, err := parseBool(rawVal)
		if err != nil {
			return err
		}
		cfg.Features.ModelPicker = v
	case "features.codeBlock":
		v, err := parseBool(rawVal)
		if err != nil {
			return err
		}
		cfg.Features.CodeBlock = v
	case "features.titlebarQuota":
		v, err := parseBool(rawVal)
		if err != nil {
			return err
		}
		cfg.Features.TitlebarQuota = v
	case "features.pixelCompanions":
		v, err := parseBool(rawVal)
		if err != nil {
			return err
		}
		cfg.Features.PixelCompanions = v
	case "companions.dayNightMode":
		v := strings.ToLower(strings.TrimSpace(rawVal))
		if v != "auto" && v != "day" && v != "night" {
			return fmt.Errorf("companions.dayNightMode must be auto, day, or night; got %q", rawVal)
		}
		cfg.Companions.DayNightMode = v
	case "companions.idleMinutes":
		var f float64
		if _, err := fmt.Sscanf(rawVal, "%f", &f); err != nil || f < 0.1 || f > 120 {
			return fmt.Errorf("companions.idleMinutes must be between 0.1 and 120; got %q", rawVal)
		}
		cfg.Companions.IdleMinutes = f
	case "companions.chatEnabled":
		v, err := parseBool(rawVal)
		if err != nil {
			return err
		}
		cfg.Companions.ChatEnabled = v
	case "companions.chatIntervalSec":
		var n int
		if _, err := fmt.Sscanf(rawVal, "%d", &n); err != nil || n < 15 || n > 3600 {
			return fmt.Errorf("companions.chatIntervalSec must be between 15 and 3600; got %q", rawVal)
		}
		cfg.Companions.ChatIntervalSec = n
	case "companions.language":
		v := strings.ToLower(strings.TrimSpace(rawVal))
		if v != "vi" && v != "en" {
			return fmt.Errorf("companions.language must be vi or en; got %q", rawVal)
		}
		cfg.Companions.Language = v
	case "companions.decisionEnabled":
		v, err := parseBool(rawVal)
		if err != nil {
			return err
		}
		cfg.Companions.DecisionEnabled = v
	case "companions.decisionModel":
		v := strings.TrimSpace(rawVal)
		if v == "" {
			v = "gemini-decision-1"
		}
		cfg.Companions.DecisionModel = v
	case "companions.decisionApiKey":
		cfg.Companions.DecisionAPIKey = strings.TrimSpace(rawVal)
	case "companions.llm.provider":
		v := strings.ToLower(strings.TrimSpace(rawVal))
		if v != "" && v != "openai" && v != "gemini" && v != "offline" {
			return fmt.Errorf("companions.llm.provider must be empty/offline, openai, or gemini; got %q", rawVal)
		}
		if v == "offline" {
			v = ""
		}
		cfg.Companions.LLM.Provider = v
	case "companions.llm.baseUrl":
		cfg.Companions.LLM.BaseURL = strings.TrimSpace(rawVal)
	case "companions.llm.model":
		cfg.Companions.LLM.Model = strings.TrimSpace(rawVal)
	case "companions.llm.apiKey":
		cfg.Companions.LLM.APIKey = strings.TrimSpace(rawVal)
	case "thresholds.warn":
		var f float64
		if _, err := fmt.Sscanf(rawVal, "%f", &f); err != nil || f < 0 || f > 100 {
			return fmt.Errorf("invalid thresholds.warn: %q", rawVal)
		}
		cfg.Thresholds.Warn = f
	case "thresholds.critical":
		var f float64
		if _, err := fmt.Sscanf(rawVal, "%f", &f); err != nil || f < 0 || f > 100 {
			return fmt.Errorf("invalid thresholds.critical: %q", rawVal)
		}
		cfg.Thresholds.Critical = f
	default:
		return fmt.Errorf("unknown config key: %s", key)
	}
	return nil
}
