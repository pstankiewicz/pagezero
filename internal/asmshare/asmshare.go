// Package asmshare lets the live users of the built-in assembler (the info
// columns of the gutter and the 6502 panel) share one zpasm assembly when
// they ask for the same one.
//
// The two users do not always assemble the same thing: the gutter starts
// from the target entry that includes a file and passes the profile's
// defines, the 6502 panel starts from the file itself without defines, and
// each reads unsaved buffers and the disk in its own way. So a result is
// never matched by a version number or a file name alone. An assembly is a
// pure function of its options and of what its source handed out, read by
// read, so Shared records every read of an assembly (the name, the text or
// bytes, the error) and hands its result to a second caller only when that
// caller has the same options and its own source gives the same answer to
// every one of those reads. A result of another buffer version, another
// include text or another error therefore never reaches a caller; it simply
// assembles on its own, as it would without sharing.
//
// Shared keeps one assembly: the one running or finished last. A caller
// whose entry text matches a running assembly waits for it on its own
// goroutine (never the UI goroutine) and gives up when its context ends.
// Only while both users are on (SetKeep) is a finished result kept, for a
// short time (Linger), so the other user, whose debounce ends a little
// later, can take it; it is dropped when that user took it or the time is
// up. With one user on nothing is kept and no timer runs.
package asmshare

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"maps"
	"sync"
	"sync/atomic"
	"time"

	"pagezero/internal/m6502"
	"pagezero/internal/zpasm"
)

// Linger is how long a finished assembly is kept for another caller. It is
// longer than the gap between the debounce times of the gutter (150 ms) and
// the 6502 panel (300 ms) with room for a busy machine.
const Linger = 2 * time.Second

// ErrTooBig is what a source read gets once the sources of an assembly are
// over the limit. The callers throw such a result away.
var ErrTooBig = errors.New("asmshare: too much source for a live assembly")

// Shared runs zpasm assemblies and shares equal ones. The zero value is not
// usable; call New. A nil *Shared is valid and shares nothing.
type Shared struct {
	linger time.Duration

	keep atomic.Bool

	mu    sync.Mutex
	last  *run
	timer *time.Timer

	runs   atomic.Uint64
	reused atomic.Uint64
}

// New returns an empty Shared.
func New() *Shared { return &Shared{linger: Linger} }

// SetLinger changes how long a finished result is kept (tests).
func (s *Shared) SetLinger(d time.Duration) {
	s.mu.Lock()
	s.linger = d
	s.mu.Unlock()
}

// SetKeep says whether a finished result is kept for another user: true
// while both users are on. Turning it off drops a kept result. It costs an
// atomic load when nothing changes, so it may be called on every frame.
func (s *Shared) SetKeep(on bool) {
	if s == nil {
		return
	}
	if s.keep.Swap(on) && !on {
		s.Drop()
	}
}

// Runs is the number of assemblies that ran.
func (s *Shared) Runs() uint64 { return s.runs.Load() }

// Reused is the number of calls that got the result of another caller.
func (s *Shared) Reused() uint64 { return s.reused.Load() }

// Drop forgets the kept result at once.
func (s *Shared) Drop() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.dropLocked()
	s.mu.Unlock()
}

func (s *Shared) dropLocked() {
	s.last = nil
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
}

// key is everything of the options but the source.
type key struct {
	entry      string
	dialect    zpasm.Dialect
	defines    map[string]int64
	maxPasses  int
	maxStmts   int
	maxFile    int
	limit      int
	hasDefines bool
	cpu        m6502.Variant
}

func keyOf(opt *zpasm.Options, limit int) key {
	k := key{entry: opt.Entry, dialect: opt.Dialect, maxPasses: opt.MaxPasses, maxStmts: opt.MaxStatements, limit: limit, cpu: opt.CPU}
	// A per-file cap at or over the total limit never acts: the limit
	// refuses such a file first.
	if opt.MaxFileSize > 0 && (limit <= 0 || opt.MaxFileSize < limit) {
		k.maxFile = opt.MaxFileSize
	}
	if len(opt.Defines) > 0 {
		k.defines, k.hasDefines = maps.Clone(opt.Defines), true
	}
	return k
}

func (k *key) equal(o *key) bool {
	return k.entry == o.entry && k.dialect == o.dialect && k.maxPasses == o.maxPasses &&
		k.maxStmts == o.maxStmts && k.maxFile == o.maxFile && k.limit == o.limit &&
		k.hasDefines == o.hasDefines && maps.Equal(k.defines, o.defines) && k.cpu == o.cpu
}

// read is one answer of a source: a text (ReadString) or bytes (ReadFile),
// or an error.
type read struct {
	name     string
	bin      bool
	text     string
	data     []byte
	failed   bool
	err      error // the error itself, handed to zpasm by the run that read it
	errText  string
	notExist bool
}

func newRead(name string, bin bool, text string, data []byte, err error) read {
	r := read{name: name, bin: bin, text: text, data: data}
	if err != nil {
		r = read{name: name, bin: bin, failed: true, err: err, errText: err.Error(), notExist: errors.Is(err, fs.ErrNotExist)}
	}
	return r
}

// same reports whether the assembler could tell the two answers apart. It
// looks at an error only through its text and fs.ErrNotExist, as zpasm does.
func (r *read) same(o *read) bool {
	if r.bin != o.bin || r.failed != o.failed {
		return false
	}
	if r.failed {
		return r.errText == o.errText && r.notExist == o.notExist
	}
	if r.bin {
		return bytes.Equal(r.data, o.data)
	}
	return r.text == o.text
}

// readText reads a file as text, the way zpasm loads a source.
func readText(src zpasm.Source, name string) (string, error) {
	if ss, ok := src.(zpasm.StringSource); ok {
		return ss.ReadString(name)
	}
	b, err := src.ReadFile(name)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// ask reads what r read from src.
func ask(src zpasm.Source, r *read) read {
	if r.bin {
		b, err := src.ReadFile(r.name)
		return newRead(r.name, true, "", b, err)
	}
	t, err := readText(src, r.name)
	return newRead(r.name, false, t, nil, err)
}

// run is one assembly. Everything but done is written before done is
// closed and only read after it.
type run struct {
	key   key
	first read // the entry, read before the assembly started
	done  chan struct{}

	res  *zpasm.Result
	over bool
	log  []read // the reads after the first, in order
}

// recorder is the source zpasm reads during a run: it answers from the
// caller's source, counts the bytes against the limit and, when log is set,
// writes down every answer.
type recorder struct {
	src   zpasm.Source
	limit int
	first *read // served for the first read of the entry
	entry string
	total int
	over  bool
	keep  bool
	log   []read
}

func (c *recorder) count(n int) bool {
	c.total += n
	if c.limit > 0 && c.total > c.limit {
		c.over = true
		return false
	}
	return true
}

// ReadString implements zpasm.StringSource.
func (c *recorder) ReadString(name string) (string, error) {
	var r read
	if c.first != nil && name == c.entry {
		r, c.first = *c.first, nil
	} else {
		t, err := readText(c.src, name)
		r = newRead(name, false, t, nil, err)
		if c.keep {
			c.log = append(c.log, r)
		}
		if err != nil {
			return "", err
		}
	}
	if r.failed {
		return "", r.err
	}
	if !c.count(len(r.text)) {
		return "", ErrTooBig
	}
	return r.text, nil
}

// ReadFile implements zpasm.Source.
func (c *recorder) ReadFile(name string) ([]byte, error) {
	b, err := c.src.ReadFile(name)
	if c.keep {
		c.log = append(c.log, newRead(name, true, "", b, err))
	}
	if err != nil {
		return nil, err
	}
	if !c.count(len(b)) {
		return nil, ErrTooBig
	}
	return b, nil
}

// Assemble assembles opt, reading the sources through opt.Files and refusing
// them past limit bytes in all (0: no limit), or returns the result of an
// equal assembly another caller ran (see the package comment). over says the
// sources were over the limit; the result is then incomplete. The result
// may be shared with another goroutine: it must not be changed, and
// Result.ItemsAt, which fills a cache, must not be called on it.
//
// err is ctx.Err() when ctx ended before the assembly started or while
// waiting for another caller's; an assembly that started runs to its end.
func (s *Shared) Assemble(ctx context.Context, opt zpasm.Options, limit int) (res *zpasm.Result, over bool, err error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if s == nil {
		rec := &recorder{src: opt.Files, limit: limit}
		opt.Files = rec
		return zpasm.Assemble(opt), rec.over, nil
	}
	k := keyOf(&opt, limit)
	t, ferr := readText(opt.Files, opt.Entry)
	first := newRead(opt.Entry, false, t, nil, ferr)

	s.mu.Lock()
	if r := s.last; r != nil && r.key.equal(&k) && r.first.same(&first) {
		s.mu.Unlock()
		select {
		case <-r.done:
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
		if r.res != nil && same(r.log, opt.Files) {
			s.reused.Add(1)
			// Both users have it now: keep it no longer.
			s.mu.Lock()
			if s.last == r {
				s.dropLocked()
			}
			s.mu.Unlock()
			return r.res, r.over, nil
		}
		if err := ctx.Err(); err != nil {
			return nil, false, err
		}
		s.mu.Lock()
	}
	r := &run{key: k, first: first, done: make(chan struct{})}
	s.last = r
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.mu.Unlock()

	s.runs.Add(1)
	rec := &recorder{src: opt.Files, limit: limit, first: &first, entry: opt.Entry, keep: true}
	opt.Files = rec
	defer func() {
		// Also when zpasm panics: a waiting caller must not wait forever
		// (it finds no result and assembles on its own).
		close(r.done)
		s.mu.Lock()
		if s.last == r {
			if r.res == nil || !s.keep.Load() {
				s.last = nil
			} else {
				s.timer = time.AfterFunc(s.linger, func() { s.expire(r) })
			}
		}
		s.mu.Unlock()
	}()
	res = zpasm.Assemble(opt)
	r.res, r.over, r.log = res, rec.over, rec.log
	return res, rec.over, nil
}

// expire drops r when it is still the kept result.
func (s *Shared) expire(r *run) {
	s.mu.Lock()
	if s.last == r {
		s.dropLocked()
	}
	s.mu.Unlock()
}

// same reports whether src gives the answers of log, in its order.
func same(log []read, src zpasm.Source) bool {
	for i := range log {
		got := ask(src, &log[i])
		if !log[i].same(&got) {
			return false
		}
	}
	return true
}
