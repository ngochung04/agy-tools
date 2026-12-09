//go:build windows

package transcript

import (
	"os"
	"path/filepath"
	"sync"
	"time"
)

// dirFileWatcher watches a target file on Windows using lightweight stat polling
// with a 120ms debounce and zero external dependencies.
type dirFileWatcher struct {
	path    string
	onEvent func()

	mu     sync.Mutex
	closed bool
	stopCh chan struct{}
	doneCh chan struct{}
}

func newDirFileWatcher(dir, filename string, onEvent func()) (*dirFileWatcher, error) {
	w := &dirFileWatcher{
		path:    filepath.Join(dir, filename),
		onEvent: onEvent,
		stopCh:  make(chan struct{}),
		doneCh:  make(chan struct{}),
	}
	go w.loop()
	return w, nil
}

func (w *dirFileWatcher) loop() {
	defer close(w.doneCh)
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	var timer *time.Timer
	var timerCh <-chan time.Time
	stopTimer := func() {
		if timer != nil {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer = nil
			timerCh = nil
		}
	}
	defer stopTimer()

	var lastSize int64 = -1
	var lastMod int64 = -1
	if st, err := os.Stat(w.path); err == nil {
		lastSize = st.Size()
		lastMod = st.ModTime().UnixNano()
	}

	for {
		select {
		case <-w.stopCh:
			return
		case <-timerCh:
			timer = nil
			timerCh = nil
			if w.onEvent != nil {
				w.onEvent()
			}
		case <-ticker.C:
			st, err := os.Stat(w.path)
			if err != nil {
				continue
			}
			sz := st.Size()
			mod := st.ModTime().UnixNano()
			if sz != lastSize || mod != lastMod {
				lastSize = sz
				lastMod = mod
				stopTimer()
				timer = time.NewTimer(120 * time.Millisecond)
				timerCh = timer.C
			}
		}
	}
}

func (w *dirFileWatcher) Close() {
	if w == nil {
		return
	}
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return
	}
	w.closed = true
	close(w.stopCh)
	w.mu.Unlock()
	<-w.doneCh
}
