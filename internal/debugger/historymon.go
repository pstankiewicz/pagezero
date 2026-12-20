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

// TextMonitor reads the CPU history and the cycle counter from VICE's text
// monitor; it implements [HistorySource] and [Clock]. Start VICE with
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

var (
	_ HistorySource = (*TextMonitor)(nil)
	_ Clock         = (*TextMonitor)(nil)
)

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
	err := hangUp(m.conn)
	m.conn = nil
	return err
}

// hangUp ends a text monitor connection so that VICE 3.10 notices. VICE
// learns that a client went away only by reading the connection. When one
// of its writes to the client fails first (the stop banner, the
// disassembly after a step, the prompt it writes on entering the monitor),
// it leaves the monitor without reading this connection or the binary
// monitor's, and enters it again at the next frame, and the next: the binary
// monitor is never served again, not even its quit. A plain close lets that
// happen whenever VICE writes after it (a stop under way, as right after a
// step) or when text was still unread (the close then resets the
// connection). So only the sending side is closed: VICE reads the end of
// the input, closes the connection and lets the CPU run (what it always does
// when the client leaves), and what it wrote up to then is read and
// dropped. The wait is bounded; a VICE that is gone ends it at once.
func hangUp(conn net.Conn) error {
	if hc, ok := conn.(interface{ CloseWrite() error }); ok && hc.CloseWrite() == nil {
		_ = conn.SetDeadline(time.Now().Add(hangUpTimeout))
		buf := make([]byte, 4096)
		for n := 0; n < hangUpMax; {
			k, err := conn.Read(buf)
			n += k
			if err != nil {
				break // io.EOF: VICE has closed its side
			}
		}
	}
	return conn.Close()
}

const (
	historyTimeout = 4 * time.Second
	// A history of MaxHistory lines is about 80 KiB.
	historyReadMax = maxHistoryText + 4096
	stopwatchMax   = 1 << 16
	// staleMax bounds the unasked text dropped before an answer.
	staleMax = 64 << 20
	// hangUpTimeout and hangUpMax bound the wait for VICE to close its side
	// of a text monitor connection and what is read meanwhile.
	hangUpTimeout = 2 * time.Second
	hangUpMax     = 1 << 20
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
	var res HistoryText
	err := m.with(ctx, func(conn net.Conn) error {
		before, err := stopwatchAt(conn)
		if err != nil {
			return err
		}
		if _, err := conn.Write([]byte("chis " + strconv.Itoa(n) + "\n")); err != nil {
			return err
		}
		text, err := readUntilPrompt(conn, historyReadMax)
		if err != nil {
			return err
		}
		after, err := stopwatchAt(conn)
		if err != nil {
			return err
		}
		res = HistoryText{Text: text, Before: before, After: after}
		return nil
	})
	return res, err
}

// ReadClock reads the stopwatch twice in a row. The program must be stopped;
// the CPU did not run when the two readings are equal. The first command
// also drops the stop banner VICE wrote unasked.
func (m *TextMonitor) ReadClock(ctx context.Context) (ClockReading, error) {
	var r ClockReading
	err := m.with(ctx, func(conn net.Conn) error {
		var err error
		if r.Before, err = stopwatchAt(conn); err != nil {
			return err
		}
		r.After, err = stopwatchAt(conn)
		return err
	})
	return r, err
}

// ResetClock zeroes the stopwatch ("stopwatch reset") and returns what it
// reads afterwards. The program must be stopped.
func (m *TextMonitor) ResetClock(ctx context.Context) (uint64, error) {
	var v uint64
	err := m.with(ctx, func(conn net.Conn) error {
		if _, err := stopwatchAt(conn); err != nil { // sync: drops the banner
			return err
		}
		if _, err := conn.Write([]byte("stopwatch reset\n")); err != nil {
			return err
		}
		if _, err := readUntilPrompt(conn, stopwatchMax); err != nil {
			return err
		}
		var err error
		v, err = stopwatchAt(conn)
		return err
	})
	return v, err
}

// with runs f on the one connection, opening it first when there is none.
// Everything that talks to the monitor goes through here, so the commands of
// concurrent callers never interleave. A failure drops the connection (it may
// be out of step with the monitor); the next call opens a new one, which the
// caller makes while the program is stopped.
func (m *TextMonitor) with(ctx context.Context, f func(conn net.Conn) error) error {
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
			return err
		}
		m.conn = conn
	}
	if err := m.run(ctx, deadline, f); err != nil {
		_ = m.dropLocked()
		return err
	}
	return nil
}

func (m *TextMonitor) run(ctx context.Context, deadline time.Time, f func(conn net.Conn) error) error {
	conn := m.conn
	_ = conn.SetDeadline(deadline)
	defer func() { _ = conn.SetDeadline(time.Time{}) }()
	// A cancelled context ends the read at once.
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	defer stop()
	return f(conn)
}

// stopwatchAt sends "stopwatch" and returns the cycles it reports. Whatever
// the monitor wrote before the answer (the stop banner) is dropped.
func stopwatchAt(conn net.Conn) (uint64, error) {
	if _, err := conn.Write([]byte("stopwatch\n")); err != nil {
		return 0, err
	}
	var ans []byte
	buf := make([]byte, 8192)
	// What came before the answer is dropped as it is read, keeping a tail
	// that can hold the start of the answer: VICE writes a line for every
	// checkpoint hit, and a drive that catches up with the computer while
	// the monitor is open (see drive.go) can pass one thousands of times.
	// Each byte is searched for the marker once: scanned is where the last
	// search ended, less what could hold the start of a marker cut by a read.
	marker := []byte("Stopwatch:")
	at, scanned := -1, 0
	for total := 0; total <= staleMax; {
		k, err := conn.Read(buf)
		total += k
		ans = append(ans, buf[:k]...)
		if at < 0 {
			from := max(scanned-len(marker)+1, 0)
			if j := bytes.Index(ans[from:], marker); j >= 0 {
				at = from + j
			}
			scanned = len(ans)
		}
		if at < 0 && len(ans) > stopwatchMax {
			ans = append(ans[:0], ans[len(ans)-64:]...)
			scanned = len(ans)
		} else if at >= 0 && len(ans)-at > stopwatchMax {
			break
		}
		if at >= 0 && textAnswered(ans) {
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
