package ide

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/ide/idetest"
)

const cartProject = `
[[targets]]
name = "rom"
assembler = "zpasm"
sources = ["rom.asm"]

[[targets]]
name = "cart"
language = "cart"
chips = [{ target = "rom" }]
`

// Debugging a cartridge: VICE gets the cartridge at launch, the breakpoints
// of the sources of its programs are set, and the machine is reset instead
// of a program being autostarted.
func TestDebugCartridgeResetsInsteadOfAutostart(t *testing.T) {
	r := newRig(t, map[string]string{"rom.asm": "        * = $8000\n        !word s, s\n        !byte $c3,$c2,$cd,$38,$30\ns       sei\n        nop\nl       jmp l\n"}, cartProject)
	fake := idetest.New()
	var opts debugger.Options
	r.attachFn = func(o debugger.Options) (DebugSession, error) { opts = o; return fake, nil }
	r.ctl.Breakpoints.Toggle("rom.asm", 5)
	if err := r.ctl.Start(Job{Project: r.proj, Target: "cart", Debug: true}); err != nil {
		t.Fatal(err)
	}
	st := r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy })
	if st.Result == nil || !st.Result.OK || st.Result.Debug == nil {
		t.Fatalf("result: %+v", st.Result)
	}
	prog := <-r.progs
	if filepath.Ext(prog.Path) != ".crt" {
		t.Fatalf("VICE was asked to run %q", prog.Path)
	}
	if opts.Lines == nil || len(opts.Lines.AddrsOf("rom.asm", 5)) != 1 {
		t.Fatal("the debugger cannot find the line of the program")
	}
	calls := strings.Join(fake.Calls(), "|")
	if strings.Contains(calls, "Autostart") {
		t.Fatalf("a PRG was autostarted: %s", calls)
	}
	var got []string
	for _, c := range fake.Calls() {
		for _, w := range []string{"AddBreakpoint rom.asm:5", "Reset hard=true"} {
			if strings.HasPrefix(c, w) {
				got = append(got, w)
			}
		}
	}
	if !slices.Equal(got, []string{"AddBreakpoint rom.asm:5", "Reset hard=true"}) {
		t.Fatalf("calls %s", calls)
	}
	r.ctl.Shutdown()
}
