//go:build linux

package transcript

import (
	"bytes"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// dirFileWatcher watches a single filename inside a directory using Linux inotify
// with a 120ms debounce, zero third-party dependencies, and negligible RAM.
type dirFileWatcher struct {
	fd      int
	wd      int
	target  []byte
	onEvent func()

	mu     sync.Mutex
	closed bool
	stopCh chan struct{}
	doneCh chan struct{}
}

func newDirFileWatcher(dir, filename string, onEvent func()) (*dirFileWatcher, error) {
	fd, err := syscall.InotifyInit1(syscall.IN_NONBLOCK | syscall.IN_CLOEXEC)
	if err != nil {
		return nil, err
	}
	mask := uint32(syscall.IN_MODIFY | syscall.IN_CLOSE_WRITE | syscall.IN_MOVED_TO | syscall.IN_CREATE)
	wd, err := syscall.InotifyAddWatch(fd, dir, mask)
	if err != nil {
		_ = syscall.Close(fd)
		return nil, err
	}
	w := &dirFileWatcher{
		fd:      fd,
		wd:      wd,
		target:  []byte(filename),
		onEvent: onEvent,
		stopCh:  make(chan struct{}),
		doneCh:  make(chan struct{}),
	}
	go w.loop()
	return w, nil
}

func (w *dirFileWatcher) loop() {
	defer close(w.doneCh)
	var buf [4096]byte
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

	// Use epoll so we block with 0% CPU until either inotify fires or Close() is called.
	epfd, err := syscall.EpollCreate1(syscall.EPOLL_CLOEXEC)
	if err != nil {
		return
	}
	defer syscall.Close(epfd)

	ev := syscall.EpollEvent{
		Events: syscall.EPOLLIN,
		Fd:     int32(w.fd),
	}
	if err := syscall.EpollCtl(epfd, syscall.EPOLL_CTL_ADD, w.fd, &ev); err != nil {
		return
	}

	var events [4]syscall.EpollEvent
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

		// Wait up to 250ms (or 50ms when debounce timer is pending) so Close() wakes promptly.
		waitMs := 250
		if timer != nil {
			waitMs = 40
		}
		n, err := syscall.EpollWait(epfd, events[:], waitMs)
		if err != nil {
			if err == syscall.EINTR {
				continue
			}
			return
		}
		if n == 0 {
			continue
		}

		matched := false
		for {
			nr, rerr := syscall.Read(w.fd, buf[:])
			if nr <= 0 || rerr != nil {
				break
			}
			off := 0
			for off+syscall.SizeofInotifyEvent <= nr {
				raw := (*syscall.InotifyEvent)(unsafe.Pointer(&buf[off]))
				nameLen := int(raw.Len)
				off += syscall.SizeofInotifyEvent
				if nameLen > 0 && off+nameLen <= nr {
					name := bytes.TrimRight(buf[off:off+nameLen], "\x00")
					if len(w.target) == 0 || bytes.Equal(name, w.target) {
						matched = true
					}
				} else if nameLen == 0 {
					matched = true
				}
				off += nameLen
			}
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
	_, _ = syscall.InotifyRmWatch(w.fd, uint32(w.wd))
	_ = syscall.Close(w.fd)
}
