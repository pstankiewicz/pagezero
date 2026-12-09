package ui

import (
	"testing"

	"pagezero/internal/ide"
)

func TestAutoNumberCommand(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.bas": "10 print 1\n"}, "main.bas")
	h.frame()
	if !h.s.ed.AutoNumber() || !h.s.itemChecked(menuItem{cmd: ide.CmdEditAutoNumber}) {
		t.Fatal("the automatic line numbers are off by default")
	}
	h.s.disp.Do(ide.CmdEditAutoNumber)
	h.frame()
	if h.s.ed.AutoNumber() || h.s.itemChecked(menuItem{cmd: ide.CmdEditAutoNumber}) {
		t.Fatal("the command did not turn them off")
	}
	h.s.disp.Do(ide.CmdEditAutoNumber)
	h.frame()
	if !h.s.ed.AutoNumber() {
		t.Fatal("the command did not turn them on again")
	}
}
