// Package x16emu starts x16emu, the Commander X16 emulator
// (github.com/X16Community/x16-emulator), with a built program.
//
// x16emu has no remote monitor: no socket, no GDB stub. Its -testbench
// mode is a headless stdin protocol for unit tests (set memory and
// registers, run a routine until it returns), with no breakpoints and no
// stepping, and its debugger is built into its own window (-debug, F12).
// So PageZero runs programs in it and, for Debug, starts it with its own
// debugger enabled and the first breakpoint of the program set; it does not
// drive a debugger of its own (see docs/manual.md).
//
// The options come from x16emu's usage text (src/main.c, release 49):
// -prg <file>[,<addr>] loads a PRG from the host file system, -run starts
// it, -scale 1-4 scales the 640x480 window, -debug [<addr>] enables the
// debugger with a breakpoint, -sound none mutes it, -warp runs at full
// speed, -fsroot sets the folder the X16 sees as its disk.
package x16emu

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Config says how to start x16emu.
type Config struct {
	// Exe is the absolute path of x16emu.
	Exe string
	// PRG is the absolute path of the program; Run starts it (-run).
	PRG string
	Run bool
	// WorkDir is the folder x16emu runs in and the root of its host file
	// system (-fsroot): the project folder, so LOAD and BLOAD of the
	// program find its files. Empty: x16emu's default.
	WorkDir string
	// Scale is the window scale, 1 to 4 (0 means DefaultScale).
	Scale int
	// Debug enables x16emu's own debugger (F12 enters it); with DebugAt
	// set it also stops at that address.
	Debug   bool
	DebugAt uint16
	HasAt   bool
	// Mute starts it without sound (-sound none).
	Mute bool
	// Warp runs it at full speed (-warp).
	Warp bool
}

// ErrComma is returned when the program path has a comma that cannot be
// avoided: x16emu reads everything after a comma of -prg as a load address.
var ErrComma = errors.New("x16emu: the program path has a comma, which -prg reads as a load address")

// SafePRG returns cfg with a PRG path x16emu reads whole. A comma in the
// path would start a load address, so the path is made relative to WorkDir
// (x16emu runs there) when the relative part has no comma; else ErrComma.
func SafePRG(cfg Config) (Config, error) {
	if !strings.Contains(cfg.PRG, ",") {
		return cfg, nil
	}
	if cfg.WorkDir != "" && filepath.IsAbs(cfg.PRG) {
		if rel, err := filepath.Rel(cfg.WorkDir, cfg.PRG); err == nil && !strings.Contains(rel, ",") &&
			rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			cfg.PRG = rel
			return cfg, nil
		}
	}
	return cfg, ErrComma
}

// DefaultScale is the window scale when none is set: 640 x 480 doubled.
const DefaultScale = 2

// Args returns the command line options of cfg, without the program name.
func Args(cfg Config) ([]string, error) {
	if cfg.PRG == "" {
		return nil, errors.New("x16emu: no program")
	}
	if !strings.EqualFold(filepath.Ext(cfg.PRG), ".prg") {
		return nil, fmt.Errorf("x16emu: %s is no .prg", filepath.Base(cfg.PRG))
	}
	if strings.Contains(cfg.PRG, ",") {
		return nil, ErrComma
	}
	scale := cfg.Scale
	if scale == 0 {
		scale = DefaultScale
	}
	if scale < 1 || scale > 4 {
		return nil, fmt.Errorf("x16emu: scale %d is not 1 to 4", scale)
	}
	args := []string{"-prg", cfg.PRG}
	if cfg.Run {
		args = append(args, "-run")
	}
	args = append(args, "-scale", strconv.Itoa(scale))
	if cfg.WorkDir != "" {
		args = append(args, "-fsroot", cfg.WorkDir)
	}
	if cfg.Debug {
		args = append(args, "-debug")
		if cfg.HasAt {
			args = append(args, fmt.Sprintf("%04x", cfg.DebugAt))
		}
	}
	if cfg.Mute {
		args = append(args, "-sound", "none")
	}
	if cfg.Warp {
		args = append(args, "-warp")
	}
	return args, nil
}

// Process is a running x16emu. It is safe for use by several goroutines.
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

// Launch starts x16emu. It returns once the process is running; the
// emulator outlives ctx-free callers until Stop or Shutdown.
func Launch(cfg Config) (*Process, error) {
	if !filepath.IsAbs(cfg.Exe) {
		return nil, fmt.Errorf("x16emu: %q is not an absolute path", cfg.Exe)
	}
	cfg, err := SafePRG(cfg)
	if err != nil {
		return nil, err
	}
	args, err := Args(cfg)
	if err != nil {
		return nil, err
	}
	out := &tail{}
	cmd := exec.Command(cfg.Exe, args...)
	cmd.Dir = cfg.WorkDir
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
		return nil, fmt.Errorf("x16emu: %w", err)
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

// Output is the last few KiB the emulator printed.
func (p *Process) Output() string { return p.out.String() }

// Shutdown stops every x16emu this process started (the IDE quits).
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
