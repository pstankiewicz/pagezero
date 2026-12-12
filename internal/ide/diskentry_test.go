package ide

import (
	"context"
	"testing"
)

type entryStart struct {
	path  string
	entry uint16
}

// A chosen file of a disk image: VICE starts without a program and the file
// is autostarted through the monitor with its number.
func TestProgramEntryAutostartsThroughTheMonitor(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	starts := make(chan entryStart, 4)
	plain := make(chan string, 4)
	r.ctl.deps.StartEntry = func(_ context.Context, _ Session, path string, entry uint16) error {
		starts <- entryStart{path, entry}
		return nil
	}
	r.ctl.deps.StartProgram = func(_ context.Context, _ Session, path string) error {
		plain <- path
		return nil
	}

	st := r.job(Job{Target: "main", Program: "/x/game.d64", ProgramEntry: 3})
	if st.Kind != KindRunning {
		t.Fatalf("status %+v", st)
	}
	if prog := <-r.progs; prog.Path != "" {
		t.Fatalf("VICE launched with %q; the file must start through the monitor", prog.Path)
	}
	if s := <-starts; s.path != "/x/game.d64" || s.entry != 3 {
		t.Fatalf("autostart %+v", s)
	}
	if len(plain) != 0 {
		t.Fatal("the plain start ran too")
	}

	// No file chosen: the plain start (VICE's command line, or the monitor
	// when the emulator is reused), as before.
	r.job(Job{Target: "main", Program: "/x/game.d64"})
	if len(starts) != 0 {
		t.Fatal("an entry started without a choice")
	}
}
