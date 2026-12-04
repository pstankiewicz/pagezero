package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// Limits of a Client.
const (
	// DefaultTimeout is how long Call waits for an answer when the context
	// has no deadline of its own.
	DefaultTimeout = 10 * time.Second
	// maxPending bounds the requests waiting for an answer.
	maxPending = 256
	// outQueue is how many messages can wait for the writer.
	outQueue = 256
)

// Errors of a Client.
var (
	// ErrClosed is returned once the connection is gone.
	ErrClosed = errors.New("lsp: connection closed")
	// ErrTimeout is returned when the server did not answer in time.
	ErrTimeout = errors.New("lsp: the server did not answer in time")
	// ErrBusy is returned when the server does not read what is sent to it.
	ErrBusy = errors.New("lsp: the server does not read its input")
)

// Handler receives what the server sends on its own. Its methods run on the
// reading goroutine, so they must return quickly and must not call Call.
type Handler interface {
	// Notification is called for a notification from the server.
	Notification(method string, params json.RawMessage)
	// Request is called for a request from the server. The result is
	// marshalled into the response; a non-nil error becomes an error
	// response (a *ResponseError keeps its code).
	Request(method string, params json.RawMessage) (any, error)
}

// Client talks JSON-RPC to one server over a connection. It is safe for use
// from several goroutines. When the connection fails for any reason (EOF, a
// malformed frame, an invalid message) the client closes it, fails every
// waiting call and reports the reason through Err; it never panics outward.
type Client struct {
	conn io.ReadWriteCloser
	h    Handler

	nextID atomic.Int64
	out    chan []byte

	mu      sync.Mutex
	pending map[int64]chan *Message

	done     chan struct{}
	closeErr error // set before done is closed
	once     sync.Once
}

// NewClient starts the reading and writing goroutines on conn. The client
// owns conn and closes it on failure or Close.
func NewClient(conn io.ReadWriteCloser, h Handler) *Client {
	c := &Client{
		conn: conn, h: h,
		out:     make(chan []byte, outQueue),
		pending: map[int64]chan *Message{},
		done:    make(chan struct{}),
	}
	go c.readLoop()
	go c.writeLoop()
	return c
}

// Done is closed when the connection has failed or was closed.
func (c *Client) Done() <-chan struct{} { return c.done }

// Err returns why the connection ended; nil while it is open.
func (c *Client) Err() error {
	select {
	case <-c.done:
		return c.closeErr
	default:
		return nil
	}
}

// Close drops the connection. Calls waiting for an answer fail.
func (c *Client) Close() { c.fail(ErrClosed) }

func (c *Client) fail(err error) {
	c.once.Do(func() {
		c.closeErr = err
		close(c.done)
		c.conn.Close()
		c.mu.Lock()
		for id, ch := range c.pending {
			close(ch)
			delete(c.pending, id)
		}
		c.mu.Unlock()
	})
}

func (c *Client) readLoop() {
	defer func() {
		if r := recover(); r != nil {
			c.fail(fmt.Errorf("lsp: internal error while reading: %v", r))
		}
	}()
	r := bufio.NewReaderSize(c.conn, readerSize)
	for {
		body, err := ReadFrame(r)
		if err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF // a server must not hang up by itself
			}
			c.fail(err)
			return
		}
		m, err := ParseMessage(body)
		if err != nil {
			c.fail(err)
			return
		}
		c.dispatch(m)
	}
}

func (c *Client) dispatch(m *Message) {
	switch m.Kind() {
	case KindResponse:
		id, err := strconv.ParseInt(string(m.ID), 10, 64)
		if err != nil {
			return // an id we never sent
		}
		c.mu.Lock()
		ch, ok := c.pending[id]
		delete(c.pending, id)
		c.mu.Unlock()
		if ok {
			ch <- m // buffered: never blocks
		}
	case KindNotification:
		if c.h != nil {
			c.safe(func() { c.h.Notification(m.Method, m.Params) })
		}
	case KindRequest:
		var res any
		var herr error = &ResponseError{Code: CodeMethodNotFound, Message: "method not supported: " + m.Method}
		if c.h != nil {
			c.safe(func() { res, herr = c.h.Request(m.Method, m.Params) })
		}
		resp := map[string]any{"jsonrpc": "2.0", "id": m.ID}
		if herr != nil {
			re := &ResponseError{Code: CodeInternal, Message: herr.Error()}
			if e, ok := herr.(*ResponseError); ok {
				re = e
			}
			resp["error"] = re
		} else {
			resp["result"] = res
		}
		if body, err := json.Marshal(resp); err == nil {
			c.enqueue(body)
		}
	}
}

// safe runs f; a panic in a handler is turned into a failed connection rather
// than a crash of the IDE.
func (c *Client) safe(f func()) {
	defer func() {
		if r := recover(); r != nil {
			c.fail(fmt.Errorf("lsp: internal error in a handler: %v", r))
		}
	}()
	f()
}

func (c *Client) writeLoop() {
	for {
		select {
		case body := <-c.out:
			if err := WriteFrame(c.conn, body); err != nil {
				c.fail(err)
				return
			}
		case <-c.done:
			return
		}
	}
}

func (c *Client) enqueue(body []byte) error {
	if len(body) > MaxMessage {
		return ErrTooLarge
	}
	select {
	case <-c.done:
		return ErrClosed
	default:
	}
	select {
	case c.out <- body:
		return nil
	default:
		return ErrBusy
	}
}

// Notify sends a notification. It never waits for the server.
func (c *Client) Notify(method string, params any) error {
	body, err := json.Marshal(struct {
		JSONRPC string `json:"jsonrpc"`
		Method  string `json:"method"`
		Params  any    `json:"params,omitempty"`
	}{"2.0", method, params})
	if err != nil {
		return err
	}
	return c.enqueue(body)
}

// Call sends a request and waits for the answer, which is decoded into out
// (when out is not nil). It stops waiting when ctx ends, or after
// DefaultTimeout when ctx has no deadline; the request is then cancelled
// with $/cancelRequest.
func (c *Client) Call(ctx context.Context, method string, params, out any) error {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, DefaultTimeout)
		defer cancel()
	}
	id := c.nextID.Add(1)
	ch := make(chan *Message, 1)
	c.mu.Lock()
	select {
	case <-c.done:
		c.mu.Unlock()
		return ErrClosed
	default:
	}
	if len(c.pending) >= maxPending {
		c.mu.Unlock()
		return ErrBusy
	}
	c.pending[id] = ch
	c.mu.Unlock()
	forget := func() {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
	}
	body, err := json.Marshal(struct {
		JSONRPC string `json:"jsonrpc"`
		ID      int64  `json:"id"`
		Method  string `json:"method"`
		Params  any    `json:"params,omitempty"`
	}{"2.0", id, method, params})
	if err == nil {
		err = c.enqueue(body)
	}
	if err != nil {
		forget()
		return err
	}
	select {
	case m, ok := <-ch:
		if !ok {
			return ErrClosed
		}
		if m.Error != nil {
			return m.Error
		}
		if out != nil && len(m.Result) > 0 && string(m.Result) != "null" {
			if err := json.Unmarshal(m.Result, out); err != nil {
				return fmt.Errorf("lsp: bad result of %s: %w", method, err)
			}
		}
		return nil
	case <-ctx.Done():
		forget()
		_ = c.Notify("$/cancelRequest", map[string]int64{"id": id})
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return ErrTimeout
		}
		return ctx.Err()
	case <-c.done:
		forget()
		return ErrClosed
	}
}
