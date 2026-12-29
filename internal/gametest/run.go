package gametest

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"pagezero/internal/preload"
	"pagezero/internal/vice"
	"pagezero/internal/vice/binmon"
)

// Env says how to start the emulator for a replay or a recording.
type Env struct {
	// Exe is the absolute path of x64sc.
	Exe string
	// NTSC selects the NTSC machine.
	NTSC bool
	// VICIIModel is the VIC-II model of the emulator (-VICIImodel, one of
	// vice.VICIIModels); empty is VICE's default for the standard.
	VICIIModel string
	// SoundDevice is passed to VICE (tests: "dummy").
	SoundDevice string
	// WorkDir is the emulator's working directory.
	WorkDir string
	// ExtraArgs are VICE options from the user's settings.
	ExtraArgs []string
	// Mute starts the emulator without sound.
	Mute bool
	// NoHostKeys makes the emulator ignore the host keyboard (a replay that
	// a tool started: keys meant for another program must not reach it).
	NoHostKeys bool
	// Window places the emulator window when valid.
	Window vice.Geometry
	// Probe, when set, is called during a recording every 50 frames, with
	// the emulator stopped at the frame boundary (tests look at the screen).
	Probe func(ctx context.Context, c *binmon.Client, frame int)
	// Launch starts the emulator (nil: vice.Launch). The IDE passes its
	// own launcher, so the settings and the tests' options apply.
	Launch func(ctx context.Context, cfg vice.Config) (Session, error)
	// Preload is written into RAM after the machine has booted and before
	// the program is loaded (the parts of the program that BASIC would load).
	Preload []preload.Block
	// Cartridge is the absolute path of a .crt the emulator starts with
	// (-cartcrt) instead of a PRG; Run and RecordSession then take no PRG
	// (nil) and frame 0 is the stop right after the machine's reset, when
	// the cartridge starts. Entry and Preload do not apply to it.
	Cartridge string
	// Disk8 is the absolute path of a disk image attached to drive 8, read
	// write; NoDrive8 starts without drive 8 (the two exclude each other).
	Disk8    string
	NoDrive8 bool
}

// Session is a running emulator with a binary monitor connection
// (*vice.Session).
type Session interface {
	Client() *binmon.Client
	Stop() error
}

// launch starts the emulator without a program and connects a driver. warp
// runs the emulation at full speed (a replay, the boot of a recording).
func (e Env) launch(ctx context.Context, warp bool) (Session, *Driver, error) {
	cfg := vice.Config{Exe: e.Exe, SoundDevice: e.SoundDevice, WorkDir: e.WorkDir, ExtraArgs: e.ExtraArgs,
		Mute: e.Mute, NoHostKeys: e.NoHostKeys, Window: e.Window, VICIIModel: e.VICIIModel, Warp: warp, StartTimeout: 60 * time.Second, StopTimeout: 10 * time.Second,
		Cartridge: vice.Cartridge{Path: e.Cartridge}, Disk8: e.Disk8, NoDrive8: e.NoDrive8}
	if e.NTSC {
		cfg.Video = vice.NTSC
	}
	launch := e.Launch
	if launch == nil {
		launch = func(ctx context.Context, cfg vice.Config) (Session, error) {
			s, err := vice.Launch(ctx, cfg, vice.Program{})
			if err != nil {
				return nil, err
			}
			return s, nil
		}
	}
	var s Session
	var err error
	for try := 0; try < 50; try++ { // a session that is still ending frees its slot soon
		s, err = launch(ctx, cfg)
		if !errors.Is(err, vice.ErrAlreadyRunning) {
			break
		}
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	if err != nil {
		return nil, nil, err
	}
	d, err := NewDriver(ctx, s.Client())
	if err != nil {
		_ = s.Stop()
		return nil, nil, err
	}
	d.Preload = e.Preload
	return s, d, nil
}

// start boots the program into the driver (or restores the snapshot).
func start(ctx context.Context, env Env, d *Driver, prg []byte, t *Test) error {
	if t.Snapshot != "" {
		return d.BootSnapshot(ctx, t.Snapshot)
	}
	if env.Cartridge != "" {
		return d.BootCart(ctx)
	}
	basic, entry, err := startOf(prg, t.Entry)
	if err != nil {
		return err
	}
	if basic {
		return d.BootBasic(ctx, prg)
	}
	return d.Boot(ctx, prg, entry)
}

// EntryBasic is the value of the entry key that starts a pure BASIC program
// with RUN (see [Driver.BootBasic]).
const EntryBasic = "basic"

// startOf says how a test starts the program: basic is true for a BASIC
// program started with RUN (entry = "basic", or no entry given and the
// program is BASIC at $0801 without a SYS line), else entry is the address
// to jump to.
func startOf(prg []byte, written string) (basic bool, entry uint16, err error) {
	if strings.EqualFold(written, EntryBasic) {
		return true, 0, nil
	}
	if written != "" {
		v, err := ParseNumber(written, 0xFFFF)
		return false, uint16(v), err
	}
	entry, err = Entry(prg)
	if err != nil && len(prg) >= 3 && prg[0] == 0x01 && prg[1] == 0x08 {
		return true, 0, nil
	}
	return false, entry, err
}

// checkStart checks how the program starts before an emulator is launched.
func checkStart(env Env, prg []byte, snapshot, entry string) error {
	if env.Cartridge != "" {
		if entry != "" {
			return errors.New("gametest: entry does not apply to a cartridge, which starts by itself at the reset")
		}
		if len(env.Preload) > 0 {
			return errors.New("gametest: preload does not apply to a cartridge")
		}
		if env.Disk8 != "" && env.NoDrive8 {
			return errors.New("gametest: disk8 and drive8 \"none\" exclude each other")
		}
		return nil
	}
	if snapshot == "" {
		if _, _, err := startOf(prg, entry); err != nil {
			return err
		}
	}
	return nil
}

// Run replays t on the program prg (the bytes of its PRG file) in a fresh
// emulator, which is stopped when it returns. limit lowers the frame limit.
// An error means the replay could not be run at all; one in Result.Err, that
// it did not finish.
func Run(ctx context.Context, env Env, prg []byte, t *Test, limit int) (Result, error) {
	if l := t.unresolved(); l != "" {
		return Result{}, fmt.Errorf("label %q is not resolved: call Resolve with the labels of the build first", l)
	}
	if err := checkStart(env, prg, t.Snapshot, t.Entry); err != nil {
		return Result{}, err
	}
	if t.Video != "" {
		env.NTSC = t.Video == "ntsc" || t.Video == "NTSC"
	}
	s, d, err := env.launch(ctx, true)
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = s.Stop() }()
	if err := start(ctx, env, d, prg, t); err != nil {
		return Result{}, err
	}
	return Play(ctx, d, t, limit), nil
}

// RecordSession starts the program in an emulator window and records the
// play, at the machine's real speed, until stop is closed or the frame limit
// is reached; the emulator is stopped when it returns. base supplies the start (entry, snapshot, video)
// of the new test.
func RecordSession(ctx context.Context, env Env, prg []byte, base Test, maxFrames int, stop, capture <-chan struct{}, progress func(int)) (*Test, error) {
	if err := checkStart(env, prg, base.Snapshot, base.Entry); err != nil {
		return nil, err
	}
	if base.Video != "" {
		env.NTSC = base.Video == "ntsc"
	}
	// The boot to the BASIC prompt runs at full speed, the play at 100 %.
	s, d, err := env.launch(ctx, true)
	if err != nil {
		return nil, err
	}
	defer func() { _ = s.Stop() }()
	if err := start(ctx, env, d, prg, &base); err != nil {
		return nil, err
	}
	if err := vice.SetWarp(ctx, s.Client(), false); err != nil {
		return nil, err
	}
	// Real time: the player sees the game at its normal speed.
	ft := PALFrame
	if env.NTSC {
		ft = NTSCFrame
	}
	if probe := env.Probe; probe != nil {
		c, then := s.Client(), progress
		progress = func(frame int) {
			if then != nil {
				then(frame)
			}
			probe(ctx, c, frame)
		}
	}
	t, err := Record(ctx, d, RecordOptions{MaxFrames: maxFrames, Stop: stop, Capture: capture, Progress: progress, FrameTime: ft})
	if t == nil {
		return nil, err
	}
	t.Name, t.Target, t.Entry, t.Snapshot, t.Video = base.Name, base.Target, base.Entry, base.Snapshot, base.Video
	if err != nil {
		return t, fmt.Errorf("recording ended early: %w", err)
	}
	return t, nil
}
