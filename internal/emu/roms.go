package emu

import (
	"errors"
	"strings"
	"unicode/utf8"

	"pagezero/internal/c64emu"
	"pagezero/internal/settings"
	"pagezero/internal/vicerom"
)

// ROMProblem says why the ROMs could not be loaded, for a message that says
// how to fix it.
type ROMProblem uint8

const (
	// ROMsOK: no problem.
	ROMsOK ROMProblem = iota
	// ROMsNoSource: an image has no file set and there is no VICE
	// installation to read it from (or VICE has no such file).
	ROMsNoSource
	// ROMsBadFile: a file set in the settings could not be read or has the
	// wrong size.
	ROMsBadFile
)

// ROMError is the error of LoadROMs.
type ROMError struct {
	Problem ROMProblem
	// Kind is the image that failed ("KERNAL", "BASIC", "character").
	Kind vicerom.Kind
	// Path is the file set in the settings, for ROMsBadFile.
	Path string
	// Detail is the underlying error's text, capped.
	Detail string
	// Size is the size the image must have, when the file has another.
	Size int
	Err    error
}

func (e *ROMError) Error() string { return e.Err.Error() }
func (e *ROMError) Unwrap() error { return e.Err }

// maxDetail caps the error text shown to the user.
const maxDetail = 200

// ROMSourceFor is where the ROMs come from with these settings: the files of
// [emulator] kernal_rom, basic_rom and char_rom, and the C64 VICE program of
// the settings (or x64sc on the PATH) for the rest.
func ROMSourceFor(set settings.Settings) c64emu.ROMSource {
	exe, _ := set.ViceProgram("c64", "x64sc")
	e := set.Emulator
	return c64emu.ROMSource{ViceExe: exe, Kernal: e.KernalROM, Basic: e.BasicROM, Chargen: e.CharROM}
}

// LoadROMs reads the three images with these settings. It reads at most
// 20 KB from disk and is meant for a background goroutine or the start of
// the emulator, never the IDE's start.
func LoadROMs(set settings.Settings) (*c64emu.ROMSet, error) {
	src := ROMSourceFor(set)
	roms, err := c64emu.LoadROMs(src)
	if err == nil {
		return roms, nil
	}
	return nil, classify(src, err)
}

func classify(src c64emu.ROMSource, err error) error {
	re := &ROMError{Err: err, Problem: ROMsNoSource}
	msg := err.Error()
	for _, k := range []vicerom.Kind{vicerom.Kernal, vicerom.Basic, vicerom.Chargen} {
		if strings.Contains(msg, ": "+k.String()+":") {
			re.Kind = k
			switch k {
			case vicerom.Kernal:
				re.Path = src.Kernal
			case vicerom.Basic:
				re.Path = src.Basic
			default:
				re.Path = src.Chargen
			}
			break
		}
	}
	if re.Path != "" {
		re.Problem = ROMsBadFile
		re.Detail = msg
		if i := strings.LastIndex(msg, ": "); i >= 0 {
			re.Detail = msg[i+2:]
		}
		re.Detail = capText(re.Detail, maxDetail)
		if strings.Contains(msg, "the image must be") {
			re.Size = re.Kind.Size()
		}
	}
	if !errors.Is(err, c64emu.ErrROM) {
		re.Problem = ROMsBadFile
	}
	return re
}

// capText cuts s to at most n bytes at a rune boundary, with an ellipsis.
func capText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}
