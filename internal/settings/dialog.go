package settings

import (
	"fmt"
	"strings"

	"pagezero/internal/machine"
)

// The settings dialog edits a few keys of the user's settings file. Each write
// touches one line (see editSettingsText), so comments and unknown keys stay.

// ToolKey describes one program setting the dialog shows.
type ToolKey struct {
	// ID is the TOML key in [tools], or "vice" for the [vice] entry of the
	// default machine (c64) and "vice_<machine>" for another machine's
	// ("vice_vic20", "vice_plus4", "vice_c128"; "vice_x16" is x16emu,
	// "vice_mega65" xmega65).
	ID string
	// Program is the plain name looked up by Detect.
	Program string
}

// ToolKeys lists the programs of the dialog in display order.
var ToolKeys = []ToolKey{
	{"vice", machine.Default().ViceBinary},
	{"vice_vic20", machine.VIC20.ViceBinary},
	{"vice_plus4", machine.Plus4.ViceBinary},
	{"vice_c128", machine.C128.ViceBinary},
	{"vice_x16", machine.X16.ViceBinary},
	{"vice_mega65", machine.MEGA65.ViceBinary},
	{"java", "java"},
	{"kickass_jar", "KickAss.jar"},
	{"acme", "acme"},
	{"64tass", "64tass"},
	{"ca65", "ca65"},
	{"ld65", "ld65"},
	{"cl65", "cl65"},
	{"cc65", "cc65"},
	{"dasm", "dasm"},
	{"oscar64", "oscar64"},
	{"llvm_mos", "mos-c64-clang"},
	{"prog8c", "prog8c"},
	{"trse", "trse"},
	{"exomizer", "exomizer"},
	{"tscrunch", "tscrunch"},
	{"dali", "dali"},
	{"zx0", "zx0"},
	{"d64copy", "d64copy"},
	{"cbmctrl", "cbmctrl"},
	{"spindle", "spin"},
	{"sidreloc", "sidreloc"},
	{"clangd", "clangd"},
	{"git", "git"},
}

// Detect looks for the program of a ToolKey in PATH and the standard install
// folders, the same search Resolve does for a plain name.
func Detect(id string) (string, error) {
	for _, k := range ToolKeys {
		if k.ID == id {
			return Resolve("", k.Program)
		}
	}
	return "", fmt.Errorf("settings: unknown tool %q", id)
}

// Tool returns the configured value of a ToolKey ("" when not set).
func (s Settings) Tool(id string) string {
	t := s.Tools
	switch id {
	case "vice":
		return s.Vice[machine.Default().ID]
	case "vice_vic20", "vice_plus4", "vice_c128", "vice_x16", "vice_mega65":
		return s.Vice[strings.TrimPrefix(id, "vice_")]
	case "java":
		return t.Java
	case "kickass_jar":
		return t.KickAssJar
	case "acme":
		return t.Acme
	case "64tass":
		return t.Tass64
	case "ca65":
		return t.Ca65
	case "ld65":
		return t.Ld65
	case "cl65":
		return t.Cl65
	case "cc65":
		return t.CC65
	case "dasm":
		return t.Dasm
	case "oscar64":
		return t.Oscar64
	case "llvm_mos":
		return t.LLVMMOS
	case "prog8c":
		return t.Prog8c
	case "trse":
		return t.Trse
	case "exomizer":
		return t.Exomizer
	case "tscrunch":
		return t.TSCrunch
	case "dali":
		return t.Dali
	case "zx0":
		return t.ZX0
	case "d64copy":
		return t.D64Copy
	case "cbmctrl":
		return t.CbmCtrl
	case "spindle":
		return t.Spindle
	case "sidreloc":
		return t.Sidreloc
	case "clangd":
		return t.Clangd
	case "git":
		return t.Git
	}
	return ""
}

// SetTool writes one program setting of the dialog: [tools] <id>, or
// [vice] c64 for "vice", [vice] vic20 for "vice_vic20" (and so on). An empty value means "look it up in PATH".
func SetTool(path, id, value string) error {
	known := false
	for _, k := range ToolKeys {
		known = known || k.ID == id
	}
	if !known {
		return fmt.Errorf("settings: unknown tool %q", id)
	}
	if err := checkValue(value); err != nil {
		return fmt.Errorf("settings: %s: %w", id, err)
	}
	table, key := "tools", id
	if id == "vice" {
		table, key = "vice", machine.Default().ID
	}
	if m, ok := strings.CutPrefix(id, "vice_"); ok {
		table, key = "vice", m
	}
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, table, key, tomlString(value))
	})
}

// SetEmulatorVideo writes "video" ("pal" or "ntsc") in [emulator].
func SetEmulatorVideo(path, video string) error {
	if video != "pal" && video != "ntsc" {
		return fmt.Errorf("settings: emulator.video %q must be \"pal\" or \"ntsc\"", video)
	}
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "emulator", "video", tomlString(video))
	})
}

// SetEmulatorWarp writes "warp_until_start" in [emulator].
func SetEmulatorWarp(path string, on bool) error {
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "emulator", "warp_until_start", fmt.Sprint(on))
	})
}

// SetEmulatorFastGuestBoot writes "fast_guest_boot" in [emulator].
func SetEmulatorFastGuestBoot(path string, on bool) error {
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "emulator", "fast_guest_boot", fmt.Sprint(on))
	})
}

// SetEmulatorSound writes "sound" in [emulator]: whether VICE starts with
// its sound on.
func SetEmulatorSound(path string, on bool) error {
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "emulator", "sound", fmt.Sprint(on))
	})
}

// SetDebugErrorHelp writes "error_help" in the [debug] table, touching only
// that line.
func SetDebugErrorHelp(path string, on bool) error {
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "debug", "error_help", fmt.Sprint(on))
	})
}

// SetDebugRaiseOnStop writes "raise_on_stop" in the [debug] table, touching
// only that line.
func SetDebugRaiseOnStop(path string, on bool) error {
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "debug", "raise_on_stop", fmt.Sprint(on))
	})
}

// SetDebugInlineValues writes "inline_values" in the [debug] table, touching
// only that line.
func SetDebugInlineValues(path string, on bool) error {
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "debug", "inline_values", fmt.Sprint(on))
	})
}

// SetDebugRewind writes "rewind" in the [debug] table, touching only that
// line.
func SetDebugRewind(path string, on bool) error {
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "debug", "rewind", fmt.Sprint(on))
	})
}

// SetEmulatorConfirmOnExit writes "confirm_on_exit" in [emulator].
func SetEmulatorConfirmOnExit(path string, on bool) error {
	return setEmulatorBool(path, "confirm_on_exit", on)
}

// SetEmulatorReuse writes "reuse" in [emulator].
func SetEmulatorReuse(path string, on bool) error {
	return setEmulatorBool(path, "reuse", on)
}

// SetEmulatorRememberWindow writes "remember_window" in [emulator].
func SetEmulatorRememberWindow(path string, on bool) error {
	return setEmulatorBool(path, "remember_window", on)
}

// SetEmulatorRunTarget writes "run_target" ("vice" or "builtin") in
// [emulator].
func SetEmulatorRunTarget(path, target string) error {
	if target != RunTargetVICE && target != RunTargetBuiltin {
		return fmt.Errorf("settings: emulator.run_target %q must be \"vice\" or \"builtin\"", target)
	}
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "emulator", "run_target", tomlString(target))
	})
}

// SetEmulatorSIDModel writes "sid_model" ("6581" or "8580") in [emulator].
func SetEmulatorSIDModel(path, model string) error {
	if model != SID6581 && model != SID8580 {
		return fmt.Errorf("settings: emulator.sid_model %q must be \"6581\" or \"8580\"", model)
	}
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "emulator", "sid_model", tomlString(model))
	})
}

// SetEmulatorSoundDevice writes "sound_device" ("default" or "none") in
// [emulator].
func SetEmulatorSoundDevice(path, dev string) error {
	if dev != SoundDeviceDefault && dev != SoundDeviceNone {
		return fmt.Errorf("settings: emulator.sound_device %q must be \"default\" or \"none\"", dev)
	}
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "emulator", "sound_device", tomlString(dev))
	})
}

// SetEmulatorKeyboard writes "keyboard" ("positional" or "symbolic") in
// [emulator].
func SetEmulatorKeyboard(path, mode string) error {
	if mode != KeyboardPositional && mode != KeyboardSymbolic {
		return fmt.Errorf("settings: emulator.keyboard %q must be \"positional\" or \"symbolic\"", mode)
	}
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "emulator", "keyboard", tomlString(mode))
	})
}

// SetEmulatorROM writes one of "kernal_rom", "basic_rom" and "char_rom" in
// [emulator]; an empty file means the ROM of the VICE installation.
func SetEmulatorROM(path, key, file string) error {
	switch key {
	case "kernal_rom", "basic_rom", "char_rom":
	default:
		return fmt.Errorf("settings: emulator.%s is not a ROM setting", key)
	}
	if err := checkValue(file); err != nil {
		return fmt.Errorf("settings: emulator.%s: %w", key, err)
	}
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "emulator", key, tomlString(file))
	})
}

func setEmulatorBool(path, key string, on bool) error {
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "emulator", key, fmt.Sprint(on))
	})
}

// SetDebugLivePreview writes "live_preview" in the [debug] table, touching
// only that line.
func SetDebugLivePreview(path string, on bool) error {
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "debug", "live_preview", fmt.Sprint(on))
	})
}

// SetRunHotReloadOnSave writes "hot_reload_on_save" in the [run] table,
// touching only that line.
func SetRunHotReloadOnSave(path string, on bool) error {
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "run", "hot_reload_on_save", fmt.Sprint(on))
	})
}

// SetHistoryEnabled writes "enabled" in the [history] table, touching only
// that line.
func SetHistoryEnabled(path string, on bool) error {
	return editSettingsText(path, func(text string) (string, error) {
		return setTableKey(text, "history", "enabled", fmt.Sprint(on))
	})
}
