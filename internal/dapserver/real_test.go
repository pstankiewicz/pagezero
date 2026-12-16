package dapserver

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/cli"
	"pagezero/internal/ide"
	"pagezero/internal/settings"
	"pagezero/internal/vice"
)

// The end-to-end test runs a real VICE and ACME and opens an emulator window,
// so it runs only when asked:
//
//	PAGEZERO_VICE_TESTS=1 go test ./internal/dapserver/ -run Real -v
//
// Sound is the dummy device, as in every test that starts VICE.

const realSrc = `* = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
* = $080d
start   ldx #0
loop    inx
        stx $d020
        jmp loop
`

func TestRealDapSession(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run tests against a real VICE")
	}
	if _, err := exec.LookPath("acme"); err != nil {
		t.Skip("acme is not on PATH")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, _ = filepath.Abs(exe)
	root := t.TempDir()
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	for name, body := range map[string]string{
		"pagezero.toml": "[[targets]]\nassembler = \"acme\"\nsources = [\"main.asm\"]\n",
		"main.asm":      realSrc,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	set := settings.Default()
	set.Vice["c64"] = exe
	set.Trust.Folders = []string{root}
	env := cli.Env{
		LoadSettings: func() (settings.Settings, error) { return set, nil },
		NewController: func(wake func()) *ide.Controller {
			deps := ide.DefaultDeps()
			deps.LoadSettings = func() (settings.Settings, error) { return set, nil }
			deps.Launch = func(ctx context.Context, cfg vice.Config, prog vice.Program) (ide.Session, error) {
				cfg.SoundDevice = "dummy"
				cfg.StartTimeout = 60 * time.Second
				cfg.StopTimeout = 10 * time.Second
				s, err := vice.Launch(ctx, cfg, prog)
				if err != nil {
					return nil, err
				}
				return s, nil
			}
			return ide.NewController(deps, wake)
		},
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	srv := NewServer(Config{Dir: root, Env: env}, outW)
	done := make(chan struct{})
	go func() { _ = srv.Serve(context.Background(), inR); outW.Close(); close(done) }()
	t.Cleanup(func() {
		inW.Close()
		select {
		case <-done:
		case <-time.After(30 * time.Second):
			t.Error("the server did not end")
		}
	})
	r := &rig{t: t, root: root, in: inW, msgs: make(chan msg, 256), srv: srv}
	go func() {
		br := bufio.NewReader(outR)
		for {
			b, err := readMessage(br)
			if err != nil {
				close(r.msgs)
				return
			}
			var m msg
			_ = json.Unmarshal(b, &m)
			r.msgs <- m
		}
	}()

	r.init()
	r.ok("launch", map[string]any{})
	r.event("initialized")
	src := map[string]any{"path": filepath.Join(root, "main.asm")}
	r.ok("setBreakpoints", map[string]any{"source": src, "breakpoints": []any{map[string]any{"line": 5}}})
	r.ok("configurationDone", nil)
	st := r.event("stopped")
	if st["reason"] != "breakpoint" {
		t.Fatalf("stopped %v", st)
	}
	frames := r.ok("stackTrace", map[string]any{"threadId": 1})["stackFrames"].([]any)
	if f := frames[0].(map[string]any); f["line"].(float64) != 5 {
		t.Fatalf("frame %v", f)
	}
	regs := r.ok("variables", map[string]any{"variablesReference": refRegisters})["variables"].([]any)
	if len(regs) < 6 {
		t.Fatalf("registers %v", regs)
	}
	if v, ok := r.call("evaluate", map[string]any{"expression": "X", "context": "watch"}), true; !ok || !v.Success {
		t.Fatalf("evaluate %+v", v)
	}
	r.ok("next", map[string]any{"threadId": 1})
	if st := r.event("stopped"); st["reason"] != "step" {
		t.Fatalf("step %v", st)
	}
	r.ok("terminate", nil)
	r.event("terminated")
	r.ok("disconnect", nil)
}
