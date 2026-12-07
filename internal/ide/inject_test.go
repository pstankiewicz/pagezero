package ide

import (
	"path/filepath"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/ide/idetest"
)

// A debug session starts VICE without the program and autostarts it once
// the breakpoints are set: a PRG is injected then, not loaded from the
// emulated drive at real speed.
func TestDebugInjectsThePRG(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	r.attachFn = func(debugger.Options) (DebugSession, error) { return idetest.New(), nil }
	r.startDebug()
	cfg := <-r.launches
	if prog := <-r.progs; prog.Path != "" {
		t.Fatalf("VICE was asked to start %q itself", prog.Path)
	}
	if !cfg.InjectPRG {
		t.Fatal("the PRG of a debug session is not injected")
	}
}

const diskDebugProject = `
[[targets]]
name = "prog"
sources = ["a.bas"]

[[targets]]
name = "main"
language = "disk"
programs = [{ target = "prog", name = "Game" }]
`

// A disk image keeps the drive: it is attached and loaded as a disk.
func TestDebugOfADiskKeepsTheDrive(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, diskDebugProject)
	r.attachFn = func(debugger.Options) (DebugSession, error) { return idetest.New(), nil }
	r.startDebug()
	st := r.wait("the build", func(st Status) bool { return st.Result != nil })
	if filepath.Ext(st.Result.Output) != ".d64" {
		t.Fatalf("the target built %q", st.Result.Output)
	}
	if cfg := <-r.launches; cfg.InjectPRG {
		t.Fatal("a disk image was set up to be injected")
	}
}

// A program behind a loader (the disk version of TSB) keeps the loader's
// way in, also in a debug session.
func TestDebugBehindALoaderKeepsTheDrive(t *testing.T) {
	r, loader := loaderRig(t)
	r.attachFn = func(debugger.Options) (DebugSession, error) { return idetest.New(), nil }
	r.startDebug()
	cfg := <-r.launches
	if prog := <-r.progs; prog.Path != loader {
		t.Fatalf("VICE started %q, not the loader", prog.Path)
	}
	if cfg.InjectPRG {
		t.Fatal("a program behind a loader was set up to be injected")
	}
}
