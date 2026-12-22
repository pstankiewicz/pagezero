package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"
)

// Limits of the Manager.
const (
	// MaxDocBytes is the largest document sent to the server.
	MaxDocBytes = 4 << 20
	maxDocs     = 256
	// maxDiags bounds the diagnostics kept per file, maxItems the
	// completion items returned.
	maxDiags = 500
	maxItems = 200
	maxText  = 2000 // bytes of one diagnostic message or completion detail
)

// State is what the server is doing, as the Manager sees it.
type State int

// The states. Nothing runs in StateIdle: no process, no goroutine and no
// timer.
const (
	StateIdle       State = iota // no server (no C file open, or it was stopped for being idle)
	StateStarting                // the process is starting and initializing
	StateReady                   // the server answers
	StateRestarting              // the server died; it is started again after a delay
	StateFailed                  // the server died too often; no more tries until it is idle
)

// Status is a snapshot of the server's state. Detail is the raw reason of the
// last failure (exit status and the end of its standard error); the UI puts it
// in its own words.
type Status struct {
	Seq    uint64
	State  State
	Detail string
	// Reason is a short code of why the server stopped (a Reason constant),
	// for the UI to put in words; "" in the states that have no failure.
	Reason Reason
}

// Reason says in one word why the server stopped or did not start.
type Reason string

// The reasons.
const (
	ReasonNone       Reason = ""
	ReasonCannotRun  Reason = "cannot-run" // the program did not start
	ReasonInitFailed Reason = "init"       // it started but initialize failed
	ReasonNoAnswer   Reason = "no-answer"  // initialize timed out
	ReasonStopped    Reason = "stopped"    // it ended while running
	ReasonInternal   Reason = "internal"   // a bug in the manager
)

// Server is a running server process: Proc, or a stand-in in tests.
type Server interface {
	io.ReadWriteCloser
	Exited() <-chan struct{}
	ExitErr() error
	StderrTail() string
}

// Config configures a Manager.
type Config struct {
	// Program and Args start the server; Dir is its working folder and the
	// folder of the compile_commands.json that the manager writes (the
	// user's cache, never a project). Program comes from the user's settings
	// only.
	Program string
	Args    []string
	Dir     string
	// Trusted says that the user trusts the project folder (see
	// settings.Trust). Without it clangd is started with its configuration
	// files off, so a .clangd of the project (or of a folder above it) cannot
	// add flags; see DefaultArgs. Change it with SetTrusted.
	Trusted bool
	// Root is the project folder, sent as the workspace root. May be empty.
	Root string
	// Toolchain says which compiler a file is built with; false when it is
	// not known (the server then uses its own defaults).
	Toolchain func(path string) (Toolchain, bool)
	// Wake is called, from any goroutine, when diagnostics or the status
	// changed. May be nil.
	Wake func()
	// Launch starts the server; nil runs Program. Tests replace it.
	Launch func() (Server, error)

	// Timing; zero values give the defaults below.
	Idle           time.Duration // stop the server this long after the last file closed (60 s)
	Debounce       time.Duration // wait this long after an edit before sending it (150 ms)
	RequestTimeout time.Duration // initialize and completion (5 s; 3x for initialize)
	Backoff        time.Duration // first restart delay, doubled each time (500 ms)
	MaxBackoff     time.Duration // (30 s)
	MaxFailures    int           // give up after this many deaths in a row (5)
}

func (c *Config) defaults() {
	if c.Idle <= 0 {
		c.Idle = 60 * time.Second
	}
	if c.Debounce <= 0 {
		c.Debounce = 150 * time.Millisecond
	}
	if c.RequestTimeout <= 0 {
		c.RequestTimeout = 5 * time.Second
	}
	if c.Backoff <= 0 {
		c.Backoff = 500 * time.Millisecond
	}
	if c.MaxBackoff <= 0 {
		c.MaxBackoff = 30 * time.Second
	}
	if c.MaxFailures <= 0 {
		c.MaxFailures = 5
	}
}

// DefaultArgs returns the clangd arguments PageZero always uses: no
// background index and no clang-tidy keep memory and CPU low, and headers are
// never inserted behind the user's back. dbDir is the folder that holds
// compile_commands.json: clangd then takes the flags of every file from it
// and does not look for a compile_commands.json or compile_flags.txt of the
// project (it does so only when dbDir is not a folder, which is why an
// untrusted folder never gets an empty name, see Manager.dbDir). In a folder
// that is not trusted the configuration files (.clangd, and the user's
// config.yaml) are off, as a .clangd of a project can add compiler flags.
func DefaultArgs(dbDir string, trusted bool) []string {
	args := []string{"--background-index=false", "--clang-tidy=false", "--header-insertion=never", "--log=error", "-j=2"}
	if dbDir != "" {
		args = append(args, "--compile-commands-dir="+dbDir)
	}
	if !trusted {
		args = append(args, "--enable-config=false")
	}
	return args
}

// Severity of a diagnostic, as in the protocol.
type Severity int

// The severities.
const (
	SevError Severity = iota + 1
	SevWarning
	SevInfo
	SevHint
)

// Diag is a diagnostic mapped into the text the server saw. Lines and columns
// are 1-based; columns count bytes, and the end is exclusive.
type Diag struct {
	Line, Col       int
	EndLine, EndCol int
	Severity        Severity
	Message         string
	Source          string
	Code            string
}

// Item is one completion candidate.
type Item struct {
	Label  string // what the list shows
	Detail string
	Kind   int    // protocol CompletionItemKind
	Insert string // the text to insert (snippet syntax removed)
	// Start and End are the byte offsets, in the text the server saw, of the
	// text Insert replaces; both are -1 when the server gave no range.
	Start, End int
	sort       string
}

type doc struct {
	path, key string
	uri       string
	text      string     // what the server was told (when sent), or knows after replay
	idx       *LineIndex // of text
	version   int
	pending   *string // newer text not sent yet
	sent      bool    // didOpen sent to the current server
	diags     []Diag
}

// Manager runs one server for the open C files of the IDE. All methods are
// safe for use from several goroutines. Nothing runs until the first Open.
type Manager struct {
	cfg     Config
	trusted atomic.Bool // Config.Trusted, changed by SetTrusted
	emptyDB string      // a folder of ours with no database, see dbDir

	mu       sync.Mutex
	st       Status
	docs     map[string]*doc
	cl       *Client // the current client once initialized
	gen      int     // generation of the supervisor goroutine
	stop     chan struct{}
	done     chan struct{}
	shut     bool
	idleT    *time.Timer
	flushT   *time.Timer
	flushing bool
	timeouts int // requests in a row that got no answer
	diagSeq  uint64
}

// NewManager returns a manager. It does nothing until Open.
func NewManager(cfg Config) *Manager {
	cfg.defaults()
	m := &Manager{cfg: cfg, docs: map[string]*doc{}}
	m.trusted.Store(cfg.Trusted)
	return m
}

// SetTrusted tells the manager whether the project folder is trusted. When it
// changes while the server runs, the server is stopped and started again with
// the arguments for the new state, in the background; its files are sent
// again. Nothing happens while no server runs: the next start uses the new
// state.
func (m *Manager) SetTrusted(t bool) {
	if m.trusted.Swap(t) == t {
		return
	}
	m.mu.Lock()
	if m.stop == nil || m.shut {
		m.mu.Unlock()
		return
	}
	done := m.haltLocked()
	for _, d := range m.docs {
		d.sent = false
	}
	m.mu.Unlock()
	go func() {
		<-done
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.stop == nil && !m.shut && len(m.docs) > 0 {
			m.startLocked()
		}
	}()
}

// Trusted reports the state last given to the manager.
func (m *Manager) Trusted() bool { return m.trusted.Load() }

// dbDir is the folder given to clangd as --compile-commands-dir. Without a
// folder of our own (no user cache) an untrusted project would let clangd
// look for the project's compile_commands.json and compile_flags.txt, so an
// empty folder of ours stands in; it is removed by Shutdown.
func (m *Manager) dbDir() (string, error) {
	if m.cfg.Dir != "" || m.trusted.Load() {
		return m.cfg.Dir, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.emptyDB == "" {
		d, err := os.MkdirTemp("", "pagezero-clangd-")
		if err != nil {
			return "", err
		}
		m.emptyDB = d
	}
	return m.emptyDB, nil
}

func (m *Manager) wake() {
	if m.cfg.Wake != nil {
		m.cfg.Wake()
	}
}

// Status returns the state of the server.
func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.st
}

// DiagSeq grows whenever any diagnostics changed.
func (m *Manager) DiagSeq() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.diagSeq
}

func (m *Manager) setStatus(s State, detail string) {
	m.setStatusWhy(s, ReasonNone, detail)
}

// setStatusWhy sets the state with the reason of a failure. A server that is
// restarting, failed or gone has no say about the files any more: its
// diagnostics are dropped (the server publishes them again after a restart).
func (m *Manager) setStatusWhy(s State, why Reason, detail string) {
	m.st.Seq++
	m.st.State, m.st.Reason, m.st.Detail = s, why, detail
	if s == StateRestarting || s == StateFailed || s == StateIdle {
		had := false
		for _, d := range m.docs {
			if len(d.diags) > 0 {
				had = true
				d.diags = nil
			}
		}
		if had {
			m.diagSeq++
		}
	}
}

// Open tells the manager that a file is open with this text and starts the
// server when it is not running. It returns false when the file is refused
// (too large, or too many files).
func (m *Manager) Open(path, text string) bool {
	if len(text) > MaxDocBytes {
		return false
	}
	key := PathKey(path)
	m.mu.Lock()
	if m.shut || (len(m.docs) >= maxDocs && m.docs[key] == nil) {
		m.mu.Unlock()
		return false
	}
	if m.idleT != nil {
		m.idleT.Stop()
	}
	if d := m.docs[key]; d != nil {
		// Already open: this is an edit.
		m.mu.Unlock()
		m.SetText(path, text)
		return true
	}
	d := &doc{path: path, key: key, uri: PathToURI(path), text: text, idx: NewLineIndex(text)}
	m.docs[key] = d
	m.writeDBLocked()
	if m.cl != nil {
		m.sendOpenLocked(m.cl, d)
	} else {
		m.startLocked()
	}
	m.mu.Unlock()
	return true
}

// SetText gives the new text of an open file. The edit reaches the server
// after a short pause, as one incremental change.
func (m *Manager) SetText(path, text string) {
	if len(text) > MaxDocBytes {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	d := m.docs[PathKey(path)]
	if d == nil {
		return
	}
	if text == d.text {
		d.pending = nil
		return
	}
	d.pending = &text
	if m.cl == nil || m.flushing {
		return
	}
	m.flushing = true
	if m.flushT == nil {
		m.flushT = time.AfterFunc(m.cfg.Debounce, m.flush)
	} else {
		m.flushT.Reset(m.cfg.Debounce)
	}
}

func (m *Manager) flush() {
	m.mu.Lock()
	m.flushing = false
	m.flushLocked()
	m.mu.Unlock()
}

// flushLocked sends every pending edit.
func (m *Manager) flushLocked() {
	cl := m.cl
	for _, d := range m.docs {
		if d.pending == nil {
			continue
		}
		text := *d.pending
		d.pending = nil
		if cl == nil || !d.sent {
			d.text, d.idx = text, NewLineIndex(text) // the replay sends it whole
			continue
		}
		ch, ok := Diff(d.idx, d.text, text)
		d.text, d.idx = text, NewLineIndex(text)
		if !ok {
			continue
		}
		d.version++
		err := cl.Notify("textDocument/didChange", map[string]any{
			"textDocument":   map[string]any{"uri": d.uri, "version": d.version},
			"contentChanges": []any{map[string]any{"range": ch.Range, "text": ch.Text}},
		})
		if err != nil {
			cl.Close() // it does not read: restart it
			return
		}
	}
}

// Close tells the manager that a file was closed. When the last one is, the
// server is stopped after the idle time.
func (m *Manager) Close(path string) {
	key := PathKey(path)
	m.mu.Lock()
	d := m.docs[key]
	if d == nil {
		m.mu.Unlock()
		return
	}
	delete(m.docs, key)
	if m.cl != nil && d.sent {
		_ = m.cl.Notify("textDocument/didClose", map[string]any{"textDocument": map[string]any{"uri": d.uri}})
	}
	had := len(d.diags) > 0
	if had {
		m.diagSeq++
	}
	m.writeDBLocked()
	if len(m.docs) == 0 {
		switch {
		case m.stop != nil:
			if m.idleT == nil {
				m.idleT = time.AfterFunc(m.cfg.Idle, m.idleExpired)
			} else {
				m.idleT.Reset(m.cfg.Idle)
			}
		case m.st.State != StateIdle:
			m.setStatus(StateIdle, "") // a failed server is forgotten
		}
	}
	m.mu.Unlock()
	if had {
		m.wake()
	}
}

func (m *Manager) idleExpired() {
	m.mu.Lock()
	if len(m.docs) > 0 || m.stop == nil {
		m.mu.Unlock()
		return
	}
	done := m.haltLocked()
	m.mu.Unlock()
	<-done
	m.mu.Lock()
	if m.stop == nil { // nobody started it again meanwhile
		m.setStatus(StateIdle, "")
	}
	m.mu.Unlock()
	m.wake()
}

// haltLocked asks the supervisor to end and returns a channel closed when it
// has. The manager is then idle: Open starts a new supervisor.
func (m *Manager) haltLocked() <-chan struct{} {
	if m.stop == nil {
		c := make(chan struct{})
		close(c)
		return c
	}
	close(m.stop)
	done := m.done
	m.stop, m.done, m.cl = nil, nil, nil
	m.gen++
	m.timeouts = 0
	return done
}

// Shutdown stops the server for good; it waits a few seconds for a polite
// exit. The manager is unusable afterwards.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	m.shut = true
	for _, t := range []*time.Timer{m.idleT, m.flushT} {
		if t != nil {
			t.Stop()
		}
	}
	done := m.haltLocked()
	m.mu.Unlock()
	select {
	case <-done:
	case <-time.After(4 * time.Second):
	}
	m.mu.Lock()
	if m.emptyDB != "" {
		_ = os.RemoveAll(m.emptyDB)
		m.emptyDB = ""
	}
	m.mu.Unlock()
}

// startLocked starts the supervisor unless it runs.
func (m *Manager) startLocked() {
	if m.stop != nil || m.shut {
		return
	}
	m.gen++
	m.stop, m.done = make(chan struct{}), make(chan struct{})
	m.setStatus(StateStarting, "")
	go m.supervise(m.gen, m.stop, m.done)
	go m.wake()
}

// writeDBLocked writes compile_commands.json for the open files into the
// cache folder. Failing to write it is not an error: the flags are also sent
// to the server directly.
func (m *Manager) writeDBLocked() {
	if m.cfg.Dir == "" || m.cfg.Toolchain == nil {
		return
	}
	var cmds []Command
	keys := make([]string, 0, len(m.docs))
	for k := range m.docs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if tc, ok := m.cfg.Toolchain(m.docs[k].path); ok {
			cmds = append(cmds, tc.CommandFor(m.docs[k].path))
		}
	}
	_ = WriteCompileCommands(m.cfg.Dir, cmds)
}

// sendOpenLocked tells the server about the compile command and the text of a
// file.
func (m *Manager) sendOpenLocked(cl *Client, d *doc) {
	if d.pending != nil {
		d.text, d.idx, d.pending = *d.pending, NewLineIndex(*d.pending), nil
	}
	if m.cfg.Toolchain != nil {
		if tc, ok := m.cfg.Toolchain(d.path); ok {
			c := tc.CommandFor(d.path)
			_ = cl.Notify("workspace/didChangeConfiguration", map[string]any{
				"settings": map[string]any{"compilationDatabaseChanges": map[string]any{
					d.path: map[string]any{"workingDirectory": c.Directory, "compilationCommand": c.Arguments},
				}},
			})
		}
	}
	d.version++
	err := cl.Notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{
		"uri": d.uri, "languageId": languageID(d.path), "version": d.version, "text": d.text,
	}})
	if err != nil {
		cl.Close()
		return
	}
	d.sent = true
}

func languageID(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".cc", ".cpp", ".cxx", ".hpp":
		return "cpp"
	}
	return "c"
}

// supervise runs the server, and runs it again with a growing delay when it
// dies, until stop is closed or it died too often.
func (m *Manager) supervise(gen int, stop <-chan struct{}, done chan<- struct{}) {
	defer close(done)
	defer func() {
		if r := recover(); r != nil { // a bug here must not take the IDE down
			m.mu.Lock()
			if m.gen == gen {
				m.setStatusWhy(StateFailed, ReasonInternal, fmt.Sprint("internal error: ", r))
				m.stop, m.done, m.cl = nil, nil, nil
			}
			m.mu.Unlock()
			m.wake()
		}
	}()
	failures := 0
	for {
		began := time.Now()
		why, reason := m.runOnce(gen, stop)
		select {
		case <-stop:
			return
		default:
		}
		if time.Since(began) > 30*time.Second {
			failures = 0
		}
		failures++
		m.mu.Lock()
		if m.gen != gen {
			m.mu.Unlock()
			return
		}
		if failures >= m.cfg.MaxFailures {
			m.setStatusWhy(StateFailed, why, reason)
			m.stop, m.done, m.cl = nil, nil, nil // idle expiry or a new Open starts afresh
			if len(m.docs) == 0 {
				m.setStatus(StateIdle, "")
			}
			m.mu.Unlock()
			m.wake()
			return
		}
		m.setStatusWhy(StateRestarting, why, reason)
		m.mu.Unlock()
		m.wake()
		delay := min(m.cfg.Backoff<<(failures-1), m.cfg.MaxBackoff)
		t := time.NewTimer(delay)
		select {
		case <-stop:
			t.Stop()
			return
		case <-t.C:
		}
	}
}

// handler receives what one server instance sends.
type handler struct {
	m   *Manager
	gen int
}

func (h handler) Notification(method string, params json.RawMessage) {
	if method == "textDocument/publishDiagnostics" {
		h.m.onDiagnostics(h.gen, params)
	}
}

func (h handler) Request(method string, params json.RawMessage) (any, error) {
	switch method {
	case "window/workDoneProgress/create", "client/registerCapability", "client/unregisterCapability":
		return nil, nil
	}
	return nil, &ResponseError{Code: CodeMethodNotFound, Message: "method not supported: " + method}
}

// runOnce starts the server and serves it until it ends. It returns why it
// ended, for a message.
func (m *Manager) runOnce(gen int, stop <-chan struct{}) (Reason, string) {
	launch := m.cfg.Launch
	if launch == nil {
		launch = func() (Server, error) {
			if m.cfg.Dir != "" {
				if err := os.MkdirAll(m.cfg.Dir, 0o700); err != nil {
					return nil, err
				}
			}
			db, err := m.dbDir()
			if err != nil {
				return nil, err
			}
			p, err := StartProc(m.cfg.Program, append(DefaultArgs(db, m.trusted.Load()), m.cfg.Args...), m.cfg.Dir)
			if err != nil {
				return nil, err
			}
			return p, nil
		}
	}
	srv, err := launch()
	if err != nil {
		return ReasonCannotRun, "cannot start: " + err.Error()
	}
	cl := NewClient(srv, handler{m, gen})
	why := func(err error) string {
		select {
		case <-srv.Exited():
		case <-time.After(300 * time.Millisecond):
		}
		var parts []string
		if err != nil && !errors.Is(err, ErrClosed) {
			parts = append(parts, err.Error())
		}
		select {
		case <-srv.Exited():
			if e := srv.ExitErr(); e != nil {
				parts = append(parts, e.Error())
			}
		default:
		}
		if t := srv.StderrTail(); t != "" {
			parts = append(parts, t)
		}
		if len(parts) == 0 {
			return "the server stopped"
		}
		return strings.Join(parts, ": ")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*m.cfg.RequestTimeout)
	err = cl.Call(ctx, "initialize", m.initParams(), nil)
	cancel()
	if err != nil {
		cl.Close()
		code := ReasonInitFailed
		if errors.Is(err, context.DeadlineExceeded) {
			code = ReasonNoAnswer
		}
		return code, "initialize failed: " + why(err)
	}
	if cl.Notify("initialized", map[string]any{}) != nil {
		cl.Close()
		return ReasonStopped, why(cl.Err())
	}
	m.mu.Lock()
	if m.gen != gen {
		m.mu.Unlock()
		m.goodbye(cl, srv)
		return ReasonNone, ""
	}
	m.cl, m.timeouts = cl, 0
	m.setStatus(StateReady, "")
	keys := make([]string, 0, len(m.docs))
	for k := range m.docs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		m.sendOpenLocked(cl, m.docs[k])
	}
	m.mu.Unlock()
	m.wake()

	select {
	case <-stop:
		m.goodbye(cl, srv)
		return ReasonNone, ""
	case <-cl.Done():
	}
	m.mu.Lock()
	if m.gen == gen {
		m.cl = nil
		for _, d := range m.docs {
			d.sent = false
		}
	}
	m.mu.Unlock()
	reason := why(cl.Err())
	cl.Close()
	return ReasonStopped, reason
}

// goodbye ends a server politely, then by force.
func (m *Manager) goodbye(cl *Client, srv Server) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	_ = cl.Call(ctx, "shutdown", nil, nil)
	cancel()
	_ = cl.Notify("exit", nil)
	select {
	case <-srv.Exited():
	case <-time.After(time.Second):
	}
	cl.Close()
}

func (m *Manager) initParams() map[string]any {
	p := map[string]any{
		"processId":  os.Getpid(),
		"clientInfo": map[string]any{"name": "PageZero"},
		"capabilities": map[string]any{
			"general": map[string]any{"positionEncodings": []string{"utf-16"}},
			"textDocument": map[string]any{
				"synchronization":    map[string]any{"didSave": false},
				"publishDiagnostics": map[string]any{},
				"completion": map[string]any{"completionItem": map[string]any{
					"snippetSupport": false, "documentationFormat": []string{"plaintext"},
				}},
			},
		},
	}
	if m.cfg.Root != "" {
		p["rootUri"] = PathToURI(m.cfg.Root)
	} else {
		p["rootUri"] = nil
	}
	return p
}

// onDiagnostics validates and stores a publishDiagnostics notification.
func (m *Manager) onDiagnostics(gen int, params json.RawMessage) {
	var p struct {
		URI         string `json:"uri"`
		Version     *int   `json:"version"`
		Diagnostics []struct {
			Range    Range           `json:"range"`
			Severity int             `json:"severity"`
			Code     json.RawMessage `json:"code"`
			Source   string          `json:"source"`
			Message  string          `json:"message"`
			Related  []struct {
				Location struct {
					URI string `json:"uri"`
				} `json:"location"`
			} `json:"relatedInformation"`
		} `json:"diagnostics"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	path, err := URIToPath(p.URI)
	if err != nil {
		return
	}
	m.mu.Lock()
	d := m.docs[PathKey(path)]
	if d == nil || m.gen != gen || (p.Version != nil && *p.Version < d.version) {
		m.mu.Unlock()
		return
	}
	var out []Diag
	for _, x := range p.Diagnostics {
		if len(out) >= maxDiags {
			break
		}
		a, b := d.idx.Offset(x.Range.Start), d.idx.Offset(x.Range.End)
		if b < a {
			b = a
		}
		sp, ep := d.idx.Position(a), d.idx.Position(b)
		sev := Severity(x.Severity)
		if sev < SevError || sev > SevHint {
			sev = SevError
		}
		code := cleanCode(string(x.Code))
		if code == "array_incomplete_or_sizeless_type" {
			var headers []string
			for i, r := range x.Related {
				if i >= 8 {
					break
				}
				if hp, err := URIToPath(r.Location.URI); err == nil {
					headers = append(headers, hp)
				}
			}
			headers = append(headers, textHeaders(x.Message)...)
			var sys []string
			if m.cfg.Toolchain != nil {
				if tc, ok := m.cfg.Toolchain(d.path); ok {
					sys = tc.SystemDirs()
				}
			}
			if hiddenCode(code, x.Message, headers, sys) {
				continue
			}
		}
		out = append(out, Diag{
			Line: sp.Line + 1, Col: d.idx.ByteCol(sp) + 1,
			EndLine: ep.Line + 1, EndCol: d.idx.ByteCol(ep) + 1,
			Severity: sev, Message: clip(x.Message), Source: clip(x.Source), Code: code,
		})
	}
	d.diags = out
	m.diagSeq++
	m.mu.Unlock()
	m.wake()
}

// clip bounds a string from the server and makes it valid UTF-8.
// cleanCode makes a diagnostic code safe to show: no quotes around it, no
// invalid UTF-8, no control characters, at most 64 bytes cut on a rune
// boundary.
func cleanCode(raw string) string {
	raw = strings.Trim(raw, `"`)
	var b strings.Builder
	for _, r := range raw {
		if r == utf8.RuneError || unicode.IsControl(r) {
			continue
		}
		if b.Len()+utf8.RuneLen(r) > 64 {
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}

func clip(s string) string {
	if len(s) > maxText {
		s = s[:maxText]
	}
	return strings.ToValidUTF8(s, "?")
}

// Diagnostics returns a copy of the diagnostics of a file.
func (m *Manager) Diagnostics(path string) []Diag {
	m.mu.Lock()
	defer m.mu.Unlock()
	if d := m.docs[PathKey(path)]; d != nil {
		return append([]Diag(nil), d.diags...)
	}
	return nil
}

// ErrNotReady is returned when the server cannot take a request now.
var ErrNotReady = errors.New("lsp: the server is not ready")

// Complete asks for completions at a byte offset of the text last given with
// Open or SetText. done is called once, from another goroutine, with the
// items or an error; it is not called when Complete itself returns an error.
// A server that does not answer twice in a row is restarted.
func (m *Manager) Complete(path string, offset int, done func([]Item, error)) error {
	m.mu.Lock()
	d := m.docs[PathKey(path)]
	if d == nil || m.cl == nil || !d.sent {
		m.mu.Unlock()
		return ErrNotReady
	}
	m.flushLocked()
	cl, idx, uri := m.cl, d.idx, d.uri
	pos := idx.Position(offset)
	m.mu.Unlock()
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done(nil, fmt.Errorf("lsp: internal error: %v", r))
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), m.cfg.RequestTimeout)
		defer cancel()
		var raw json.RawMessage
		err := cl.Call(ctx, "textDocument/completion", map[string]any{
			"textDocument": map[string]any{"uri": uri},
			"position":     pos,
		}, &raw)
		m.mu.Lock()
		switch {
		case err == nil:
			m.timeouts = 0
		case errors.Is(err, ErrTimeout):
			if m.timeouts++; m.timeouts >= 2 && m.cl == cl {
				cl.Close() // hung: the supervisor starts it again
			}
		}
		m.mu.Unlock()
		if err != nil {
			done(nil, err)
			return
		}
		done(parseCompletion(raw, idx), nil)
	}()
	return nil
}

// parseCompletion reads a completion result: null, a list of items or a
// CompletionList. It never fails: items that do not parse are dropped.
func parseCompletion(raw json.RawMessage, idx *LineIndex) []Item {
	if len(raw) == 0 {
		return nil
	}
	var list []json.RawMessage
	if raw[0] == '[' {
		if json.Unmarshal(raw, &list) != nil {
			return nil
		}
	} else {
		var l struct {
			Items []json.RawMessage `json:"items"`
		}
		if json.Unmarshal(raw, &l) != nil {
			return nil
		}
		list = l.Items
	}
	var items []Item
	for _, r := range list {
		if len(items) >= maxItems {
			break
		}
		var x struct {
			Label      string `json:"label"`
			Kind       int    `json:"kind"`
			Detail     string `json:"detail"`
			SortText   string `json:"sortText"`
			InsertText string `json:"insertText"`
			Format     int    `json:"insertTextFormat"`
			TextEdit   *struct {
				Range   Range  `json:"range"`
				NewText string `json:"newText"`
			} `json:"textEdit"`
		}
		if json.Unmarshal(r, &x) != nil {
			continue
		}
		label := strings.Trim(clip(x.Label), " \t•·")
		if label == "" {
			continue
		}
		it := Item{Label: label, Detail: clip(x.Detail), Kind: x.Kind, Start: -1, End: -1, sort: x.SortText}
		ins := x.InsertText
		if x.TextEdit != nil {
			ins = x.TextEdit.NewText
			a, b := idx.Offset(x.TextEdit.Range.Start), idx.Offset(x.TextEdit.Range.End)
			if a <= b {
				it.Start, it.End = a, b
			}
		}
		if ins == "" {
			ins = label
		}
		if x.Format == 2 {
			ins = StripSnippet(ins)
		}
		it.Insert = clip(ins)
		items = append(items, it)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].sort < items[j].sort })
	return items
}

// StripSnippet turns snippet syntax into plain text: "$1" and "$0" vanish,
// "${1:name}" becomes "name", and a backslash escapes $, } and \.
func StripSnippet(s string) string {
	var b strings.Builder
	depth := 0 // inside ${...}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && (s[i+1] == '$' || s[i+1] == '}' || s[i+1] == '\\'):
			i++
			b.WriteByte(s[i])
		case c == '$' && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9':
			for i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9' {
				i++
			}
		case c == '$' && i+1 < len(s) && s[i+1] == '{':
			depth++
			i++
			for i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '9' {
				i++
			}
			if i+1 < len(s) && s[i+1] == ':' {
				i++
			}
		case c == '}' && depth > 0:
			depth--
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}
