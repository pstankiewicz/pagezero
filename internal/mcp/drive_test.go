package mcp

import (
	"strings"
	"testing"

	"pagezero/internal/ide"
	"pagezero/internal/vice"
)

func TestDriveNoSession(t *testing.T) {
	r := newRig(t, opts{})
	r.init()
	_, isErr, text := r.tool("drive", map[string]any{"drive8": "off"})
	if !isErr || !strings.Contains(text, "No program is running. Call run first.") {
		t.Fatalf("%v %q", isErr, text)
	}
	if len(r.drives) != 0 {
		t.Fatalf("calls %v", r.drives)
	}
}

func TestDriveBadArgs(t *testing.T) {
	r := liveRig(t)
	for _, args := range []map[string]any{{}, {"drive8": "none"}, {"drive8": "off", "unit": 9}} {
		if _, isErr, text := r.tool("drive", args); !isErr {
			t.Fatalf("%v accepted: %q", args, text)
		}
	}
	if len(r.drives) != 0 {
		t.Fatalf("calls %v", r.drives)
	}
}

func TestDriveOffOn(t *testing.T) {
	r := liveRig(t)
	if got := r.ok("drive", map[string]any{"drive8": "off"}); got["drive8"] != "off" {
		t.Fatalf("%v", got)
	}
	if got := r.ok("drive", map[string]any{"drive8": "on"}); got["drive8"] != "on" {
		t.Fatalf("%v", got)
	}
	if len(r.drives) != 2 || !r.drives[0] || r.drives[1] {
		t.Fatalf("calls %v", r.drives)
	}
}

func TestDriveRefusals(t *testing.T) {
	r := liveRig(t)
	for _, c := range []struct {
		err  error
		want string
	}{
		{vice.ErrNoDrive8, `no drive 8 (drive8 "none")`},
		{vice.ErrDrive8Off, "already off"},
		{vice.ErrDrive8On, "already on"},
		{ide.ErrDrive8Unsupported, "built-in emulator"},
	} {
		r.driveErr = c.err
		_, isErr, text := r.tool("drive", map[string]any{"drive8": "off"})
		if !isErr || !strings.Contains(text, c.want) {
			t.Errorf("%v: %v %q", c.err, isErr, text)
		}
	}
}
