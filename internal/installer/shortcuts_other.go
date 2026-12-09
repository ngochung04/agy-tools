//go:build !windows

package installer

func patchWindowsShortcuts(_ string, _ int) (DesktopPatchResult, error) {
	return DesktopPatchResult{Skipped: true}, nil
}

func restoreWindowsShortcuts(_ string) (bool, error) {
	return false, nil
}

func hasPatchedWindowsShortcuts(_ string, _ int) bool {
	return false
}

func ensureWindowsUserPath(_ string) {}
