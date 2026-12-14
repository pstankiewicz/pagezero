package ui

import (
	"context"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

func diskKeyRig(t *testing.T) (*harness, *diskTab, func() []uint16) {
	t.Helper()
	root, _ := diskFixture(t)
	deps, _ := fakeDeps(t, true)
	var mu sync.Mutex
	var entries []uint16
	deps.StartEntry = func(_ context.Context, _ ide.Session, _ string, entry uint16) error {
		mu.Lock()
		defer mu.Unlock()
		entries = append(entries, entry)
		return nil
	}
	deps.StartProgram = func(_ context.Context, _ ide.Session, _ string) error {
		mu.Lock()
		defer mu.Unlock()
		entries = append(entries, 0)
		return nil
	}
	h := newHarness(t, filepath.Join(root, "main.asm"), deps)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	if !h.s.openPath(filepath.Join(root, "game.d64")) {
		t.Fatalf("not opened: %s", h.s.status)
	}
	return h, h.s.disk.cur, func() []uint16 { mu.Lock(); defer mu.Unlock(); return append([]uint16(nil), entries...) }
}

// Enter on a PRG runs it, R runs the disk, E and I open the dialogs, Mod+Y
// redoes.
func TestDiskTabKeys(t *testing.T) {
	h, d, started := diskKeyRig(t)
	d.sel = 1
	h.s.diskKey(d, key.NameReturn, 0)
	h.waitFor("Enter runs the PRG", func() bool { return len(started()) == 1 })
	if started()[0] != 2 {
		t.Fatalf("entries %v", started())
	}
	h.s.diskKey(d, "R", 0)
	h.waitFor("R runs the disk", func() bool { return len(started()) == 2 })
	if started()[1] != 0 {
		t.Fatalf("entries %v", started())
	}
	var asked atomic.Int32
	h.s.dlg.chooseFiles = func() ([]string, error) { asked.Add(1); return nil, nil }
	h.s.dlg.chooseFolder = func() (string, error) { asked.Add(10); return "", nil }
	h.s.diskKey(d, "I", 0)
	h.waitFor("import dialog", func() bool { h.s.pollDialogs(); return asked.Load() == 1 && !h.s.dlg.busy })
	h.s.diskKey(d, "E", 0)
	h.waitFor("export dialog", func() bool { h.s.pollDialogs(); return asked.Load() == 11 })
	n := len(d.ents)
	h.s.diskDelete(d)
	h.s.diskUndo(d)
	h.s.diskKey(d, "Y", key.ModShortcut)
	if len(d.ents) != n-1 {
		t.Fatalf("redo by key: %d entries, want %d", len(d.ents), n-1)
	}
}

// A button that is off says why in its tooltip; one that is on shows its key.
func TestDiskButtonsSayWhyTheyAreOff(t *testing.T) {
	h, d, _ := diskKeyRig(t)
	d.sel = -1
	for _, b := range h.s.diskBtns(d) {
		if !b.on && b.why == "" {
			t.Errorf("%s is off without a reason", b.id)
		}
		if b.on && b.why != "" {
			t.Errorf("%s is on with a reason", b.id)
		}
	}
	got := map[string]diskBtn{}
	for _, b := range h.s.diskBtns(d) {
		got[b.id] = b
	}
	if got["run"].on || got["run"].why != h.s.tr.T("disk_why_select_prg") {
		t.Errorf("run: %+v", got["run"])
	}
	if got["rundisk"].keys != "R" || got["import"].keys != "I" || got["export"].keys != "E" || got["run"].keys != "Enter" {
		t.Errorf("keys: %+v", got)
	}
	if got["redo"].why != h.s.tr.T("disk_why_no_redo") {
		t.Errorf("redo: %+v", got["redo"])
	}
}
