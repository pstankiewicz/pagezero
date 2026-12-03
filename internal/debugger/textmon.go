package debugger

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"

	"pagezero/internal/vice/binmon"
)

// The binary monitor reports the raster position but no running cycle
// counter. VICE's text monitor (-remotemonitor) has one, the stopwatch, and
// answers it while the binary monitor holds the CPU. TextClock reads it.
// Start VICE with "-remotemonitor -remotemonitoraddress ip4://127.0.0.1:PORT"
// (through Config.ExtraArgs) and pass the address to [NewTextClock]. Ported
// from the C64 Studio plugin's textmon.py (MIT; see THIRD_PARTY_NOTICES.md).

const (
	textMaxAnswer = 64 * 1024
	textTimeout   = 2 * time.Second
)

// TextClock implements [Clock] over VICE's text monitor.
type TextClock struct {
	addr string

	mu   sync.Mutex
	conn net.Conn
}

// NewTextClock prepares a clock for the text monitor at addr (127.0.0.1:port
// only). It connects on first use.
func NewTextClock(addr string) (*TextClock, error) {
	ap, err := binmon.CheckAddr(addr)
	if err != nil {
		return nil, err
	}
	return &TextClock{addr: ap.String()}, nil
}

// Close drops the connection.
func (t *TextClock) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.conn == nil {
		return nil
	}
	err := t.conn.Close()
	t.conn = nil
	return err
}

// Cycles reads the stopwatch: CPU cycles since VICE started or the stopwatch
// was last reset.
func (t *TextClock) Cycles(ctx context.Context) (uint64, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.conn == nil {
		var d net.Dialer
		dctx, cancel := context.WithTimeout(ctx, textTimeout)
		conn, err := d.DialContext(dctx, "tcp4", t.addr)
		cancel()
		if err != nil {
			return 0, err
		}
		t.conn = conn
		// The greeting ends in a prompt too; take it before asking.
		var greet []byte
		buf := make([]byte, 4096)
		_ = conn.SetReadDeadline(time.Now().Add(time.Second))
		for len(greet) < textMaxAnswer && !textAnswered(greet) {
			n, err := conn.Read(buf)
			greet = append(greet, buf[:n]...)
			if err != nil {
				break
			}
		}
	}
	n, err := stopwatch(ctx, t.conn)
	if err != nil {
		_ = t.conn.Close() // out of step with the monitor: start over next time
		t.conn = nil
	}
	return n, err
}

func stopwatch(ctx context.Context, conn net.Conn) (uint64, error) {
	deadline := time.Now().Add(textTimeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	// Whatever VICE wrote since the last command (checkpoint messages and
	// prompts) is not the answer.
	buf := make([]byte, 4096)
	for i := 0; i < 64; i++ {
		_ = conn.SetReadDeadline(time.Now().Add(time.Millisecond))
		if n, err := conn.Read(buf); n == 0 || err != nil {
			break
		}
	}
	_ = conn.SetWriteDeadline(deadline)
	if _, err := conn.Write([]byte("stopwatch\n")); err != nil {
		return 0, err
	}
	var ans []byte
	_ = conn.SetReadDeadline(deadline)
	for len(ans) < textMaxAnswer {
		n, err := conn.Read(buf)
		ans = append(ans, buf[:n]...)
		if textAnswered(ans) && bytes.Contains(ans, []byte("Stopwatch:")) {
			break
		}
		if err != nil {
			return 0, err
		}
	}
	v, ok := parseStopwatch(ans)
	if !ok {
		return 0, fmt.Errorf("debugger: no stopwatch in the text monitor's answer %q", truncate(ans, 200))
	}
	return v, nil
}

// textAnswered reports whether b ends with the monitor's prompt "(C:$xxxx) ".
func textAnswered(b []byte) bool {
	b = bytes.TrimRight(b, " \t\r\n")
	if len(b) == 0 || b[len(b)-1] != ')' {
		return false
	}
	tail := b
	if len(tail) > 10 {
		tail = tail[len(tail)-10:]
	}
	return bytes.Contains(tail, []byte("(C:$"))
}

// parseStopwatch finds the last "Stopwatch:" in the text and the number after
// it (at most 20 digits, which must fit a uint64).
func parseStopwatch(b []byte) (uint64, bool) {
	i := bytes.LastIndex(b, []byte("Stopwatch:"))
	if i < 0 {
		return 0, false
	}
	b = bytes.TrimLeft(b[i+len("Stopwatch:"):], " \t")
	n := 0
	for n < len(b) && n < 20 && b[n] >= '0' && b[n] <= '9' {
		n++
	}
	if n == 0 {
		return 0, false
	}
	v, err := strconv.ParseUint(string(b[:n]), 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func truncate(b []byte, n int) []byte {
	if len(b) > n {
		return b[:n]
	}
	return b
}
