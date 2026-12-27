// Package mcp is PageZero's Model Context Protocol server: pagezero mcp
// lets an AI agent read a project, build it, run its 6502 tests, run it in
// the emulator and look at the debugger, over standard input and output.
//
// The protocol is JSON-RPC 2.0, one message per line (the MCP stdio
// transport), written by hand: the server needs only initialize, ping,
// tools/list and tools/call. There is no network listener. Every input is
// capped and parsed defensively; the project files an agent may touch are
// the project's own, checked by the same path rules as the rest of PageZero,
// and everything except project_info needs a trusted folder.
//
// Standard output carries the protocol and nothing else; messages for the
// person who started the server go to standard error.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"pagezero/internal/buildinfo"
)

// Protocol versions the server speaks, newest first. A client that asks for
// another one is told the first.
var protocolVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

// Limits.
const (
	// MaxMessage is the longest message (one line) the server reads.
	MaxMessage = 1 << 20
	// maxPending is how many tool calls may be in progress at once.
	maxPending = 8
	// drainGrace is how long a wait for the emulator goes on after the input
	// ended; drainCap bounds the answers of all calls in progress.
	drainGrace = 2 * time.Second
	drainCap   = 10 * time.Second
)

// JSON-RPC error codes.
const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternal       = -32603
	codeNotInitialized = -32002
	codeBusy           = -32000
)

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
	// Result and Error are only there to recognise a response from the
	// client, which the server ignores.
	Result json.RawMessage `json:"result"`
	Error  json.RawMessage `json:"error"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// transport writes messages, one per line, from any goroutine.
type transport struct {
	mu sync.Mutex
	w  io.Writer
}

func (t *transport) send(v any) {
	b, err := marshal(v)
	if err != nil {
		b = []byte(`{"jsonrpc":"2.0","id":null,"error":{"code":-32603,"message":"internal error"}}`)
	}
	b = append(b, '\n')
	t.mu.Lock()
	defer t.mu.Unlock()
	_, _ = t.w.Write(b) // a closed pipe ends the server through its input
}

func (t *transport) result(id json.RawMessage, v any) {
	b, err := marshal(v)
	if err != nil {
		t.fail(id, codeInternal, "internal error")
		return
	}
	t.send(rpcResponse{JSONRPC: "2.0", ID: id, Result: b})
}

func (t *transport) fail(id json.RawMessage, code int, msg string) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	t.send(rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: msg}})
}

// readLine reads one line of at most max bytes (without the line break). A
// longer line is read to its end and dropped: big is set. At the end of the
// input it returns what is left and io.EOF.
func readLine(r *bufio.Reader, max int) (line []byte, big bool, err error) {
	for {
		chunk, e := r.ReadSlice('\n')
		if !big {
			n := len(line) + len(chunk)
			if len(chunk) > 0 && chunk[len(chunk)-1] == '\n' {
				n-- // the line break is not part of the line
			}
			if n > max {
				big, line = true, nil
			} else {
				line = append(line, chunk...)
			}
		}
		if errors.Is(e, bufio.ErrBufferFull) {
			continue
		}
		if e != nil {
			err = e
		}
		break
	}
	if big {
		return nil, true, err
	}
	return bytes.TrimRight(line, "\r\n"), false, err
}

// Server is one MCP session over a pair of streams.
type Server struct {
	cfg Config
	out transport

	initialized atomic.Bool
	pending     atomic.Int32
	sem         chan struct{} // one tool at a time (control tools excepted)
	intr        atomic.Uint64 // bumped by stop and pause: long waits end early
	drain       chan struct{} // closed shortly after the input ended
	lastCall    atomic.Int64  // unix nanoseconds of the last tool call start or end

	cmu      sync.Mutex
	cancels  map[string]context.CancelFunc // by request ID
	wg       sync.WaitGroup
	runState // the emulator session (debug.go)
}

// NewServer makes a server that writes to out.
func NewServer(cfg Config, out io.Writer) *Server {
	s := &Server{cfg: cfg.withDefaults(), out: transport{w: out}, sem: make(chan struct{}, 1), cancels: map[string]context.CancelFunc{}}
	s.wake = make(chan struct{}, 1)
	s.drain = make(chan struct{})
	return s
}

// Close ends the emulator the server started, if any. Serve calls it when
// it returns.
func (s *Server) Close() { s.shutdownRun() }

// cancelWait is how long Serve waits for the calls to end after the cancel.
var cancelWait = 2 * time.Second

// Serve reads messages from in until it ends or ctx is cancelled, answers
// them, ends the emulator and returns. The end of the input is the normal way
// to end a session.
func (s *Server) Serve(ctx context.Context, in io.Reader) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type item struct {
		line []byte
		big  bool
		err  error
	}
	lines := make(chan item)
	go s.watchIdle(ctx)
	go func() {
		r := bufio.NewReaderSize(in, 64<<10)
		for {
			line, big, err := readLine(r, MaxMessage)
			select {
			case lines <- item{line, big, err}:
			case <-ctx.Done():
				return
			}
			if err != nil {
				return
			}
		}
	}()
	defer func() {
		// The input ended: the calls in progress still answer. Waits for
		// the emulator end after a short grace, and everything is cut after
		// drainCap.
		timer := time.AfterFunc(drainGrace, func() { close(s.drain) })
		done := make(chan struct{})
		go func() { s.wg.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(drainCap):
		case <-ctx.Done():
		}
		timer.Stop()
		cancel() // ends the calls still in progress
		// A call stuck in a system call may not see the cancel; do not
		// wait for it for good.
		stuck := make(chan struct{})
		go func() { s.wg.Wait(); close(stuck) }()
		select {
		case <-stuck:
		case <-time.After(cancelWait):
		}
		s.Close()
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case it := <-lines:
			switch {
			case it.big:
				s.out.fail(nil, codeInvalidRequest, fmt.Sprintf("message is longer than %d bytes", MaxMessage))
			case len(bytes.TrimSpace(it.line)) > 0:
				s.handle(ctx, it.line)
			}
			if it.err != nil {
				if errors.Is(it.err, io.EOF) {
					return nil
				}
				return it.err
			}
		}
	}
}

// handle answers one message.
func (s *Server) handle(ctx context.Context, line []byte) {
	trimmed := bytes.TrimSpace(line)
	if trimmed[0] == '[' {
		s.out.fail(nil, codeInvalidRequest, "batches are not supported")
		return
	}
	var req rpcRequest
	if err := json.Unmarshal(trimmed, &req); err != nil {
		s.out.fail(nil, codeParse, "parse error: the message is not a JSON object")
		return
	}
	isRequest := len(req.ID) > 0
	if isRequest && (string(req.ID) == "null" || (req.ID[0] != '"' && !isNumber(req.ID))) {
		s.out.fail(nil, codeInvalidRequest, "the id must be a string or a number")
		return
	}
	if req.Method == "" {
		if len(req.Result) > 0 || len(req.Error) > 0 {
			return // a response of the client: the server asks for nothing
		}
		if isRequest {
			s.out.fail(req.ID, codeInvalidRequest, "no method")
		}
		return
	}
	if req.JSONRPC != "2.0" {
		if isRequest {
			s.out.fail(req.ID, codeInvalidRequest, `"jsonrpc" must be "2.0"`)
		}
		return
	}
	if len(req.Params) > 0 && req.Params[0] != '{' && string(req.Params) != "null" {
		if isRequest {
			s.out.fail(req.ID, codeInvalidParams, "params must be an object")
		}
		return
	}
	if !isRequest {
		s.notification(req)
		return
	}
	switch req.Method {
	case "initialize":
		s.initialize(req)
	case "ping":
		s.out.result(req.ID, struct{}{})
	case "tools/list":
		if !s.ready(req) {
			return
		}
		s.out.result(req.ID, map[string]any{"tools": toolList()})
	case "tools/call":
		if !s.ready(req) {
			return
		}
		s.startCall(ctx, req)
	default:
		s.out.fail(req.ID, codeMethodNotFound, "unknown method "+quoteShort(req.Method))
	}
}

func isNumber(b json.RawMessage) bool {
	var n json.Number
	return json.Unmarshal(b, &n) == nil && len(b) > 0 && b[0] != '"'
}

func (s *Server) ready(req rpcRequest) bool {
	if s.initialized.Load() {
		return true
	}
	s.out.fail(req.ID, codeNotInitialized, "the server is not initialized: send initialize first")
	return false
}

// quoteShort shows text from the client in an error message.
func quoteShort(s string) string {
	if len(s) > 60 {
		s = s[:60] + "..."
	}
	return fmt.Sprintf("%q", s)
}

func (s *Server) notification(req rpcRequest) {
	switch req.Method {
	case "notifications/initialized":
		// nothing to do: tools are usable after the initialize request
	case "notifications/cancelled":
		var p struct {
			RequestID json.RawMessage `json:"requestId"`
		}
		if json.Unmarshal(req.Params, &p) != nil || len(p.RequestID) == 0 {
			return
		}
		s.cmu.Lock()
		cancel := s.cancels[string(p.RequestID)]
		s.cmu.Unlock()
		if cancel != nil {
			cancel()
		}
	}
	// other notifications are ignored, as the specification asks
}

func (s *Server) initialize(req rpcRequest) {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &p); err != nil {
			s.out.fail(req.ID, codeInvalidParams, "bad initialize parameters")
			return
		}
	}
	version := protocolVersions[0]
	for _, v := range protocolVersions {
		if v == p.ProtocolVersion {
			version = v
		}
	}
	s.initialized.Store(true)
	s.out.result(req.ID, map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
		"serverInfo":      map[string]any{"name": "pagezero", "title": "PageZero " + buildinfo.Get(s.cfg.Version).String(), "version": s.cfg.Version},
		"instructions": "PageZero is a C64 IDE. These tools work on one project folder: read and write its files, build it, " +
			"run its 6502 unit tests, run it in VICE and debug it. The folder must be trusted in PageZero's settings " +
			"(File > Trust Project Folder); project_info says whether it is. The emulator ends when this server ends.",
	})
}

// startCall runs a tools/call in the background so that ping and cancel still
// work while a tool waits for the emulator.
func (s *Server) startCall(ctx context.Context, req rpcRequest) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &p); err != nil || p.Name == "" {
		s.out.fail(req.ID, codeInvalidParams, "tools/call needs a tool name")
		return
	}
	t := findTool(p.Name)
	if t == nil {
		s.out.fail(req.ID, codeInvalidParams, "unknown tool "+quoteShort(p.Name))
		return
	}
	if s.pending.Add(1) > maxPending {
		s.pending.Add(-1)
		s.out.fail(req.ID, codeBusy, "too many calls in progress")
		return
	}
	cctx, cancel := context.WithCancel(ctx)
	key := string(req.ID)
	s.cmu.Lock()
	if _, dup := s.cancels[key]; dup {
		s.cmu.Unlock()
		cancel()
		s.pending.Add(-1)
		s.out.fail(req.ID, codeInvalidRequest, "this id is already in use by a call in progress")
		return
	}
	s.cancels[key] = cancel
	s.cmu.Unlock()
	s.touch()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer s.pending.Add(-1)
		defer s.touch()
		defer func() {
			s.cmu.Lock()
			delete(s.cancels, key)
			s.cmu.Unlock()
			cancel()
		}()
		res := s.runTool(cctx, t, p.Arguments)
		if cctx.Err() != nil {
			return // cancelled by the client or the server is ending: no answer
		}
		s.out.result(req.ID, res.wire())
	}()
}

// runTool runs one tool, one at a time, and turns a panic into an error
// result. The control tools (stop, pause) do not wait for the slot: they must
// be able to end a wait_stop or a run that holds it.
func (s *Server) runTool(ctx context.Context, t *tool, args json.RawMessage) (res *toolResult) {
	if t.control {
		s.interrupt()
	} else {
		select {
		case s.sem <- struct{}{}:
			defer func() { <-s.sem }()
		case <-ctx.Done():
			return errResult("Cancelled.")
		}
	}
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(s.cfg.Stderr, "pagezero mcp: tool %s: panic: %v\n%s", t.name, r, debug.Stack())
			res = errResult("Internal error in the tool " + t.name + ".")
		}
	}()
	if len(bytes.TrimSpace(args)) == 0 || string(bytes.TrimSpace(args)) == "null" {
		args = json.RawMessage("{}")
	}
	if len(args) > MaxMessage {
		return errResult("The arguments are too long.")
	}
	res = t.run(s, ctx, args)
	if t.name != "run" { // a failed start says why itself
		s.explainGone(res)
	}
	return res
}
