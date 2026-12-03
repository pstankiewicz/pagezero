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
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := len(p)
	if len(p) >= tailSize {
		p = p[len(p)-tailSize:]
		t.buf = append(t.buf[:0], p...)
		return n, nil
	}
	if over := len(t.buf) + len(p) - tailSize; over > 0 {
		t.buf = append(t.buf[:0], t.buf[over:]...)
	}
	t.buf = append(t.buf, p...)
	return n, nil
}

// String returns the text with Windows line ends turned into \n.
func (t *tail) String() string {
	t.mu.Lock()
	s := string(t.buf)
	t.mu.Unlock()
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}
