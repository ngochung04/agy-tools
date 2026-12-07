package installer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopAndBinWrapperPatchRestore(t *testing.T) {
	root := t.TempDir()
	backupDir := filepath.Join(root, "backups")
	desktopPath := filepath.Join(root, "antigravity-2.0.desktop")
	origDesktop := "[Desktop Entry]\nName=Antigravity\nExec=/opt/antigravity --no-sandbox %U\n"
	if err := os.WriteFile(desktopPath, []byte(origDesktop), 0o644); err != nil {
		t.Fatal(err)
	}

	res1, err := PatchDesktopEntry(desktopPath, backupDir, 9229)
	if err != nil || !res1.Changed {
		t.Fatalf("expected desktop change, got %+v %v", res1, err)
	}
	patched, _ := os.ReadFile(desktopPath)
	if !strings.Contains(string(patched), "--remote-debugging-port=9229 --remote-debugging-address=127.0.0.1 %U") {
		t.Fatalf("unexpected patched desktop: %s", string(patched))
	}
	// Idempotent
	res2, _ := PatchDesktopEntry(desktopPath, backupDir, 9229)
	if res2.Changed {
		t.Fatal("second patch must be idempotent")
	}
	// Restore
	restored, err := RestoreDesktopEntry(desktopPath, backupDir)
	if err != nil || !restored {
		t.Fatalf("restore failed: %v", err)
	}
	after, _ := os.ReadFile(desktopPath)
	if string(after) != origDesktop {
		t.Fatalf("restored desktop mismatch:\n%s", string(after))
	}

	// Bin wrapper test
	binPath := filepath.Join(root, "antigravity")
	if err := os.Symlink("/opt/antigravity", binPath); err != nil {
		t.Fatal(err)
	}
	changed, err := InstallBinWrapper(binPath, "/opt/antigravity", backupDir, 9229)
	if err != nil || !changed {
		t.Fatalf("bin wrapper install failed: %v", err)
	}
	restoredBin, err := RestoreBinWrapper(binPath, backupDir)
	if err != nil || !restoredBin {
		t.Fatalf("bin wrapper restore failed: %v", err)
	}
	linkTarget, err := os.Readlink(binPath)
	if err != nil || linkTarget != "/opt/antigravity" {
		t.Fatalf("symlink not restored: %q %v", linkTarget, err)
	}

	// Systemd unit rendering
	unit := RenderSystemdUnit("/home/user/bin/agy-composer")
	if !strings.Contains(unit, `ExecStart="/home/user/bin/agy-composer" run`) {
		t.Fatalf("unexpected unit:\n%s", unit)
	}

	// Plugin bundle install & remove
	fakeBin := filepath.Join(root, "fake-bin")
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	pluginDir := filepath.Join(root, "plugins", "agy-composer")
	if _, err := InstallPluginBundle(pluginDir, fakeBin); err != nil {
		t.Fatalf("InstallPluginBundle failed: %v", err)
	}
	for _, rel := range []string{"plugin.json", "README.md", "assets/logo.svg", "sidecars/composer/sidecar.json", "sidecars/composer/agy-composer"} {
		if _, err := os.Stat(filepath.Join(pluginDir, rel)); err != nil {
			t.Fatalf("expected %s in plugin bundle: %v", rel, err)
		}
	}
	if !RemovePluginBundle(pluginDir) {
		t.Fatal("RemovePluginBundle should return true")
	}
	if _, err := os.Stat(pluginDir); err == nil {
		t.Fatal("pluginDir should be removed")
	}
}
