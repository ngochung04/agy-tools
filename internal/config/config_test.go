package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSaveAndSetKey(t *testing.T) {
	dir := t.TempDir()
	def := Load(dir)
	if def.CDPPort != 9229 || !def.Features.Context || !def.Features.Cache || !def.Features.Sidebar || !def.Features.HideMissingProjects || !def.Features.StandaloneShowMore {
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
	if _, err := Save(merged, dir); err != nil {
		t.Fatal(err)
	}
	reloaded := Load(dir)
	if reloaded.ModelLimits["gemini-4-*"] != 2_000_000 || reloaded.GlowMode != "active" || reloaded.Features.Cache {
		t.Fatalf("reload mismatch: %+v", reloaded)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json")); err != nil {
		t.Fatal(err)
	}
}
