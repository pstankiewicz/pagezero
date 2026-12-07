package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// peer is the hand-driven server side of a Client connection.
type peer struct {
	t *testing.T
	r *bufio.Reader // what the client sent
	w io.WriteCloser
}

type pipeConn struct {
	io.Reader
	io.Writer
	closers []io.Closer
}

func (p pipeConn) Close() error {
	for _, c := range p.closers {
		c.Close()
	}
	return nil
}

func newPair(t *testing.T, h Handler) (*Client, *peer) {
	t.Helper()
	cr, sw := io.Pipe() // the server writes, the client reads
	sr, cw := io.Pipe() // the client writes, the server reads
	c := NewClient(pipeConn{Reader: cr, Writer: cw, closers: []io.Closer{cr, cw}}, h)
	t.Cleanup(func() { c.Close(); sw.Close(); sr.Close() })
	return c, &peer{t: t, r: NewReader(sr), w: sw}
}

func (p *peer) send(v string) {
	p.t.Helper()
	if err := WriteFrame(p.w, []byte(v)); err != nil {
		p.t.Fatal(err)
	}
}

func (p *peer) recv() *Message {
	p.t.Helper()
	body, err := ReadFrame(p.r)
	if err != nil {
		p.t.Fatal(err)
	}
	m, err := ParseMessage(body)
	if err != nil {
		p.t.Fatal(err)
	}
	return m
}

type recorder struct {
	mu      sync.Mutex
	notes   []string
	panicOn string
}

func (r *recorder) Notification(method string, params json.RawMessage) {
	if method == r.panicOn {
		panic("handler bug")
	}
	r.mu.Lock()
	r.notes = append(r.notes, method)
	r.mu.Unlock()
}

func (r *recorder) Request(method string, params json.RawMessage) (any, error) {
	if method == "ok" {
		return map[string]int{"n": 1}, nil
	}
	return nil, &ResponseError{Code: CodeMethodNotFound, Message: "nope"}
}

func TestClientCall(t *testing.T) {
	c, p := newPair(t, &recorder{})
	go func() {
		m := p.recv()
		p.send(`{"jsonrpc":"2.0","id":` + string(m.ID) + `,"result":{"v":"żółw"}}`)
		m = p.recv()
		p.send(`{"jsonrpc":"2.0","id":` + string(m.ID) + `,"error":{"code":-32000,"message":"bad thing"}}`)
	}()
	var out struct{ V string }
	if err := c.Call(context.Background(), "a", map[string]int{"x": 1}, &out); err != nil || out.V != "żółw" {
		t.Fatalf("got %+v, %v", out, err)
	}
	err := c.Call(context.Background(), "b", nil, nil)
	var re *ResponseError
	if !errors.As(err, &re) || re.Code != -32000 {
		t.Fatalf("got %v", err)
	}
}

func TestClientTimeoutCancels(t *testing.T) {
	c, p := newPair(t, &recorder{})
	got := make(chan string, 4)
	go func() {
		for {
			body, err := ReadFrame(p.r)
			if err != nil {
				return
			}
			m, _ := ParseMessage(body)
			if m != nil {
				got <- m.Method
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := c.Call(ctx, "slow", nil, nil); !errors.Is(err, ErrTimeout) {
		t.Fatalf("got %v", err)
	}
	if m := <-got; m != "slow" {
		t.Fatalf("first message %q", m)
	}
	select {
	case m := <-got:
		if m != "$/cancelRequest" {
			t.Fatalf("second message %q", m)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no cancel sent")
	}
	// A late answer to the forgotten request is ignored.
	p.send(`{"jsonrpc":"2.0","id":1,"result":1}`)
	if c.Err() != nil {
		t.Fatalf("client failed: %v", c.Err())
	}
}

func TestClientServerRequestsAndNotifications(t *testing.T) {
	rec := &recorder{}
	c, p := newPair(t, rec)
	p.send(`{"jsonrpc":"2.0","method":"hello","params":{}}`)
	p.send(`{"jsonrpc":"2.0","id":"s-1","method":"ok"}`)
	m := p.recv()
	if string(m.ID) != `"s-1"` || !strings.Contains(string(m.Result), `"n":1`) {
		t.Fatalf("reply %+v", m)
	}
	p.send(`{"jsonrpc":"2.0","id":7,"method":"unknown"}`)
	m = p.recv()
	if string(m.ID) != "7" || m.Error == nil || m.Error.Code != CodeMethodNotFound {
		t.Fatalf("reply %+v", m)
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if len(rec.notes) != 1 || rec.notes[0] != "hello" {
		t.Fatalf("notes %v", rec.notes)
	}
	if c.Err() != nil {
		t.Fatal(c.Err())
	}
}

func TestClientBadInputFailsConnection(t *testing.T) {
	bad := map[string]string{
		"garbled header": "Content-Length: nope\r\n\r\n",
		"oversized":      "Content-Length: 999999999\r\n\r\n",
		"not json":       "Content-Length: 3\r\n\r\nabc",
		"not a message":  "Content-Length: 2\r\n\r\n{}",
		"deep":           frame(`{"jsonrpc":"2.0","method":"m","params":` + strings.Repeat("[", 100) + strings.Repeat("]", 100) + `}`),
	}
	for name, in := range bad {
		c, p := newPair(t, &recorder{})
		errc := make(chan error, 1)
		go func() { errc <- c.Call(context.Background(), "x", nil, nil) }()
		p.recv()
		go p.w.Write([]byte(in))
		select {
		case err := <-errc:
			if !errors.Is(err, ErrClosed) {
				t.Errorf("%s: call returned %v", name, err)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("%s: call still waiting", name)
		}
		select {
		case <-c.Done():
		case <-time.After(time.Second):
			t.Fatalf("%s: client still open", name)
		}
		if c.Err() == nil {
			t.Errorf("%s: no error recorded", name)
		}
		if err := c.Notify("n", nil); !errors.Is(err, ErrClosed) {
			t.Errorf("%s: Notify after failure: %v", name, err)
		}
	}
}

func TestClientServerHangsUp(t *testing.T) {
	c, p := newPair(t, &recorder{})
	errc := make(chan error, 1)
	go func() { errc <- c.Call(context.Background(), "x", nil, nil) }()
	p.recv()
	p.w.Close()
	if err := <-errc; !errors.Is(err, ErrClosed) {
		t.Fatalf("got %v", err)
	}
	if !errors.Is(c.Err(), io.ErrUnexpectedEOF) {
		t.Fatalf("err = %v", c.Err())
	}
}

func TestClientHandlerPanicIsContained(t *testing.T) {
	c, p := newPair(t, &recorder{panicOn: "boom"})
	p.send(`{"jsonrpc":"2.0","method":"boom"}`)
	select {
	case <-c.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("client did not fail")
	}
	if c.Err() == nil || !strings.Contains(c.Err().Error(), "handler") {
		t.Fatalf("err = %v", c.Err())
	}
}

func TestClientFlood(t *testing.T) {
	// A peer that never reads: the queue fills and Notify says so instead
	// of blocking.
	cr, _ := io.Pipe()
	sr, cw := io.Pipe()
	_ = sr
	c := NewClient(pipeConn{Reader: cr, Writer: cw, closers: []io.Closer{cr, cw}}, nil)
	defer c.Close()
	var err error
	for range 2000 {
		if err = c.Notify("n", map[string]string{"k": "v"}); err != nil {
			break
		}
	}
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("got %v", err)
	}
}
