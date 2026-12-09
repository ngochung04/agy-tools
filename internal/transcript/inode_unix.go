//go:build !windows

package transcript

import (
	"os"
	"syscall"
)

func fileInode(st os.FileInfo) (uint64, bool) {
	if sys, ok := st.Sys().(*syscall.Stat_t); ok {
		return sys.Ino, true
	}
	return 0, false
}
