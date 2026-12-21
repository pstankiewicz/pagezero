package ui

import (
	"encoding/json"
	"errors"
	"image"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/key"

	"pagezero/internal/i18n"
	"pagezero/internal/ide"
	"pagezero/internal/lsp"
	"pagezero/internal/problems"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

// fakeServer is an in-memory language server: it reports an error on every
// "BAD" in an opened file and answers completions with two items.
type fakeServer struct {
	in      *io.PipeReader // what the client writes
	inW     *io.PipeWriter
	out     *io.PipeReader // what the client reads
	outW    *io.PipeWriter
	exited  chan struct{}
	mu      sync.Mutex
	opened  []string
	changed int
}

func newFakeServer() *fakeServer {
	f := &fakeServer{exited: make(chan struct{})}
	f.in, f.inW = io.Pipe()
	f.out, f.outW = io.Pipe()
	go f.serve()
	return f
}

func (f *fakeServer) Read(b []byte) (int, error)  { return f.out.Read(b) }
func (f *fakeServer) Write(b []byte) (int, error) { return f.inW.Write(b) }
func (f *fakeServer) Close() error {
	f.inW.Close()
	f.outW.Close()
	return nil
}
func (f *fakeServer) Exited() <-chan struct{} { return f.exited }
func (f *fakeServer) ExitErr() error          { return nil }
func (f *fakeServer) StderrTail() string      { return "" }

func (f *fakeServer) send(v any) {
	b, _ := json.Marshal(v)
	_ = lsp.WriteFrame(f.outW, b)
}

func (f *fakeServer) serve() {
	defer close(f.exited)
	r := lsp.NewReader(f.in)
	texts := map[string]string{}
	for {
		body, err := lsp.ReadFrame(r)
		if err != nil {
			return
		}
		var m lsp.Message
		if json.Unmarshal(body, &m) != nil {
			return
		}
		switch m.Method {
		case "initialize", "shutdown":
			f.send(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(m.ID), "result": map[string]any{"capabilities": map[string]any{}}})
		case "exit":
			return
		case "textDocument/didOpen", "textDocument/didChange":
			var p struct {
				TextDocument struct{ URI, Text string } `json:"textDocument"`
				Changes      []struct {
					Range lsp.Range
					Text  string
				} `json:"contentChanges"`
			}
			_ = json.Unmarshal(m.Params, &p)
			uri := p.TextDocument.URI
			if m.Method == "textDocument/didOpen" {
				texts[uri] = p.TextDocument.Text
				f.mu.Lock()
				f.opened = append(f.opened, uri)
				f.mu.Unlock()
			} else {
				f.mu.Lock()
				f.changed++
				f.mu.Unlock()
				for _, c := range p.Changes {
					x := lsp.NewLineIndex(texts[uri])
					texts[uri] = texts[uri][:x.Offset(c.Range.Start)] + c.Text + texts[uri][x.Offset(c.Range.End):]
				}
			}
			x := lsp.NewLineIndex(texts[uri])
			var ds []any
			for off := 0; ; {
				i := strings.Index(texts[uri][off:], "BAD")
				if i < 0 {
					break
				}
				a := off + i
				ds = append(ds, map[string]any{"range": lsp.Range{Start: x.Position(a), End: x.Position(a + 3)},
					"severity": 1, "message": "bad word", "source": "fake"})
				off = a + 3
			}
			f.send(map[string]any{"jsonrpc": "2.0", "method": "textDocument/publishDiagnostics",
				"params": map[string]any{"uri": uri, "diagnostics": ds}})
		case "textDocument/hover":
			var p struct {
				Position lsp.Position `json:"position"`
			}
			_ = json.Unmarshal(m.Params, &p)
			var res any // nothing on the first line
			if p.Position.Line > 0 {
				res = map[string]any{"contents": map[string]any{"kind": "plaintext", "value": "fake hover"}}
			}
			f.send(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(m.ID), "result": res})
		case "textDocument/completion":
			f.send(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(m.ID), "result": []any{
				map[string]any{"label": "printf(const char *, ...)", "detail": "int", "insertText": "printf"},
				map[string]any{"label": "puts(const char *)", "insertText": "puts"},
			}})
		}
	}
}

func lspHarness(t *testing.T, root string, srv *fakeServer) *harness {
	t.Helper()
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	deps := ide.DefaultDeps()
	deps.LoadSettings = func() (settings.Settings, error) { return settings.Default(), nil }
	opts := Options{Tr: tr, Path: root, Deps: &deps, Config: &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}}
	h := &harness{t: t, size: image.Pt(1100, 640)}
	h.s = newState(opts, func() {})
	h.s.lsp.mk = func(_ settings.Settings, ws ide.Workspace, wake func()) (*lsp.Manager, error) {
		return lsp.NewManager(lsp.Config{
			Root: ws.Root, Debounce: 10 * time.Millisecond, RequestTimeout: 3 * time.Second,
			Toolchain: ide.ClangdToolchain(settings.Default(), toolchain.Programs{}, ws),
			Wake:      wake,
			Launch:    func() (lsp.Server, error) { return srv, nil },
		}), nil
	}
	t.Cleanup(h.s.lspShutdown)
	h.frame()
	h.frame()
	h.waitLoaded()
	return h
}

func TestLSPDiagnosticsSquigglesAndCompletion(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nlanguage = \"c\"\ncompiler = \"cc65\"\nsources = [\"src/main.c\"]\n",
		"src/main.c":    "int é;\nint BAD;\n\n",
	})
	srv := newFakeServer()
	h := lspHarness(t, root, srv)
	h.waitFor("main.c shown", func() bool { return strings.HasSuffix(h.s.doc.Path, "main.c") })

	// Diagnostics arrive: a problem in the list and an underline.
	h.waitFor("the problem", func() bool { return h.s.probs.Len() == 1 })
	p := h.s.probs.At(0)
	if p.File != "src/main.c" || p.Line != 2 || p.Col != 5 || p.Tool != "clangd" || p.Message != "bad word" {
		t.Fatalf("problem %+v", p)
	}
	var sq []int
	for _, s := range h.s.ed.Squiggles(1, nil) {
		sq = append(sq, s.Start, s.End)
	}
	if len(sq) != 2 || sq[0] != 4 || sq[1] != 7 {
		t.Fatalf("squiggles %v", sq)
	}
	if got := h.s.lspStatusText(); got != "clangd" {
		t.Fatalf("status text %q", got)
	}

	// Build errors and editor problems live side by side.
	h.s.probs.Set([]problems.Problem{{File: "src/main.c", Line: 1, Severity: toolchain.Error, Message: "build"}})
	if h.s.probs.Len() != 2 {
		t.Fatalf("len %d", h.s.probs.Len())
	}

	// Editing sends an incremental change and the diagnostics follow.
	h.s.ed.SetCaret(len("int é;\nint BAD;\n"))
	h.router.Queue(key.EditEvent{Text: "B"})
	h.frame()
	h.router.Queue(key.EditEvent{Text: "A"})
	h.frame()
	h.router.Queue(key.EditEvent{Text: "D"})
	h.waitFor("a second problem", func() bool { return h.s.probs.Len() == 3 })
	srv.mu.Lock()
	changes := srv.changed
	srv.mu.Unlock()
	if changes == 0 {
		t.Fatal("no didChange reached the server")
	}

	// Completion: type a word, ask with Ctrl+Space, take the first item.
	h.s.ed.SetCaret(len("int é;\nint BAD;\nBAD"))
	for _, c := range "\npri" {
		h.router.Queue(key.EditEvent{Text: string(c)})
		h.frame()
	}
	h.waitFor("the popup", func() bool { return h.s.ed.CompletionOpen() })
	h.press(key.NameReturn, 0)
	if !strings.HasSuffix(string(h.s.doc.Buf.Bytes()), "\nprintf\n") {
		t.Fatalf("text %q", h.s.doc.Buf.Bytes())
	}
}

func TestLSPStaysOffWithoutCFiles(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nsources = [\"game.bas\"]\n",
		"game.bas":      "10 print \"hi\"\n",
	})
	srv := newFakeServer()
	h := lspHarness(t, root, srv)
	for range 5 {
		h.frame()
	}
	if h.s.lsp.mgr != nil || h.s.lspStatusText() != "" {
		t.Fatal("a manager was made without a C file")
	}
	srv.mu.Lock()
	n := len(srv.opened)
	srv.mu.Unlock()
	if n != 0 {
		t.Fatal("the server was told about a file")
	}
}

func TestLSPOffWithoutConfigOrWhenDisabled(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nlanguage = \"c\"\nsources = [\"m.c\"]\n",
		"m.c":           "int BAD;\n",
	})
	tr, _ := i18n.New("en")
	run := func(name string, withCfg bool, set settings.Settings) {
		deps := ide.DefaultDeps()
		deps.LoadSettings = func() (settings.Settings, error) { return set, nil }
		opts := Options{Tr: tr, Path: root, Deps: &deps}
		if withCfg {
			opts.Config = &ide.UserConfig{Dir: filepath.Join(t.TempDir(), "cfg")}
		}
		h := &harness{t: t, size: image.Pt(900, 500)}
		h.s = newState(opts, func() {})
		h.s.lsp.mk = func(settings.Settings, ide.Workspace, func()) (*lsp.Manager, error) {
			if !set.LSP.Disabled {
				t.Errorf("%s: a manager was made", name)
			}
			return ide.NewClangd(set, ide.Workspace{}, nil)
		}
		for range 3 {
			h.frame()
		}
		if h.s.lsp.mgr != nil {
			t.Errorf("%s: a manager exists", name)
		}
	}
	run("no config folder", false, settings.Default())
	off := settings.Default()
	off.LSP.Disabled = true
	run("disabled", true, off)
}

// A late answer to an old completion request must not replace the answer of
// a newer one that has not been shown yet.
func TestLSPStaleCompletionAnswerKeepsTheNewer(t *testing.T) {
	var l lspState
	l.storeResult(&complRes{req: &complReq{id: 4}})
	l.storeResult(&complRes{req: &complReq{id: 3}})
	if r := l.res.Load(); r == nil || r.req.id != 4 {
		t.Fatalf("kept %+v, want request 4", r)
	}
	l.storeResult(&complRes{req: &complReq{id: 5}})
	if r := l.res.Load(); r.req.id != 5 {
		t.Fatalf("kept %d, want 5", r.req.id)
	}
}

// C47-P3, P4 and P5: a failed server says a short translated reason in the
// status line, the raw text goes to the Problems panel, the restart command
// starts it again and the old diagnostics are gone.
func TestLSPFailureReasonAndRestart(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nlanguage = \"c\"\ncompiler = \"cc65\"\nsources = [\"src/main.c\"]\n",
		"src/main.c":    "int BAD;\n",
	})
	srv := newFakeServer()
	var broken atomic.Bool
	broken.Store(true)
	h := lspHarness(t, root, srv)
	h.s.lsp.mk = func(_ settings.Settings, ws ide.Workspace, wake func()) (*lsp.Manager, error) {
		return lsp.NewManager(lsp.Config{
			Root: ws.Root, Debounce: 10 * time.Millisecond, RequestTimeout: time.Second,
			Backoff: time.Millisecond, MaxBackoff: time.Millisecond, MaxFailures: 2,
			Toolchain: ide.ClangdToolchain(settings.Default(), toolchain.Programs{}, ws),
			Wake:      wake,
			Launch: func() (lsp.Server, error) {
				if broken.Load() {
					return nil, errors.New("secret-go-error-text")
				}
				return newFakeServer(), nil
			},
		}), nil
	}
	h.s.lspReset()
	h.waitFor("failed state", func() bool { return h.s.lsp.stat.State == lsp.StateFailed })
	if strings.Contains(h.s.status, "secret-go-error-text") || !strings.Contains(h.s.status, "did not start") {
		t.Fatalf("status %q", h.s.status)
	}
	raw := false
	for i := 0; i < h.s.probs.Len(); i++ {
		if p := h.s.probs.At(i); strings.Contains(p.Message, "secret-go-error-text") && p.Tool == "clangd" {
			raw = true
		}
	}
	if !raw {
		t.Fatal("the raw text is not in the Problems panel")
	}
	if on, _ := h.s.cmdState(ide.CmdLSPRestart); !on {
		t.Fatal("lsp.restart is off with a C file open")
	}
	broken.Store(false)
	h.s.runCommand(ide.CmdLSPRestart)
	h.waitFor("diagnostics after the restart", func() bool { return h.s.lsp.stat.State == lsp.StateReady && h.s.probs.Len() == 1 })
	if p := h.s.probs.At(0); p.Message != "bad word" {
		t.Fatalf("problem %+v", p)
	}
}
