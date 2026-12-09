// Package prgtrace runs a program in VICE for a short time with the
// emulator's profiler on and reports which addresses an instruction was
// executed at. The import of a .prg file (package prgimport) takes them as
// code for certain.
//
// What a trace sees is what the program does in the time given: a path that
// waits for a key, the joystick or a later moment is not taken, and the code
// behind it stays unknown.
package prgtrace

import (
	"context"
	"errors"
	"fmt"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/machine"
	"pagezero/internal/vice"
)

// Limits of a trace, in seconds.
const (
	MinSeconds = 1
	MaxSeconds = 120
)

// callTimeout bounds one monitor call.
const callTimeout = 10 * time.Second

// Config says how to run the program.
type Config struct {
	// Exe is the absolute path of the emulator (resolved from the settings).
	Exe string
	// Machine is the machine; the emulator model and options follow it.
	Machine machine.Profile
	NTSC    bool
	// Seconds is how long the program runs with the profiler on.
	Seconds int
	// ExtraArgs are emulator options from the user's settings.
	ExtraArgs []string
	// SoundDevice is passed as -sounddev when not empty (tests: "dummy").
	SoundDevice string
	// WorkDir is the emulator's working directory (absolute), "" for none.
	WorkDir string
}

// Run starts the emulator without a program, switches the profiler on,
// starts the program through the monitor, lets it run for Seconds and reads
// every instruction that ran. It returns the addresses, in address order. The
// emulator is stopped on every path out. The profiler starts right after the
// program was handed to the emulator, so the first moments of its start-up
// can be missed.
func Run(ctx context.Context, prgPath string, c Config) ([]uint16, error) {
	if c.Seconds < MinSeconds || c.Seconds > MaxSeconds {
		return nil, fmt.Errorf("prgtrace: %d seconds, want %d..%d", c.Seconds, MinSeconds, MaxSeconds)
	}
	cfg := vice.Config{Exe: c.Exe, WarpUntilStart: true, TextMonitor: true, InjectPRG: true, Mute: true,
		SoundDevice: c.SoundDevice, WorkDir: c.WorkDir, ExtraArgs: c.ExtraArgs}
	if !c.Machine.IsC64() {
		cfg.Model = c.Machine.ViceModelFor(c.NTSC)
		cfg.Memory = c.Machine.ViceMemory
		cfg.ExtraArgs = append(append([]string(nil), c.Machine.ViceArgs...), cfg.ExtraArgs...)
	}
	var sess *vice.Session
	var err error
	for try := 0; try < 20; try++ { // a session that is still ending frees its slot soon
		sess, err = vice.Launch(ctx, cfg, vice.Program{})
		if !errors.Is(err, vice.ErrAlreadyRunning) {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	if err != nil {
		return nil, err
	}
	defer sess.Stop()

	tm, err := debugger.NewTextMonitor(sess.TextAddr())
	if err != nil {
		return nil, err
	}
	d, err := debugger.Attach(ctx, sess.Client(), debugger.Options{Text: tm, History: tm, Clock: tm})
	if err != nil {
		return nil, err
	}
	defer d.Close()

	cctx, cancel := context.WithTimeout(ctx, callTimeout)
	err = sess.Client().Autostart(cctx, prgPath, true)
	if err == nil {
		err = d.ProfileStart(cctx)
	}
	cancel()
	if err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(time.Duration(c.Seconds) * time.Second):
	}
	rctx, cancel := context.WithTimeout(ctx, 16*callTimeout)
	defer cancel()
	p, err := d.CoverageCollect(rctx)
	if err != nil {
		return nil, err
	}
	var out []uint16
	for _, in := range p.Instrs {
		if in.Count > 0 {
			out = append(out, in.Addr)
		}
	}
	return out, nil
}
