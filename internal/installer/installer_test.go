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

func TestDiscoverDesktopAndSystemOverride(t *testing.T) {
	root := t.TempDir()
	userApps := filepath.Join(root, "user-apps")
	sysApps := filepath.Join(root, "sys-apps")
	backupDir := filepath.Join(root, "backups")
	if err := os.MkdirAll(sysApps, 0o755); err != nil {
		t.Fatal(err)
	}

	sysDesktop := filepath.Join(sysApps, "antigravity.desktop")
	sysContent := "[Desktop Entry]\nName=Antigravity\nExec=\"/opt/Antigravity/antigravity\" --no-sandbox %U\n"
	if err := os.WriteFile(sysDesktop, []byte(sysContent), 0o644); err != nil {
		t.Fatal(err)
	}

	desktopPath, sysSource := discoverDesktopEntry(userApps, []string{sysApps})
	wantUserDesktop := filepath.Join(userApps, "antigravity.desktop")
	if desktopPath != wantUserDesktop || sysSource != sysDesktop {
		t.Fatalf("unexpected discovery: desktop=%q sys=%q", desktopPath, sysSource)
	}

	// Patch creates a user override without mutating system .desktop
	res1, err := PatchDesktopEntryWithSource(desktopPath, sysSource, backupDir, 9229)
	if err != nil || !res1.Changed || res1.Skipped {
		t.Fatalf("override patch failed: %+v %v", res1, err)
	}
	patched, err := os.ReadFile(desktopPath)
	if err != nil || !strings.Contains(string(patched), "--remote-debugging-port=9229 --remote-debugging-address=127.0.0.1 %U") {
		t.Fatalf("unexpected override desktop: %s %v", string(patched), err)
	}
	// Re-patching the user override is idempotent and preserves override state
	res2, err := PatchDesktopEntryWithSource(desktopPath, "", backupDir, 9229)
	if err != nil || res2.Changed {
		t.Fatalf("expected idempotent override patch, got %+v %v", res2, err)
	}
	// Restore deletes the user override cleanly
	restored, err := RestoreDesktopEntry(desktopPath, backupDir)
	if err != nil || !restored {
		t.Fatalf("restore override failed: %v", err)
	}
	if _, err := os.Stat(desktopPath); !os.IsNotExist(err) {
		t.Fatalf("expected user override removed, stat err=%v", err)
	}
	if origSys, _ := os.ReadFile(sysDesktop); string(origSys) != sysContent {
		t.Fatal("system desktop file must remain untouched")
	}
}

func TestDiscoverTargetBinaryAndCLISymlinkSurvivesTempRemoval(t *testing.T) {
	root := t.TempDir()
	binDir := filepath.Join(root, "local-bin")
	realBin := filepath.Join(root, "opt", "antigravity")
	if err := os.MkdirAll(filepath.Dir(realBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(realBin, []byte("#!/bin/sh\necho real\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	desktopPath := filepath.Join(root, "antigravity.desktop")
	if err := os.WriteFile(desktopPath, []byte("[Desktop Entry]\nExec=\""+realBin+"\" %U\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got := discoverTargetBinary(root, filepath.Join(binDir, "antigravity"), desktopPath, "", "")
	if got != realBin {
		t.Fatalf("expected %q from desktop Exec, got %q", realBin, got)
	}
	if empty := discoverTargetBinary(root, filepath.Join(binDir, "antigravity"), "", "", ""); empty != "" {
		t.Fatalf("expected empty target when nothing installed, got %q", empty)
	}

	// Simulate running install from a temporary downloaded binary, then deleting it.
	tmpBin := filepath.Join(root, "tmp-download", "agy-composer-linux-amd64")
	if err := os.MkdirAll(filepath.Dir(tmpBin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tmpBin, []byte("#!/bin/sh\necho composer\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	paths := Paths{
		Home:                root,
		ConfigDir:           filepath.Join(root, "config"),
		BackupDir:           filepath.Join(root, "config", "backups"),
		PIDFile:             filepath.Join(root, "config", "daemon.pid"),
		PluginDir:           filepath.Join(root, "plugins", "agy-composer"),
		DesktopPath:         filepath.Join(root, "user-apps", "antigravity.desktop"),
		BinPath:             filepath.Join(binDir, "antigravity"),
		CLILinkPath:         filepath.Join(binDir, "agy-composer"),
		DefaultTargetBinary: "",
		SystemdUnitPath:     filepath.Join(root, "systemd", ServiceName),
		ExecutablePath:      tmpBin,
	}

	res, err := InstallAll(9229, false, paths)
	if err != nil {
		t.Fatalf("InstallAll failed: %v", err)
	}
	if !res.BinSkipped {
		t.Fatal("expected BinSkipped=true when no target binary exists")
	}
	if _, err := os.Lstat(paths.BinPath); !os.IsNotExist(err) {
		t.Fatalf("expected no dangling bin wrapper, stat err=%v", err)
	}

	// Delete the original downloaded binary; CLI symlink must still resolve to plugin binary.
	if err := os.Remove(tmpBin); err != nil {
		t.Fatal(err)
	}
	wantTarget := filepath.Join(paths.PluginDir, "sidecars", "composer", "agy-composer")
	linkTarget, err := os.Readlink(paths.CLILinkPath)
	if err != nil || linkTarget != wantTarget {
		t.Fatalf("expected CLI symlink -> %q, got %q (%v)", wantTarget, linkTarget, err)
	}
	if _, err := os.Stat(paths.CLILinkPath); err != nil {
		t.Fatalf("CLI symlink broken after temp binary removed: %v", err)
	}

	_, _, plugRemoved := UninstallAll(paths)
	if !plugRemoved {
		t.Fatal("expected pluginRemoved=true")
	}
	if _, err := os.Lstat(paths.CLILinkPath); !os.IsNotExist(err) {
		t.Fatalf("expected CLI symlink removed on uninstall, stat err=%v", err)
	}
}

func TestRenderBinWrapperCrossPlatform(t *testing.T) {
	macWrap := renderBinWrapper("/Applications/Antigravity.app", 9229)
	if !strings.Contains(macWrap, `open -a "$APP" --args --remote-debugging-port=9229 --remote-debugging-address=127.0.0.1`) {
		t.Fatalf("unexpected macOS wrapper:\n%s", macWrap)
	}
	winWrap := renderBinWrapper(`C:\Program Files\Antigravity\Antigravity.exe`, 9229)
	if !strings.Contains(winWrap, `@echo off`) || !strings.Contains(winWrap, `--remote-debugging-port=9229 --remote-debugging-address=127.0.0.1`) {
		t.Fatalf("unexpected Windows wrapper:\n%s", winWrap)
	}
}
