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
	writes  []uint16 // addresses written, in order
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
	out := append([]byte(nil), f.mem[addr:int(addr)+n]...)
	for i := range out {
		// What the CPU sees: BASIC ROM, I/O and KERNAL cover the RAM there.
		if a := int(addr) + i; (a >= 0xA000 && a < 0xC000) || a >= 0xD000 {
			out[i] = 0x60
		}
	}
	return out, nil
}

func (f *fakeSysIO) WriteMem(_ context.Context, addr uint16, data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := range data {
		f.writes = append(f.writes, addr+uint16(i))
	}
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
	ok, err := sysStart(context.Background(), x, sysTarget{Addr: 0xC000, Head: head, Need: true}, func() error { launched = true; return nil }, nil, nil)
	if err != nil || !ok || !launched {
		t.Fatalf("ok=%v err=%v launched=%v", ok, err, launched)
	}
	if len(x.fed) != 1 || x.fed[0] != "SYS 49152\r" {
		t.Fatalf("typed %q", x.fed)
	}
	if x.reads < 3 {
		t.Fatalf("typed after %d reads, before the load", x.reads)
	}
}

func TestSysStartGivesUpWhenNothingLoads(t *testing.T) {
	fastSys(t)
	x := &fakeSysIO{prg: []byte{1, 2}, at: 0xC000}
	ok, err := sysStart(context.Background(), x, sysTarget{Addr: 0xC000, Head: []byte{1, 2}, Need: true}, func() error { return nil }, nil, nil)
	if err != nil || ok || len(x.fed) != 0 {
		t.Fatalf("ok=%v err=%v typed %q", ok, err, x.fed)
	}
}

func TestSysStartLaunchError(t *testing.T) {
	fastSys(t)
	x := &fakeSysIO{}
	boom := errors.New("boom")
	if ok, err := sysStart(context.Background(), x, sysTarget{Addr: 0xC000, Head: []byte{1}}, func() error { return boom }, nil, nil); ok || !errors.Is(err, boom) {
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
		{"a000.prg", []byte{0x00, 0xA0, 0xEE, 0x09, 0xC0, 0x60}, false, true, 0xA000},
		{"d000.prg", []byte{0x00, 0xD0, 0xEE, 0x09, 0xC0, 0x60}, false, true, 0xD000},
		{"e000.prg", []byte{0x00, 0xE0, 0xEE, 0x09, 0xC0, 0x60}, false, true, 0xE000},
		{"cross.prg", []byte{0xFC, 0x9F, 1, 2, 3, 4, 5, 6, 7, 8}, false, true, 0x9FFC},
		{"zp.prg", []byte{0x01, 0x00, 0xEE, 0x09, 0xC0, 0x60}, false, true, 0x0001},
		{"buf.prg", []byte{0x00, 0x03, 0xEE, 0x09, 0xC0, 0x60}, false, true, 0x0300},
		{"tape.prg", []byte{0x34, 0x03, 0xEE, 0x09, 0xC0, 0x60}, true, false, 0x0334},
		{"ram9fff.prg", []byte{0xF0, 0x9F, 1, 2, 3, 4, 5, 6, 7, 8}, true, false, 0x9FF0},
		{"cffc.prg", []byte{0xFC, 0xCF, 1, 2, 3, 4, 5, 6, 7, 8}, false, true, 0xCFFC},
	} {
		got := sysTargetOf(write(c.name, c.prg), c64)
		if got.Need != c.need || got.Hint != c.hint || got.Addr != c.addr || got.Under != (c.hint && c.addr != 0) {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
	if got := sysTargetOf(&build.Result{Language: project.LangBASIC, Output: filepath.Join(dir, "c000.prg")}, c64); got.Need || got.Hint {
		t.Errorf("a BASIC program: %+v", got)
	}
}

// noLoadSession is a debug session whose autostart loads nothing.
type noLoadSession struct{ *idetest.Session }

func (noLoadSession) Autostart(context.Context, string, debugger.AutostartOptions) error { return nil }

func TestSysStartTimeoutKeepsDebugSession(t *testing.T) {
	fastSys(t)
	r := newRig(t, map[string]string{"a.asm": c000Src}, zpasmProject)
	fake := idetest.New()
	r.attachFn = func(debugger.Options) (DebugSession, error) { return noLoadSession{fake}, nil }
	r.ctl.deps.SysIO = func(Session) (SysIO, error) { return nil, errors.New("unused") }
	r.startDebug()
	st := r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy })
	if st.Kind != KindRunning || st.SysStarted || !st.NoStart || st.SysWaiting || st.Err != nil {
		t.Fatalf("status %+v", st)
	}
	if fake.Count("KeyboardFeed") != 0 {
		t.Fatalf("typed: %q", fake.Calls())
	}
	r.ctl.Shutdown()
}

// A load under ROM or in I/O is told at once: no check byte written, no wait.
func TestMachineRunUnderROMSaysSoAtOnce(t *testing.T) {
	for _, org := range []string{"$a000", "$d000", "$e000"} {
		r := newRig(t, map[string]string{"a.asm": "*=" + org + "\n rts\n"}, zpasmProject)
		x := &fakeSysIO{at: 0xA000}
		r.ctl.deps.WatchMachine = func(context.Context, Session, debugger.MachineWatchOptions) (MachineWatcher, error) {
			return &fakeWatch{}, nil
		}
		r.ctl.deps.StartProgram = func(context.Context, Session, string) error { return nil }
		r.ctl.deps.SysIO = func(Session) (SysIO, error) { return x, nil }
		begin := time.Now()
		r.start(true)
		st := r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy })
		if !st.NoStart || !st.SysUnder || st.SysStarted || time.Since(begin) > 5*time.Second {
			t.Fatalf("%s: status %+v after %v", org, st, time.Since(begin))
		}
		if len(x.writes) != 0 || len(x.fed) != 0 || x.reads != 0 {
			t.Fatalf("%s: touched the emulator: writes %v reads %d typed %q", org, x.writes, x.reads, x.fed)
		}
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
	if len(x.fed) != 1 || x.fed[0] != "SYS 49152\r" {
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
	if fake.Count(`KeyboardFeed "SYS 49152\r"`) != 1 {
		t.Fatalf("calls %q", fake.Calls())
	}
	r.ctl.Shutdown()
}

// A plain run after a debug session does not keep the debug status.
func TestRunAfterDebugClearsTheDebugStatus(t *testing.T) {
	r := newRig(t, map[string]string{"a.bas": "10 print 1\n"}, basicProject)
	fake := idetest.New()
	r.attachFn = func(debugger.Options) (DebugSession, error) { return fake, nil }
	r.startDebug()
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy })
	r.start(true)
	st := r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy && !st.Debug.Active })
	if st.Debug.Active {
		t.Fatal("debug still active")
	}
	r.ctl.Shutdown()
}

// lazyLoad is a debug session whose later autostarts load nothing.
type lazyLoad struct {
	*idetest.Session
	mu sync.Mutex
	n  int
}

func (l *lazyLoad) Autostart(ctx context.Context, path string, o debugger.AutostartOptions) error {
	l.mu.Lock()
	l.n++
	n := l.n
	l.mu.Unlock()
	if n > 1 {
		return nil
	}
	return l.Session.Autostart(ctx, path, o)
}

// Restart of a debug session that waits for a SYS start says so, and Stop
// ends the wait at once without a Running status afterwards.
func TestRestartDebugSysWaitShowsAndStopCancels(t *testing.T) {
	fastSys(t)
	r := newRig(t, map[string]string{"a.asm": c000Src}, zpasmProject)
	fake := &lazyLoad{Session: idetest.New()}
	r.attachFn = func(debugger.Options) (DebugSession, error) { return fake, nil }
	r.ctl.deps.SysIO = func(Session) (SysIO, error) { return nil, errors.New("unused") }
	r.startDebug()
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy && st.SysStarted })
	sysLoadWait = 20 * time.Second // the program never loads again
	if err := r.ctl.Restart(); err != nil {
		t.Fatal(err)
	}
	st := r.wait("waiting", func(st Status) bool { return st.SysWaiting })
	if st.Kind != KindRunning {
		t.Fatalf("kind %v while waiting for the load", st.Kind)
	}
	r.ctl.Stop()
	start := time.Now()
	st = r.wait("idle", func(st Status) bool { return !st.Busy })
	if time.Since(start) > time.Second || st.Kind == KindRunning {
		t.Fatalf("after Stop: kind %v after %v", st.Kind, time.Since(start))
	}
	time.Sleep(50 * time.Millisecond)
	if st = r.ctl.Status(); st.Kind == KindRunning {
		t.Fatalf("status flipped to Running: %+v", st)
	}
}

// When the emulator ends by itself while Restart waits for the SYS load, the
// wait stops at once and the status keeps the crash, not "Cancelled".
func TestRestartDebugSysWaitEmulatorCrashIsNotCancelled(t *testing.T) {
	fastSys(t)
	r := newRig(t, map[string]string{"a.asm": c000Src}, zpasmProject)
	fake := &lazyLoad{Session: idetest.New()}
	r.attachFn = func(debugger.Options) (DebugSession, error) { return fake, nil }
	r.ctl.deps.SysIO = func(Session) (SysIO, error) { return nil, errors.New("unused") }
	r.startDebug()
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy && st.SysStarted })
	sess := <-r.sessions
	sysLoadWait = 20 * time.Second
	if err := r.ctl.Restart(); err != nil {
		t.Fatal(err)
	}
	r.wait("waiting", func(st Status) bool { return st.SysWaiting })
	start := time.Now()
	sess.end(errors.New("boom"), "vice: crashed")
	r.wait("idle", func(st Status) bool { return !st.Busy })
	time.Sleep(50 * time.Millisecond)
	st := r.ctl.Status()
	if d := time.Since(start); d > time.Second {
		t.Fatalf("the wait took %v after the crash", d)
	}
	if st.Kind != KindCrashed || st.Err == nil || st.Err.Error() != "boom" || st.SysWaiting {
		t.Fatalf("kind %v err %v waiting %v", st.Kind, st.Err, st.SysWaiting)
	}
}

// The same for a plain run and for the first start of a debug session.
func TestSysWaitEndsWhenEmulatorCrashes(t *testing.T) {
	for _, debug := range []bool{false, true} {
		fastSys(t)
		sysLoadWait = 20 * time.Second
		r := newRig(t, map[string]string{"a.asm": c000Src}, zpasmProject)
		x := &fakeSysIO{at: 0xC000} // never loads
		r.ctl.deps.WatchMachine = func(context.Context, Session, debugger.MachineWatchOptions) (MachineWatcher, error) {
			return &fakeWatch{}, nil
		}
		r.ctl.deps.StartProgram = func(context.Context, Session, string) error { return nil }
		r.ctl.deps.SysIO = func(Session) (SysIO, error) { return x, nil }
		r.attachFn = func(debugger.Options) (DebugSession, error) { return &lazyLoad{Session: idetest.New(), n: 1}, nil }
		if debug {
			r.startDebug()
		} else {
			r.start(true)
		}
		r.wait("waiting", func(st Status) bool { return st.SysWaiting })
		sess := <-r.sessions
		start := time.Now()
		sess.end(errors.New("boom"), "vice: crashed")
		r.wait("idle", func(st Status) bool { return !st.Busy })
		time.Sleep(50 * time.Millisecond)
		st := r.ctl.Status()
		if d := time.Since(start); d > time.Second || st.Kind != KindCrashed || st.SysWaiting {
			t.Fatalf("debug %v: kind %v waiting %v after %v", debug, st.Kind, st.SysWaiting, d)
		}
	}
}
