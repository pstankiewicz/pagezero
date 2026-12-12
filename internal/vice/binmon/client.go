package binmon

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// DefaultCallTimeout applies to a [Client.Call] whose context has no deadline.
	DefaultCallTimeout = 10 * time.Second

	eventBuffer = 256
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
		events:  make(chan Message, eventBuffer),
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
		select {
		case c.events <- m:
		default:
			c.dropped.Add(1) // consumer is not keeping up
		}
	}
}

// Events delivers unsolicited messages in order. The channel is closed when
// the connection ends. If the consumer falls more than 256 messages behind,
// further events are dropped (see [Client.Dropped]) instead of growing memory.
func (c *Client) Events() <-chan Message { return c.events }

// Dropped is the number of events discarded because Events was not drained.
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
// channel of capacity one; a multi-response call (checkpoint list) gets every
// message up to and including the one for which final is true.
type waiter struct {
	ch    chan Message
	final func(Message) bool // nil: the first message is the last
}

// maxMulti bounds the messages a multi-response call collects.
const maxMulti = 4096

func (c *Client) deliver(m Message) {
	c.mu.Lock()
	w, ok := c.pending[m.RequestID]
	if !ok {
		c.mu.Unlock()
		return
	}
	last := w.final == nil || w.final(m) || m.Error != ErrCodeOK
	if last {
		delete(c.pending, m.RequestID)
	}
	c.mu.Unlock()
	select {
	case w.ch <- m:
	default:
		// Too many messages for a call that never ends: give up on it.
		c.mu.Lock()
		delete(c.pending, m.RequestID)
		c.mu.Unlock()
		close(w.ch)
		return
	}
	if last && w.final != nil {
		close(w.ch)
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
	w := &waiter{ch: make(chan Message, maxMulti), final: final}
	id, err := c.allocID(w)
	if err != nil {
		return nil, err
	}
	frame, err := EncodeRequest(id, cmd, body)
	if err != nil {
		c.forget(id)
		return nil, err
	}
	if err := c.write(ctx, frame); err != nil {
		c.forget(id)
		return nil, err
	}
	var out []Message
	for {
		select {
		case m, ok := <-w.ch:
			if !ok {
				if len(out) > 0 && (final(out[len(out)-1]) || out[len(out)-1].Error != ErrCodeOK) {
					return finishMulti(cmd, out)
				}
				return nil, fmt.Errorf("binmon: command %#02x: more than %d responses", uint8(cmd), maxMulti)
			}
			out = append(out, m)
		case <-c.done:
			// Drain what arrived before the hang-up.
			for {
				select {
				case m, ok := <-w.ch:
					if !ok {
						return finishMulti(cmd, out)
					}
					out = append(out, m)
				default:
					return nil, c.Err()
				}
			}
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
	if err := c.write(ctx, frame); err != nil {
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

func (c *Client) write(ctx context.Context, frame []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if dl, ok := ctx.Deadline(); ok {
		_ = c.conn.SetWriteDeadline(dl)
	}
	if _, err := c.conn.Write(frame); err != nil {
		// A half-written frame corrupts the stream: give up the connection.
		_ = c.conn.Close()
		return fmt.Errorf("%w: write: %w", ErrClosed, err)
	}
	return nil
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
