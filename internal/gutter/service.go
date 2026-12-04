package gutter

import (
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/project"
	"pagezero/internal/zpasm"
)

// DefaultDebounce is how long the buffers must stay unchanged before the
// assembly starts.
const DefaultDebounce = 150 * time.Millisecond

// Job is what to assemble. The UI goroutine builds it from the open
// documents; the Service only reads it.
type Job struct {
	Project *project.Project
	// Doc is the project-relative slash path of the file whose gutter is
	// wanted.
	Doc string
	// Buffers are the unsaved buffers by project-relative path. A file that
	// is in the map is read from there, not from the disk, so edits of an
	// included file count before they are saved.
	Buffers map[string]string
}

// Service assembles in the background and keeps the newest Snapshot. Touch,
// Due and Latest are safe to call from any goroutine and cost O(1).
type Service struct {
	wake     func()
	debounce time.Duration

	gen   atomic.Uint64 // bumped by every Touch
	due   atomic.Bool   // the debounce timer fired
	timer *time.Timer
	snap  atomic.Pointer[Snapshot]

	mu      sync.Mutex
	running bool
	pending *Job
	pendGen uint64
	owner   map[string]string // file -> entry that included it last time
	closed  bool
}

// New returns a Service. wake is called from a worker goroutine when a new
// Snapshot is published or the debounce timer fired, so a frame is drawn.
func New(wake func()) *Service {
	return &Service{wake: wake, debounce: DefaultDebounce, owner: map[string]string{}}
}

// SetDebounce changes the quiet time before an assembly (tests).
func (s *Service) SetDebounce(d time.Duration) { s.debounce = d }

// Touch tells the Service the sources changed. It arms the debounce timer;
// nothing else happens on the caller's goroutine. When no more Touch comes
// for the debounce time, Due turns true and wake is called. No timer runs
// while nothing is touched.
func (s *Service) Touch() {
	s.gen.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	if s.timer == nil {
		s.timer = time.AfterFunc(s.debounce, s.fire)
		return
	}
	s.timer.Reset(s.debounce)
}

func (s *Service) fire() {
	s.due.Store(true)
	if s.wake != nil {
		s.wake()
	}
}

// Due reports, once, that the debounce time passed after the last Touch: the
// caller should now build a Job and Start it.
func (s *Service) Due() bool { return s.due.Swap(false) }

// Latest returns the newest snapshot, or nil. It is never changed after it
// is published.
func (s *Service) Latest() *Snapshot { return s.snap.Load() }

// Clear drops the published snapshot (the project changed, or the columns
// were switched off).
func (s *Service) Clear() {
	s.snap.Store(nil)
	s.mu.Lock()
	s.pending = nil
	clear(s.owner)
	s.mu.Unlock()
}

// Close stops the timer. A running assembly finishes but is not published.
func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true
	if s.timer != nil {
		s.timer.Stop()
	}
	s.mu.Unlock()
}

// Start assembles job in a worker goroutine. One job runs at a time; a job
// started meanwhile replaces the one waiting, so a burst of edits costs at
// most one extra assembly. A result older than the one already published
// is dropped.
func (s *Service) Start(job Job) {
	gen := s.gen.Load()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.pending, s.pendGen = &job, gen
	if s.running {
		s.mu.Unlock()
		return
	}
	s.running = true
	s.mu.Unlock()
	go s.work()
}

func (s *Service) work() {
	for {
		s.mu.Lock()
		job, gen := s.pending, s.pendGen
		s.pending = nil
		if job == nil || s.closed {
			s.running = false
			s.mu.Unlock()
			return
		}
		owner := s.owner[key(job.Doc)]
		s.mu.Unlock()

		snap, entry := run(job, gen, owner)

		s.mu.Lock()
		if entry != "" {
			s.owner[key(job.Doc)] = entry
		} else {
			delete(s.owner, key(job.Doc))
		}
		closed := s.closed
		s.mu.Unlock()
		if closed {
			continue
		}
		// Drop a result that is older than the published one. The worker
		// handles one job at a time, so this only guards against a Clear
		// and restart racing with a long assembly.
		if old := s.snap.Load(); snap != nil && (old == nil || old.Gen <= snap.Gen) {
			s.snap.Store(snap)
			if s.wake != nil {
				s.wake()
			}
		}
	}
}

// run assembles the candidates of the job until one covers the document and
// builds the snapshot. entry is the entry that included the document ("" when
// the document was assembled on its own).
func run(job *Job, gen uint64, owner string) (snap *Snapshot, entry string) {
	src := &overlay{buf: make(map[string]string, len(job.Buffers)), disk: build.ProjectSource(job.Project)}
	for name, text := range job.Buffers {
		src.buf[key(name)] = text
	}
	var defines map[string]int64
	if prof, ok := job.Project.Profiles[job.Project.DefaultProfile]; ok {
		defines = prof.Defines
	}
	cands := Candidates(job.Project, job.Doc, owner)
	for i, c := range cands {
		head, _ := src.ReadFile(c.Entry)
		if len(head) > 32*1024 {
			head = head[:32*1024]
		}
		dialect := build.ZPAsmDialect(c.Kind, string(head), strings.ToLower(filepath.Ext(c.Entry)))
		r := zpasm.Assemble(zpasm.Options{Dialect: dialect, Entry: c.Entry, Files: src, Defines: defines})
		last := i == len(cands)-1
		if last || covers(r, job.Doc) {
			if c.Entry != job.Doc {
				entry = c.Entry
			}
			return newSnapshot(r, c.Entry, gen), entry
		}
	}
	return nil, ""
}

// covers reports whether the assembly read the file.
func covers(r *zpasm.Result, doc string) bool {
	for _, f := range r.Files {
		if sameFile(f, doc) {
			return true
		}
	}
	return false
}

// overlay reads unsaved buffers first and the project files after them.
type overlay struct {
	buf  map[string]string
	disk zpasm.Source
}

func (o *overlay) ReadFile(name string) ([]byte, error) {
	if s, ok := o.buf[key(name)]; ok {
		return []byte(s), nil
	}
	if o.disk == nil {
		return nil, fs.ErrNotExist
	}
	return o.disk.ReadFile(name)
}
