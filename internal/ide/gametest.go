package ide

import (
	"errors"

	"pagezero/internal/gametest"
	"pagezero/internal/machine"
	"pagezero/internal/settings"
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
	return gametest.Env{Exe: exe, NTSC: set.Emulator.NTSC(), Mute: !set.Emulator.Sound}, set.GameTest, nil
}
