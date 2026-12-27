package binmon

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// DefaultCallTimeout applies to a [Client.Call] whose context has no deadline.
	DefaultCallTimeout = 10 * time.Second

	// eventBuffer is how many informational events (checkpoint reports,
	// unknown types) may wait for the consumer; more are dropped.
	eventBuffer = 256
	// stateReserve is extra room kept for state events (stopped, resumed,
	// jam, registers), so a flood of checkpoint reports never pushes one out.
	stateReserve = 256
)

// ErrClosed is returned by calls on a connection that is gone, whether
// Close was called, VICE hung up, or VICE sent something undecodable.
var ErrClosed = errors.New("binmon: connection closed")

// Client is one connection to the binary monitor. It is safe for concurrent
// use. A reader goroutine decodes everything VICE sends: responses go to the
// call waiting for them, events to [Client.Events].
type Client struct {
	conn net.Conn

	wmu sync.Mutex // serialises writes

	mu      sync.Mutex
	pending map[uint32]*waiter
	nextID  uint32

	events  chan Message
	dropped atomic.Uint64

	done    chan struct{} // closed when the reader has stopped
	readErr error         // why; written before done is closed
}

// NewClient wraps an established connection and starts reading from it.
// The client owns conn from here on.
func NewClient(conn net.Conn) *Client {
	c := &Client{
		conn:    conn,
		pending: make(map[uint32]*waiter),
		events:  make(chan Message, eventBuffer+stateReserve),
		done:    make(chan struct{}),
	}
	go c.readLoop()
	return c
}

func (c *Client) readLoop() {
	// done closes before events: a consumer that sees Events end must find
	// Err already set.
	defer close(c.events)
	defer close(c.done)
	for {
		m, err := ReadMessage(c.conn)
		if err != nil {
			c.readErr = err
			_ = c.conn.Close() // a protocol error ends the session
			return
		}
		if !m.IsEvent() {
			c.deliver(m)
			// A response nobody waits for any more (the call timed out)
			// is dropped.
			continue
		}
		c.queueEvent(m)
	}
}

// isStateEvent reports whether an event changes or describes the CPU state:
// losing one would leave the consumer sure of a state VICE is not in.
func isStateEvent(m Message) bool {
	switch m.Type {
	case EvStopped, EvResumed, EvJam, EvRegisters:
		return true
	}
	return false
}

// queueEvent hands an event to the consumer without ever blocking the reader
// (a blocked reader would starve the consumer's own calls). Only the reader
// sends on c.events, so a length check followed by a send cannot block.
func (c *Client) queueEvent(m Message) {
	if !isStateEvent(m) {
		if len(c.events) >= eventBuffer {
			c.dropped.Add(1) // consumer is not keeping up
			return
		}
		c.events <- m
		return
	}
	if len(c.events) < cap(c.events) {
		c.events <- m
		return
	}
	c.compactEvents(m)
}

// compactEvents makes room for the state event m in a full queue. It takes
// back what is still queued (the consumer may take some meanwhile; it only
// ever gets the oldest, so the order holds), drops the informational events,
// and if state events alone still fill the queue it coalesces them: only the
// last resume and what follows it are kept. A consumer that thinks the CPU
// stopped sees that resume and then the final stop; one that thinks it runs
// ignores the resume. Either way it ends in the state VICE is in.
func (c *Client) compactEvents(m Message) {
	queued := make([]Message, 0, cap(c.events)+1)
take:
	for len(queued) < cap(c.events) {
		select {
		case q := <-c.events:
			queued = append(queued, q)
		default:
			break take
		}
	}
	queued = append(queued, m)
	kept := queued[:0]
	for _, q := range queued {
		if isStateEvent(q) {
			kept = append(kept, q)
		}
	}
	if len(kept) > cap(c.events) {
		last := -1
		for i, q := range kept {
			if q.Type == EvResumed {
				last = i
			}
		}
		if last > 0 {
			kept = kept[last:]
		}
	}
	if n := len(kept) - cap(c.events); n > 0 {
		kept = kept[n:] // no resume to start from: the newest win
	}
	c.dropped.Add(uint64(len(queued) - len(kept)))
	for _, q := range kept {
		c.events <- q
	}
}

// Events delivers unsolicited messages in order. The channel is closed when
// the connection ends. Memory stays bounded: when the consumer falls more
// than 256 messages behind, further checkpoint reports are dropped, while
// state events (stopped, resumed, jam, registers) still get in. If state
// events alone fill the queue they are coalesced so that the last state VICE
// reported always arrives. [Client.Dropped] counts what was discarded.
func (c *Client) Events() <-chan Message { return c.events }

// Dropped is the number of events discarded or coalesced because Events was
// not drained.
func (c *Client) Dropped() uint64 { return c.dropped.Load() }

// Done is closed when the connection has ended.
func (c *Client) Done() <-chan struct{} { return c.done }

// Err explains why the connection ended; nil while it is alive.
func (c *Client) Err() error {
	select {
	case <-c.done:
		return fmt.Errorf("%w: %w", ErrClosed, c.readErr)
	default:
		return nil
	}
}

// Close ends the connection and waits for the reader to stop.
func (c *Client) Close() error {
	err := c.conn.Close()
	<-c.done
	if errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

// waiter is a call waiting for its response. A single-response call has a
// channel of capacity one. A multi-response call (checkpoint list) collects
// every message up to and including the one for which final is true in msgs,
// which grows with the answer (guarded by Client.mu), and is woken through
// ready.
type waiter struct {
	ch    chan Message
	final func(Message) bool // nil: the first message is the last

	// multi-response calls only
	msgs     []Message
	ready    chan struct{} // capacity one: something was added or it ended
	ended    bool          // the last message came, or the series overflowed
	overflow bool
	bytes    int // summed body bytes of msgs
}

// maxMulti bounds the messages a multi-response call collects.
const maxMulti = 4096

// maxMultiBytes bounds the summed body bytes a multi-response call keeps. A
// real list is a few hundred bytes; this is far above that.
const maxMultiBytes = 64 << 20

func (c *Client) deliver(m Message) {
	c.mu.Lock()
	w, ok := c.pending[m.RequestID]
	if !ok {
		c.mu.Unlock()
		return
	}
	if w.final != nil {
		if len(w.msgs) >= maxMulti || w.bytes+len(m.Body) > maxMultiBytes {
			// Too many messages, or too many bytes, for a call that never
			// ends: give up on it.
			w.overflow = true
		} else {
			w.msgs = append(w.msgs, m)
			w.bytes += len(m.Body)
		}
		if w.overflow || w.final(m) || m.Error != ErrCodeOK {
			w.ended = true
			delete(c.pending, m.RequestID)
		}
		c.mu.Unlock()
		select {
		case w.ready <- struct{}{}:
		default: // a wake-up is pending already
		}
		return
	}
	delete(c.pending, m.RequestID)
	c.mu.Unlock()
	select {
	case w.ch <- m:
	default: // cannot happen: one response per call
	}
}

func (c *Client) allocID(w *waiter) (uint32, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	select {
	case <-c.done:
		return 0, c.Err()
	default:
	}
	c.nextID++
	if c.nextID == EventID || c.nextID == 0 {
		c.nextID = 1
	}
	c.pending[c.nextID] = w
	return c.nextID, nil
}

func (c *Client) forget(id uint32) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}

// CallMulti is like [Client.Call] for a command that VICE answers with a
// series of messages sharing the request id (checkpoint list). It returns
// all of them, ending with the first one for which final is true; a message
// with a non-zero error code ends the series and comes back as a
// *[CommandError]. At most 4096 messages are collected.
func (c *Client) CallMulti(ctx context.Context, cmd Command, body []byte, final func(Message) bool) ([]Message, error) {
	if final == nil {
		return nil, errors.New("binmon: CallMulti needs a final predicate")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, DefaultCallTimeout)
		defer cancel()
	}
	w := &waiter{final: final, ready: make(chan struct{}, 1)}
	id, err := c.allocID(w)
	if err != nil {
		return nil, err
	}
	frame, err := EncodeRequest(id, cmd, body)
	if err != nil {
		c.forget(id)
		return nil, err
	}
	if err := c.write(ctx, cmd, frame); err != nil {
		c.forget(id)
		return nil, err
	}
	// result reports whether the series ended, and how.
	result := func() (bool, []Message, error) {
		c.mu.Lock()
		defer c.mu.Unlock()
		switch {
		case !w.ended:
			return false, nil, nil
		case w.overflow:
			return true, nil, fmt.Errorf("binmon: command %#02x: more than %d responses or %d bytes", uint8(cmd), maxMulti, maxMultiBytes)
		}
		out, err := finishMulti(cmd, w.msgs)
		return true, out, err
	}
	for {
		select {
		case <-w.ready:
			if ok, out, err := result(); ok {
				return out, err
			}
		case <-c.done:
			// The end may have arrived just before the hang-up.
			if ok, out, err := result(); ok {
				return out, err
			}
			c.forget(id)
			return nil, c.Err()
		case <-ctx.Done():
			c.forget(id)
			return nil, fmt.Errorf("binmon: command %#02x: %w", uint8(cmd), ctx.Err())
		}
	}
}

func finishMulti(cmd Command, msgs []Message) ([]Message, error) {
	if n := len(msgs); n > 0 && msgs[n-1].Error != ErrCodeOK {
		return msgs, &CommandError{Command: cmd, Code: msgs[n-1].Error}
	}
	return msgs, nil
}

// Call sends one command and waits for its response. A response with a
// non-zero error code comes back as the Message together with a
// *[CommandError]. A context without a deadline gets [DefaultCallTimeout].
func (c *Client) Call(ctx context.Context, cmd Command, body []byte) (Message, error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, DefaultCallTimeout)
		defer cancel()
	}
	w := &waiter{ch: make(chan Message, 1)}
	id, err := c.allocID(w)
	if err != nil {
		return Message{}, err
	}
	ch := w.ch
	frame, err := EncodeRequest(id, cmd, body)
	if err != nil {
		c.forget(id)
		return Message{}, err
	}
	if err := c.write(ctx, cmd, frame); err != nil {
		c.forget(id)
		return Message{}, err
	}
	select {
	case m := <-ch:
		if m.Error != ErrCodeOK {
			return m, &CommandError{Command: cmd, Code: m.Error}
		}
		return m, nil
	case <-c.done:
		// The answer may have arrived just before the hang-up.
		select {
		case m := <-ch:
			if m.Error != ErrCodeOK {
				return m, &CommandError{Command: cmd, Code: m.Error}
			}
			return m, nil
		default:
		}
		return Message{}, c.Err()
	case <-ctx.Done():
		c.forget(id)
		return Message{}, fmt.Errorf("binmon: command %#02x: %w", uint8(cmd), ctx.Err())
	}
}

// write sends one frame. A call whose context has ended (or whose deadline
// passes before a byte went out) fails without touching the connection:
// nothing reached VICE, so the stream is intact. On a loaded machine a call
// can easily start after its deadline (it waited for a lock or the
// scheduler), and closing the connection then made the IDE take the monitor
// as lost and close VICE. Only a frame cut in the middle, or a real write
// error, gives up the connection.
func (c *Client) write(ctx context.Context, cmd Command, frame []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("binmon: command %#02x: %w", uint8(cmd), err)
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = c.conn.SetWriteDeadline(dl)
	} else {
		_ = c.conn.SetWriteDeadline(time.Time{})
	}
	n, err := c.conn.Write(frame)
	if err == nil {
		return nil
	}
	if n == 0 && errors.Is(err, os.ErrDeadlineExceeded) {
		cause := ctx.Err()
		if cause == nil {
			cause = context.DeadlineExceeded
		}
		return fmt.Errorf("binmon: command %#02x: %w", uint8(cmd), cause)
	}
	// A half-written frame corrupts the stream: give up the connection.
	_ = c.conn.Close()
	return fmt.Errorf("%w: write: %w", ErrClosed, err)
}

// Ping checks that VICE answers. Note that the monitor stops the emulated
// CPU while it handles commands; [Client.Resume] lets it run again.
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.Call(ctx, CmdPing, nil)
	return err
}

// Resume leaves the monitor so the emulation runs ("exit").
func (c *Client) Resume(ctx context.Context) error {
	_, err := c.Call(ctx, CmdExit, nil)
	return err
}

// Autostart makes VICE load and optionally run a file, given by a path on
// VICE's side of the file system.
func (c *Client) Autostart(ctx context.Context, path string, run bool) error {
	return c.AutostartEntry(ctx, path, run, 0)
}

// AutostartEntry is [Client.Autostart] for a disk image with the number of
// the file to start: VICE counts from 1, and 0 and 1 both mean the first file
// (VICE's autostart code takes the number as "the n-th directory entry", 0
// meaning no choice).
func (c *Client) AutostartEntry(ctx context.Context, path string, run bool, entry uint16) error {
	body, err := AutostartBody(path, run, entry)
	if err != nil {
		return err
	}
	_, err = c.Call(ctx, CmdAutostart, body)
	return err
}

// Quit asks VICE to exit. VICE may close the connection before or instead of
// answering; that counts as success.
func (c *Client) Quit(ctx context.Context) error {
	_, err := c.Call(ctx, CmdQuit, nil)
	if err != nil && (errors.Is(err, ErrClosed) || errors.Is(err, io.EOF)) {
		return nil
	}
	return err
}

// DialOptions tune [Dial].
type DialOptions struct {
	// Interval between attempts while nothing listens yet. Default 50 ms.
	Interval time.Duration
	// Abort, when closed, stops retrying (the emulator process died).
	Abort <-chan struct{}
}

// ErrNotLoopback is returned for any address other than 127.0.0.1:port.
var ErrNotLoopback = errors.New("binmon: address must be 127.0.0.1:port")

// CheckAddr accepts only an IPv4 loopback literal with a numeric port.
func CheckAddr(addr string) (netip.AddrPort, error) {
	ap, err := netip.ParseAddrPort(addr)
	if err != nil || ap.Addr() != netip.AddrFrom4([4]byte{127, 0, 0, 1}) || ap.Port() == 0 {
		return netip.AddrPort{}, fmt.Errorf("%w: %q", ErrNotLoopback, addr)
	}
	return ap, nil
}

// Dial connects to a monitor at addr (127.0.0.1:port only), retrying while
// connection attempts are refused, until ctx ends or opt.Abort is closed.
func Dial(ctx context.Context, addr string, opt DialOptions) (*Client, error) {
	ap, err := CheckAddr(addr)
	if err != nil {
		return nil, err
	}
	if opt.Interval <= 0 {
		opt.Interval = 50 * time.Millisecond
	}
	var d net.Dialer
	var last error
	for {
		conn, err := d.DialContext(ctx, "tcp4", ap.String())
		if err == nil {
			return NewClient(conn), nil
		}
		last = err
		timer := time.NewTimer(opt.Interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, fmt.Errorf("binmon: connecting to %s: %w (last error: %v)", ap, ctx.Err(), last)
		case <-opt.Abort:
			timer.Stop()
			return nil, fmt.Errorf("binmon: connecting to %s: emulator exited (last error: %v)", ap, last)
		case <-timer.C:
		}
	}
}
