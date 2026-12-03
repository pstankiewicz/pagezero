package debugger

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"

	"pagezero/internal/vice/binmon"
)

// TextMonitor reads the CPU history from VICE's text monitor. Start VICE with
// the text monitor on a loopback port (vice.Config.TextMonitor) and pass its
// address to [NewTextMonitor]. See the comment at the top of history.go for
// how VICE behaves; the short version is that the connection must stay open
// (closing it lets the CPU run) and that nothing may be sent while the
// program runs.
type TextMonitor struct {
	addr string

	mu   sync.Mutex
	conn net.Conn
}

var _ HistorySource = (*TextMonitor)(nil)

// NewTextMonitor prepares a reader for the text monitor at addr (127.0.0.1
// only, like the binary monitor). It connects at the first read, which the
// caller makes while the program is stopped.
func NewTextMonitor(addr string) (*TextMonitor, error) {
	ap, err := binmon.CheckAddr(addr)
	if err != nil {
		return nil, err
	}
	return &TextMonitor{addr: ap.String()}, nil
}

// Close drops the connection. If the emulator still holds a stop that the
// binary monitor made, VICE lets the CPU run on.
func (m *TextMonitor) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.dropLocked()
}

func (m *TextMonitor) dropLocked() error {
	if m.conn == nil {
		return nil
	}
	err := m.conn.Close()
	m.conn = nil
	return err
}

const (
	historyTimeout = 4 * time.Second
	// A history of MaxHistory lines is about 80 KiB.
	historyReadMax = maxHistoryText + 4096
	stopwatchMax   = 1 << 16
)

// ReadHistory asks for the last n instructions. The program must be stopped.
// It reads the stopwatch first, which drops whatever VICE wrote unasked (the
// stop banner) and says where the CPU stood, then asks for the history, then
// reads the stopwatch again. The commands go one at a time: VICE's text
// monitor does not answer a second command that arrives in the same segment
// as the first.
func (m *TextMonitor) ReadHistory(ctx context.Context, n int) (HistoryText, error) {
	if n < 1 || n > MaxHistory {
		return HistoryText{}, fmt.Errorf("debugger: history length %d is not between 1 and %d", n, MaxHistory)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	deadline := time.Now().Add(historyTimeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if m.conn == nil {
		dctx, cancel := context.WithDeadline(ctx, deadline)
		var d net.Dialer
		conn, err := d.DialContext(dctx, "tcp4", m.addr)
		cancel()
		if err != nil {
			return HistoryText{}, err
		}
		m.conn = conn
	}
	res, err := m.exchange(ctx, deadline, n)
	if err != nil {
		// Out of step with the monitor, or it is gone: start over next time.
		_ = m.dropLocked()
		return HistoryText{}, err
	}
	return res, nil
}

func (m *TextMonitor) exchange(ctx context.Context, deadline time.Time, n int) (HistoryText, error) {
	conn := m.conn
	_ = conn.SetDeadline(deadline)
	defer func() { _ = conn.SetDeadline(time.Time{}) }()
	// A cancelled context ends the read at once.
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()

	before, err := stopwatchAt(conn)
	if err != nil {
		return HistoryText{}, err
	}
	if _, err := conn.Write([]byte("chis " + strconv.Itoa(n) + "\n")); err != nil {
		return HistoryText{}, err
	}
	text, err := readUntilPrompt(conn, historyReadMax)
	if err != nil {
		return HistoryText{}, err
	}
	after, err := stopwatchAt(conn)
	if err != nil {
		return HistoryText{}, err
	}
	return HistoryText{Text: text, Before: before, After: after}, nil
}

// stopwatchAt sends "stopwatch" and returns the cycles it reports. Whatever
// the monitor wrote before the answer (the stop banner) is dropped.
func stopwatchAt(conn net.Conn) (uint64, error) {
	if _, err := conn.Write([]byte("stopwatch\n")); err != nil {
		return 0, err
	}
	var ans []byte
	buf := make([]byte, 8192)
	for len(ans) <= stopwatchMax {
		k, err := conn.Read(buf)
		ans = append(ans, buf[:k]...)
		if bytes.Contains(ans, []byte("Stopwatch:")) && textAnswered(ans) {
			v, ok := parseStopwatch(ans)
			if !ok {
				return 0, fmt.Errorf("debugger: no stopwatch in the text monitor's answer %q", truncate(ans, 200))
			}
			return v, nil
		}
		if err != nil {
			return 0, err
		}
	}
	return 0, errors.New("debugger: the text monitor sent too much")
}

// readUntilPrompt reads the answer to a command: everything up to the
// monitor's next prompt, which it keeps (the parser skips prompts).
func readUntilPrompt(conn net.Conn, max int) ([]byte, error) {
	var ans []byte
	buf := make([]byte, 8192)
	for len(ans) <= max {
		k, err := conn.Read(buf)
		ans = append(ans, buf[:k]...)
		if textAnswered(ans) {
			return ans, nil
		}
		if err != nil {
			return nil, err
		}
	}
	return nil, fmt.Errorf("debugger: the text monitor sent more than %d bytes", max)
}
