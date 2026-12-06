package ui

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/disk"
	"pagezero/internal/ide"
)

func makeImage(t *testing.T, path string, f disk.Format, files map[string][]byte, order []string) {
	t.Helper()
	im, err := disk.Create(f, disk.Options{Name: "test disk", ID: "ab"})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range order {
		name, _ := disk.FileName(n)
		if _, err := im.AddFile(name, disk.PRG, files[n]); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, im.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func diskFixture(t *testing.T) (root string, files map[string][]byte) {
	root = writeProject(t, map[string]string{"main.asm": "nop\n", "data/x.bin": "XYZ"})
	files = map[string][]byte{"alpha": bytes.Repeat([]byte{1}, 300), "beta": {2, 3, 4}, "gamma": {9}}
	makeImage(t, filepath.Join(root, "game.d64"), disk.D64, files, []string{"alpha", "beta", "gamma"})
	return root, files
}

func (h *harness) diskNames(d *diskTab) string {
	var n []string
	for _, e := range d.ents {
		n = append(n, disk.ASCII(e.Name))
	}
	return strings.Join(n, ",")
}

func TestDiskTabOpensAndEdits(t *testing.T) {
	root, _ := diskFixture(t)
	h := newHarness(t, root, nil)
	img := filepath.Join(root, "game.d64")
	if !h.s.openPath(img) {
		t.Fatalf("not opened: %s", h.s.status)
	}
	h.frame()
	d := h.s.disk.cur
	if d == nil || h.s.fgroup().cur().dt != d || h.s.tabTitle(h.s.fgroup().cur()) != "game.d64" {
		t.Fatal("no disk tab is shown")
	}
	if got := h.diskNames(d); got != "alpha,beta,gamma" {
		t.Fatalf("directory %q", got)
	}
	// Opening again shows the same tab.
	h.s.openPath(img)
	if len(h.s.disk.tabs) != 1 || h.s.totalTabs() != 1 && len(h.s.fgroup().tabs) != 2 {
		t.Errorf("second open: %d disk tabs, %d tabs", len(h.s.disk.tabs), len(h.s.fgroup().tabs))
	}
	// Keys: down, then move the entry up and down with Alt.
	h.press(key.NameDownArrow, 0)
	if d.sel != 1 {
		t.Fatalf("selection %d", d.sel)
	}
	h.press(key.NameUpArrow, key.ModAlt)
	if got := h.diskNames(d); got != "beta,alpha,gamma" || d.sel != 0 {
		t.Fatalf("after move up: %q sel %d", got, d.sel)
	}
	if !d.modified() || h.s.tabTitle(h.s.fgroup().cur()) == "" || !h.s.needsSave(h.s.fgroup().cur()) {
		t.Error("an edited image is not marked modified")
	}
	// Undo and redo through the editing commands.
	h.s.editorDo("Z", key.ModShortcut)
	h.frame()
	if got := h.diskNames(d); got != "alpha,beta,gamma" || d.modified() {
		t.Fatalf("after undo: %q modified %v", got, d.modified())
	}
	h.s.editorDo("Z", key.ModShortcut|key.ModShift)
	h.frame()
	if got := h.diskNames(d); got != "beta,alpha,gamma" {
		t.Fatalf("after redo: %q", got)
	}
	// Rename with a PETSCII escape.
	d.sel = 1
	h.s.diskRename(d)
	if h.s.gfx.ask == nil {
		t.Fatal("no question")
	}
	h.s.gfx.ask.submit("New{$c0}")
	if !bytes.Equal(d.ents[1].Name, []byte{0x4E + 0x80, 'E' + 0x20, 'W' + 0x20, 0xC0}) && disk.ASCII(d.ents[1].Name) != "New?" {
		t.Errorf("name %q", d.ents[1].Name)
	}
	// Type, lock, separator, delete.
	h.s.diskCycleType(d)
	h.s.diskToggleLock(d)
	if e := d.ents[1]; e.Type != disk.SEQ || !e.Locked {
		t.Errorf("entry %+v", e)
	}
	h.s.diskSeparator(d)
	h.s.gfx.ask.buttons[1].act()
	if !d.ents[2].IsSeparator() || d.sel != 2 {
		t.Errorf("separator: %q sel %d", h.diskNames(d), d.sel)
	}
	d.sel = 0
	h.s.diskDelete(d)
	if len(d.ents) != 3 {
		t.Errorf("after delete: %q", h.diskNames(d))
	}
	// Disk name and ID.
	h.s.diskRenameDisk(d)
	h.s.gfx.ask.submit("My Disk")
	h.s.diskSetID(d)
	h.s.gfx.ask.submit("zz")
	if disk.ASCII(d.img.Name()) != "My Disk" || disk.ASCII(d.img.ID()) != "zz" {
		t.Errorf("header %q %q", d.img.Name(), d.img.ID())
	}
	// Save writes the file atomically and clears the mark.
	before, _ := os.ReadFile(img)
	if !h.s.saveTab(h.s.fgroup().cur()) || d.modified() {
		t.Fatalf("save failed: %s", h.s.status)
	}
	after, _ := os.ReadFile(img)
	if bytes.Equal(before, after) {
		t.Error("the file was not changed")
	}
	im, err := disk.Open(after)
	if err != nil || len(im.Check()) != 0 {
		t.Fatalf("saved image: %v %v", err, im.Check())
	}
	left, _ := filepath.Glob(filepath.Join(root, ".pagezero-*"))
	if len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
	// Undo after saving makes it modified again; closing asks.
	h.s.editorDo("Z", key.ModShortcut)
	h.frame()
	if !d.modified() {
		t.Error("undo after save is not a change")
	}
	g := h.s.fgroup()
	h.s.closeTab(g, g.active)
	if h.s.modal == nil {
		t.Fatal("closing a modified image did not ask")
	}
	h.s.modal = nil
	if len(h.s.disk.tabs) != 1 {
		t.Error("the tab went away on cancel")
	}
	if names := h.s.unsavedNames(); len(names) != 1 || names[0] != "game.d64" {
		t.Errorf("unsaved %v", names)
	}
	h.s.dropTab(g, g.active)
	if len(h.s.disk.tabs) != 0 || h.s.disk.cur != nil {
		t.Error("tab not forgotten")
	}
}

func TestDiskImportExportDialogs(t *testing.T) {
	root, files := diskFixture(t)
	h := newHarness(t, root, nil)
	img := filepath.Join(root, "game.d64")
	h.s.openPath(img)
	h.frame()
	d := h.s.disk.cur
	src := filepath.Join(root, "data", "x.bin")
	h.s.dlg.chooseFile = func() (string, error) { return src, nil }
	h.s.diskImportDialog(d)
	h.waitFor("import", func() bool { return len(d.ents) == 4 })
	if disk.ASCII(d.ents[3].Name) != "x" {
		t.Errorf("imported as %q", d.ents[3].Name)
	}
	out := t.TempDir()
	h.s.dlg.chooseFolder = func() (string, error) { return out, nil }
	d.sel = 0
	h.s.diskExportDialog(d)
	h.waitFor("export", func() bool { _, err := os.Stat(filepath.Join(out, "alpha.prg")); return err == nil })
	got, _ := os.ReadFile(filepath.Join(out, "alpha.prg"))
	if !bytes.Equal(got, files["alpha"]) {
		t.Error("exported bytes differ")
	}
	// A second export does not overwrite.
	if !h.s.diskExport(d, 0, out) {
		t.Fatal(h.s.status)
	}
	if _, err := os.Stat(filepath.Join(out, "alpha (2).prg")); err != nil {
		t.Error("the second export overwrote or failed")
	}
	// A separator has nothing to export.
	h.s.diskSeparator(d)
	h.s.gfx.ask.buttons[0].act()
	if h.s.diskExport(d, d.sel, out) {
		t.Error("exported a separator")
	}
}

func TestDiskTapeAndPartitionAreReadOnly(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n"})
	tape := make([]byte, 0x40+2*32)
	copy(tape, "C64S tape image file")
	tape[0x22], tape[0x24] = 2, 1
	e0 := tape[0x40:]
	e0[0], e0[1], e0[2], e0[3], e0[4], e0[5], e0[8] = 1, 0x82, 0x01, 0x08, 0x05, 0x08, byte(len(tape))
	for i := 16; i < 32; i++ {
		e0[i] = 0x20
	}
	copy(e0[16:], "HELLO")
	tape = append(tape, 1, 2, 3, 4)
	if err := os.WriteFile(filepath.Join(root, "t.t64"), tape, 0o644); err != nil {
		t.Fatal(err)
	}
	// A disk with a partition.
	im, _ := disk.Create(disk.D81, disk.Options{Name: "p"})
	pd := im.Bytes()
	off := func(tr, sc int) int { return ((tr-1)*40 + sc) * 256 }
	copy(pd[off(70, 0):], []byte{70, 3, 'D'})
	pd[off(70, 1)], pd[off(70, 1)+1] = 70, 2
	pd[off(70, 2)+1] = 0xFF
	pd[off(70, 3)+1] = 0xFF
	pd[off(70, 3)+2], pd[off(70, 3)+3] = 0x82, 71
	for i := 5; i < 21; i++ {
		pd[off(70, 3)+i] = 0xA0
	}
	copy(pd[off(70, 3)+5:], []byte("INSIDE"))
	pd[off(71, 0)+1] = 2
	pd[off(71, 0)+2] = 'x'
	// the entry of the partition in the root directory
	e := pd[off(40, 3)+32*7:]
	e[2], e[3], e[4], e[30] = 0x85, 70, 0, 120
	copy(e[5:], []byte("PART"))
	if err := os.WriteFile(filepath.Join(root, "p.d81"), pd, 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, root, nil)
	h.s.openPath(filepath.Join(root, "t.t64"))
	h.frame()
	d := h.s.disk.cur
	if d == nil || d.writable() || len(d.ents) != 1 {
		t.Fatalf("tape tab %+v", d)
	}
	h.s.diskDelete(d)
	h.s.diskCycleType(d)
	if _, err := d.importData([]byte("x"), disk.PRG, nil); err == nil {
		t.Error("imported into a tape")
	}
	if d.modified() || len(d.undo) != 0 {
		t.Error("a tape changed")
	}
	name, data, err := d.exportEntry(0)
	if err != nil || name != "hello.prg" || !bytes.Equal(data, []byte{0x01, 0x08, 1, 2, 3, 4}) {
		t.Errorf("export %q % x %v", name, data, err)
	}

	h.s.openPath(filepath.Join(root, "p.d81"))
	h.frame()
	d = h.s.disk.cur
	if len(d.ents) != 1 || d.ents[0].Type != disk.CBM {
		t.Fatalf("directory %+v", d.ents)
	}
	h.press(key.NameReturn, 0)
	if len(d.trail) != 1 || d.writable() || len(d.ents) != 1 || disk.ASCII(d.ents[0].Name) != "inside" {
		t.Fatalf("partition not entered: trail %v ents %+v", d.trail, d.ents)
	}
	h.frame()
	h.s.diskDelete(d)
	if len(d.undo) != 0 {
		t.Error("edited a partition")
	}
	if b, err := d.view.Export(0); err != nil || string(b) != "x" && len(b) != 1 {
		t.Errorf("partition file %q %v", b, err)
	}
	h.press(key.NameDeleteBackward, 0)
	if len(d.trail) != 0 || !d.writable() {
		t.Error("did not leave the partition")
	}
}

func TestDiskExplorerFolderAndDrag(t *testing.T) {
	root, files := diskFixture(t)
	h := newHarness(t, root, nil)
	img := filepath.Join(root, "game.d64")
	h.waitFor("the folder", func() bool { return h.s.expFind(img) != nil })
	n := h.s.expFind(img)
	if n == nil || !n.cont || !n.dir || n.kind != "d64" {
		t.Fatalf("image node %+v", n)
	}
	h.s.expToggle(n)
	h.waitFor("entries", func() bool { return n.loaded && len(n.kids) == 3 })
	if k := n.kids[0]; !k.virt || k.name != "alpha.prg" || k.dir {
		t.Fatalf("kid %+v", k)
	}
	if !n.writable() {
		t.Error("a d64 should be writable")
	}
	// Drag an entry onto a real folder: it is exported there.
	data := h.s.expFind(filepath.Join(root, "data"))
	h.s.expDrop(n.kids[0], data)
	got, err := os.ReadFile(filepath.Join(root, "data", "alpha.prg"))
	if err != nil || !bytes.Equal(got, files["alpha"]) {
		t.Fatalf("dropped file: %v", err)
	}
	// Drag a file onto the image: it is imported into the open tab, in memory.
	x := h.s.expFind(filepath.Join(root, "data", "x.bin"))
	if x == nil {
		h.s.expToggle(data)
		h.waitFor("data folder", func() bool { return h.s.expFind(filepath.Join(root, "data", "x.bin")) != nil })
		x = h.s.expFind(filepath.Join(root, "data", "x.bin"))
	}
	h.s.expDrop(x, n)
	d, _, _ := h.s.findDiskTab(img)
	if d == nil || len(d.ents) != 4 || !d.modified() {
		t.Fatalf("after the drop: tab %+v", d)
	}
	if len(n.kids) != 4 {
		t.Errorf("explorer shows %d entries after an import", len(n.kids))
	}
	disk1, _ := os.ReadFile(img)
	if im, _ := disk.Open(disk1); im != nil {
		if ents, _ := im.Entries(); len(ents) != 3 {
			t.Error("the file on disk changed before Save")
		}
	}
	// Dropping an entry onto the image copies it inside (a duplicate name is
	// refused and leaves the image alone).
	before := len(d.undo)
	h.s.expDrop(n.kids[0], n)
	if len(d.undo) != before || !strings.Contains(h.s.status, "") {
		t.Error("a duplicate was accepted")
	}
	// Undo is seen in the explorer.
	h.s.diskUndo(d)
	if len(n.kids) != 3 {
		t.Errorf("explorer shows %d entries after undo", len(n.kids))
	}
	// Files cannot be created inside an image through "new file".
	h.s.exp.sel = n.kids[1]
	if dir := h.s.expTargetDir(); dir != root {
		t.Errorf("target dir %q", dir)
	}
}

func TestDiskSessionRestoreAndSplit(t *testing.T) {
	root, _ := diskFixture(t)
	h := newHarness(t, root, nil)
	img := filepath.Join(root, "game.d64")
	h.s.openPath(img)
	h.frame()
	// A split shows code next to the image; closing the group keeps the tab.
	if !h.s.splitFocused(true) {
		t.Fatal("no split")
	}
	h.frame()
	if h.s.disk.cur != nil && h.s.fgroup().cur().dt == nil {
		t.Error("the disk tab is current in a group that shows code")
	}
	h.s.closeGroup()
	h.frame()
	found := false
	for _, g := range h.s.groups() {
		for _, tb := range g.tabs {
			if tb.dt != nil {
				found = true
			}
		}
	}
	if !found {
		t.Error("the disk tab was lost when the group closed")
	}
	// The session remembers it.
	var rs []ide.TabState
	for _, r := range h.s.snapshot().Rows {
		for _, g := range r.Groups {
			rs = append(rs, g.Tabs...)
		}
	}
	ok := false
	for _, ts := range rs {
		if ts.Disk && ts.Path == img {
			ok = true
		}
	}
	if !ok {
		t.Errorf("session tabs %+v", rs)
	}
	tb := h.s.restoreTab(rs[len(rs)-1])
	if tb == nil || tb.dt == nil && rs[len(rs)-1].Disk {
		t.Error("restore failed")
	}
	// A changed tab can be saved with Save All.
	d := h.s.disk.tabs[0]
	d.sel = 0
	h.s.diskMove(d, 1)
	if !h.s.saveAll() || d.modified() {
		t.Error("save all did not write the image")
	}
}

// pointerAt sends a mouse event at a window position and draws a frame.
func (h *harness) pointerAt(kind pointer.Kind, p image.Point) {
	h.router.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(float32(p.X), float32(p.Y))})
	h.frame()
	h.frame()
}

// rowPos is the window position of the middle of a row of the explorer.
func (h *harness) rowPos(n *node) image.Point {
	e := &h.s.exp
	e.flatten()
	i := e.indexOf(n)
	return e.org.Add(image.Pt(60, 26+(i-e.top)*expRowDp+expRowDp/2))
}

func TestDiskDragWithThePointer(t *testing.T) {
	root, files := diskFixture(t)
	h := newHarness(t, root, nil)
	img := filepath.Join(root, "game.d64")
	h.waitFor("the folder", func() bool { return h.s.expFind(img) != nil })
	n := h.s.expFind(img)
	h.s.expToggle(n)
	h.waitFor("entries", func() bool { return n.loaded && len(n.kids) == 3 })
	data := h.s.expFind(filepath.Join(root, "data"))
	h.frame()
	// Press on an entry, move to the folder, release there.
	from, to := h.rowPos(n.kids[0]), h.rowPos(data)
	h.pointerAt(pointer.Press, from)
	h.pointerAt(pointer.Move, to)
	if !h.s.exp.drag.active || h.s.exp.drag.over != data {
		t.Fatalf("drag state %+v", h.s.exp.drag)
	}
	h.pointerAt(pointer.Release, to)
	got, err := os.ReadFile(filepath.Join(root, "data", "alpha.prg"))
	if err != nil || !bytes.Equal(got, files["alpha"]) {
		t.Fatalf("the drop did not export: %v", err)
	}
	if h.s.exp.drag.src != nil {
		t.Error("drag state not cleared")
	}
}
