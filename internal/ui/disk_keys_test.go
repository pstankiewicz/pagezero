package ui

import (
	"context"
	"image"
	"os"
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
	if err := os.WriteFile(filepath.Join(root, "pagezero.toml"), []byte(tomlOne), 0o644); err != nil {
		t.Fatal(err)
	}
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
	h.waitFor("project", func() bool { return h.s.ws.Project != nil })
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
	// The entry is recorded inside the job; a second Start is refused (and R
	// silently lost) while that job is still finishing.
	h.waitFor("the first job ends", func() bool { return !h.s.ctl.Status().Busy })
	h.s.diskKey(d, "R", 0)
	h.waitFor("R runs the disk", func() bool { return len(started()) == 2 })
	if started()[1] != 0 {
		t.Fatalf("entries %v", started())
	}
	var asked atomic.Int32
	h.s.dlg.chooseFiles = func() ([]string, error) { asked.Add(1); return nil, nil }
	h.s.dlg.chooseFolder = func() (string, error) { asked.Add(10); return "", nil }
	h.s.diskKey(d, "I", 0)
	if h.s.gfx.ask == nil || len(h.s.gfx.ask.buttons) != 1 {
		t.Fatal("I did not ask for the file")
	}
	h.s.gfx.ask.buttons[0].act() // Browse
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

// With a project, Import asks for the path of a file of the project (the
// system chooser has no start folder); Browse is a button; a folder is no file.
func TestDiskImportTakesAProjectPath(t *testing.T) {
	h, d, _ := diskKeyRig(t)
	if h.s.ws.Project == nil || h.s.ws.Implicit {
		t.Skip("no project")
	}
	n := len(d.ents)
	h.s.diskImportDialog(d)
	a := h.s.gfx.ask
	if a == nil || !a.hasText || len(a.buttons) != 1 || a.buttons[0].label != h.s.tr.T("newproj_browse") {
		t.Fatalf("no import strip: %+v", a)
	}
	a.submit("data")
	if len(d.ents) != n || h.s.status != h.s.tr.TF("disk_import_not_file", map[string]any{"Name": "data"}) {
		t.Fatalf("a folder: status %q", h.s.status)
	}
	h.s.diskImportDialog(d)
	h.s.gfx.ask.submit("data/x.bin, data/x.bin , ")
	if len(d.ents) < n+1 {
		t.Fatalf("not imported: %d entries, status %q", len(d.ents), h.s.status)
	}
}

// The explorer's Import on an image node asks the same project path question.
func TestExplorerDiskImportAsksProjectPath(t *testing.T) {
	root, _ := diskFixture(t)
	if err := os.WriteFile(filepath.Join(root, "pagezero.toml"), []byte(tomlOne), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, filepath.Join(root, "main.asm"), nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil && !h.s.ws.Implicit })
	img := filepath.Join(root, "game.d64")
	h.waitFor("the image", func() bool { return h.s.expFind(img) != nil })
	n := h.s.expFind(img)
	h.s.expDiskMenu(n, image.Pt(1, 1))
	var act func()
	for _, it := range h.s.menu.pop.items {
		if it.label == h.s.tr.T("disk_btn_import") {
			act = it.act
		}
	}
	if act == nil {
		t.Fatal("no Import item")
	}
	act()
	a := h.s.gfx.ask
	if a == nil || !a.hasText || len(a.buttons) != 1 {
		t.Fatalf("no path question: %+v", a)
	}
	a.submit("data/x.bin")
	d := h.s.diskTabFor(img)
	h.waitFor("imported", func() bool { return d != nil && len(d.ents) == 4 })
}
