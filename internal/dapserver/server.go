package dapserver

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"pagezero/internal/cli"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
)

// Config is what a server needs from the outside world. Tests replace parts
// of it.
type Config struct {
	// Dir is the project folder (or its pagezero.toml): absolute or relative
	// to the current folder. A launch request may name another one.
	Dir     string
	Version string
	// Stderr gets the log; nil discards it.
	Stderr io.Writer
	// Env is the environment of the build (see package cli). Its Stdout and
	// Stderr are not used.
	Env cli.Env
}

func (c Config) withDefaults() Config {
	if c.Stderr == nil {
		c.Stderr = io.Discard
	}
	if c.Version == "" {
		c.Version = "dev"
	}
	if c.Env.LoadSettings == nil {
		c.Env.LoadSettings = func() (settings.Settings, error) {
			s, _, err := settings.LoadDefault()
			return s, err
		}
	}
	c.Env.Stdout, c.Env.Stderr = io.Discard, io.Discard
	return c
}

// request is a message of the client.
type request struct {
	Seq       int             `json:"seq"`
	Type      string          `json:"type"`
	Command   string          `json:"command"`
	Arguments json.RawMessage `json:"arguments"`
}

// Server is one debug adapter session over a pair of streams.
type Server struct {
	cfg Config
	out writer

	// Set by initialize.
	initialized bool
	// lineBase is 1, or 0 when the client counts lines from 0. initialize
	// writes it on the request goroutine and the monitor goroutine reads it
	// for breakpoint events, so it is atomic; read it through base.
	lineBase atomic.Int32

	// The emulator session: made by launch, ended with the server.
	mu      sync.Mutex
	ctl     *ide.Controller
	ses     *session
	wake    chan struct{}
	monStop context.CancelFunc
	monDone chan struct{}

	termOnce sync.Once
	ending   atomic.Bool // the client ended the program: no event of the monitor
	closed   bool
}

// NewServer makes a server that writes to out.
func NewServer(cfg Config, out io.Writer) *Server {
	s := &Server{cfg: cfg.withDefaults(), out: writer{w: out}, wake: make(chan struct{}, 1)}
	s.lineBase.Store(1)
	return s
}

// base is the first line number of the client (1 or 0).
func (s *Server) base() int { return int(s.lineBase.Load()) }

// Serve reads requests from in until the input ends, the client disconnects
// or ctx is cancelled, answers them one at a time, ends the emulator and
// returns. The end of the input is a normal way to end a session; the request
// that was being handled is answered first.
func (s *Server) Serve(ctx context.Context, in io.Reader) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer s.Close()
	type item struct {
		body []byte
		err  error
	}
	items := make(chan item)
	go func() {
		r := bufio.NewReaderSize(in, 64<<10)
		for {
			body, err := readMessage(r)
			select {
			case items <- item{body, err}:
			case <-ctx.Done():
				return
			}
			if err != nil && !errors.Is(err, errTooBig) {
				return
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case it := <-items:
			switch {
			case errors.Is(it.err, errTooBig):
				s.out.respond(&request{Command: "unknown"}, nil, fmt.Errorf("the message is longer than %d bytes", MaxMessage))
			case errors.Is(it.err, io.EOF):
				return nil
			case it.err != nil:
				return it.err
			default:
				if s.handle(ctx, it.body) {
					return nil // disconnect
				}
			}
		}
	}
}

// Close ends the emulator and the watcher of the session. Serve calls it when
// it returns.
func (s *Server) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	ctl, stop, done := s.ctl, s.monStop, s.monDone
	s.mu.Unlock()
	if stop != nil {
		stop()
		<-done
	}
	if ctl != nil {
		ctl.Shutdown()
	}
}

func (s *Server) logf(format string, a ...any) {
	fmt.Fprintf(s.cfg.Stderr, "pagezero dap: "+format+"\n", a...)
}

// handle answers one message; it reports whether the session is over.
func (s *Server) handle(ctx context.Context, body []byte) (done bool) {
	var req request
	if err := json.Unmarshal(body, &req); err != nil {
		s.out.respond(&request{Command: "unknown"}, nil, errors.New("the message is not a JSON object"))
		return false
	}
	if req.Type != "request" {
		return false // the server asks the client for nothing
	}
	if len(req.Arguments) > 0 && req.Arguments[0] != '{' && string(req.Arguments) != "null" {
		s.out.respond(&req, nil, errors.New("arguments must be an object"))
		return false
	}
	if len(req.Arguments) == 0 || string(req.Arguments) == "null" {
		req.Arguments = json.RawMessage("{}")
	}
	defer func() {
		if r := recover(); r != nil {
			s.logf("%s: panic: %v\n%s", req.Command, r, debug.Stack())
			s.out.respond(&req, nil, errors.New("internal error in "+req.Command))
		}
	}()
	if req.Command != "initialize" && !s.initialized {
		s.out.respond(&req, nil, errors.New("the adapter is not initialized: send initialize first"))
		return false
	}
	h, ok := handlers[req.Command]
	if !ok {
		s.out.respond(&req, nil, errors.New("unsupported request "+quoteShort(req.Command)))
		return false
	}
	res, err := h(s, ctx, req.Arguments)
	s.out.respond(&req, res.body, err)
	if err == nil {
		for _, after := range res.after {
			after()
		}
	}
	return res.exit && err == nil
}

func quoteShort(s string) string { return fmt.Sprintf("%q", clip(s)) }

// result is what a handler gives back: the body of the response, work to do
// after the response is sent (events that must follow it), and whether the
// session ends.
type result struct {
	body  any
	after []func()
	exit  bool
}

type handler func(s *Server, ctx context.Context, args json.RawMessage) (result, error)

var handlers map[string]handler

func init() {
	handlers = map[string]handler{
		"initialize":                (*Server).initialize,
		"launch":                    (*Server).launch,
		"attach":                    (*Server).attach,
		"configurationDone":         (*Server).configurationDone,
		"disconnect":                (*Server).disconnect,
		"terminate":                 (*Server).terminate,
		"threads":                   (*Server).threads,
		"setBreakpoints":            (*Server).setBreakpoints,
		"setInstructionBreakpoints": (*Server).setInstructionBreakpoints,
		"setExceptionBreakpoints":   (*Server).setExceptionBreakpoints,
		"continue":                  (*Server).continueReq,
		"next":                      (*Server).next,
		"stepIn":                    (*Server).stepIn,
		"stepOut":                   (*Server).stepOut,
		"pause":                     (*Server).pause,
		"stackTrace":                (*Server).stackTrace,
		"scopes":                    (*Server).scopes,
		"variables":                 (*Server).variables,
		"setVariable":               (*Server).setVariable,
		"evaluate":                  (*Server).evaluate,
		"readMemory":                (*Server).readMemory,
		"writeMemory":               (*Server).writeMemory,
		"disassemble":               (*Server).disassemble,
		"source":                    (*Server).sourceReq,
	}
}

func (s *Server) initialize(ctx context.Context, args json.RawMessage) (result, error) {
	var a struct {
		LinesStartAt1 *bool `json:"linesStartAt1"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return result{}, errors.New("bad initialize arguments")
	}
	base := int32(1)
	if a.LinesStartAt1 != nil && !*a.LinesStartAt1 {
		base = 0
	}
	s.lineBase.Store(base)
	s.initialized = true
	return result{body: map[string]any{
		"supportsConfigurationDoneRequest":      true,
		"supportsConditionalBreakpoints":        true,
		"supportsHitConditionalBreakpoints":     true,
		"supportsLogPoints":                     true,
		"supportsSetVariable":                   true,
		"supportsReadMemoryRequest":             true,
		"supportsWriteMemoryRequest":            true,
		"supportsDisassembleRequest":            true,
		"supportsInstructionBreakpoints":        true,
		"supportsSteppingGranularity":           true,
		"supportsTerminateRequest":              true,
		"supportsEvaluateForHovers":             true,
		"supportsSingleThreadExecutionRequests": false,
		"exceptionBreakpointFilters":            []any{},
	}}, nil
}

// asyncWait waits until cond holds, the timeout passes or ctx ends; the
// monitor wakes it when the controller's status changes.
func (s *Server) wait(ctx context.Context, timeout time.Duration, cond func() bool) bool {
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		if cond() {
			return true
		}
		select {
		case <-s.wake:
		case <-tick.C:
		case <-deadline.C:
			return cond()
		case <-ctx.Done():
			return false
		}
	}
}
