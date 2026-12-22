// Package xmega65 starts xmega65, the MEGA65 emulator of the Xemu project
// (github.com/lgblgblgb/xemu), with a built program.
//
// Xemu's only remote interface for the MEGA65 is the "uartmon" serial
// monitor (-uartmon): a line protocol with memory reads and writes, the
// registers, trace mode and one breakpoint. The debugger (session.go) drives
// it: on macOS and Linux through a Unix socket in a private folder, on
// Windows through a TCP port that Xemu binds on every network interface,
// an exception the owner approved with a warning at every debug start
// (transport.go, docs/mega65-debug.md).
//
// The options come from xmega65 -h of the Xemu release 20261205130457
// (master): -prg <file> loads a PRG and starts it, choosing C64 or MEGA65
// mode from its load address ($0801 or $2001); -rom <file> overrides the
// ROM Hyppo loaded; -useinitrom uses Xemu's built-in init ROM (the free
// Open-ROMs) instead; -besure skips the "are you sure" questions; -nosound
// mutes it; -fastboot boots without sleeping; -virtsd -sdimg <folder>
// builds the SD card in memory; -extonboard <file> replaces the onboarding
// utility (profile.go).
package xmega65

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Config says how to start xmega65.
type Config struct {
	// Exe is the absolute path of xmega65.
	Exe string
	// PRG is the absolute path of the program.
	PRG string
	// ROM is the absolute path of the MEGA65 ROM (MEGA65.ROM, 128 KB).
	// Empty: Xemu's built-in init ROM (-useinitrom), the free Open-ROMs
	// (BuiltinROMVersion), which run C64-mode programs only.
	ROM string
	// WorkDir is the folder xmega65 runs in. Empty: the current one.
	WorkDir string
	// Mute starts it without sound (-nosound).
	Mute bool
	// Monitor is the value of -uartmon (Transport.Arg) for a debug
	// session; empty for a plain run.
	Monitor string
	// Extra are options for tests (-headless, -sleepless); never from a
	// project file.
	Extra []string
	// Env are extra environment variables for tests (XEMU_PREF_DIR, which
	// keeps the user's Xemu settings out of a test); never from a project.
	Env []string
	// Profile, when set, is an absolute folder Xemu uses as its settings
	// folder instead of the user's (XEMU_PREF_DIR), with a virtual SD card
	// and the onboarding utility replaced (profile.go). PageZero sets it
	// for the Open-ROMs.
	Profile string
}

// Args returns the command line options of cfg, without the program name.
func Args(cfg Config) ([]string, error) {
	if cfg.PRG == "" {
		return nil, errors.New("xmega65: no program")
	}
	if !strings.EqualFold(filepath.Ext(cfg.PRG), ".prg") {
		return nil, fmt.Errorf("xmega65: %s is no .prg", filepath.Base(cfg.PRG))
	}
	args := []string{"-besure", "-fastboot"}
	if cfg.ROM == "" {
		args = append(args, "-useinitrom")
	} else {
		args = append(args, "-rom", cfg.ROM)
	}
	// The whole value is one string: Xemu's -prg is not split on ',' (see
	// configdb.c and inject.c in github.com/lgblgblgb/xemu, where it goes to
	// inject_register_prg and xemu_load_file as is), unlike x16emu's
	// "-prg <file>[,<addr>]". A comma in the path needs no workaround; the
	// load address is the PRG's own two-byte header.
	args = append(args, "-prg", cfg.PRG)
	if cfg.Mute {
		args = append(args, "-nosound")
	}
	if cfg.Monitor != "" {
		args = append(args, "-uartmon", cfg.Monitor)
	}
	if cfg.Profile != "" {
		if !filepath.IsAbs(cfg.Profile) {
			return nil, errors.New("xmega65: the profile folder is not an absolute path")
		}
		args = append(args, profileArgs(cfg.Profile)...)
	}
	return append(args, cfg.Extra...), nil
}

// Process is a running xmega65. It is safe for use by several goroutines.
type Process struct {
	cmd     *exec.Cmd
	out     *tail
	exited  chan struct{}
	waitErr error
	stop    sync.Once
	stopped atomic.Bool
	// lifetimeErr is set when the emulator could not be tied to the IDE's
	// life (Windows job object refused); it runs anyway.
	lifetimeErr error
}

// LifetimeErr is non-nil when the emulator could not be tied to the IDE's
// lifetime (the Windows job object refused it). The emulator still runs.
func (p *Process) LifetimeErr() error { return p.lifetimeErr }

var (
	runningMu sync.Mutex
	running   = map[*Process]bool{}
)

// Launch starts xmega65 and returns once the process runs.
func Launch(cfg Config) (*Process, error) {
	if !filepath.IsAbs(cfg.Exe) {
		return nil, fmt.Errorf("xmega65: %q is not an absolute path", cfg.Exe)
	}
	args, err := Args(cfg)
	if err != nil {
		return nil, err
	}
	env := cfg.Env
	if cfg.Profile != "" {
		if err := PrepareProfile(cfg.Profile); err != nil {
			return nil, fmt.Errorf("xmega65: profile: %w", err)
		}
		// Last, so it wins over an XEMU_PREF_DIR of the environment.
		env = append(append([]string(nil), env...), "XEMU_PREF_DIR="+cfg.Profile)
	}
	out := &tail{}
	cmd := exec.Command(cfg.Exe, args...)
	cmd.Dir = cfg.WorkDir
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = 2 * time.Second
	prepare(cmd)
	p := &Process{cmd: cmd, out: out, exited: make(chan struct{})}
	// Start and wait from one goroutine pinned to its OS thread: on Linux
	// the parent-death signal belongs to the thread that forked.
	started := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		if err := cmd.Start(); err != nil {
			started <- err
			close(p.exited)
			return
		}
		p.lifetimeErr = bind(cmd)
		runningMu.Lock()
		running[p] = true
		runningMu.Unlock()
		started <- nil
		p.waitErr = cmd.Wait()
		runningMu.Lock()
		delete(running, p)
		runningMu.Unlock()
		close(p.exited)
	}()
	if err := <-started; err != nil {
		return nil, fmt.Errorf("xmega65: %w", err)
	}
	return p, nil
}

// Stop ends the emulator and waits a little for it.
func (p *Process) Stop() error {
	p.stop.Do(func() {
		p.stopped.Store(true)
		select {
		case <-p.exited:
			return
		default:
		}
		killTree(p.cmd)
		select {
		case <-p.exited:
		case <-time.After(5 * time.Second):
		}
	})
	return nil
}

// Exited is closed when the process has ended.
func (p *Process) Exited() <-chan struct{} { return p.exited }

// ExitErr is why the process ended: nil when the user closed it (or Stop
// did), else the wait error. Valid after Exited.
func (p *Process) ExitErr() error {
	select {
	case <-p.exited:
	default:
		return nil
	}
	if p.stopped.Load() {
		return nil
	}
	return p.waitErr
}

// Output is the last few KiB the emulator printed (Xemu logs a lot).
func (p *Process) Output() string { return p.out.String() }

// Shutdown stops every xmega65 this process started (the IDE quits).
func Shutdown() {
	runningMu.Lock()
	ps := make([]*Process, 0, len(running))
	for p := range running {
		ps = append(ps, p)
	}
	runningMu.Unlock()
	for _, p := range ps {
		_ = p.Stop()
	}
}

const tailSize = 8 << 10

// tail keeps the last tailSize bytes written to it: memory use is bounded
// whatever the emulator prints.
type tail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *tail) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := len(b)
	if len(b) > tailSize {
		b = b[len(b)-tailSize:]
	}
	t.buf = append(t.buf, b...)
	if over := len(t.buf) - tailSize; over > 0 {
		t.buf = append(t.buf[:0], t.buf[over:]...)
	}
	return n, nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.ToValidUTF8(string(t.buf), "?")
}
