//go:build windows

package installer

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

type winShortcutBackup struct {
	OriginalPath string `json:"originalPath"`
	BackupFile   string `json:"backupFile"`
}

func findWindowsShortcuts() []string {
	var dirs []string
	if appData := os.Getenv("APPDATA"); appData != "" {
		dirs = append(dirs, filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs"))
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		dirs = append(dirs, filepath.Join(home, "Desktop"))
	}
	var found []string
	seen := map[string]bool{}
	for _, root := range dirs {
		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			lower := strings.ToLower(d.Name())
			if strings.HasSuffix(lower, ".lnk") && strings.Contains(lower, "antigravity") {
				clean := filepath.Clean(p)
				if !seen[clean] {
					seen[clean] = true
					found = append(found, clean)
				}
			}
			return nil
		})
	}
	return found
}

func runPSHidden(script string) (string, error) {
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func psSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func patchWindowsShortcuts(backupDir string, port int) (DesktopPatchResult, error) {
	shortcuts := findWindowsShortcuts()
	if len(shortcuts) == 0 {
		return DesktopPatchResult{Skipped: true}, nil
	}
	scBackupDir := filepath.Join(backupDir, "shortcuts")
	if err := os.MkdirAll(scBackupDir, 0o755); err != nil {
		return DesktopPatchResult{}, err
	}
	metaPath := filepath.Join(scBackupDir, "meta.json")
	var backups []winShortcutBackup
	backedUp := map[string]bool{}
	if b, err := os.ReadFile(metaPath); err == nil {
		if json.Unmarshal(b, &backups) == nil {
			for _, item := range backups {
				backedUp[strings.ToLower(filepath.Clean(item.OriginalPath))] = true
			}
		}
	}

	flags := fmt.Sprintf("--remote-debugging-port=%d --remote-debugging-address=127.0.0.1", port)
	changed := false
	for idx, lnkPath := range shortcuts {
		key := strings.ToLower(filepath.Clean(lnkPath))
		if !backedUp[key] {
			origBytes, err := os.ReadFile(lnkPath)
			if err == nil {
				bakFile := filepath.Join(scBackupDir, fmt.Sprintf("shortcut-%d.lnk.bak", len(backups)+idx))
				if err := os.WriteFile(bakFile, origBytes, 0o644); err == nil {
					backups = append(backups, winShortcutBackup{OriginalPath: lnkPath, BackupFile: bakFile})
					backedUp[key] = true
				}
			}
		}

		script := fmt.Sprintf(`
$ws = New-Object -ComObject WScript.Shell
$sc = $ws.CreateShortcut(%s)
$cur = [string]$sc.Arguments
$cleaned = [regex]::Replace($cur, '(?:^|\s)--remote-debugging-(?:port|address)=\S+', '').Trim()
$desired = if ($cleaned) { "$cleaned %s" } else { "%s" }
if ($cur.Trim() -ne $desired) {
  $sc.Arguments = $desired
  $sc.Save()
  Write-Output "CHANGED"
} else {
  Write-Output "UNCHANGED"
}
`, psSingleQuote(lnkPath), flags, flags)
		if out, err := runPSHidden(script); err == nil && strings.Contains(out, "CHANGED") {
			changed = true
		}
	}
	if len(backups) > 0 {
		if b, err := json.MarshalIndent(backups, "", "  "); err == nil {
			_ = os.WriteFile(metaPath, b, 0o644)
		}
	}
	return DesktopPatchResult{Changed: changed, BackupPath: scBackupDir}, nil
}

func restoreWindowsShortcuts(backupDir string) (bool, error) {
	scBackupDir := filepath.Join(backupDir, "shortcuts")
	metaPath := filepath.Join(scBackupDir, "meta.json")
	b, err := os.ReadFile(metaPath)
	if err != nil {
		return false, nil
	}
	var backups []winShortcutBackup
	if err := json.Unmarshal(b, &backups); err != nil || len(backups) == 0 {
		return false, nil
	}
	restored := false
	for _, item := range backups {
		if orig, err := os.ReadFile(item.BackupFile); err == nil {
			if err := os.WriteFile(item.OriginalPath, orig, 0o644); err == nil {
				restored = true
			}
			_ = os.Remove(item.BackupFile)
		}
	}
	_ = os.Remove(metaPath)
	_ = os.Remove(scBackupDir)
	return restored, nil
}

func hasPatchedWindowsShortcuts(_ string, port int) bool {
	want := fmt.Sprintf("--remote-debugging-port=%d", port)
	for _, lnkPath := range findWindowsShortcuts() {
		script := fmt.Sprintf(`$ws = New-Object -ComObject WScript.Shell; $ws.CreateShortcut(%s).Arguments`, psSingleQuote(lnkPath))
		if out, err := runPSHidden(script); err == nil && strings.Contains(out, want) {
			return true
		}
	}
	return false
}

func ensureWindowsUserPath(binDir string) {
	if binDir == "" {
		return
	}
	script := fmt.Sprintf(`
$dir = %s
$cur = [Environment]::GetEnvironmentVariable("Path", "User")
if (-not $cur) { $cur = "" }
$parts = $cur -split ';' | Where-Object { $_ -ne '' }
if ($parts -notcontains $dir) {
  $next = ($parts + $dir) -join ';'
  [Environment]::SetEnvironmentVariable("Path", $next, "User")
}
`, psSingleQuote(binDir))
	_, _ = runPSHidden(script)
}
