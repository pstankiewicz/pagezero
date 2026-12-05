package ide

import (
	"errors"
	"fmt"

	"pagezero/internal/machine"
	"pagezero/internal/settings"
	"pagezero/internal/sid"
)

// HVSCPath returns the folder of the user's local HVSC copy from the settings
// ("" when none is set).
func (c *Controller) HVSCPath() string {
	if c.deps.LoadSettings == nil {
		return ""
	}
	set, err := c.deps.LoadSettings()
	if err != nil {
		return ""
	}
	return set.SID.HVSCPath
}

// SetHVSCPath writes the HVSC folder to the settings file.
func (c *Controller) SetHVSCPath(p string) error {
	if c.deps.SettingsPath == nil {
		return errors.New("no settings file")
	}
	file, err := c.deps.SettingsPath()
	if err != nil {
		return err
	}
	return settings.SetSIDHVSCPath(file, p)
}

// BASICROMs reads the BASIC and KERNAL images from the VICE the settings name
// for the C64, for RSID tunes that are BASIC programs. PageZero never ships
// them.
func (c *Controller) BASICROMs() (*sid.ROMs, error) {
	if c.deps.LoadSettings == nil {
		return nil, sid.ErrNoBASICROM
	}
	set, err := c.deps.LoadSettings()
	if err != nil {
		return nil, err
	}
	m := machine.C64
	exe, err := set.ViceProgram(m.ID, m.ViceBinary)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", sid.ErrNoBASICROM, err)
	}
	return sid.LoadROMs(exe)
}
