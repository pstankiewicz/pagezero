package ide

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pagezero/internal/ide/idetest"
	"pagezero/internal/xmega65"
)

const mega65DebugSrc = "        * = $2001\n        !byte $0b,$20,$0a,$00,$9e,$38,$32,$30,$39,$00,$00,$00\n        lda #1\n        rts\n"

// m65Fake is a debug session that also answers watchOnboarding.
type m65Fake struct {
	*idetest.Session
	onboarding atomic.Bool
	loaded     atomic.Bool
	lost       chan struct{}
}

func (f *m65Fake) Lost() <-chan struct{} { return f.lost }

func (f *m65Fake) ProgramLoaded(context.Context) (bool, error) { return f.loaded.Load(), nil }
func (f *m65Fake) Onboarding(context.Context) (bool, error)    { return f.onboarding.Load(), nil }

type m65Attach struct {
	mu   sync.Mutex
	tr   []xmega65.Transport
	opts []xmega65.Options
	fake *m65Fake
}

func mega65DebugRig(t *testing.T, goos string) (*rig, chan xmega65.Config, *m65Attach) {
	r, ch := mega65Rig(t, map[string]string{"a.asm": mega65DebugSrc}, mega65AsmProject)
	r.ctl.deps.GOOS = goos
	a := &m65Attach{fake: &m65Fake{Session: idetest.New(), lost: make(chan struct{})}}
	r.ctl.deps.AttachMEGA65 = func(_ context.Context, _ Session, tr xmega65.Transport, o xmega65.Options) (DebugSession, error) {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.tr = append(a.tr, tr)
		a.opts = append(a.opts, o)
		return a.fake, nil
	}
	return r, ch, a
}

// On macOS and Linux the MEGA65 debugger talks to Xemu through a Unix
// socket in a private folder; the breakpoints go in before the program is
// let go, and the debug session is the IDE's.
func TestMEGA65DebugUnixSocket(t *testing.T) {
	for _, goos := range []string{"darwin", "linux"} {
		t.Run(goos, func(t *testing.T) {
			r, ch, a := mega65DebugRig(t, goos)
			r.ctl.Breakpoints.Toggle("a.asm", 3)
			if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Run: true, Debug: true}); err != nil {
				t.Fatal(err)
			}
			st := r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy })
			if !st.MEGA65 || st.Kind != KindRunning {
				t.Fatalf("status %+v", st)
			}
			cfg := <-ch
			a.mu.Lock()
			tr, opt := a.tr[0], a.opts[0]
			a.mu.Unlock()
			if !tr.Unix || cfg.Monitor != tr.Path || !strings.HasSuffix(tr.Path, "mon") {
				t.Fatalf("monitor %q, transport %+v", cfg.Monitor, tr)
			}
			if fi, err := os.Stat(filepath.Dir(tr.Path)); err != nil || fi.Mode().Perm() != 0o700 {
				t.Fatalf("socket folder %v %v", fi, err)
			}
			if !opt.Hold || len(opt.PRG) < 3 || opt.PRG[0] != 0x01 || opt.PRG[1] != 0x20 || !opt.HasStart || opt.StartAddr != 8209 || opt.Lines == nil {
				t.Fatalf("options %+v", opt)
			}
			calls := a.fake.Calls()
			bp, auto := -1, -1
			for i, c := range calls {
				if strings.HasPrefix(c, "AddBreakpoint") && bp < 0 {
					bp = i
				}
				if strings.HasPrefix(c, "Autostart") {
					auto = i
				}
			}
			if bp < 0 || auto < bp {
				t.Fatalf("calls %q", calls)
			}
			// Stop ends xmega65 and the socket folder goes.
			r.ctl.Stop()
			s := <-r.sessions
			waitCond(t, "stopped", func() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.stops > 0 })
			waitCond(t, "socket folder removed", func() bool { _, err := os.Stat(tr.Dir); return os.IsNotExist(err) })
		})
	}
}

// On Windows a MEGA65 debug start needs the user's consent to the network
// port (the UI asks every time); without it nothing starts. With it Xemu
// gets a ":port" monitor.
func TestMEGA65DebugWindowsNeedsConsent(t *testing.T) {
	r, ch, a := mega65DebugRig(t, "windows")
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Run: true, Debug: true}); err != nil {
		t.Fatal(err)
	}
	if st := r.wait("refused", idle); st.Kind != KindC64Only || st.C64Only != C64OnlyMEGA65Net || !st.MEGA65 {
		t.Fatalf("status %+v", st)
	}
	noLaunch(t, r, ch)
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Run: true, Debug: true, MEGA65Network: true}); err != nil {
		t.Fatal(err)
	}
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy })
	cfg := <-ch
	a.mu.Lock()
	tr := a.tr[0]
	a.mu.Unlock()
	if tr.Unix || tr.Port < 1024 || cfg.Monitor != tr.Arg() || !strings.HasPrefix(cfg.Monitor, ":") {
		t.Fatalf("monitor %q, transport %+v", cfg.Monitor, tr)
	}
	// A plain run needs no consent and gets no monitor.
	r.start(true)
	r.wait("running", func(st Status) bool { return st.Kind == KindRunning && !st.Busy && !st.Debug.Active })
	if cfg := <-ch; cfg.Monitor != "" {
		t.Fatalf("plain run with a monitor %q", cfg.Monitor)
	}
}

// A fresh Xemu waits in the MEGA65's onboarding utility: the status says
// so until the program is in memory.
func TestMEGA65OnboardingHint(t *testing.T) {
	r, _, a := mega65DebugRig(t, "darwin")
	r.ctl.deps.OnboardingPoll = 5 * time.Millisecond
	a.fake.onboarding.Store(true)
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Run: true, Debug: true}); err != nil {
		t.Fatal(err)
	}
	r.wait("onboarding hint", func(st Status) bool { return st.MEGA65Onboarding && st.Debug.Active })
	a.fake.onboarding.Store(false)
	a.fake.loaded.Store(true)
	r.wait("hint gone", func(st Status) bool { return !st.MEGA65Onboarding })
}

// When the debugger loses Xemu's monitor while Xemu runs, a breakpoint's
// BRA may still be in memory: Xemu is closed and the status says why.
func TestMEGA65MonitorLostStopsXemu(t *testing.T) {
	r, _, a := mega65DebugRig(t, "darwin")
	if err := r.ctl.Start(Job{Project: r.proj, Target: "main", Run: true, Debug: true}); err != nil {
		t.Fatal(err)
	}
	r.wait("debugging", func(st Status) bool { return st.Debug.Active && !st.Busy })
	s := <-r.sessions
	close(a.fake.lost)
	waitCond(t, "xemu stopped", func() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.stops > 0 })
	r.wait("lost", func(st Status) bool {
		return st.Kind == KindError && errors.Is(st.Err, ErrMEGA65MonitorLost) && !st.Debug.Active
	})
}
