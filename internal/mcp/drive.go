package mcp

import (
	"context"
	"encoding/json"
	"errors"

	"pagezero/internal/cli"
	"pagezero/internal/ide"
	"pagezero/internal/vice"
)

var toolDrive = &tool{
	name: "drive", title: "Switch drive 8 off or on",
	description: "Switch drive 8 of the running VICE off or back on while the program keeps running, to test what a program does " +
		"when a load breaks off. Off, a KERNAL LOAD or OPEN on device 8 fails with DEVICE NOT PRESENT (error 5); on, the drive " +
		"answers again with the same disk. Needs a run that has a drive 8 (not drive8 \"none\"); the built-in emulator has none to switch.",
	schema: obj(map[string]any{
		"drive8": enumProp("\"off\" switches drive 8 off, \"on\" switches it back on.", "off", "on"),
	}, "drive8"),
	run: func(s *Server, ctx context.Context, args json.RawMessage) *toolResult {
		var a struct {
			Drive8 string `json:"drive8"`
		}
		if r := decode(args, &a); r != nil {
			return r
		}
		if a.Drive8 != "off" && a.Drive8 != "on" {
			return errResult(`drive8 is "off" or "on".`)
		}
		if r := s.trust(); r != nil {
			return r
		}
		err := s.controller().SetDrive8(a.Drive8 == "off")
		switch {
		case err == nil:
			return okResult(map[string]any{"drive8": a.Drive8})
		case errors.Is(err, ide.ErrNoSession):
			return errResult(s.withGone("No program is running. Call run first."))
		case errors.Is(err, vice.ErrNoDrive8):
			return errResult("This run has no drive 8 (drive8 \"none\"), so there is nothing to switch. Call run again without drive8 \"none\".")
		case errors.Is(err, vice.ErrDrive8Off):
			return errResult("Drive 8 is already off. Call drive with drive8 \"on\" to switch it on.")
		case errors.Is(err, vice.ErrDrive8On):
			return errResult("Drive 8 is already on.")
		case errors.Is(err, ide.ErrDrive8Unsupported):
			return errResult("This emulator has no drive 8 to switch: drive works on VICE only, not on the built-in emulator.")
		}
		return errResult("Cannot switch drive 8: " + cli.OneLine(err.Error(), 200) + ".")
	},
}
