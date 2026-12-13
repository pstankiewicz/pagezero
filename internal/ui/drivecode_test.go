package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
)

const driveToml = "name = \"g\"\n\n[[targets]]\nname = \"main\"\nsources = [\"main.asm\", \"drive.asm\"]\n"

// A file is marked as drive code from the command or the tab menu; the
// project file gets a minimal edit and the project reloads.
func TestMarkFileAsDriveCode(t *testing.T) {
	h := projectWindow(t, map[string]string{"pagezero.toml": driveToml, "main.asm": "rts\n", "drive.asm": "rts\n"}, "drive.asm")
	s := h.s
	if !s.cmdEnabled(ide.CmdDriveCodeToggle) {
		t.Fatal("the command is off with a project file open")
	}
	if s.cmdTitle(ide.CmdDriveCodeToggle) != s.tr.T("cmd_drivecode_on") {
		t.Fatalf("title %q", s.cmdTitle(ide.CmdDriveCodeToggle))
	}
	g := s.fgroup()
	if it := s.tabDriveCodeItem(g, g.active); it.disabled || it.label != s.tr.T("cmd_drivecode_on") {
		t.Fatalf("tab item %+v", it)
	}
	s.disp.Do(ide.CmdDriveCodeToggle)
	if !s.ws.Project.IsDriveCode("drive.asm") {
		t.Fatalf("not marked: %v (%s)", s.ws.Project.Debug.DriveCode, s.status)
	}
	data, err := os.ReadFile(filepath.Join(s.ws.Project.Root, "pagezero.toml"))
	if err != nil || !strings.HasSuffix(string(data), "[debug]\ndrive_code = [\"drive.asm\"]\n") || !strings.HasPrefix(string(data), driveToml) {
		t.Fatalf("%v\n%s", err, data)
	}
	if s.cmdTitle(ide.CmdDriveCodeToggle) != s.tr.T("cmd_drivecode_off") {
		t.Fatalf("title %q", s.cmdTitle(ide.CmdDriveCodeToggle))
	}
	// The tab menu unmarks it again.
	it := s.tabDriveCodeItem(g, g.active)
	if it.label != s.tr.T("cmd_drivecode_off") {
		t.Fatalf("tab item %q", it.label)
	}
	it.act()
	if s.ws.Project.IsDriveCode("drive.asm") {
		t.Fatalf("still marked: %s", s.status)
	}
}
