package lspserver

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/cli"
	"pagezero/internal/lsp"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

const tomlOne = "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"main.asm\"]\n"

type rig struct {
	t       *testing.T
	root    string
	in      *io.PipeWriter
	msgs    chan json.RawMessage
	done    chan int
	next    int
	mu      sync.Mutex
	pending []json.RawMessage // notifications seen while waiting for a response
	builds  int
	buildFn func() (*build.Result, error)
}

type rigOpts struct {
	files     map[string]string
	untrusted bool
	init      map[string]any
	noInit    bool
	noDir     bool
}

func writeFiles(t *testing.T, files map[string]string) string {
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func newRig(t *testing.T, o rigOpts) *rig {
	t.Helper()
	if o.files == nil {
		o.files = map[string]string{"pagezero.toml": tomlOne, "main.asm": "* = $c000\nstart lda #1\n sta $d020\n rts\n"}
	}
	root := writeFiles(t, o.files)
	r := &rig{t: t, root: root, msgs: make(chan json.RawMessage, 256), done: make(chan int, 1)}
	set := settings.Default()
	if !o.untrusted {
		set.Trust.Folders = []string{root}
	}
	env := cli.Env{
		LoadSettings: func() (settings.Settings, error) { return set, nil },
		Build: func(ctx context.Context, p *project.Project, target string, bo build.Options) (*build.Result, error) {
			r.mu.Lock()
			r.builds++
			fn := r.buildFn
			r.mu.Unlock()
			if fn != nil {
				return fn()
			}
			return &build.Result{Target: target, OK: true}, nil
		},
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	r.in = inW
	srv := New(Config{Env: env, Version: "test", Debounce: 40 * time.Millisecond, Stderr: io.Discard}, outW)
	go func() {
		code := srv.Serve(inR)
		outW.Close()
		r.done <- code
	}()
	go func() {
		br := lsp.NewReader(outR)
		for {
			b, err := lsp.ReadFrame(br)
			if err != nil {
				close(r.msgs)
				return
			}
			r.msgs <- b
		}
	}()
	t.Cleanup(func() { inW.Close() })
	if !o.noInit {
		params := map[string]any{"rootUri": pathToURI(root), "capabilities": map[string]any{}}
		if o.init != nil {
			params["initializationOptions"] = o.init
		}
		r.call("initialize", params)
		r.notify("initialized", map[string]any{})
	}
	return r
}

func (r *rig) write(v any) {
	r.t.Helper()
	b, _ := json.Marshal(v)
	if err := lsp.WriteFrame(r.in, b); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) notify(method string, params any) {
	r.write(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
}

type reply struct {
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

func (r *rig) call(method string, params any) reply {
	r.t.Helper()
	r.next++
	id := r.next
	r.write(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	for {
		select {
		case b, ok := <-r.msgs:
			if !ok {
				r.t.Fatalf("%s: the server closed the output", method)
			}
			var m struct {
				ID     *int            `json:"id"`
				Method string          `json:"method"`
				Result json.RawMessage `json:"result"`
				Error  *rpcError       `json:"error"`
			}
			_ = json.Unmarshal(b, &m)
			if m.ID != nil && *m.ID == id && m.Method == "" {
				return reply{m.Result, m.Error}
			}
			r.pending = append(r.pending, b)
		case <-time.After(20 * time.Second):
			r.t.Fatalf("%s: no answer", method)
		}
	}
}

// ok calls and fails on a protocol error; result decoded into v.
func (r *rig) ok(method string, params, v any) {
	r.t.Helper()
	x := r.call(method, params)
	if x.Error != nil {
		r.t.Fatalf("%s: %+v", method, x.Error)
	}
	if v != nil && string(x.Result) != "null" {
		if err := json.Unmarshal(x.Result, v); err != nil {
			r.t.Fatalf("%s: %v in %s", method, err, x.Result)
		}
	}
}

// waitNote returns the next notification of a method whose params satisfy ok.
func (r *rig) waitNote(method string, ok func(params json.RawMessage) bool) json.RawMessage {
	r.t.Helper()
	check := func(b json.RawMessage) (json.RawMessage, bool) {
		var m struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		_ = json.Unmarshal(b, &m)
		if m.Method == method && (ok == nil || ok(m.Params)) {
			return m.Params, true
		}
		return nil, false
	}
	for i, b := range r.pending {
		if p, hit := check(b); hit {
			r.pending = append(r.pending[:i], r.pending[i+1:]...)
			return p
		}
	}
	for {
		select {
		case b, open := <-r.msgs:
			if !open {
				r.t.Fatalf("no %s", method)
			}
			if p, hit := check(b); hit {
				return p
			}
		case <-time.After(10 * time.Second):
			r.t.Fatalf("no %s", method)
		}
	}
}

func (r *rig) uri(rel string) string {
	return pathToURI(filepath.Join(r.root, filepath.FromSlash(rel)))
}

func (r *rig) open(rel, langID, text string) string {
	u := r.uri(rel)
	r.notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{"uri": u, "languageId": langID, "version": 1, "text": text}})
	return u
}

func pos(line, ch int) map[string]any { return map[string]any{"line": line, "character": ch} }

func at(uri string, line, ch int) map[string]any {
	return map[string]any{"textDocument": map[string]any{"uri": uri}, "position": pos(line, ch)}
}

func (r *rig) diagsOf(uri string) []diagnostic {
	var p struct {
		Diagnostics []diagnostic `json:"diagnostics"`
	}
	b := r.waitNote("textDocument/publishDiagnostics", func(b json.RawMessage) bool {
		var q struct{ URI string }
		_ = json.Unmarshal(b, &q)
		return q.URI == uri
	})
	_ = json.Unmarshal(b, &p)
	return p.Diagnostics
}

func hasText(v any, sub string) bool {
	b, _ := json.Marshal(v)
	return strings.Contains(string(b), sub)
}

var _ = toolchain.ACME

type buildResult = build.Result

func failingBuild() *build.Result {
	return &build.Result{OK: false, Diagnostics: []toolchain.Diagnostic{{File: "main.asm", Line: 2, Col: 1, Severity: toolchain.Error, Message: "boom", Tool: "acme"}}}
}
