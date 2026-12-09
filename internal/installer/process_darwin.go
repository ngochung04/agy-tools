//go:build darwin

package installer

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func findRunningSidecarPID(pluginDir string) int {
	if pluginDir == "" {
		return 0
	}
	target := filepath.Join(pluginDir, "sidecars", "composer", binaryFileName())
	out, err := exec.Command("ps", "-axo", "pid=,command=").Output()
	if err != nil {
		return 0
	}
	selfPID := os.Getpid()
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.Contains(line, target) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err == nil && pid > 0 && pid != selfPID {
			return pid
		}
	}
	return 0
}
