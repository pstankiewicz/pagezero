package binmon

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strconv"
	"testing"
	"time"
)

// response builds a frame as VICE sends it.
func response(typ, errCode uint8, id uint32, body []byte) []byte {
	b := make([]byte, responseHeaderLen+len(body))
	b[0], b[1] = stx, APIVersion
	binary.LittleEndian.PutUint32(b[2:], uint32(len(body)))
	b[6], b[7] = typ, errCode
	binary.LittleEndian.PutUint32(b[8:], id)
	copy(b[responseHeaderLen:], body)
	return b
}

type request struct {
	id   uint32
	cmd  Command
	body []byte
}

// readRequest decodes one request (the server side of the protocol).
func readRequest(r io.Reader) (request, error) {
	var h [requestHeaderLen]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return request{}, err
	}
	n := binary.LittleEndian.Uint32(h[2:6])
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return request{}, err
	}
	return request{id: binary.LittleEndian.Uint32(h[6:10]), cmd: Command(h[10]), body: body}, nil
}

// fakeServer listens on 127.0.0.1 and hands the first connection to handler.
func fakeServer(t *testing.T, handler func(net.Conn)) string {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		handler(conn)
	}()
	return ln.Addr().String()
}

func ctxTimeout(t *testing.T, d time.Duration) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	t.Cleanup(cancel)
	return ctx
}

func dial(t *testing.T, addr string) *Client {
	t.Helper()
	c, err := Dial(ctxTimeout(t, 5*time.Second), addr, DialOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// echoServer answers every request with an empty success response.
func echoServer(conn net.Conn) {
	for {
		req, err := readRequest(conn)
		if err != nil {
			return
		}
		if _, err := conn.Write(response(uint8(req.cmd), 0, req.id, nil)); err != nil {
			return
		}
	}
}

func TestPingResumeAndEvents(t *testing.T) {
	addr := fakeServer(t, func(conn net.Conn) {
		for {
			req, err := readRequest(conn)
			if err != nil {
				return
			}
			if req.cmd == CmdExit {
				// An event goes out before the answer, as VICE does.
				conn.Write(response(EvResumed, 0, EventID, []byte{0x0D, 0x08}))
			}
			conn.Write(response(uint8(req.cmd), 0, req.id, nil))
		}
	})
	c := dial(t, addr)
	ctx := ctxTimeout(t, 5*time.Second)
	if err := c.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case ev := <-c.Events():
		pc, err := ParseStop(ev.Body)
		if ev.Type != EvResumed || err != nil || pc != 0x080D {
			t.Fatalf("event %+v, pc %#x, %v", ev, pc, err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no event")
	}
}

func TestRequestEncodingOnTheWire(t *testing.T) {
	got := make(chan request, 1)
	addr := fakeServer(t, func(conn net.Conn) {
		req, err := readRequest(conn)
		if err != nil {
			return
		}
		got <- req
		conn.Write(response(uint8(req.cmd), 0, req.id, nil))
	})
	c := dial(t, addr)
	if err := c.Autostart(ctxTimeout(t, 5*time.Second), `C:\My Games\a.prg`, true); err != nil {
		t.Fatal(err)
	}
	req := <-got
	if req.cmd != CmdAutostart || req.id == 0 || req.id == EventID {
		t.Fatalf("%+v", req)
	}
	if string(req.body[4:]) != `C:\My Games\a.prg` || req.body[0] != 1 || req.body[3] != byte(len(req.body)-4) {
		t.Fatalf("body %q", req.body)
	}
}

func TestOutOfOrderResponses(t *testing.T) {
	addr := fakeServer(t, func(conn net.Conn) {
		a, err1 := readRequest(conn)
		b, err2 := readRequest(conn)
		if err1 != nil || err2 != nil {
			return
		}
		conn.Write(response(uint8(b.cmd), 0, b.id, []byte("second")))
		conn.Write(response(uint8(a.cmd), 0, a.id, []byte("first")))
	})
	c := dial(t, addr)
	ctx := ctxTimeout(t, 5*time.Second)
	res := make(chan string, 2)
	for _, cmd := range []Command{CmdPing, CmdBanksAvailable} {
		go func() {
			m, err := c.Call(ctx, cmd, nil)
			if err != nil {
				res <- err.Error()
				return
			}
			res <- string(m.Body)
		}()
		time.Sleep(50 * time.Millisecond) // keep the order of the requests
	}
	seen := map[string]bool{<-res: true, <-res: true}
	if !seen["first"] || !seen["second"] {
		t.Fatalf("got %v", seen)
	}
}

func TestCommandError(t *testing.T) {
	addr := fakeServer(t, func(conn net.Conn) {
		req, err := readRequest(conn)
		if err != nil {
			return
		}
		conn.Write(response(uint8(req.cmd), ErrCodeInvalidParameter, req.id, nil))
	})
	c := dial(t, addr)
	err := c.Ping(ctxTimeout(t, 5*time.Second))
	var ce *CommandError
	if !errors.As(err, &ce) || ce.Code != ErrCodeInvalidParameter || ce.Command != CmdPing {
		t.Fatalf("got %v", err)
	}
}

func TestCallTimeout(t *testing.T) {
	release := make(chan struct{})
	addr := fakeServer(t, func(conn net.Conn) {
		readRequest(conn) // never answers
		<-release
	})
	t.Cleanup(func() { close(release) })
	c := dial(t, addr)
	start := time.Now()
	err := c.Ping(ctxTimeout(t, 100*time.Millisecond))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("took too long")
	}
	if c.Err() != nil {
		t.Fatal("a timed-out call must not kill the connection")
	}
}

func TestLateResponseAfterTimeoutIsDropped(t *testing.T) {
	proceed := make(chan struct{})
	addr := fakeServer(t, func(conn net.Conn) {
		first, err := readRequest(conn)
		if err != nil {
			return
		}
		<-proceed
		conn.Write(response(uint8(first.cmd), 0, first.id, nil)) // late
		echoServer(conn)
	})
	c := dial(t, addr)
	if err := c.Ping(ctxTimeout(t, 50*time.Millisecond)); err == nil {
		t.Fatal("expected a timeout")
	}
	close(proceed)
	if err := c.Ping(ctxTimeout(t, 5*time.Second)); err != nil {
		t.Fatal(err)
	}
}

func TestPartialWrites(t *testing.T) {
	addr := fakeServer(t, func(conn net.Conn) {
		req, err := readRequest(conn)
		if err != nil {
			return
		}
		frame := response(uint8(req.cmd), 0, req.id, []byte("slow body"))
		for i := range frame {
			conn.Write(frame[i : i+1])
			time.Sleep(time.Millisecond)
		}
	})
	c := dial(t, addr)
	m, err := c.Call(ctxTimeout(t, 5*time.Second), CmdPing, nil)
	if err != nil || string(m.Body) != "slow body" {
		t.Fatalf("%q, %v", m.Body, err)
	}
}

func TestGarbageClosesConnection(t *testing.T) {
	for name, garbage := range map[string][]byte{
		"not a frame":       []byte("HTTP/1.1 400 Bad Request\r\n\r\n"),
		"huge length":       {0x02, 0x02, 0xFF, 0xFF, 0xFF, 0x7F, 0x81, 0, 1, 0, 0, 0},
		"wrong api version": {0x02, 0x07, 0, 0, 0, 0, 0x81, 0, 1, 0, 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			addr := fakeServer(t, func(conn net.Conn) {
				readRequest(conn)
				conn.Write(garbage)
				time.Sleep(2 * time.Second) // stay connected: the client must hang up itself
			})
			c := dial(t, addr)
			err := c.Ping(ctxTimeout(t, 5*time.Second))
			if !errors.Is(err, ErrClosed) {
				t.Fatalf("got %v", err)
			}
			// Later calls fail at once.
			if err := c.Ping(ctxTimeout(t, time.Second)); !errors.Is(err, ErrClosed) {
				t.Fatalf("second call: %v", err)
			}
			if _, open := <-c.Events(); open {
				t.Fatal("events channel still open")
			}
		})
	}
}

func TestDisconnectMidResponse(t *testing.T) {
	addr := fakeServer(t, func(conn net.Conn) {
		req, err := readRequest(conn)
		if err != nil {
			return
		}
		conn.Write(response(uint8(req.cmd), 0, req.id, []byte("0123456789"))[:15])
	})
	c := dial(t, addr)
	err := c.Ping(ctxTimeout(t, 5*time.Second))
	if !errors.Is(err, ErrClosed) || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("got %v", err)
	}
}

func TestDisconnectWakesWaiters(t *testing.T) {
	addr := fakeServer(t, func(conn net.Conn) {
		readRequest(conn)
		// close without answering
	})
	c := dial(t, addr)
	if err := c.Ping(ctxTimeout(t, 5*time.Second)); !errors.Is(err, ErrClosed) {
		t.Fatalf("got %v", err)
	}
}

func TestQuitTreatsHangUpAsSuccess(t *testing.T) {
	addr := fakeServer(t, func(conn net.Conn) {
		readRequest(conn)
		// VICE exits without answering.
	})
	c := dial(t, addr)
	if err := c.Quit(ctxTimeout(t, 5*time.Second)); err != nil {
		t.Fatal(err)
	}
}

func TestEventOverflowDropsInsteadOfBlocking(t *testing.T) {
	const n = eventBuffer + 50
	addr := fakeServer(t, func(conn net.Conn) {
		req, err := readRequest(conn)
		if err != nil {
			return
		}
		for range n {
			conn.Write(response(EvCheckpointInfo, 0, EventID, nil))
		}
		conn.Write(response(uint8(req.cmd), 0, req.id, nil))
		time.Sleep(time.Second)
	})
	c := dial(t, addr)
	if err := c.Ping(ctxTimeout(t, 5*time.Second)); err != nil {
		t.Fatal(err) // the response must get through although nobody reads events
	}
	if c.Dropped() != 50 {
		t.Fatalf("dropped %d", c.Dropped())
	}
}

// floodThenPing makes a fake VICE send frames while nobody reads events,
// then answer one ping; it returns the client once the ping came back, so
// every frame sent before it has been queued or dropped.
func floodThenPing(t *testing.T, frames [][]byte) *Client {
	t.Helper()
	addr := fakeServer(t, func(conn net.Conn) {
		req, err := readRequest(conn)
		if err != nil {
			return
		}
		for _, f := range frames {
			conn.Write(f)
		}
		conn.Write(response(uint8(req.cmd), 0, req.id, nil))
		readRequest(conn) // hold the connection until the client closes
	})
	c := dial(t, addr)
	if err := c.Ping(ctxTimeout(t, 5*time.Second)); err != nil {
		t.Fatal(err)
	}
	return c
}

// queued takes everything the client has queued, without waiting.
func queued(c *Client) []Message {
	var out []Message
	for {
		select {
		case m := <-c.Events():
			out = append(out, m)
		default:
			return out
		}
	}
}

func lastState(msgs []Message) (Message, bool) {
	for i := len(msgs) - 1; i >= 0; i-- {
		if isStateEvent(msgs[i]) {
			return msgs[i], true
		}
	}
	return Message{}, false
}

func TestEventFloodKeepsStateEvents(t *testing.T) {
	// A drive passing a checkpoint thousands of times while the consumer is
	// busy, then the CPU stops: the stop must arrive.
	var frames [][]byte
	for range 3 * eventBuffer {
		frames = append(frames, response(EvCheckpointInfo, 0, EventID, nil))
	}
	frames = append(frames,
		response(EvResumed, 0, EventID, []byte{0x00, 0x10}),
		response(EvRegisters, 0, EventID, []byte{0, 0}),
		response(EvStopped, 0, EventID, []byte{0x34, 0x12}))
	c := floodThenPing(t, frames)
	got := queued(c)
	if len(got) != eventBuffer+3 {
		t.Fatalf("queued %d, want %d", len(got), eventBuffer+3)
	}
	tail := got[len(got)-3:]
	if tail[0].Type != EvResumed || tail[1].Type != EvRegisters || tail[2].Type != EvStopped {
		t.Fatalf("tail %#02x %#02x %#02x", tail[0].Type, tail[1].Type, tail[2].Type)
	}
	if d := c.Dropped(); d != 2*eventBuffer {
		t.Fatalf("dropped %d, want %d", d, 2*eventBuffer)
	}
}

func TestEventFloodCoalescesStateEvents(t *testing.T) {
	// Far more stops and resumes than the queue holds, mixed with checkpoint
	// reports: memory stays bounded, the order of what is kept holds and the
	// last state reported arrives last.
	for _, final := range []uint8{EvStopped, EvResumed} {
		var frames [][]byte
		for i := range 2000 {
			frames = append(frames, response(EvCheckpointInfo, 0, EventID, nil))
			typ := EvStopped
			if i%2 == 1 {
				typ = EvResumed
			}
			frames = append(frames, response(typ, 0, EventID, []byte{byte(i), byte(i >> 8)}))
		}
		frames = append(frames, response(final, 0, EventID, []byte{0xFF, 0xFF}))
		c := floodThenPing(t, frames)
		got := queued(c)
		if len(got) > eventBuffer+stateReserve {
			t.Fatalf("final %#02x: queued %d, more than the cap", final, len(got))
		}
		last, ok := lastState(got)
		if !ok || last.Type != final || last.Body[0] != 0xFF || last.Body[1] != 0xFF {
			t.Fatalf("final %#02x: last state %#02x % x", final, last.Type, last.Body)
		}
		prev := -1
		for _, m := range got {
			if m.Type == EvCheckpointInfo {
				continue
			}
			n := int(m.Body[0]) | int(m.Body[1])<<8
			if n <= prev {
				t.Fatalf("final %#02x: order broken at %d after %d", final, n, prev)
			}
			prev = n
		}
		if c.Dropped() == 0 {
			t.Fatalf("final %#02x: nothing counted as dropped", final)
		}
		c.Close()
	}
}

func TestResponseIDsSkipEventID(t *testing.T) {
	c := &Client{pending: map[uint32]*waiter{}, done: make(chan struct{})}
	c.nextID = EventID - 1
	id, err := c.allocID(&waiter{})
	if err != nil || id == EventID || id == 0 {
		t.Fatalf("id %#x, %v", id, err)
	}
	id, _ = c.allocID(&waiter{})
	if id == EventID || id == 0 {
		t.Fatalf("id %#x", id)
	}
}

func TestCloseWhileCallPending(t *testing.T) {
	release := make(chan struct{})
	addr := fakeServer(t, func(conn net.Conn) {
		readRequest(conn)
		<-release
	})
	t.Cleanup(func() { close(release) })
	c := dial(t, addr)
	errc := make(chan error, 1)
	go func() { errc <- c.Ping(ctxTimeout(t, 5*time.Second)) }()
	time.Sleep(50 * time.Millisecond)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-errc; !errors.Is(err, ErrClosed) {
		t.Fatalf("got %v", err)
	}
}

func TestDialRetriesUntilListening(t *testing.T) {
	// Reserve a port, release it, and start listening on it a little later.
	probe, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := probe.Addr().String()
	probe.Close()
	go func() {
		time.Sleep(300 * time.Millisecond)
		ln, err := net.Listen("tcp4", addr)
		if err != nil {
			return
		}
		defer ln.Close()
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		echoServer(conn)
	}()
	c, err := Dial(ctxTimeout(t, 10*time.Second), addr, DialOptions{Interval: 20 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Ping(ctxTimeout(t, 5*time.Second)); err != nil {
		t.Fatal(err)
	}
}

func TestDialGivesUpOnContext(t *testing.T) {
	probe, _ := net.Listen("tcp4", "127.0.0.1:0")
	addr := probe.Addr().String()
	probe.Close()
	_, err := Dial(ctxTimeout(t, 200*time.Millisecond), addr, DialOptions{Interval: 10 * time.Millisecond})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
}

func TestDialAbort(t *testing.T) {
	probe, _ := net.Listen("tcp4", "127.0.0.1:0")
	addr := probe.Addr().String()
	probe.Close()
	abort := make(chan struct{})
	time.AfterFunc(100*time.Millisecond, func() { close(abort) })
	start := time.Now()
	_, err := Dial(ctxTimeout(t, 10*time.Second), addr, DialOptions{Interval: 10 * time.Millisecond, Abort: abort})
	if err == nil || time.Since(start) > 5*time.Second {
		t.Fatalf("got %v after %v", err, time.Since(start))
	}
}

func TestCheckAddr(t *testing.T) {
	for _, ok := range []string{"127.0.0.1:6502"} {
		if _, err := CheckAddr(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{
		"", "127.0.0.1", "127.0.0.1:0", "127.0.0.1:99999", "0.0.0.0:6502", "192.168.1.5:6502",
		"localhost:6502", "[::1]:6502", "example.com:80", "127.0.0.2:6502", ":6502",
		"127.0.0.1:" + strconv.Itoa(1<<20),
	} {
		if _, err := CheckAddr(bad); !errors.Is(err, ErrNotLoopback) {
			t.Errorf("%q accepted (%v)", bad, err)
		}
	}
	if _, err := Dial(context.Background(), "10.0.0.1:6502", DialOptions{}); !errors.Is(err, ErrNotLoopback) {
		t.Errorf("Dial to a remote address: %v", err)
	}
}

// A consumer that sees Events end must already find the reason in Err.
func TestErrIsSetWhenEventsClose(t *testing.T) {
	addr := fakeServer(t, func(conn net.Conn) {})
	c := dial(t, addr)
	for range c.Events() {
	}
	if err := c.Err(); !errors.Is(err, ErrClosed) {
		t.Fatalf("got %v", err)
	}
}

func TestAutostartEntryOnTheWire(t *testing.T) {
	got := make(chan request, 1)
	addr := fakeServer(t, func(conn net.Conn) {
		req, err := readRequest(conn)
		if err != nil {
			return
		}
		got <- req
		conn.Write(response(uint8(req.cmd), 0, req.id, nil))
	})
	c := dial(t, addr)
	if err := c.AutostartEntry(ctxTimeout(t, 5*time.Second), "g.d64", true, 0x0203); err != nil {
		t.Fatal(err)
	}
	req := <-got
	if req.cmd != CmdAutostart || string(req.body[4:]) != "g.d64" || req.body[0] != 1 || req.body[1] != 0x03 || req.body[2] != 0x02 {
		t.Fatalf("body %q", req.body)
	}
}
