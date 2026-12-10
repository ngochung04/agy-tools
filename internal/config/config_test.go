package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSaveAndSetKey(t *testing.T) {
	dir := t.TempDir()
	def := Load(dir)
	if def.CDPPort != 9229 || !def.Features.Context || !def.Features.Cache || !def.Features.Sidebar || !def.Features.HideMissingProjects || !def.Features.StandaloneShowMore || !def.Features.ModelPicker || !def.Features.CodeBlock || !def.Features.TitlebarQuota {
		t.Fatalf("unexpected defaults: %+v", def)
	}

	if err := os.WriteFile(Path(dir), []byte(`{"cdpPort":9333,"features":{"glow":false,"sidebar":false}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	merged := Load(dir)
	if merged.CDPPort != 9333 || merged.Features.Glow || merged.Features.Sidebar || !merged.Features.Context || !merged.Features.PinnedQuota {
		t.Fatalf("unexpected merged config: %+v", merged)
	}

	if err := SetKey(&merged, "modelLimits.gemini-4-*", "2000000"); err != nil {
		t.Fatal(err)
	}
	if err := SetKey(&merged, "glowMode", "active"); err != nil {
		t.Fatal(err)
	}
	if err := SetKey(&merged, "features.cache", "false"); err != nil {
		t.Fatal(err)
	}
	if err := SetKey(&merged, "features.modelPicker", "false"); err != nil {
		t.Fatal(err)
	}
	if err := SetKey(&merged, "features.codeBlock", "false"); err != nil {
		t.Fatal(err)
	}
	if err := SetKey(&merged, "features.titlebarQuota", "false"); err != nil {
		t.Fatal(err)
	}
	if _, err := Save(merged, dir); err != nil {
		t.Fatal(err)
	}
	reloaded := Load(dir)
	if reloaded.ModelLimits["gemini-4-*"] != 2_000_000 || reloaded.GlowMode != "active" || reloaded.Features.Cache || reloaded.Features.ModelPicker || reloaded.Features.CodeBlock || reloaded.Features.TitlebarQuota {
		t.Fatalf("reload mismatch: %+v", reloaded)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json")); err != nil {
		t.Fatal(err)
	}
}

func TestCompanionConfigLoadSaveAndSetKey(t *testing.T) {
	dir := t.TempDir()
	def := Load(dir)
	if !def.Features.PixelCompanions {
		t.Fatalf("expected PixelCompanions default true, got %+v", def.Features)
	}
	if def.Companions.DayNightMode != "auto" || def.Companions.IdleMinutes != 2 || !def.Companions.ChatEnabled || def.Companions.ChatIntervalSec != 45 || def.Companions.Language != "vi" || def.Companions.DecisionModel != "gemini-decision-1" || def.Companions.LLM.Provider != "" {
		t.Fatalf("unexpected companion defaults: %+v", def.Companions)
	}

	// Legacy config without companions should preserve all companion defaults.
	if err := os.WriteFile(Path(dir), []byte(`{"cdpPort":9229,"features":{"glow":false}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	merged := Load(dir)
	if !merged.Features.PixelCompanions || merged.Companions.DayNightMode != "auto" || merged.Companions.IdleMinutes != 2 || !merged.Companions.ChatEnabled || merged.Companions.ChatIntervalSec != 45 || merged.Companions.Language != "vi" {
		t.Fatalf("legacy config lost companion defaults: %+v", merged)
	}

	// Valid SetKey updates.
	for _, kv := range [][2]string{
		{"features.pixelCompanions", "false"},
		{"companions.dayNightMode", "night"},
		{"companions.idleMinutes", "0.5"},
		{"companions.chatEnabled", "false"},
		{"companions.chatIntervalSec", "30"},
		{"companions.language", "en"},
		{"companions.decisionEnabled", "true"},
		{"companions.decisionModel", "gemini-decision-2"},
		{"companions.decisionApiKey", "AIza-decision-key"},
		{"companions.llm.provider", "openai"},
		{"companions.llm.baseUrl", "http://127.0.0.1:11434/v1"},
		{"companions.llm.model", "qwen2.5:1.5b"},
		{"companions.llm.apiKey", "sk-test-key"},
	} {
		if err := SetKey(&merged, kv[0], kv[1]); err != nil {
			t.Fatalf("SetKey(%q, %q) unexpected err: %v", kv[0], kv[1], err)
		}
	}

	// Invalid SetKey rejections.
	for _, kv := range [][2]string{
		{"companions.dayNightMode", "midnight"},
		{"companions.idleMinutes", "0"},
		{"companions.chatIntervalSec", "5"},
		{"companions.language", "fr"},
		{"companions.llm.provider", "unknown"},
	} {
		if err := SetKey(&merged, kv[0], kv[1]); err == nil {
			t.Fatalf("SetKey(%q, %q) expected error, got nil", kv[0], kv[1])
		}
	}

	if _, err := Save(merged, dir); err != nil {
		t.Fatal(err)
	}
	reloaded := Load(dir)
	if reloaded.Features.PixelCompanions ||
		reloaded.Companions.DayNightMode != "night" ||
		reloaded.Companions.IdleMinutes != 0.5 ||
		reloaded.Companions.ChatEnabled ||
		reloaded.Companions.ChatIntervalSec != 30 ||
		reloaded.Companions.Language != "en" ||
		!reloaded.Companions.DecisionEnabled ||
		reloaded.Companions.DecisionModel != "gemini-decision-2" ||
		reloaded.Companions.DecisionAPIKey != "AIza-decision-key" ||
		reloaded.Companions.LLM.Provider != "openai" ||
		reloaded.Companions.LLM.BaseURL != "http://127.0.0.1:11434/v1" ||
		reloaded.Companions.LLM.Model != "qwen2.5:1.5b" ||
		reloaded.Companions.LLM.APIKey != "sk-test-key" {
		t.Fatalf("reloaded companion config mismatch: %+v", reloaded)
	}
	st, err := os.Stat(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if mode := st.Mode().Perm(); mode != 0o600 {
		t.Fatalf("expected config.json mode 0600, got %o", mode)
	}
}

func TestCompanionExtendedFieldsLoadSaveAndSetKey(t *testing.T) {
	dir := t.TempDir()
	def := Load(dir)
	if def.Companions.WeatherMode != "auto" || def.Companions.Scale != "normal" || def.Companions.HealthIntervalMin != 45 || def.Companions.SoundEnabled || def.Companions.CursorWatch || def.Companions.HealthBuddyEnabled {
		t.Fatalf("unexpected extended companion defaults: %+v", def.Companions)
	}
	for _, pet := range []string{"cat", "shiba", "frog", "owl", "bunny"} {
		if !def.Companions.Roster[pet] {
			t.Fatalf("expected default roster[%s]=true, got %+v", pet, def.Companions.Roster)
		}
	}

	// Legacy config missing new fields should keep defaults and fill omitted roster keys.
	if err := os.WriteFile(Path(dir), []byte(`{"companions":{"dayNightMode":"dawn","roster":{"frog":false,"dragon":false}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	upgraded := Load(dir)
	if upgraded.Companions.DayNightMode != "dawn" || upgraded.Companions.WeatherMode != "auto" || upgraded.Companions.Scale != "normal" || upgraded.Companions.HealthIntervalMin != 45 {
		t.Fatalf("unexpected upgraded companion fields: %+v", upgraded.Companions)
	}
	if upgraded.Companions.Roster["frog"] || !upgraded.Companions.Roster["cat"] {
		t.Fatalf("unexpected upgraded roster: %+v", upgraded.Companions.Roster)
	}
	if _, hasUnknown := upgraded.Companions.Roster["dragon"]; hasUnknown {
		t.Fatalf("expected unknown pet key dragon to be ignored: %+v", upgraded.Companions.Roster)
	}

	for _, kv := range [][2]string{
		{"companions.dayNightMode", "dusk"},
		{"companions.dailyMaxRequests", "250"},
		{"companions.dailyMaxVnd", "15000"},
		{"companions.soundEnabled", "true"},
		{"companions.weatherMode", "snow"},
		{"companions.scale", "compact"},
		{"companions.cursorWatch", "true"},
		{"companions.roster.owl", "false"},
		{"companions.healthBuddyEnabled", "true"},
		{"companions.healthIntervalMin", "30"},
	} {
		if err := SetKey(&upgraded, kv[0], kv[1]); err != nil {
			t.Fatalf("SetKey(%q, %q) unexpected error: %v", kv[0], kv[1], err)
		}
	}

	for _, kv := range [][2]string{
		{"companions.weatherMode", "tornado"},
		{"companions.scale", "huge"},
		{"companions.dailyMaxRequests", "-1"},
		{"companions.dailyMaxVnd", "-5"},
		{"companions.healthIntervalMin", "2"},
		{"companions.roster.dragon", "false"},
	} {
		if err := SetKey(&upgraded, kv[0], kv[1]); err == nil {
			t.Fatalf("SetKey(%q, %q) expected error, got nil", kv[0], kv[1])
		}
	}

	if _, err := Save(upgraded, dir); err != nil {
		t.Fatal(err)
	}
	reloaded := Load(dir)
	if reloaded.Companions.DayNightMode != "dusk" ||
		reloaded.Companions.DailyMaxRequests != 250 ||
		reloaded.Companions.DailyMaxVND != 15000 ||
		!reloaded.Companions.SoundEnabled ||
		reloaded.Companions.WeatherMode != "snow" ||
		reloaded.Companions.Scale != "compact" ||
		!reloaded.Companions.CursorWatch ||
		reloaded.Companions.Roster["owl"] ||
		reloaded.Companions.Roster["frog"] ||
		!reloaded.Companions.Roster["cat"] ||
		!reloaded.Companions.HealthBuddyEnabled ||
		reloaded.Companions.HealthIntervalMin != 30 {
		t.Fatalf("reloaded extended companion config mismatch: %+v", reloaded.Companions)
	}
}
