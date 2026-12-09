//go:build windows

package installer

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

const (
	winProcessQueryLimitedInfo = 0x1000
	winStillActive             = 259
	winDetachedProcess         = 0x00000008
	winCreateNewProcessGroup   = 0x00000200
)

var (
	modKernel32            = syscall.NewLazyDLL("kernel32.dll")
	procOpenProcess        = modKernel32.NewProc("OpenProcess")
	procGetExitCodeProcess = modKernel32.NewProc("GetExitCodeProcess")
	procCloseHandle        = modKernel32.NewProc("CloseHandle")
)

func binaryFileName() string {
	return "agy-composer.exe"
}

func isProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, _, _ := procOpenProcess.Call(uintptr(winProcessQueryLimitedInfo), 0, uintptr(pid))
	if h == 0 {
		return false
	}
	defer procCloseHandle.Call(h)
	var code uint32
	r, _, _ := procGetExitCodeProcess.Call(h, uintptr(unsafe.Pointer(&code)))
	return r != 0 && code == winStillActive
}

func terminateProcess(pid int) {
	if pid <= 0 {
		return
	}
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
	}
}

func detachCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: winDetachedProcess | winCreateNewProcessGroup,
	}
}

func findRunningSidecarPID(pluginDir string) int {
	if pluginDir == "" {
		return 0
	}
	target := strings.ToLower(filepath.Join(pluginDir, "sidecars", "composer", binaryFileName()))
	psCmd := `Get-CimInstance Win32_Process -Filter "Name='agy-composer.exe'" | ForEach-Object { "$($_.ProcessId)|$($_.CommandLine)" }`
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", psCmd)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.Output()
	if err != nil {
		return 0
	}
	selfPID := os.Getpid()
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		pidStr, cmdline, ok := strings.Cut(line, "|")
		if !ok {
			continue
		}
		if !strings.Contains(strings.ToLower(cmdline), target) {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(pidStr))
		if err == nil && pid > 0 && pid != selfPID {
			return pid
		}
	}
	return 0
}
