package templates_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
	"pagezero/internal/vice"
)

// TestRealVICEDebugCartridge debugs the 8K template the way the IDE does:
// VICE starts with the cartridge attached, a breakpoint is set on a source
// line of the cartridge's program, the machine is reset, and the program
// stops at the line. Opt in with PAGEZERO_VICE_TESTS=1.
func TestRealVICEDebugCartridge(t *testing.T) {
	if os.Getenv("PAGEZERO_VICE_TESTS") != "1" {
		t.Skip("set PAGEZERO_VICE_TESTS=1 to run against a real VICE")
	}
	exe, err := exec.LookPath(vice.DefaultExeName())
	if err != nil {
		t.Skipf("%s is not on PATH", vice.DefaultExeName())
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		t.Fatal(err)
	}
	res, _ := buildCart(t, "cart-8k")
	if res.Debug == nil {
		t.Fatal("no debug information")
	}
	// The line of "show    lda text,x" in the program.
	src, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(res.Output)), "src", "cart.asm"))
	if err != nil {
		t.Fatal(err)
	}
	line := 0
	for i, l := range strings.Split(string(src), "\n") {
		if strings.HasPrefix(l, "show ") {
			line = i + 1
		}
	}
	if line == 0 {
		t.Fatal("no show label in the template")
	}
	addrs := ide.NewLines(res.Debug).AddrsOf("src/cart.asm", line)
	if len(addrs) != 1 {
		t.Fatalf("line %d has addresses %v", line, addrs)
	}

	cfg := vice.Config{Exe: exe, SoundDevice: "dummy", StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second}
	s, err := vice.Launch(context.Background(), cfg, vice.Program{Path: res.Output})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	d, err := debugger.Attach(ctx, s.Client(), debugger.Options{Lines: ide.NewLines(res.Debug)})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.AddBreakpoint(ctx, debugger.BreakpointSpec{File: "src/cart.asm", Line: line}); err != nil {
		t.Fatal(err)
	}
	if err := d.Reset(ctx, true); err != nil {
		t.Fatal(err)
	}
	st, err := d.WaitStopped(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.PC != addrs[0] || st.Reason != debugger.ReasonBreakpoint || st.File != "src/cart.asm" || st.Line != line {
		t.Fatalf("stopped at $%04X (%s:%d) for %v, want $%04X at line %d", st.PC, st.File, st.Line, st.Reason, addrs[0], line)
	}
	// The program has just cleared X: the first character is about to be copied.
	if st.Registers.X != 0 {
		t.Fatalf("X = %d", st.Registers.X)
	}
}
