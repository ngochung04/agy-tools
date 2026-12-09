//go:build windows

package transcript

import "os"

func fileInode(_ os.FileInfo) (uint64, bool) {
	return 0, false
}
