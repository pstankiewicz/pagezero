package vice

import (
	"strings"
	"sync"
)

const tailSize = 8 << 10

// tail keeps the last few KiB written to it: the emulator's stdout and
// stderr, for error messages. Memory use is bounded whatever VICE prints.
type tail struct {
	mu  sync.Mutex
	buf []byte

	bindFailed bool          // a line says that a port could not be bound
	sig        chan struct{} // closed once bindFailed is set; see BindFailed
}

// bindMarkers are what VICE (and the operating system) print when the
// monitor port is taken: "vice_network_server(): bind() failed: Address
// already in use" and "monitor_binary_activate(): could not initialize
// listening socket" (VICE 3.10), the Windows wording of the same error.
var bindMarkers = []string{
	"bind() failed",
	"listening socket",
	"address already in use",
	"only one usage of each socket address",
}

func hasBindMarker(b []byte) bool {
	s := strings.ToLower(string(b))
	for _, m := range bindMarkers {
		if strings.Contains(s, m) {
			return true
		}
	}
	return false
}

// BindFailed returns a channel that is closed when the output says that a
// port could not be bound: the monitor port is not VICE's.
func (t *tail) BindFailed() <-chan struct{} {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.sig == nil {
		t.sig = make(chan struct{})
		if t.bindFailed {
			close(t.sig)
		}
	}
	return t.sig
}

// SawBindFailure reports whether the output said so already.
func (t *tail) SawBindFailure() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.bindFailed
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := len(p)
	switch {
	case len(p) >= tailSize:
		p = p[len(p)-tailSize:]
		t.buf = append(t.buf[:0], p...)
	default:
		if over := len(t.buf) + len(p) - tailSize; over > 0 {
			t.buf = append(t.buf[:0], t.buf[over:]...)
		}
		t.buf = append(t.buf, p...)
	}
	if !t.bindFailed && hasBindMarker(t.buf) {
		t.bindFailed = true
		if t.sig != nil {
			close(t.sig)
		}
	}
	return n, nil
}

// String returns the text with Windows line ends turned into \n.
func (t *tail) String() string {
	t.mu.Lock()
	s := string(t.buf)
	t.mu.Unlock()
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}
