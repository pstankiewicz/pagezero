package templates_test

// Opt-in test against a real TRSE: PAGEZERO_TRSE is the path of the trse
// program (on macOS inside the app: trse.app/Contents/MacOS/trse). It builds
// the "Turbo Rascal hello" template through the IDE's build path, then a
// source with a syntax error and one with an unknown name, and checks the
// parsed problems and the labels. With PAGEZERO_VICE_TESTS=1 and x64sc in
// PATH it also runs the program in VICE (autostart, a limited number of
// cycles, no sound, a screenshot on exit) and checks that the screenshot is
// written.
//
//	PAGEZERO_TRSE=/path/to/trse go test ./internal/templates -run RealTrse -v

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/toolchain"
)

func trseBuild(t *testing.T, p *project.Project, exe string) *build.Result {
	t.Helper()
	s := settings.Default()
	s.Tools.Trse = exe
	res, err := build.Build(context.Background(), p, "main", build.Options{Settings: s, Trusted: true})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestRealTrse(t *testing.T) {
	exe := os.Getenv("PAGEZERO_TRSE")
	if exe == "" {
		t.Skip("set PAGEZERO_TRSE to the trse program")
	}
	p := create(t, "rascal")
	res := trseBuild(t, p, exe)
	if !res.OK || res.Tool != "trse" || res.LoadAddress != 0x0801 {
		t.Fatalf("build: %+v\n%s", res, res.ToolOutput)
	}
	for _, d := range res.Diagnostics {
		t.Errorf("diagnostic on a good program: %+v", d)
	}
	if st, err := os.Stat(res.Output); err != nil || st.Size() < 100 {
		t.Fatalf("output %q: %v", res.Output, err)
	}
	// the labels of the .sym file: the program block sits behind the BASIC
	// stub at $0810
	if l, ok := res.Debug.Lookup("Hello"); !ok || l.Addr != 0x0810 {
		t.Errorf("label Hello: %+v %v", l, ok)
	}
	if _, ok := res.Debug.Lookup("main_block_begin_"); !ok {
		t.Error("no label main_block_begin_")
	}

	if os.Getenv("PAGEZERO_VICE_TESTS") == "1" {
		if x64sc, err := exec.LookPath("x64sc"); err == nil {
			shot := filepath.Join(t.TempDir(), "shot.png")
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, x64sc, "-sounddev", "dummy", "-warp", "-autostart", res.Output,
				"-limitcycles", "40000000", "-exitscreenshot", shot, "-console")
			cmd.WaitDelay = 5 * time.Second // the run cannot outlive its context
			out, _ := cmd.CombinedOutput()
			if st, err := os.Stat(shot); err != nil || st.Size() < 500 {
				t.Errorf("no screenshot: %v\n%s", err, out)
			}
		}
	}

	main := filepath.Join(p.Root, "src", "main.ras")
	for _, c := range []struct {
		name, src, msg string
		line           int
	}{
		{"syntax", "program Bad;\nvar\n\ti : byte = 0;\nbegin\n\ti := 1\n\ti := 2;\nend.\n",
			"Did you forget a semicolon? (Token should not be ID in Parser)", 6},
		{"unknown", "program Unk;\nvar\n\ti : byte = 0;\nbegin\n\ti := 1;\n\tfoo := 2;\nend.\n",
			"Could not find variable 'foo'.", 6},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := os.WriteFile(main, []byte(c.src), 0o644); err != nil {
				t.Fatal(err)
			}
			res := trseBuild(t, p, exe)
			if res.OK {
				t.Fatalf("a broken program built:\n%s", res.ToolOutput)
			}
			var errs []toolchain.Diagnostic
			for _, d := range res.Diagnostics {
				if d.Severity == toolchain.Error {
					errs = append(errs, d)
				}
			}
			if len(errs) != 1 || errs[0].File != "src/main.ras" || errs[0].Line != c.line || errs[0].Message != c.msg {
				t.Errorf("diagnostics %+v\n%s", res.Diagnostics, res.ToolOutput)
			}
		})
	}
}
