package ide

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/ide/idetest"
)

func img(load uint16, data ...byte) *prgImage { return &prgImage{Load: load, Data: data} }

func TestPlanReloadChangedRuns(t *testing.T) {
	old := img(0x0800, 1, 2, 3, 4, 5, 6)
	cur := img(0x0800, 1, 9, 3, 8, 8, 6)
	p := PlanReload(old, cur, ReloadOK)
	if p.Reason != ReloadOK || len(p.Runs) != 2 || p.Bytes() != 3 {
		t.Fatalf("plan %+v", p)
	}
	if p.Runs[0] != (ReloadRun{0x0801, 0x0802}) || p.Runs[1] != (ReloadRun{0x0803, 0x0805}) {
		t.Fatalf("runs %+v", p.Runs)
	}
	// Two ranges one byte apart are written in one go; the byte between them
	// is the old one (memory is put back as it is at the write).
	if len(p.Chunks) != 1 || p.Chunks[0].Addr != 0x0801 || !slices.Equal(p.Chunks[0].Data, []byte{9, 3, 8, 8}) || !slices.Equal(p.Chunks[0].Old, []byte{2, 3, 4, 5}) {
		t.Fatalf("chunks %+v", p.Chunks)
	}
	if p.Chunks[0].Bank != "cpu" {
		t.Errorf("bank %q", p.Chunks[0].Bank)
	}
	if p := PlanReload(old, old, ReloadOK); p.Reason != ReloadOK || len(p.Chunks) != 0 {
		t.Fatalf("no change: %+v", p)
	}
}

func TestPlanReloadBanking(t *testing.T) {
	// Code under the BASIC ROM and the I/O area goes to the RAM bank, and a
	// run that crosses the border is cut there.
	old := img(0x9FFE, 0, 0, 0, 0)
	cur := img(0x9FFE, 1, 1, 1, 1)
	p := PlanReload(old, cur, ReloadOK)
	if len(p.Chunks) != 2 || p.Chunks[0].Bank != "cpu" || p.Chunks[1].Bank != "ram" || p.Chunks[1].Addr != 0xA000 || len(p.Chunks[0].Data) != 2 {
		t.Fatalf("chunks %+v", p.Chunks)
	}
	for addr, want := range map[int]string{0x0801: "cpu", 0x9FFF: "cpu", 0xA000: "ram", 0xBFFF: "ram", 0xC000: "cpu", 0xCFFF: "cpu", 0xD000: "ram", 0xE000: "ram", 0xFFFF: "ram"} {
		if got := bankFor(addr); got != want {
			t.Errorf("bank of $%04X is %q, want %q", addr, got, want)
		}
	}
}

func TestPlanReloadUnsafe(t *testing.T) {
	base := img(0x0800, 1, 2, 3)
	cases := []struct {
		name     string
		old, cur *prgImage
		why      ReloadReason
		want     ReloadReason
	}{
		{"load address", base, img(0x0900, 1, 2, 3), ReloadOK, ReloadLoadAddress},
		{"size", base, img(0x0800, 1, 2, 3, 4), ReloadOK, ReloadSize},
		{"no old image", nil, base, ReloadOK, ReloadNoImage},
		{"BASIC", nil, base, ReloadBASIC, ReloadBASIC},
		{"no new image", base, nil, ReloadOK, ReloadNoImage},
	}
	for _, c := range cases {
		if p := PlanReload(c.old, c.cur, c.why); p.Reason != c.want || len(p.Chunks) != 0 {
			t.Errorf("%s: %+v, want reason %d", c.name, p, c.want)
		}
	}
	// Segments that moved make it unsafe even when the size is the same.
	b1, b2 := debuginfo.NewBuilder(debuginfo.Resolver{Root: "/proj", Dir: "/proj"}), debuginfo.NewBuilder(debuginfo.Resolver{Root: "/proj", Dir: "/proj"})
	b1.AddSegment(debuginfo.Segment{Name: "Code", Start: 0x800, Size: 2})
	b2.AddSegment(debuginfo.Segment{Name: "Code", Start: 0x800, Size: 1})
	a, c := img(0x0800, 1, 2, 3), img(0x0800, 1, 2, 4)
	a.Debug, c.Debug = b1.Info(), b2.Info()
	if p := PlanReload(a, c, ReloadOK); p.Reason != ReloadSegments {
		t.Errorf("segments: %+v", p)
	}
	c.Debug = b1.Info()
	if p := PlanReload(a, c, ReloadOK); p.Reason != ReloadOK || p.Bytes() != 1 {
		t.Errorf("same segments: %+v", p)
	}
	c.Debug = nil
	if p := PlanReload(a, c, ReloadOK); p.Reason != ReloadSegments {
		t.Errorf("debug info lost: %+v", p)
	}
}

const asmProject = "[[targets]]\nassembler = \"zpasm\"\nsources = [\"main.asm\"]\n"

const asmSrc = "        * = $0810\n        lda #%d\n        sta $d020\nl       jmp l\n"

func writeSrc(t *testing.T, r *rig, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(r.proj.Root, "main.asm"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func startAsmDebug(t *testing.T) (*rig, *idetest.Session) {
	t.Helper()
	r := newRig(t, map[string]string{"main.asm": fmt.Sprintf(asmSrc, 1)}, asmProject)
	fake := idetest.New()
	r.attachFn = func(debugger.Options) (DebugSession, error) { return fake, nil }
	r.ctl.Breakpoints.Toggle("main.asm", 3)
	r.startDebug()
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy && st.Kind == KindRunning })
	return r, fake
}

func TestHotReloadWritesOnlyTheChange(t *testing.T) {
	r, fake := startAsmDebug(t)
	defer r.ctl.Shutdown()
	writeSrc(t, r, fmt.Sprintf(asmSrc, 7))
	seq := r.ctl.Status().Seq
	if err := r.ctl.ApplyChanges(ReloadOptions{}); err != nil {
		t.Fatal(err)
	}
	st := r.wait("reload", func(st Status) bool { return st.Kind == KindReloaded && st.Seq > seq && !st.Busy })
	if st.Reload.Bytes != 1 || st.Reload.Chunks != 1 || st.Reload.Jumped {
		t.Fatalf("reload %+v", st.Reload)
	}
	if n := fake.Count("WriteMemory cpu 0811 07"); n != 1 {
		t.Fatalf("calls %q", fake.Calls())
	}
	if fake.Count("SetDebugInfo") != 1 || fake.Count("RemovePoint") != 1 || fake.Count("AddBreakpoint") != 2 {
		t.Fatalf("breakpoints were not put on the new build: %q", fake.Calls())
	}
	if len(r.launches) != 1 {
		t.Fatal("Apply Changes started another emulator")
	}
	// Nothing changed: nothing written.
	seq = st.Seq
	if err := r.ctl.ApplyChanges(ReloadOptions{}); err != nil {
		t.Fatal(err)
	}
	st = r.wait("second reload", func(st Status) bool { return st.Kind == KindReloaded && st.Seq > seq && !st.Busy })
	if st.Reload.Bytes != 0 || fake.Count("WriteMemory") != 1 {
		t.Fatalf("reload %+v calls %q", st.Reload, fake.Calls())
	}
}

func TestHotReloadJump(t *testing.T) {
	r, fake := startAsmDebug(t)
	defer r.ctl.Shutdown()
	writeSrc(t, r, fmt.Sprintf(asmSrc, 2))
	if err := r.ctl.ApplyChanges(ReloadOptions{Jump: "$0810"}); err != nil {
		t.Fatal(err)
	}
	st := r.wait("reload", func(st Status) bool { return st.Kind == KindReloaded && !st.Busy })
	if !st.Reload.Jumped || st.Reload.Jump != 0x0810 {
		t.Fatalf("reload %+v", st.Reload)
	}
	if fake.Count("SetRegister PC 2064") != 1 || fake.Count("Pause") != 1 {
		t.Fatalf("calls %q", fake.Calls())
	}
	// A bad address is an error and writes nothing more.
	before := fake.Count("WriteMemory")
	writeSrc(t, r, fmt.Sprintf(asmSrc, 3))
	if err := r.ctl.ApplyChanges(ReloadOptions{Jump: "nowhere"}); err != nil {
		t.Fatal(err)
	}
	st = r.wait("bad jump", func(st Status) bool { return st.Kind == KindReloadFailed && !st.Busy })
	if st.Err == nil || fake.Count("WriteMemory") != before {
		t.Fatalf("status %+v calls %q", st, fake.Calls())
	}
}

func TestApplyChangesRefusesASizeChange(t *testing.T) {
	r, fake := startAsmDebug(t)
	defer r.ctl.Shutdown()
	writeSrc(t, r, fmt.Sprintf(asmSrc, 1)+"        nop\n")
	if err := r.ctl.ApplyChanges(ReloadOptions{}); err != nil {
		t.Fatal(err)
	}
	st := r.wait("refused", func(st Status) bool { return st.Kind == KindReloadRefused && !st.Busy })
	if st.Reload.Reason != ReloadSize || len(r.progs) != 1 || fake.Count("Autostart") != 1 || !st.Running {
		t.Fatalf("reload %+v calls %q", st.Reload, fake.Calls())
	}
}

func TestHotReloadNeedsARunningProgramAndAGoodBuild(t *testing.T) {
	r := newRig(t, map[string]string{"main.asm": fmt.Sprintf(asmSrc, 1)}, asmProject)
	if err := r.ctl.ApplyChanges(ReloadOptions{}); !errors.Is(err, ErrNoReload) {
		t.Fatalf("without a program: %v", err)
	}
	r, fake := startAsmDebug(t)
	defer r.ctl.Shutdown()
	writeSrc(t, r, "        * = $0810\n        bogus\n")
	if err := r.ctl.ApplyChanges(ReloadOptions{}); err != nil {
		t.Fatal(err)
	}
	st := r.wait("failed build", func(st Status) bool { return st.Kind == KindBuildFailed && !st.Busy })
	if st.Errors == 0 || fake.Count("WriteMemory") != 0 || !st.Running {
		t.Fatalf("status %+v calls %q", st, fake.Calls())
	}
}

func TestApplyChangesRefusesABASICProgram(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	fake := idetest.New()
	r.attachFn = func(debugger.Options) (DebugSession, error) { return fake, nil }
	r.startDebug()
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy && st.Kind == KindRunning })
	defer r.ctl.Shutdown()
	if err := r.ctl.ApplyChanges(ReloadOptions{}); err != nil {
		t.Fatal(err)
	}
	st := r.wait("refused", func(st Status) bool { return st.Kind == KindReloadRefused && !st.Busy })
	if st.Reload.Reason != ReloadBASIC || fake.Count("Autostart") != 1 {
		t.Fatalf("reload %+v", st.Reload)
	}
}
