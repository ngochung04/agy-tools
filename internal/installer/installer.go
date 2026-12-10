package installer

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"agy-composer/internal/cdp"
	"agy-composer/internal/config"
)

const (
	WrapperMarker = "# agy-composer-wrapper"
	ServiceName   = "agy-composer.service"
)

var (
	reDebugPort = regexp.MustCompile(`\s--remote-debugging-port=\S+`)
	reDebugAddr = regexp.MustCompile(`\s--remote-debugging-address=\S+`)
	reFieldCode = regexp.MustCompile(`\s(%[uUfF])(\s*)$`)
)

type Paths struct {
	Home                string
	ConfigDir           string
	BackupDir           string
	PIDFile             string
	PluginDir           string
	DesktopPath         string
	SystemDesktopPath   string
	BinPath             string
	CLILinkPath         string
	DefaultTargetBinary string
	SystemdUnitPath     string
	ExecutablePath      string
}

func DefaultPaths() Paths {
	home, _ := os.UserHomeDir()
	cfgDir := config.DefaultDir()
	exe, _ := os.Executable()
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	pluginDir := filepath.Join(home, ".gemini", "config", "plugins", "agy-composer")

	switch runtime.GOOS {
	case "windows":
		localAppData := os.Getenv("LOCALAPPDATA")
		if localAppData == "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
		cliDir := filepath.Join(localAppData, "agy-composer", "bin")
		binPath := filepath.Join(cliDir, "antigravity.cmd")
		targetBin := discoverTargetBinary(home, binPath, "", "", os.Getenv("PATH"))
		return Paths{
			Home:                home,
			ConfigDir:           cfgDir,
			BackupDir:           filepath.Join(cfgDir, "backups"),
			PIDFile:             filepath.Join(cfgDir, "daemon.pid"),
			PluginDir:           pluginDir,
			BinPath:             binPath,
			CLILinkPath:         filepath.Join(cliDir, binaryFileName()),
			DefaultTargetBinary: targetBin,
			ExecutablePath:      exe,
		}
	case "darwin":
		binPath := filepath.Join(home, ".local", "bin", "antigravity")
		targetBin := discoverTargetBinary(home, binPath, "", "", os.Getenv("PATH"))
		return Paths{
			Home:                home,
			ConfigDir:           cfgDir,
			BackupDir:           filepath.Join(cfgDir, "backups"),
			PIDFile:             filepath.Join(cfgDir, "daemon.pid"),
			PluginDir:           pluginDir,
			BinPath:             binPath,
			CLILinkPath:         filepath.Join(home, ".local", "bin", binaryFileName()),
			DefaultTargetBinary: targetBin,
			ExecutablePath:      exe,
		}
	default:
		userAppsDir := filepath.Join(home, ".local", "share", "applications")
		desktopPath, systemDesktopPath := discoverDesktopEntry(userAppsDir, []string{"/usr/share/applications", "/usr/local/share/applications"})
		binPath := filepath.Join(home, ".local", "bin", "antigravity")
		targetBin := discoverTargetBinary(home, binPath, desktopPath, systemDesktopPath, os.Getenv("PATH"))
		return Paths{
			Home:                home,
			ConfigDir:           cfgDir,
			BackupDir:           filepath.Join(cfgDir, "backups"),
			PIDFile:             filepath.Join(cfgDir, "daemon.pid"),
			PluginDir:           pluginDir,
			DesktopPath:         desktopPath,
			SystemDesktopPath:   systemDesktopPath,
			BinPath:             binPath,
			CLILinkPath:         filepath.Join(home, ".local", "bin", binaryFileName()),
			DefaultTargetBinary: targetBin,
			SystemdUnitPath:     filepath.Join(home, ".config", "systemd", "user", ServiceName),
			ExecutablePath:      exe,
		}
	}
}

func discoverDesktopEntry(userAppsDir string, systemAppsDirs []string) (string, string) {
	candidates := []string{"antigravity-2.0.desktop", "antigravity.desktop"}
	for _, name := range candidates {
		p := filepath.Join(userAppsDir, name)
		if _, err := os.Stat(p); err == nil {
			return p, ""
		}
	}
	for _, dir := range systemAppsDirs {
		for _, name := range candidates {
			sysPath := filepath.Join(dir, name)
			if _, err := os.Stat(sysPath); err == nil {
				return filepath.Join(userAppsDir, name), sysPath
			}
		}
	}
	return filepath.Join(userAppsDir, "antigravity-2.0.desktop"), ""
}

func execBinaryFromDesktop(desktopPath string) string {
	if desktopPath == "" {
		return ""
	}
	data, err := os.ReadFile(desktopPath)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "Exec=") {
			continue
		}
		val := strings.TrimSpace(strings.TrimPrefix(line, "Exec="))
		if val == "" {
			continue
		}
		if strings.HasPrefix(val, "\"") {
			if end := strings.Index(val[1:], "\""); end > 0 {
				return val[1 : 1+end]
			}
		}
		fields := strings.Fields(val)
		if len(fields) > 0 {
			return fields[0]
		}
	}
	return ""
}

func isRealAntigravityBinary(candidate, binPath string) bool {
	if candidate == "" {
		return false
	}
	if binPath != "" && filepath.Clean(candidate) == filepath.Clean(binPath) {
		return false
	}
	st, err := os.Stat(candidate)
	if err != nil {
		return false
	}
	if strings.HasSuffix(strings.ToLower(candidate), ".app") && st.IsDir() {
		if _, merr := os.Stat(filepath.Join(candidate, "Contents", "MacOS")); merr == nil {
			return true
		}
		return false
	}
	if st.IsDir() {
		return false
	}
	if runtime.GOOS != "windows" && st.Mode()&0o111 == 0 {
		return false
	}
	f, err := os.Open(candidate)
	if err != nil {
		return false
	}
	defer f.Close()
	var head [256]byte
	n, _ := f.Read(head[:])
	return !strings.Contains(string(head[:n]), WrapperMarker)
}

func discoverTargetBinary(home, binPath, desktopPath, systemDesktopPath, pathEnv string) string {
	var candidates []string
	switch runtime.GOOS {
	case "darwin":
		candidates = []string{
			"/Applications/Antigravity.app",
			filepath.Join(home, "Applications", "Antigravity.app"),
			"/usr/local/bin/antigravity",
			"/opt/homebrew/bin/antigravity",
		}
	case "windows":
		localAppData := os.Getenv("LOCALAPPDATA")
		if localAppData == "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
		progFiles := os.Getenv("ProgramFiles")
		if progFiles == "" {
			progFiles = `C:\Program Files`
		}
		progFilesX86 := os.Getenv("ProgramFiles(x86)")
		candidates = []string{
			filepath.Join(localAppData, "Programs", "Antigravity", "Antigravity.exe"),
			filepath.Join(progFiles, "Antigravity", "Antigravity.exe"),
		}
		if progFilesX86 != "" {
			candidates = append(candidates, filepath.Join(progFilesX86, "Antigravity", "Antigravity.exe"))
		}
	default:
		candidates = []string{
			execBinaryFromDesktop(desktopPath),
			execBinaryFromDesktop(systemDesktopPath),
			filepath.Join(home, "Applications", "Antigravity", "antigravity"),
			"/usr/bin/antigravity",
			"/usr/local/bin/antigravity",
			"/opt/Antigravity/antigravity",
			"/opt/antigravity/antigravity",
		}
	}
	binName := "antigravity"
	if runtime.GOOS == "windows" {
		binName = "Antigravity.exe"
	}
	for _, dir := range filepath.SplitList(pathEnv) {
		if dir != "" {
			candidates = append(candidates, filepath.Join(dir, binName))
		}
	}
	for _, c := range candidates {
		if isRealAntigravityBinary(c, binPath) {
			return c
		}
	}
	return ""
}

const (
	pluginManifestJSON = `{
  "name": "agy-composer",
  "displayName": "Agy Composer",
  "version": "0.1.1",
  "description": "Ultra-light Go sidecar (~8 MB RAM) for Antigravity Desktop: color-coded context ring, compaction count, token speed, aurora glow, side chat support, and sidebar enhancements.",
  "logo": "assets/logo.svg",
  "suggestedPrompts": [
    "Check agy-composer status and current config",
    "Toggle agy-composer sidebar features or model limits",
    "Inspect context usage and compaction count"
  ]
}
`
	pluginLogoSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" fill="none">
  <defs>
    <linearGradient id="aurora" x1="8" y1="8" x2="56" y2="56" gradientUnits="userSpaceOnUse">
      <stop offset="0%" stop-color="#7c5cff"/>
      <stop offset="30%" stop-color="#ec4899"/>
      <stop offset="55%" stop-color="#ef4444"/>
      <stop offset="78%" stop-color="#f97316"/>
      <stop offset="100%" stop-color="#22c55e"/>
    </linearGradient>
  </defs>
  <rect x="4" y="4" width="56" height="56" rx="16" fill="#181a20" stroke="url(#aurora)" stroke-width="3"/>
  <circle cx="32" cy="32" r="15" stroke="rgba(255,255,255,0.16)" stroke-width="5"/>
  <circle cx="32" cy="32" r="15" stroke="url(#aurora)" stroke-width="5" stroke-linecap="round" stroke-dasharray="72 95" transform="rotate(-90 32 32)"/>
  <circle cx="32" cy="32" r="4" fill="#22c55e"/>
</svg>
`
	pluginReadmeMD = `# Agy Composer

Ultra-light Go sidecar (~9-10 MB RAM, ~0% idle CPU) adding live telemetry and sidebar enhancements to Antigravity Desktop.

## Features
- **Context Window & Cache Hit Rate**: Live percentage, token count, color-coded ring, compaction counter (` + "`Nx`" + `), ` + "`XX.XX%`" + ` cache hit rate, ` + "`tok/s`" + ` output speed, and detailed hover popover (supports both main composer and Side Chat ` + "`/btw`" + `).
- **Sidebar Telemetry & Glow**: Per-session context usage badges, red pin indicators, warm aurora border for running main sessions, and cool cyan aurora border + pulsing indicator when a Side Chat is running.
- **Sidebar Enhancements**: Pinned sessions excluded from the 6-item Show Less quota, auto-hide missing local project groups, and Show More/Less pagination on standalone Conversations.

## Configuration
Edit settings via CLI (hot-reloads automatically):

` + "```bash" + `
agy-composer config
agy-composer config features.cache false
agy-composer config features.hideMissingProjects false
agy-composer config glowMode active
agy-composer config showExactOnBar true
` + "```" + `
`
)

func RenderSidecarJSON(binaryCmd string) string {
	b, _ := json.MarshalIndent(map[string]any{
		"command":        binaryCmd,
		"args":           []string{"run"},
		"restart_policy": "always",
		"display_name":   "Agy Composer",
		"description":    "Ultra-light Go sidecar for composer telemetry, aurora glow, and sidebar enhancements.",
		"has_web_ui":     false,
	}, "", "  ")
	return string(b) + "\n"
}

func copyBinaryAtomic(srcPath, destPath string) error {
	srcBytes, err := os.ReadFile(srcPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.%d.tmp", destPath, os.Getpid())
	if err := os.WriteFile(tmp, srcBytes, 0o755); err != nil {
		return err
	}
	_ = os.Chmod(tmp, 0o755)
	if runtime.GOOS == "windows" {
		_ = os.Remove(destPath)
	}
	if err := os.Rename(tmp, destPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func InstallPluginBundle(pluginDir, execPath string) (string, error) {
	if pluginDir == "" {
		return "", fmt.Errorf("pluginDir is empty")
	}
	sidecarDir := filepath.Join(pluginDir, "sidecars", "composer")
	assetsDir := filepath.Join(pluginDir, "assets")
	if err := os.MkdirAll(sidecarDir, 0o755); err != nil {
		return "", err
	}
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		return "", err
	}

	destBin := filepath.Join(sidecarDir, binaryFileName())
	if execPath != "" {
		if err := copyBinaryAtomic(execPath, destBin); err != nil {
			return "", err
		}
	}

	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.json"), []byte(pluginManifestJSON), 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "README.md"), []byte(pluginReadmeMD), 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(assetsDir, "logo.svg"), []byte(pluginLogoSVG), 0o644); err != nil {
		return "", err
	}
	// Use absolute path to the bundled binary inside sidecars/composer/ so it works regardless of sidecar runner CWD
	if err := os.WriteFile(filepath.Join(sidecarDir, "sidecar.json"), []byte(RenderSidecarJSON(destBin)), 0o644); err != nil {
		return "", err
	}
	return pluginDir, nil
}

func RemovePluginBundle(pluginDir string) bool {
	if pluginDir == "" {
		return false
	}
	if _, err := os.Stat(pluginDir); err != nil {
		return false
	}
	return os.RemoveAll(pluginDir) == nil
}

func patchExecLine(line string, port int) string {
	if !strings.HasPrefix(line, "Exec=") {
		return line
	}
	cleaned := reDebugPort.ReplaceAllString(line, "")
	cleaned = reDebugAddr.ReplaceAllString(cleaned, "")
	flags := fmt.Sprintf("--remote-debugging-port=%d --remote-debugging-address=127.0.0.1", port)
	if loc := reFieldCode.FindStringSubmatchIndex(cleaned); loc != nil {
		return fmt.Sprintf("%s %s %s%s", cleaned[:loc[0]], flags, cleaned[loc[2]:loc[3]], cleaned[loc[4]:loc[5]])
	}
	return cleaned + " " + flags
}

type DesktopPatchResult struct {
	Changed    bool
	Skipped    bool
	BackupPath string
}

func PatchDesktopEntry(desktopPath, backupDir string, port int) (DesktopPatchResult, error) {
	return PatchDesktopEntryWithSource(desktopPath, "", backupDir, port)
}

func PatchDesktopEntryWithSource(desktopPath, systemSourcePath, backupDir string, port int) (DesktopPatchResult, error) {
	base := filepath.Base(desktopPath)
	overridePath := filepath.Join(backupDir, base+".override")
	backupPath := filepath.Join(backupDir, base+".bak")

	sourcePath := desktopPath
	creatingOverride := false
	if _, err := os.Stat(desktopPath); err != nil {
		if systemSourcePath == "" {
			return DesktopPatchResult{Skipped: true}, nil
		}
		if _, serr := os.Stat(systemSourcePath); serr != nil {
			return DesktopPatchResult{Skipped: true}, nil
		}
		sourcePath = systemSourcePath
		creatingOverride = true
	}
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return DesktopPatchResult{}, err
	}
	if err := os.MkdirAll(filepath.Dir(desktopPath), 0o755); err != nil {
		return DesktopPatchResult{}, err
	}
	origBytes, err := os.ReadFile(sourcePath)
	if err != nil {
		return DesktopPatchResult{}, err
	}
	original := string(origBytes)
	if creatingOverride {
		if err := os.WriteFile(overridePath, []byte(systemSourcePath+"\n"), 0o644); err != nil {
			return DesktopPatchResult{}, err
		}
	} else if _, oerr := os.Stat(overridePath); oerr != nil {
		if _, err := os.Stat(backupPath); err != nil {
			if err := os.WriteFile(backupPath, origBytes, 0o644); err != nil {
				return DesktopPatchResult{}, err
			}
		}
	}

	lines := strings.Split(original, "\n")
	for i, l := range lines {
		lines[i] = patchExecLine(l, port)
	}
	updated := strings.Join(lines, "\n")
	if !creatingOverride && updated == original {
		return DesktopPatchResult{Changed: false, BackupPath: backupPath}, nil
	}
	tmp := fmt.Sprintf("%s.%d.tmp", desktopPath, os.Getpid())
	if err := os.WriteFile(tmp, []byte(updated), 0o644); err != nil {
		return DesktopPatchResult{}, err
	}
	if err := os.Rename(tmp, desktopPath); err != nil {
		_ = os.Remove(tmp)
		return DesktopPatchResult{}, err
	}
	if creatingOverride {
		return DesktopPatchResult{Changed: true, BackupPath: overridePath}, nil
	}
	return DesktopPatchResult{Changed: true, BackupPath: backupPath}, nil
}

func RestoreDesktopEntry(desktopPath, backupDir string) (bool, error) {
	base := filepath.Base(desktopPath)
	overridePath := filepath.Join(backupDir, base+".override")
	if _, err := os.Stat(overridePath); err == nil {
		_ = os.Remove(desktopPath)
		_ = os.Remove(overridePath)
		return true, nil
	}
	backupPath := filepath.Join(backupDir, base+".bak")
	data, err := os.ReadFile(backupPath)
	if err != nil {
		backupPath = filepath.Join(backupDir, "antigravity-2.0.desktop.bak")
		data, err = os.ReadFile(backupPath)
		if err != nil {
			return false, nil
		}
	}
	if err := os.WriteFile(desktopPath, data, 0o644); err != nil {
		return false, err
	}
	_ = os.Remove(backupPath)
	return true, nil
}

func RefreshDesktopDatabase(desktopPath string) {
	if desktopPath == "" {
		return
	}
	_ = exec.Command("update-desktop-database", filepath.Dir(desktopPath)).Run()
}

type binMeta struct {
	Type   string `json:"type"`
	Target string `json:"target,omitempty"`
	Backup string `json:"backup,omitempty"`
}

func renderBinWrapper(targetBinary string, port int) string {
	if runtime.GOOS == "windows" || strings.HasSuffix(strings.ToLower(targetBinary), ".exe") {
		return strings.Join([]string{
			"@echo off",
			"REM " + WrapperMarker,
			fmt.Sprintf(`set "TARGET=%s"`, targetBinary),
			fmt.Sprintf(`echo %%* | findstr /C:"--remote-debugging-port=" >nul && (start "" "%%TARGET%%" %%* & exit /b 0)`),
			fmt.Sprintf(`start "" "%%TARGET%%" --remote-debugging-port=%d --remote-debugging-address=127.0.0.1 %%*`, port),
			"",
		}, "\r\n")
	}
	quoted := "'" + strings.ReplaceAll(targetBinary, "'", `'\''`) + "'"
	if strings.HasSuffix(strings.ToLower(targetBinary), ".app") {
		return strings.Join([]string{
			"#!/usr/bin/env sh",
			WrapperMarker,
			"APP=" + quoted,
			`for arg in "$@"; do`,
			`  case "$arg" in`,
			`    --remote-debugging-port=*) exec open -a "$APP" --args "$@" ;;`,
			`  esac`,
			`done`,
			fmt.Sprintf(`exec open -a "$APP" --args --remote-debugging-port=%d --remote-debugging-address=127.0.0.1 "$@"`, port),
			"",
		}, "\n")
	}
	return strings.Join([]string{
		"#!/usr/bin/env sh",
		WrapperMarker,
		"TARGET=" + quoted,
		`for arg in "$@"; do`,
		`  case "$arg" in`,
		`    --remote-debugging-port=*) exec "$TARGET" "$@" ;;`,
		`  esac`,
		`done`,
		fmt.Sprintf(`exec "$TARGET" --remote-debugging-port=%d --remote-debugging-address=127.0.0.1 "$@"`, port),
		"",
	}, "\n")
}

func InstallBinWrapper(binPath, targetBinary, backupDir string, port int) (bool, error) {
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(binPath), 0o755); err != nil {
		return false, err
	}
	metaPath := filepath.Join(backupDir, "antigravity.bin.meta.json")
	binBackupPath := filepath.Join(backupDir, "antigravity.bin.bak")
	effectiveTarget := targetBinary

	if _, err := os.Stat(metaPath); err != nil {
		if st, lerr := os.Lstat(binPath); lerr == nil {
			if st.Mode()&os.ModeSymlink != 0 {
				linkTarget, _ := os.Readlink(binPath)
				effectiveTarget = filepath.Clean(filepath.Join(filepath.Dir(binPath), linkTarget))
				if filepath.IsAbs(linkTarget) {
					effectiveTarget = linkTarget
				}
				b, _ := json.MarshalIndent(binMeta{Type: "symlink", Target: linkTarget}, "", "  ")
				_ = os.WriteFile(metaPath, b, 0o644)
			} else {
				content, _ := os.ReadFile(binPath)
				if !strings.Contains(string(content), WrapperMarker) {
					_ = os.WriteFile(binBackupPath, content, 0o755)
					b, _ := json.MarshalIndent(binMeta{Type: "file", Backup: binBackupPath}, "", "  ")
					_ = os.WriteFile(metaPath, b, 0o644)
				}
			}
		} else {
			b, _ := json.MarshalIndent(binMeta{Type: "none"}, "", "  ")
			_ = os.WriteFile(metaPath, b, 0o644)
		}
	} else if data, err := os.ReadFile(metaPath); err == nil {
		var meta binMeta
		if json.Unmarshal(data, &meta) == nil && meta.Type == "symlink" && meta.Target != "" {
			if filepath.IsAbs(meta.Target) {
				effectiveTarget = meta.Target
			} else {
				effectiveTarget = filepath.Clean(filepath.Join(filepath.Dir(binPath), meta.Target))
			}
		}
	}

	desired := renderBinWrapper(effectiveTarget, port)
	if st, err := os.Lstat(binPath); err == nil && st.Mode()&os.ModeSymlink == 0 {
		if cur, rerr := os.ReadFile(binPath); rerr == nil && string(cur) == desired {
			return false, nil
		}
	}
	_ = os.Remove(binPath)
	if err := os.WriteFile(binPath, []byte(desired), 0o755); err != nil {
		return false, err
	}
	_ = os.Chmod(binPath, 0o755)
	return true, nil
}

func RestoreBinWrapper(binPath, backupDir string) (bool, error) {
	metaPath := filepath.Join(backupDir, "antigravity.bin.meta.json")
	data, err := os.ReadFile(metaPath)
	if err != nil {
		return false, nil
	}
	var meta binMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return false, err
	}
	_ = os.Remove(binPath)
	switch meta.Type {
	case "symlink":
		if meta.Target != "" {
			_ = os.Symlink(meta.Target, binPath)
		}
	case "file":
		if meta.Backup != "" {
			if b, err := os.ReadFile(meta.Backup); err == nil {
				_ = os.WriteFile(binPath, b, 0o755)
				_ = os.Chmod(binPath, 0o755)
				_ = os.Remove(meta.Backup)
			}
		}
	}
	_ = os.Remove(metaPath)
	return true, nil
}

func RenderSystemdUnit(execPath string) string {
	return strings.Join([]string{
		"[Unit]",
		"Description=Antigravity Composer Telemetry & Glow Daemon",
		"After=graphical-session.target",
		"",
		"[Service]",
		"Type=simple",
		fmt.Sprintf(`ExecStart="%s" run`, execPath),
		"Restart=on-failure",
		"RestartSec=3",
		"",
		"[Install]",
		"WantedBy=default.target",
		"",
	}, "\n")
}

func hasSystemdUser() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	return exec.Command("systemctl", "--user", "show-environment").Run() == nil
}

func ReadDaemonPID(pidFile string) int {
	b, err := os.ReadFile(pidFile)
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		return 0
	}
	if !isProcessAlive(pid) {
		return 0
	}
	return pid
}

func StartDaemonBackground(p Paths, useSystemd bool) (string, int, error) {
	if useSystemd && hasSystemdUser() && p.SystemdUnitPath != "" {
		if _, err := os.Stat(p.SystemdUnitPath); err == nil {
			_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
			_ = exec.Command("systemctl", "--user", "enable", "--now", ServiceName).Run()
			if err := exec.Command("systemctl", "--user", "restart", ServiceName).Run(); err != nil {
				return "systemd", 0, err
			}
			return "systemd", 0, nil
		}
	}

	if existing := ReadDaemonPID(p.PIDFile); existing > 0 {
		return "pid", existing, nil
	}
	if err := os.MkdirAll(filepath.Dir(p.PIDFile), 0o755); err != nil {
		return "pid", 0, err
	}
	cmd := exec.Command(p.ExecutablePath, "run")
	detachCmd(cmd)
	if err := cmd.Start(); err != nil {
		return "pid", 0, err
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()
	_ = os.WriteFile(p.PIDFile, []byte(fmt.Sprintf("%d\n", pid)), 0o644)
	return "pid", pid, nil
}

func StopDaemonBackground(p Paths) {
	if hasSystemdUser() && p.SystemdUnitPath != "" {
		if _, err := os.Stat(p.SystemdUnitPath); err == nil {
			_ = exec.Command("systemctl", "--user", "stop", ServiceName).Run()
		}
	}
	if pid := ReadDaemonPID(p.PIDFile); pid > 0 {
		terminateProcess(pid)
	}
	_ = os.Remove(p.PIDFile)
}

type InstallResult struct {
	CDPPort     int
	CLILinkPath string
	PluginDir   string
	Desktop     DesktopPatchResult
	BinChanged  bool
	BinSkipped  bool
	DaemonMode  string
}

func removeSystemdUnit(unitPath string) {
	if unitPath == "" {
		return
	}
	if _, err := os.Stat(unitPath); err == nil {
		if hasSystemdUser() {
			_ = exec.Command("systemctl", "--user", "stop", ServiceName).Run()
			_ = exec.Command("systemctl", "--user", "disable", ServiceName).Run()
		}
		_ = os.Remove(unitPath)
		if hasSystemdUser() {
			_ = exec.Command("systemctl", "--user", "daemon-reload").Run()
		}
	}
}

func InstallAll(port int, useSystemdMode bool, p Paths) (InstallResult, error) {
	cfg := config.Load(p.ConfigDir)
	if port > 0 && port < 65536 {
		cfg.CDPPort = port
	}
	if _, err := config.Save(cfg, p.ConfigDir); err != nil {
		return InstallResult{}, err
	}

	var desktop DesktopPatchResult
	var err error
	switch runtime.GOOS {
	case "windows":
		desktop, err = patchWindowsShortcuts(p.BackupDir, cfg.CDPPort)
		if err != nil {
			return InstallResult{}, err
		}
	case "darwin":
		desktop = DesktopPatchResult{Skipped: true}
	default:
		desktop, err = PatchDesktopEntryWithSource(p.DesktopPath, p.SystemDesktopPath, p.BackupDir, cfg.CDPPort)
		if err != nil {
			return InstallResult{}, err
		}
		if !desktop.Skipped {
			RefreshDesktopDatabase(p.DesktopPath)
		}
	}

	var binChanged, binSkipped bool
	_, binExistsErr := os.Lstat(p.BinPath)
	if p.DefaultTargetBinary == "" && binExistsErr != nil {
		binSkipped = true
	} else {
		binChanged, err = InstallBinWrapper(p.BinPath, p.DefaultTargetBinary, p.BackupDir, cfg.CDPPort)
		if err != nil {
			return InstallResult{}, err
		}
	}

	StopDaemonBackground(p)

	if useSystemdMode {
		RemovePluginBundle(p.PluginDir)
		daemonBin := p.ExecutablePath
		if p.CLILinkPath != "" && p.ExecutablePath != "" {
			if p.CLILinkPath != p.ExecutablePath {
				if err := copyBinaryAtomic(p.ExecutablePath, p.CLILinkPath); err != nil {
					return InstallResult{}, err
				}
			}
			daemonBin = p.CLILinkPath
		}
		pDaemon := p
		pDaemon.ExecutablePath = daemonBin
		useSystemd := hasSystemdUser()
		if useSystemd {
			if err := os.MkdirAll(filepath.Dir(p.SystemdUnitPath), 0o755); err != nil {
				return InstallResult{}, err
			}
			if err := os.WriteFile(p.SystemdUnitPath, []byte(RenderSystemdUnit(daemonBin)), 0o644); err != nil {
				return InstallResult{}, err
			}
		}
		mode, _, err := StartDaemonBackground(pDaemon, useSystemd)
		if err != nil {
			return InstallResult{}, err
		}
		return InstallResult{
			CDPPort:     cfg.CDPPort,
			CLILinkPath: p.CLILinkPath,
			Desktop:     desktop,
			BinChanged:  binChanged,
			BinSkipped:  binSkipped,
			DaemonMode:  mode,
		}, nil
	}

	// Default: install as native Antigravity Plugin + Go Sidecar (managed by Antigravity)
	removeSystemdUnit(p.SystemdUnitPath)
	// Stop any running sidecar before replacing the binary (required on Windows, safe on Unix).
	if pid := findRunningSidecarPID(p.PluginDir); pid > 0 {
		terminateProcess(pid)
		if runtime.GOOS == "windows" {
			time.Sleep(250 * time.Millisecond)
		}
	}
	pluginDir, err := InstallPluginBundle(p.PluginDir, p.ExecutablePath)
	if err != nil {
		return InstallResult{}, err
	}
	cliTarget := filepath.Join(pluginDir, "sidecars", "composer", binaryFileName())
	if _, err := os.Stat(cliTarget); err != nil {
		cliTarget = p.ExecutablePath
	}
	if p.CLILinkPath != "" && cliTarget != "" {
		_ = os.MkdirAll(filepath.Dir(p.CLILinkPath), 0o755)
		if filepath.Clean(p.CLILinkPath) != filepath.Clean(cliTarget) {
			if runtime.GOOS == "windows" {
				_ = copyBinaryAtomic(cliTarget, p.CLILinkPath)
				ensureWindowsUserPath(filepath.Dir(p.CLILinkPath))
			} else {
				_ = os.Remove(p.CLILinkPath)
				_ = os.Symlink(cliTarget, p.CLILinkPath)
			}
		}
	}
	// If Antigravity already respawned the sidecar during install, nudge once more on Unix.
	if runtime.GOOS != "windows" {
		if pid := findRunningSidecarPID(p.PluginDir); pid > 0 {
			terminateProcess(pid)
		}
	}

	return InstallResult{
		CDPPort:     cfg.CDPPort,
		CLILinkPath: p.CLILinkPath,
		PluginDir:   pluginDir,
		Desktop:     desktop,
		BinChanged:  binChanged,
		BinSkipped:  binSkipped,
		DaemonMode:  "plugin-sidecar",
	}, nil
}

func UninstallAll(p Paths) (desktopRestored bool, binRestored bool, pluginRemoved bool) {
	StopDaemonBackground(p)
	removeSystemdUnit(p.SystemdUnitPath)
	if pid := findRunningSidecarPID(p.PluginDir); pid > 0 {
		terminateProcess(pid)
		if runtime.GOOS == "windows" {
			time.Sleep(250 * time.Millisecond)
		}
	}
	pluginRemoved = RemovePluginBundle(p.PluginDir)
	switch runtime.GOOS {
	case "windows":
		desktopRestored, _ = restoreWindowsShortcuts(p.BackupDir)
	case "darwin":
		desktopRestored = false
	default:
		desktopRestored, _ = RestoreDesktopEntry(p.DesktopPath, p.BackupDir)
		if desktopRestored {
			RefreshDesktopDatabase(p.DesktopPath)
		}
	}
	binRestored, _ = RestoreBinWrapper(p.BinPath, p.BackupDir)
	if p.CLILinkPath != "" {
		_ = os.Remove(p.CLILinkPath)
	}
	return desktopRestored, binRestored, pluginRemoved
}

type InstallStatus struct {
	CDPPort          int
	PluginInstalled  bool
	PluginDir        string
	DesktopPatched   bool
	BinPatched       bool
	ServiceActive    bool
	ServiceMode      string
	CDPReachable     bool
	WorkbenchTargets int
	ConfigPath       string
}

func GetInstallStatus(p Paths) InstallStatus {
	cfg := config.Load(p.ConfigDir)
	st := InstallStatus{
		CDPPort:     cfg.CDPPort,
		PluginDir:   p.PluginDir,
		ServiceMode: "stopped",
		ConfigPath:  config.Path(p.ConfigDir),
	}

	if _, err := os.Stat(filepath.Join(p.PluginDir, "plugin.json")); err == nil {
		st.PluginInstalled = true
	}
	if runtime.GOOS == "windows" {
		st.DesktopPatched = hasPatchedWindowsShortcuts(p.BackupDir, cfg.CDPPort)
	} else if p.DesktopPath != "" {
		if b, err := os.ReadFile(p.DesktopPath); err == nil {
			st.DesktopPatched = strings.Contains(string(b), fmt.Sprintf("--remote-debugging-port=%d", cfg.CDPPort))
		}
	}
	if info, err := os.Lstat(p.BinPath); err == nil && info.Mode()&os.ModeSymlink == 0 {
		if b, err := os.ReadFile(p.BinPath); err == nil {
			st.BinPatched = strings.Contains(string(b), WrapperMarker)
		}
	}

	if pid := findRunningSidecarPID(p.PluginDir); pid > 0 {
		st.ServiceActive = true
		st.ServiceMode = fmt.Sprintf("plugin-sidecar (pid:%d)", pid)
	}
	if !st.ServiceActive && hasSystemdUser() {
		if _, err := os.Stat(p.SystemdUnitPath); err == nil {
			out, err := exec.Command("systemctl", "--user", "is-active", ServiceName).Output()
			if err == nil && strings.TrimSpace(string(out)) == "active" {
				st.ServiceActive = true
				st.ServiceMode = "systemd"
			}
		}
	}
	if !st.ServiceActive {
		if pid := ReadDaemonPID(p.PIDFile); pid > 0 {
			st.ServiceActive = true
			st.ServiceMode = fmt.Sprintf("pid:%d", pid)
		}
	}

	if targets, err := cdp.DiscoverTargets("127.0.0.1", cfg.CDPPort, 800*time.Millisecond); err == nil {
		st.CDPReachable = true
		st.WorkbenchTargets = len(targets)
	}
	return st
}
