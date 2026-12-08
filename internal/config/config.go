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
}

type Thresholds struct {
	Warn     float64 `json:"warn"`
	Critical float64 `json:"critical"`
}

type Config struct {
	CDPPort        int            `json:"cdpPort"`
	Features       Features       `json:"features"`
	GlowMode       string         `json:"glowMode"`
	ShowExactOnBar bool           `json:"showExactOnBar"`
	Thresholds     Thresholds     `json:"thresholds"`
	ModelLimits    map[string]int `json:"modelLimits"`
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
		},
		GlowMode:       "always",
		ShowExactOnBar: false,
		Thresholds: Thresholds{
			Warn:     70,
			Critical: 85,
		},
		ModelLimits: map[string]int{},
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
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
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
