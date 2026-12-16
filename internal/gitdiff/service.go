package gitdiff

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// DefaultDebounce is how long a file must stay unchanged before it is
// compared with HEAD again.
const DefaultDebounce = 200 * time.Millisecond

// Refetch says when the text at HEAD is read again before a comparison.
type Refetch uint8

const (
	// Keep uses the text read before; it is read once when there is none.
	Keep Refetch = iota
	// IfMoved reads it again when HEAD moved since the last read (a few
	// stats, no process otherwise). For saves and focus regain.
	IfMoved
	// Force reads it again.
	Force
)

// Handle is one open file. Result and Base are safe to call from any
// goroutine and cost O(1).
type Handle struct {
	path string
	res  atomic.Pointer[Result]
	base atomic.Pointer[Base]

	// Under Service.mu.
	stamp  Stamp
	req    *request
	queued bool
	dead   bool
}

type request struct {
	text    string
	refetch Refetch
}

// Path returns the absolute path the handle was made for.
func (h *Handle) Path() string { return h.path }

// Result returns the newest comparison, or nil when there is none (no git,
// not tracked, too big, not compared yet). It is never changed after it is
// published.
func (h *Handle) Result() *Result { return h.res.Load() }

// Base returns what was read from HEAD last, or nil before the first read.
func (h *Handle) Base() *Base { return h.base.Load() }

// Service reads files at HEAD and compares them with the buffers in a worker
// goroutine, one job at a time. It keeps the base text of tracked (open)
// files only. No timer runs while nothing is touched.
type Service struct {
	wake     func()
	program  func() string
	debounce time.Duration
	ctx      context.Context
	stop     context.CancelFunc

	mu      sync.Mutex
	handles map[string]*Handle
	touched map[*Handle]struct{}
	timer   *time.Timer
	due     bool
	queue   []*Handle
	running bool
	closed  bool
	prog    string // the git program of the worker; "" none
	progOK  bool   // prog was resolved
}

// New returns a Service. program returns the path of the git program ("" for
// none); it is called from the worker, once, and again on a Force. wake is
// called from the worker or the timer when a frame is due.
func New(wake func(), program func() string) *Service {
	ctx, stop := context.WithCancel(context.Background())
	return &Service{
		wake: wake, program: program, debounce: DefaultDebounce, ctx: ctx, stop: stop,
		handles: map[string]*Handle{}, touched: map[*Handle]struct{}{},
	}
}

// SetDebounce changes the quiet time before a comparison (tests).
func (s *Service) SetDebounce(d time.Duration) { s.debounce = d }

// Track returns the handle of a file, made when there is none.
func (s *Service) Track(path string) *Handle {
	s.mu.Lock()
	defer s.mu.Unlock()
	if h := s.handles[path]; h != nil {
		return h
	}
	h := &Handle{path: path}
	s.handles[path] = h
	return h
}

// Tracked is the number of files tracked now.
func (s *Service) Tracked() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.handles)
}

// Untrack forgets a file and its base text.
func (s *Service) Untrack(h *Handle) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.handles[h.path] == h {
		delete(s.handles, h.path)
	}
	delete(s.touched, h)
	h.dead, h.req = true, nil
	h.res.Store(nil)
	h.base.Store(nil)
}

// Clear drops every result and base text (the markers were switched off).
func (s *Service) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.touched)
	for _, h := range s.handles {
		h.req = nil
		h.res.Store(nil)
		h.base.Store(nil)
		h.stamp = Stamp{}
	}
}

// Touch tells the Service the text of a file changed. It arms the debounce
// timer; when no more Touch comes for the debounce time, TakeDue returns the
// file and wake is called.
func (s *Service) Touch(h *Handle) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || h.dead {
		return
	}
	s.touched[h] = struct{}{}
	if s.timer == nil {
		s.timer = time.AfterFunc(s.debounce, s.fire)
		return
	}
	s.timer.Reset(s.debounce)
}

func (s *Service) fire() {
	s.mu.Lock()
	s.due = true
	s.mu.Unlock()
	if s.wake != nil {
		s.wake()
	}
}

// TakeDue returns the touched files once the debounce time passed (nil
// before). The caller then gives each one its text with Request.
func (s *Service) TakeDue() []*Handle {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.due {
		return nil
	}
	s.due = false
	out := make([]*Handle, 0, len(s.touched))
	for h := range s.touched {
		out = append(out, h)
	}
	clear(s.touched)
	return out
}

// Request queues a comparison of text, the content of the file, with HEAD.
// A request made while an older one waits replaces it (the stronger Refetch
// wins), so a burst costs one comparison.
func (s *Service) Request(h *Handle, text string, refetch Refetch) {
	s.mu.Lock()
	if s.closed || h.dead {
		s.mu.Unlock()
		return
	}
	if h.req != nil {
		refetch = max(refetch, h.req.refetch)
	}
	h.req = &request{text: text, refetch: refetch}
	if !h.queued {
		h.queued = true
		s.queue = append(s.queue, h)
	}
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	s.mu.Unlock()
	go s.work()
}

// Close stops the timer and the worker.
func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true
	if s.timer != nil {
		s.timer.Stop()
	}
	s.mu.Unlock()
	s.stop()
}

func (s *Service) work() {
	for {
		s.mu.Lock()
		if len(s.queue) == 0 || s.closed {
			s.running = false
			s.queue = nil
			s.mu.Unlock()
			return
		}
		h := s.queue[0]
		s.queue = s.queue[1:]
		h.queued = false
		req := h.req
		h.req = nil
		s.mu.Unlock()
		if req == nil {
			continue
		}
		s.process(h, req)
	}
}

func (s *Service) gitProgram(force bool) string {
	s.mu.Lock()
	ok, prog := s.progOK, s.prog
	s.mu.Unlock()
	if ok && !force {
		return prog
	}
	prog = ""
	if s.program != nil {
		prog = s.program()
	}
	s.mu.Lock()
	s.prog, s.progOK = prog, true
	s.mu.Unlock()
	return prog
}

func (s *Service) process(h *Handle, req *request) {
	base := h.base.Load()
	fetch := base == nil || req.refetch == Force
	if !fetch && req.refetch == IfMoved {
		switch base.Status {
		case StatusNoGit:
		case StatusNotRepo, StatusError:
			fetch = true
		default:
			s.mu.Lock()
			old := h.stamp
			s.mu.Unlock()
			fetch = StampOf(base.GitDir) != old
		}
	}
	if fetch {
		prog := s.gitProgram(req.refetch == Force)
		// The stamp is taken before the read: a commit that lands meanwhile
		// then shows up as a change of the stamp next time.
		var st Stamp
		b := Fetch(s.ctx, prog, h.path)
		if b.GitDir != "" {
			st = StampOf(b.GitDir)
		}
		if s.ctx.Err() != nil {
			return
		}
		base = &b
		s.mu.Lock()
		dead := h.dead
		if !dead {
			h.stamp = st
			h.base.Store(base)
		}
		s.mu.Unlock()
		if dead {
			return
		}
	}
	var res *Result
	if base.Status == StatusOK {
		res = Diff(base.Text, req.text)
	}
	s.mu.Lock()
	if !h.dead {
		h.res.Store(res)
	}
	s.mu.Unlock()
	if s.wake != nil {
		s.wake()
	}
}

// Busy reports whether a worker runs, a request waits or a touch is not yet taken. When it is false,
// every wake-up of finished work has been made (tests settle on it).
func (s *Service) Busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running || len(s.queue) > 0 || len(s.touched) > 0 || s.due
}
