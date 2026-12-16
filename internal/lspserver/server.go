package lspserver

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
	"time"

	"pagezero/internal/cli"
	"pagezero/internal/lsp"
)

// DefaultDebounce is how long a document must stay unchanged before its
// diagnostics are computed.
const DefaultDebounce = 300 * time.Millisecond

// Config is what the server needs from the outside.
type Config struct {
	// Env is the environment of builds and trust checks (the settings, the
	// build function); the zero value is the real one.
	Env cli.Env
	// Version is the version of the program, reported to the client.
	Version string
	// Dir is a project folder given on the command line; it is used when the
	// client names no folder.
	Dir string
	// Debounce overrides DefaultDebounce (tests).
	Debounce time.Duration
	// Stderr gets the messages for the person who started the server.
	Stderr io.Writer
}

// options are the initializationOptions the client may send.
type options struct {
	// InlayHints turns on the inlay hints of cycles and bytes (off by
	// default: many editors show them in a noisy way).
	InlayHints bool `json:"inlayHints"`
	// BuildOnSave builds the project when a file is saved and reports the
	// problems of the build (default on; only in a trusted folder).
	BuildOnSave *bool `json:"buildOnSave"`
	// Target is the target a build on save builds; default the first.
	Target string `json:"target"`
}

func (o options) build() bool { return o.BuildOnSave == nil || *o.BuildOnSave }

// Server is one language server session.
type Server struct {
	cfg Config
	wmu sync.Mutex
	w   io.Writer

	// mu guards everything below and is held while a message is handled.
	mu          sync.Mutex
	initialized bool
	shutdown    bool
	opts        options
	docs        map[string]*doc // by the URI the client uses
	paths       map[string]*doc // by pathKey
	projs       []*proj
	// gen counts changes of any text; analyses are valid for one value.
	gen        uint64
	timers     map[string]*time.Timer
	buildDiags map[string]map[string][]diagnostic // project root -> URI -> diagnostics
	ctx        context.Context
	cancel     context.CancelFunc
	wg         sync.WaitGroup
}

// New returns a server that writes its messages to out.
func New(cfg Config, out io.Writer) *Server {
	if cfg.Debounce <= 0 {
		cfg.Debounce = DefaultDebounce
	}
	if cfg.Stderr == nil {
		cfg.Stderr = io.Discard
	}
	s := &Server{cfg: cfg, w: out, docs: map[string]*doc{}, paths: map[string]*doc{},
		timers: map[string]*time.Timer{}, buildDiags: map[string]map[string][]diagnostic{}}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	if cfg.Env.Ctx != nil {
		parent := cfg.Env.Ctx
		go func() {
			select {
			case <-parent.Done():
				s.cancel()
			case <-s.ctx.Done():
			}
		}()
	}
	return s
}

func (s *Server) logf(format string, args ...any) {
	fmt.Fprintf(s.cfg.Stderr, "pagezero lsp: "+format+"\n", args...)
}

// Serve reads messages from in until the client says exit or the input
// ends, and returns the exit code the program ends with: 0 after a
// shutdown request, 1 when the client exits without one or the stream is
// broken.
func (s *Server) Serve(in io.Reader) int {
	r := lsp.NewReader(in)
	code := s.loop(r)
	s.close()
	return code
}

func (s *Server) loop(r *bufio.Reader) int {
	for {
		body, err := lsp.ReadFrame(r)
		switch {
		case err == io.EOF:
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.shutdown {
				return 0
			}
			return 1
		case errors.Is(err, lsp.ErrTooLarge):
			s.logf("a message is larger than %d bytes; closing", lsp.MaxMessage)
			return 1
		case err != nil:
			s.logf("broken input (%v); closing", err)
			return 1
		}
		if exit, code := s.handle(body); exit {
			return code
		}
	}
}

// close stops the timers and cancels the builds.
func (s *Server) close() {
	s.cancel()
	s.mu.Lock()
	for k, t := range s.timers {
		t.Stop()
		delete(s.timers, k)
	}
	s.mu.Unlock()
	s.wg.Wait()
}

// send writes one message.
func (s *Server) send(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	s.wmu.Lock()
	defer s.wmu.Unlock()
	_ = lsp.WriteFrame(s.w, b) // a closed pipe ends the server through its input
}

func (s *Server) reply(id json.RawMessage, result any, e *rpcError) {
	resp := response{JSONRPC: "2.0", ID: id}
	if e != nil {
		resp.Error = e
	} else {
		b, err := json.Marshal(result)
		if err != nil {
			resp.Error = &rpcError{Code: codeInternal, Message: "internal error"}
		} else {
			resp.Result = b
		}
	}
	if len(resp.ID) == 0 {
		resp.ID = json.RawMessage("null")
	}
	s.send(resp)
}

func (s *Server) notify(method string, params any) {
	s.send(notification{JSONRPC: "2.0", Method: method, Params: params})
}

// handle dispatches one message under the lock. exit says the session ends.
func (s *Server) handle(body []byte) (exit bool, code int) {
	var m message
	dec := json.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(&m); err != nil {
		s.reply(nil, nil, &rpcError{Code: codeParse, Message: "parse error"})
		return false, 0
	}
	isRequest := len(m.ID) > 0 && string(m.ID) != "null"
	if m.Method == "" {
		return false, 0 // a response of the client: the server asks nothing
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	defer func() {
		if r := recover(); r != nil {
			s.logf("internal error in %s: %v\n%s", m.Method, r, debug.Stack())
			if isRequest {
				s.reply(m.ID, nil, &rpcError{Code: codeInternal, Message: "internal error"})
			}
			exit = false
		}
	}()
	if m.Method == "exit" {
		if s.shutdown {
			return true, 0
		}
		return true, 1
	}
	if !isRequest {
		s.notification(m.Method, m.Params)
		return false, 0
	}
	if !s.initialized && m.Method != "initialize" {
		s.reply(m.ID, nil, &rpcError{Code: codeNotInitialized, Message: "the server is not initialized: send initialize first"})
		return false, 0
	}
	if s.shutdown && m.Method != "shutdown" {
		s.reply(m.ID, nil, &rpcError{Code: codeInvalidRequest, Message: "the server is shutting down"})
		return false, 0
	}
	res, e := s.request(m.Method, m.Params)
	s.reply(m.ID, res, e)
	return false, 0
}

// decode reads request parameters; unknown fields are fine (clients add
// their own).
func decode(raw json.RawMessage, v any) *rpcError {
	if len(raw) == 0 {
		return &rpcError{Code: codeInvalidParams, Message: "missing parameters"}
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return &rpcError{Code: codeInvalidParams, Message: "bad parameters"}
	}
	return nil
}
