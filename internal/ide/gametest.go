package ide

import (
	"context"
	"errors"

	"pagezero/internal/build"
	"pagezero/internal/gametest"
	"pagezero/internal/machine"
	"pagezero/internal/preload"
	"pagezero/internal/project"
	"pagezero/internal/settings"
	"pagezero/internal/vice"
)

// ErrGameTestMachine is returned by GameTestEnv for a machine other than the
// C64: the game tests drive CIA 1 and the C64 KERNAL.
var ErrGameTestMachine = errors.New("game tests run on the C64 only")

// GameTestEnv returns how to start VICE for a game test (the program from
// the settings, the video standard, sound off) and the caps of the settings.
func (c *Controller) GameTestEnv(mach machine.Profile) (gametest.Env, settings.GameTest, error) {
	if !mach.IsC64() {
		return gametest.Env{}, settings.GameTest{}, ErrGameTestMachine
	}
	set, err := c.deps.LoadSettings()
	if err != nil {
		return gametest.Env{}, settings.GameTest{}, err
	}
	exe, err := set.ViceProgram(mach.ID, mach.ViceBinary)
	if err != nil {
		return gametest.Env{}, settings.GameTest{}, err
	}
	// Sound stays off whatever the settings say. The game tests stop the
	// emulator at every frame, and each monitor stop suspends and resumes
	// VICE's sound device: with the sound on that took about 38 ms a stop
	// on macOS (VICE 3.10, Core Audio; measured), so a recording ran at
	// about 13 frames a second and the window stayed black for the ten
	// seconds of the boot to the BASIC prompt.
	env := gametest.Env{Exe: exe, NTSC: set.Emulator.NTSC(), VICIIModel: set.Emulator.VICIIModel, Mute: true}
	if launch := c.deps.Launch; launch != nil {
		// The IDE's launcher: what it adds for every emulator (in tests:
		// the dummy sound device) applies to the game tests too.
		env.Launch = func(ctx context.Context, cfg vice.Config) (gametest.Session, error) {
			s, err := launch(ctx, cfg, vice.Program{})
			if err != nil {
				return nil, err
			}
			gs, ok := s.(gametest.Session)
			if !ok {
				_ = s.Stop()
				return nil, errors.New("ide: the emulator session has no monitor connection")
			}
			return gs, nil
		}
	}
	return env, set.GameTest, nil
}

// GamePreload builds what the `preload` key of target names and returns the
// blocks a game test of target puts into RAM before its program loads; output
// is the program of target (checked for overlap). It returns nil for a
// target without the key.
func (c *Controller) GamePreload(ctx context.Context, p *project.Project, target, output string) ([]preload.Block, error) {
	specs := PreloadSpecs(p, target, nil)
	if len(specs) == 0 {
		return nil, nil
	}
	set, err := c.deps.LoadSettings()
	if err != nil {
		return nil, err
	}
	bopts := build.Options{Settings: set, Compilers: c.deps.Compilers, Incremental: true}
	return resolveRunPreload(ctx, p, target, specs, c.deps.Build, bopts, output)
}
