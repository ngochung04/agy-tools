//go:build linux

package installer

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func findRunningSidecarPID(pluginDir string) int {
	if pluginDir == "" {
		return 0
	}
	target := filepath.Join(pluginDir, "sidecars", "composer", binaryFileName())
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	selfPID := os.Getpid()
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(ent.Name())
		if err != nil || pid <= 0 || pid == selfPID {
			continue
		}
		cmdline, err := os.ReadFile(filepath.Join("/proc", ent.Name(), "cmdline"))
		if err != nil {
			continue
		}
		if strings.Contains(string(cmdline), target) {
			return pid
		}
	}
	return 0
}
