package xmega65

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"time"
)

// The client of Xemu's uartmon, the text protocol of the MEGA65's serial
// monitor (targets/mega65/uart_monitor.c of Xemu; docs/mega65-debug.md has
// the commands and replies PageZero uses). In short:
//
//   - a command is one line ended by LF; Xemu echoes it, adds CRLF, runs it,
//     prints its output and ends the reply with a line holding only "." (a
//     CR alone or a CRLF pair split over two reads would be taken as an
//     extra, empty command, which single-steps a paused CPU: PageZero sends
//     LF only);
//   - Xemu reads the next command only once the whole reply is sent, and
//     whatever followed the end of line in the same read is dropped: one
//     command at a time;
//   - a breakpoint hit prints a register dump with no command and no ".";
//     it can come at any time between replies, and inside the reply of a
//     trace step.

// Caps on what is read from Xemu.
const (
	maxLine       = 512 // longer lines are cut (Xemu's longest is ~200)
	maxReplyLines = 64  // the "M" command prints 16 lines
	maxCommand    = 200 // the longest command PageZero sends
)

// ErrClosed is returned once the connection to the monitor has ended.
var ErrClosed = errors.New("xmega65: the monitor connection is closed")

// ErrTimeout is returned when the monitor did not answer in time. The
// connection is closed then: the late reply could not be told from the
// next one.
var ErrTimeout = errors.New("xmega65: the monitor did not answer")

// Hit is a register dump Xemu printed by itself: a breakpoint was reached
// (Regs are those before the instruction at the breakpoint ran).
type Hit struct{ Regs Regs }

// Monitor is a connection to xmega65's uartmon. Commands are serialised;
// it is safe for concurrent use.
type Monitor struct {
	conn    net.Conn
	cmdMu   sync.Mutex // one command in flight
	mu      sync.Mutex
	pending *call
	dump    dumpState
	hit     *Hit // the last hit not taken yet
	hits    chan Hit
	done    chan struct{}
	err     error
	closeMu sync.Once
}

type call struct {
	echo     string
	seenEcho bool
	lines    []string
	over     bool // more lines than maxReplyLines came
	ok       bool // the "." line came
	done     chan struct{}
}

// dumpState follows a register dump outside a reply.
type dumpState struct {
	header bool // the header line came; the values line is next
}

// NewMonitor starts the client on a connection.
func NewMonitor(conn net.Conn) *Monitor {
	m := &Monitor{conn: conn, hits: make(chan Hit, 16), done: make(chan struct{})}
	go m.read()
	return m
}

// DialMonitor connects to the monitor of a starting xmega65, trying again
// until it listens, ctx ends or exited is closed (the emulator ended).
func DialMonitor(ctx context.Context, t Transport, exited <-chan struct{}) (*Monitor, error) {
	var last error
	for {
		conn, err := t.Dial()
		if err == nil {
			m := NewMonitor(conn)
			if err := m.verify(ctx); err != nil {
				m.Close()
				return nil, err
			}
			return m, nil
		}
		last = err
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("xmega65: connecting to the monitor: %w (%v)", ctx.Err(), last)
		case <-exited:
			return nil, errors.New("xmega65: the emulator ended before its monitor answered")
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// verifyTimeout bounds the first answer of a monitor that accepted the
// connection.
var verifyTimeout = 5 * time.Second

// ErrNotXemu says the program behind the monitor port does not answer like
// Xemu's monitor: another process may have taken the port between the probe
// that picked it and the start of the emulator.
var ErrNotXemu = errors.New("xmega65: the monitor port does not answer like Xemu's monitor (another program may use it)")

// verify sends the read-only register command and checks that the answer is
// Xemu's register dump, so false memory and registers from a program that
// took the port are never shown as the emulator's.
func (m *Monitor) verify(ctx context.Context) error {
	vctx, cancel := context.WithTimeout(ctx, verifyTimeout)
	defer cancel()
	lines, err := m.Command(vctx, "r")
	if err == nil {
		_, err = lastRegs(lines)
	}
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: %v", ErrNotXemu, err)
	}
	return nil
}

// Hits delivers the breakpoint hits. It is never closed; watch Done.
func (m *Monitor) Hits() <-chan Hit { return m.hits }

// TakeHit returns the last hit that came and forgets it. The hit is
// recorded before the line after it is read, so after any reply it is
// known whether a hit came before.
func (m *Monitor) TakeHit() (Hit, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.hit == nil {
		return Hit{}, false
	}
	h := *m.hit
	m.hit = nil
	return h, true
}

// HasHit reports whether a hit is waiting.
func (m *Monitor) HasHit() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.hit != nil
}

// Done is closed when the connection has ended.
func (m *Monitor) Done() <-chan struct{} { return m.done }

// Err is why the connection ended (nil while it is open).
func (m *Monitor) Err() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.err
}

// Close ends the connection.
func (m *Monitor) Close() error {
	m.fail(ErrClosed)
	return nil
}

func (m *Monitor) fail(err error) {
	m.closeMu.Do(func() {
		m.mu.Lock()
		m.err = err
		p := m.pending
		m.pending = nil
		m.mu.Unlock()
		_ = m.conn.Close()
		close(m.done)
		if p != nil {
			close(p.done)
		}
	})
}

// Command sends one command and returns the lines of its reply (without the
// echo and the "." line). A reply that reports a syntax error is an error.
func (m *Monitor) Command(ctx context.Context, cmd string) ([]string, error) {
	if len(cmd) == 0 || len(cmd) > maxCommand || strings.ContainsAny(cmd, "\r\n") {
		return nil, fmt.Errorf("xmega65: bad command %.20q", cmd)
	}
	m.cmdMu.Lock()
	defer m.cmdMu.Unlock()
	c := &call{echo: cmd, done: make(chan struct{})}
	m.mu.Lock()
	if m.err != nil {
		m.mu.Unlock()
		return nil, m.err
	}
	m.pending = c
	m.mu.Unlock()
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(5 * time.Second)
	}
	_ = m.conn.SetWriteDeadline(deadline)
	if _, err := io.WriteString(m.conn, cmd+"\n"); err != nil {
		m.fail(fmt.Errorf("xmega65: writing to the monitor: %w", err))
		return nil, m.Err()
	}
	t := time.NewTimer(time.Until(deadline))
	defer t.Stop()
	select {
	case <-c.done:
	case <-ctx.Done():
		m.fail(ErrTimeout)
		return nil, ctx.Err()
	case <-t.C:
		m.fail(ErrTimeout)
		return nil, ErrTimeout
	}
	m.mu.Lock()
	err, ok := m.err, c.ok
	m.mu.Unlock()
	if !ok {
		if err == nil {
			err = ErrClosed
		}
		return nil, err
	}
	if c.over {
		return nil, errors.New("xmega65: the monitor's reply is too long")
	}
	if err := replyError(c.lines); err != nil {
		return c.lines, err
	}
	return c.lines, nil
}

// read is the reader goroutine: it splits what Xemu sends into lines and
// hands them to the call in flight or to the hit parser.
func (m *Monitor) read() {
	br := bufio.NewReaderSize(m.conn, 4096)
	for {
		line, err := readLine(br)
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = ErrClosed
			}
			m.fail(err)
			return
		}
		m.line(line)
	}
}

// line routes one line.
func (m *Monitor) line(line string) {
	m.mu.Lock()
	p := m.pending
	switch {
	case p != nil && p.seenEcho:
		if line == "." {
			p.ok = true
			m.pending = nil
			m.mu.Unlock()
			close(p.done)
			return
		}
		if len(p.lines) < maxReplyLines {
			p.lines = append(p.lines, line)
		} else {
			p.over = true
		}
		m.mu.Unlock()
		return
	case p != nil && line == p.echo:
		p.seenEcho = true
		m.mu.Unlock()
		return
	}
	hit, ok := m.dumpLine(line)
	if ok {
		h := hit
		m.hit = &h
	}
	m.mu.Unlock()
	if ok {
		select {
		case m.hits <- hit:
		default: // nobody reads fast enough: the session asks for the registers anyway
		}
	}
}

// dumpLine follows a register dump outside a reply; ok when one is complete.
func (m *Monitor) dumpLine(line string) (Hit, bool) {
	if strings.HasPrefix(line, regHeader) {
		m.dump.header = true
		return Hit{}, false
	}
	if !m.dump.header {
		return Hit{}, false
	}
	m.dump.header = false
	r, err := ParseRegLine(line)
	if err != nil {
		return Hit{}, false
	}
	return Hit{Regs: r}, true
}

// readLine reads one line ended by LF, drops CR, cuts it at maxLine bytes
// and replaces anything that is not printable ASCII.
func readLine(br *bufio.Reader) (string, error) {
	var b []byte
	for {
		frag, err := br.ReadSlice('\n')
		if len(b)+len(frag) <= maxLine+1 {
			b = append(b, frag...)
		} else if len(b) < maxLine+1 {
			b = append(b, frag[:maxLine+1-len(b)]...)
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			return "", err
		}
		break
	}
	out := make([]byte, 0, len(b))
	for _, c := range b {
		switch {
		case c == '\n' || c == '\r':
		case c < 32 || c > 126:
			out = append(out, '?')
		default:
			out = append(out, c)
		}
		if len(out) >= maxLine {
			break
		}
	}
	return string(out), nil
}
