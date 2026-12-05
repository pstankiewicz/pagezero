package preview

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// DefaultDebounce is the quiet time after an edit before a build starts.
const DefaultDebounce = 300 * time.Millisecond

// Outcome is the result of one build.
type Outcome struct {
	Seq      uint64 // grows with every build started
	Entry    string
	Provider string // ID of the provider, "" when none handles the file
	Listing  *Listing
	Err      error
	Elapsed  time.Duration
}

// Config of a Service.
type Config struct {
	Providers []Provider
	// Debounce is the quiet time after Changed; 0 means DefaultDebounce.
	Debounce time.Duration
	// Wake is called (from any goroutine) when an outcome is ready; it must
	// not block. May be nil.
	Wake func()
}

// Service builds listings off the UI goroutine.
//
// Nothing runs while the panel is hidden: no timer, no goroutine, no
// memory kept. While it is visible:
//
//   - Changed (an edit, a change of file) starts a build after the debounce
//     time, but only for the built-in providers, or for any provider when
//     the folder is trusted (SetTrusted);
//   - Refresh builds at once for any provider: the "on demand" case, which
//     is how a compiler that starts a program runs in a folder that is not
//     trusted;
//   - a build that is running when a new request comes is cancelled and its
//     result thrown away; requests that arrive meanwhile are merged into
//     the last one.
//
// The owner of the Service tells it whether the folder of the file shown is
// trusted (a list in the user's settings, see settings.Trust); until it does,
// trusted is false and only on-demand builds run external tools.
type Service struct {
	providers []Provider
	debounce  time.Duration
	wake      func()

	mu      sync.Mutex
	visible bool
	trusted bool
	seq     uint64
	timer   *time.Timer
	timerG  uint64 // generation of the timer that may fire
	cancel  context.CancelFunc
	running bool
	pending *Request // the request to run when the build now running ends
	out     *Outcome
	closed  bool
}

// NewService returns a hidden service.
func NewService(c Config) *Service {
	d := c.Debounce
	if d <= 0 {
		d = DefaultDebounce
	}
	return &Service{providers: c.Providers, debounce: d, wake: c.Wake}
}

// ProviderFor returns the provider for a file, or nil.
func (s *Service) ProviderFor(path string) Provider {
	return s.ProviderForOptions(path, nil)
}

// ProviderForOptions is ProviderFor for a request with these options: a
// provider that is a Chooser for them goes first.
func (s *Service) ProviderForOptions(path string, opts map[string]string) Provider {
	for _, p := range s.providers {
		if c, ok := p.(Chooser); ok && c.Chooses(path, opts) {
			return p
		}
	}
	for _, p := range s.providers {
		if _, ok := p.(Chooser); !ok && p.Handles(path) {
			return p
		}
	}
	for _, p := range s.providers {
		if p.Handles(path) {
			return p
		}
	}
	return nil
}

// AutoBuilds reports whether an edit of the file starts a build by itself:
// true for the built-in providers (and for a file nobody handles, which
// gets its "no preview" outcome at once), and for an external provider only
// in a trusted folder. Otherwise the owner waits for Refresh.
func (s *Service) AutoBuilds(path string) bool { return s.AutoBuildsOptions(path, nil) }

// AutoBuildsOptions is AutoBuilds for a request with these options.
func (s *Service) AutoBuildsOptions(path string, opts map[string]string) bool {
	p := s.ProviderForOptions(path, opts)
	if p == nil || !p.External() {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.trusted
}

// SetVisible shows or hides the panel. Hiding stops everything and drops the
// outcome.
func (s *Service) SetVisible(v bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.visible == v {
		return
	}
	s.visible = v
	if !v {
		s.stopLocked()
		s.out = nil
	}
}

// Visible reports whether the panel is shown.
func (s *Service) Visible() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.visible
}

// SetTrusted says whether the folder is trusted to run external tools. Losing
// the trust stops what is waiting or running at once; the owner asks again for
// what it wants shown. Gaining it builds nothing by itself either: the owner
// calls Refresh, and only a visible panel builds.
func (s *Service) SetTrusted(t bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.trusted && !t {
		s.stopLocked()
	}
	s.trusted = t
}

// Close stops the service for good.
func (s *Service) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.stopLocked()
}

// stopLocked cancels the timer and the running build.
func (s *Service) stopLocked() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.timerG++
	s.pending = nil
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}

// Changed asks for a build after the debounce time. It does nothing while
// hidden, and for an external provider in a folder that is not trusted.
func (s *Service) Changed(req Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.visible || s.closed {
		return
	}
	if p := s.ProviderForOptions(req.Entry, req.Options); p != nil && p.External() && !s.trusted {
		return
	}
	if s.timer != nil {
		s.timer.Stop()
	}
	s.timerG++
	g := s.timerG
	s.timer = time.AfterFunc(s.debounce, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if g != s.timerG || !s.visible || s.closed {
			return
		}
		s.timer = nil
		s.startLocked(req)
	})
}

// Refresh builds now, whatever the provider. It does nothing while hidden.
func (s *Service) Refresh(req Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.visible || s.closed {
		return
	}
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.timerG++
	s.startLocked(req)
}

// Take returns the outcome made since the last Take, if any.
func (s *Service) Take() (Outcome, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.out == nil {
		return Outcome{}, false
	}
	o := *s.out
	s.out = nil
	return o, true
}

// startLocked starts a build, or queues it behind the one that runs.
func (s *Service) startLocked(req Request) {
	if s.running {
		r := req
		s.pending = &r
		if s.cancel != nil {
			s.cancel() // the result would be thrown away anyway
		}
		return
	}
	s.seq++
	seq := s.seq
	p := s.ProviderForOptions(req.Entry, req.Options)
	if p == nil {
		s.out = &Outcome{Seq: seq, Entry: req.Entry, Err: ErrNoProvider}
		s.wakeLater()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.running = true
	go s.run(ctx, seq, p, req)
}

func (s *Service) wakeLater() {
	if s.wake != nil {
		go s.wake()
	}
}

// run builds one listing; it is the only goroutine of the service.
func (s *Service) run(ctx context.Context, seq uint64, p Provider, req Request) {
	start := time.Now()
	var l *Listing
	var err error
	func() {
		defer func() {
			if r := recover(); r != nil {
				l, err = nil, fmt.Errorf("preview: %s failed: %v", p.ID(), r)
			}
		}()
		l, err = p.Build(ctx, req)
	}()
	o := &Outcome{Seq: seq, Entry: req.Entry, Provider: p.ID(), Listing: l, Err: err, Elapsed: time.Since(start)}

	s.mu.Lock()
	s.running = false
	cancelled := ctx.Err() != nil
	if s.cancel != nil {
		s.cancel() // release the context
		s.cancel = nil
	}
	notify := false
	if s.pending != nil && s.visible && !s.closed {
		next := *s.pending
		s.pending = nil
		s.startLocked(next)
	} else if !cancelled && s.visible && !s.closed {
		s.out = o
		notify = true
	}
	s.mu.Unlock()
	if notify && s.wake != nil {
		s.wake()
	}
}
