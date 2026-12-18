package ide

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"pagezero/internal/build"
	"pagezero/internal/debugger"
	"pagezero/internal/ide/idetest"
	"pagezero/internal/machine"
	"pagezero/internal/project"
)

func fastSys(t *testing.T) {
	t.Helper()
	w, p, s := sysLoadWait, sysPoll, sysSettle
	sysLoadWait, sysPoll, sysSettle = 300*time.Millisecond, time.Millisecond, time.Millisecond
	t.Cleanup(func() { sysLoadWait, sysPoll, sysSettle = w, p, s })
}

// fakeSysIO is a 64 KiB memory that "loads" a program after a few reads.
type fakeSysIO struct {
	mu      sync.Mutex
	mem     [0x10000]byte
	prg     []byte
	at      uint16
	loadAt  int // the read that finds the program (0: never)
	reads   int
	fed     []string
	failFed error
}

func (f *fakeSysIO) ReadMem(_ context.Context, addr uint16, n int) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reads++
	if f.loadAt > 0 && f.reads >= f.loadAt {
		copy(f.mem[f.at:], f.prg)
	}
	return append([]byte(nil), f.mem[addr:int(addr)+n]...), nil
}

func (f *fakeSysIO) WriteMem(_ context.Context, addr uint16, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	copy(f.mem[addr:], data)
	return nil
}

func (f *fakeSysIO) Feed(_ context.Context, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fed = append(f.fed, text)
	return f.failFed
}

func TestSysStartTypesSysAfterTheLoad(t *testing.T) {
	fastSys(t)
	head := []byte{0xEE, 0x09, 0xC0, 0xD0}
	// The program is in memory from an earlier run: it must not look loaded.
	x := &fakeSysIO{prg: head, at: 0xC000, loadAt: 3}
	copy(x.mem[0xC000:], head)
	launched := false
	ok, err := sysStart(context.Background(), x, sysTarget{Addr: 0xC000, Head: head, Need: true}, func() error { launched = true; return nil })
	if err != nil || !ok || !launched {
		t.Fatalf("ok=%v err=%v launched=%v", ok, err, launched)
	}
	if len(x.fed) != 1 || x.fed[0] != "sys 49152\r" {
		t.Fatalf("typed %q", x.fed)
	}
	if x.reads < 3 {
		t.Fatalf("typed after %d reads, before the load", x.reads)
	}
}

func TestSysStartGivesUpWhenNothingLoads(t *testing.T) {
	fastSys(t)
	x := &fakeSysIO{prg: []byte{1, 2}, at: 0xC000}
	ok, err := sysStart(context.Background(), x, sysTarget{Addr: 0xC000, Head: []byte{1, 2}, Need: true}, func() error { return nil })
	if err != nil || ok || len(x.fed) != 0 {
		t.Fatalf("ok=%v err=%v typed %q", ok, err, x.fed)
	}
}

func TestSysStartLaunchError(t *testing.T) {
	fastSys(t)
	x := &fakeSysIO{}
	boom := errors.New("boom")
	if ok, err := sysStart(context.Background(), x, sysTarget{Addr: 0xC000, Head: []byte{1}}, func() error { return boom }); ok || !errors.Is(err, boom) {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestSysTargetOf(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, b []byte) *build.Result {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return &build.Result{Language: project.LangASM, Output: p}
	}
	c64 := machine.C64
	stub := []byte{0x01, 0x08, 0x0b, 0x08, 0x0a, 0x00, 0x9e, '2', '0', '6', '1', 0, 0, 0}
	for _, c := range []struct {
		name       string
		prg        []byte
		need, hint bool
		addr       uint16
	}{
		{"c000.prg", []byte{0x00, 0xC0, 0xEE, 0x09, 0xC0, 0x60}, true, false, 0xC000},
		{"stub.prg", stub, false, false, 0},
		{"nosys.prg", []byte{0x01, 0x08, 0xA9, 0x00, 0x60}, false, true, 0},
		{"short.prg", []byte{0x00, 0xC0}, false, true, 0},
	} {
		got := sysTargetOf(write(c.name, c.prg), c64)
		if got.Need != c.need || got.Hint != c.hint || got.Addr != c.addr {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
	if got := sysTargetOf(&build.Result{Language: project.LangBASIC, Output: filepath.Join(dir, "c000.prg")}, c64); got.Need || got.Hint {
		t.Errorf("a BASIC program: %+v", got)
	}
}

const c000Src = "*=$c000\n inc lo\n bne skip\n inc hi\nskip rts\nlo !byte 0\nhi !byte 0\n"

func TestMachineRunAtC000TypesSys(t *testing.T) {
	fastSys(t)
	r := newRig(t, map[string]string{"a.asm": c000Src}, zpasmProject)
	x := &fakeSysIO{at: 0xC000, loadAt: 2}
	r.ctl.deps.WatchMachine = func(context.Context, Session, debugger.MachineWatchOptions) (MachineWatcher, error) {
		return &fakeWatch{}, nil
	}
	r.ctl.deps.StartProgram = func(ctx context.Context, s Session, path string) error {
		prg, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		x.mu.Lock()
		x.prg = prg[2:min(len(prg), 2+sysHeadMax)]
		x.mu.Unlock()
		return nil
	}
	r.ctl.deps.SysIO = func(Session) (SysIO, error) { return x, nil }
	r.start(true)
	st := r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	if !st.SysStarted || st.SysStart != 0xC000 || st.NoStart {
		t.Fatalf("status %+v", st)
	}
	if len(x.fed) != 1 || x.fed[0] != "sys 49152\r" {
		t.Fatalf("typed %q", x.fed)
	}
}

func TestMachineRunAtC000NotLoadedSaysSo(t *testing.T) {
	fastSys(t)
	r := newRig(t, map[string]string{"a.asm": c000Src}, zpasmProject)
	x := &fakeSysIO{at: 0xC000}
	r.ctl.deps.WatchMachine = func(context.Context, Session, debugger.MachineWatchOptions) (MachineWatcher, error) {
		return &fakeWatch{}, nil
	}
	r.ctl.deps.StartProgram = func(context.Context, Session, string) error { return nil }
	r.ctl.deps.SysIO = func(Session) (SysIO, error) { return x, nil }
	r.start(true)
	st := r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
	if st.SysStarted || !st.NoStart || st.SysStart != 0xC000 {
		t.Fatalf("status %+v", st)
	}
}

func TestMachineDebugAtC000TypesSys(t *testing.T) {
	fastSys(t)
	r := newRig(t, map[string]string{"a.asm": c000Src}, zpasmProject)
	fake := idetest.New()
	r.attachFn = func(debugger.Options) (DebugSession, error) { return fake, nil }
	r.ctl.deps.SysIO = func(Session) (SysIO, error) { return nil, errors.New("unused: a debug run types through its session") }
	r.startDebug()
	st := r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy && st.SysStarted })
	if st.SysStart != 0xC000 || st.NoStart {
		t.Fatalf("status %+v", st)
	}
	if fake.Count(`KeyboardFeed "sys 49152\r"`) != 1 {
		t.Fatalf("calls %q", fake.Calls())
	}
	r.ctl.Shutdown()
}
