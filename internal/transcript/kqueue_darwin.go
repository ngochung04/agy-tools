//go:build darwin

package transcript

import (
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// dirFileWatcher watches a directory and target file on macOS using kqueue (EVFILT_VNODE)
// with a 120ms debounce, zero third-party dependencies, and ~0% idle CPU.
type dirFileWatcher struct {
	kq      int
	dirFD   int
	fileFD  int
	path    string
	onEvent func()

	mu     sync.Mutex
	closed bool
	stopCh chan struct{}
	doneCh chan struct{}
}

func newDirFileWatcher(dir, filename string, onEvent func()) (*dirFileWatcher, error) {
	kq, err := syscall.Kqueue()
	if err != nil {
		return nil, err
	}
	dirFD, err := syscall.Open(dir, syscall.O_EVTONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		_ = syscall.Close(kq)
		return nil, err
	}
	w := &dirFileWatcher{
		kq:      kq,
		dirFD:   dirFD,
		fileFD:  -1,
		path:    filepath.Join(dir, filename),
		onEvent: onEvent,
		stopCh:  make(chan struct{}),
		doneCh:  make(chan struct{}),
	}
	if err := w.registerVnode(dirFD); err != nil {
		_ = syscall.Close(dirFD)
		_ = syscall.Close(kq)
		return nil, err
	}
	w.attachTargetFile()
	go w.loop()
	return w, nil
}

func (w *dirFileWatcher) registerVnode(fd int) error {
	ev := []syscall.Kevent_t{{
		Ident:  uint64(fd),
		Filter: syscall.EVFILT_VNODE,
		Flags:  syscall.EV_ADD | syscall.EV_CLEAR,
		Fflags: syscall.NOTE_WRITE | syscall.NOTE_EXTEND | syscall.NOTE_ATTRIB | syscall.NOTE_RENAME | syscall.NOTE_DELETE | syscall.NOTE_LINK,
	}}
	_, err := syscall.Kevent(w.kq, ev, nil, nil)
	return err
}

func (w *dirFileWatcher) attachTargetFile() {
	if w.fileFD >= 0 {
		_ = syscall.Close(w.fileFD)
		w.fileFD = -1
	}
	fd, err := syscall.Open(w.path, syscall.O_EVTONLY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return
	}
	if err := w.registerVnode(fd); err != nil {
		_ = syscall.Close(fd)
		return
	}
	w.fileFD = fd
}

func (w *dirFileWatcher) loop() {
	defer close(w.doneCh)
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

	var events [4]syscall.Kevent_t
	var lastSig string
	if st, err := os.Stat(w.path); err == nil {
		lastSig = st.ModTime().String()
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
			continue
		default:
		}

		wait := syscall.Timespec{Nsec: 250_000_000}
		if timer != nil {
			wait.Nsec = 40_000_000
		}
		n, err := syscall.Kevent(w.kq, nil, events[:], &wait)
		if err != nil {
			if err == syscall.EINTR {
				continue
			}
			return
		}
		if n == 0 {
			continue
		}

		reattach := false
		matched := false
		for i := 0; i < n; i++ {
			ev := events[i]
			if int(ev.Ident) == w.fileFD {
				matched = true
				if ev.Fflags&(syscall.NOTE_DELETE|syscall.NOTE_RENAME) != 0 {
					reattach = true
				}
			} else if int(ev.Ident) == w.dirFD {
				// Directory changed (file created or atomically replaced)
				if st, serr := os.Stat(w.path); serr == nil {
					sig := st.ModTime().String()
					if sig != lastSig || w.fileFD < 0 {
						lastSig = sig
						matched = true
						reattach = true
					}
				}
			}
		}
		if reattach {
			w.attachTargetFile()
		}
		if matched {
			stopTimer()
			timer = time.NewTimer(120 * time.Millisecond)
			timerCh = timer.C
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
	if w.fileFD >= 0 {
		_ = syscall.Close(w.fileFD)
		w.fileFD = -1
	}
	_ = syscall.Close(w.dirFD)
	_ = syscall.Close(w.kq)
}
