package ui

import (
	"bytes"
	"image"
	"os"
	"pagezero/internal/i18n"
	"path/filepath"
	"slices"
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
	if len(h.s.disk.models) != 1 || len(h.s.disk.models[0].views) != 1 {
		t.Errorf("second open: %d images", len(h.s.disk.models))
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
	if len(h.s.disk.models) != 1 {
		t.Error("the tab went away on cancel")
	}
	if names := h.s.unsavedNames(); len(names) != 1 || names[0] != "game.d64" {
		t.Errorf("unsaved %v", names)
	}
	h.s.dropTab(g, g.active)
	if len(h.s.disk.models) != 0 || h.s.disk.cur != nil {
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
	h.s.dlg.chooseFiles = func() ([]string, error) { return []string{src}, nil }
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
	if _, err := os.Stat(filepath.Join(out, "alpha-2.prg")); err != nil {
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
	tw := disk.NewTapWriter(disk.TapOptions{})
	hello, _ := disk.FileName("hello")
	if err := tw.AddFile(hello, []byte{0x01, 0x08, 1, 2, 3, 4}); err != nil {
		t.Fatal(err)
	}
	tape, _ := tw.Bytes()
	if err := os.WriteFile(filepath.Join(root, "t.tap"), tape, 0o644); err != nil {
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
	h.s.openPath(filepath.Join(root, "t.tap"))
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
	if len(d.trail) != 1 || !d.writable() || len(d.ents) != 1 || disk.ASCII(d.ents[0].Name) != "inside" {
		t.Fatalf("partition not entered: trail %v ents %+v", d.trail, d.ents)
	}
	h.frame()
	h.s.diskDelete(d)
	if len(d.undo) != 1 || len(d.ents) != 0 {
		t.Fatalf("partition not edited: undo %d ents %d", len(d.undo), len(d.ents))
	}
	h.s.diskUndo(d)
	if len(d.ents) != 1 {
		t.Error("undo did not restore the partition file")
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
	// A split shows the same image in the new group, as a second view.
	first := h.s.fgroup().cur().dt
	if !h.s.splitFocused(true) {
		t.Fatal("no split")
	}
	h.frame()
	second := h.s.fgroup().cur().dt
	if second == nil || second == first || second.diskModel != first.diskModel || len(first.views) != 2 {
		t.Fatalf("the split does not show a second view: %v", second)
	}
	if len(h.s.disk.models) != 1 {
		t.Fatalf("%d models", len(h.s.disk.models))
	}
	// An edit in one view shows in the other; the selections are separate.
	first.sel, second.sel = 0, 2
	h.s.diskMove(second, -1)
	if got := h.diskNames(first); got != "alpha,gamma,beta" || first.sel != 0 || second.sel != 1 {
		t.Fatalf("views: %q sel %d %d", got, first.sel, second.sel)
	}
	// Closing one view of a changed image does not ask; the last one does.
	g2 := h.s.fgroup()
	h.s.closeTab(g2, g2.active)
	if h.s.modal != nil {
		t.Fatal("closing one of two views asked")
	}
	if len(first.views) != 1 {
		t.Fatalf("%d views left", len(first.views))
	}
	// Two groups again; closing the group merges the views into one.
	h.s.splitFocused(false)
	h.frame()
	h.s.closeGroup()
	h.frame()
	if len(h.s.disk.models) != 1 || len(h.s.disk.models[0].views) != 1 {
		t.Errorf("after closing the group: %d views", len(h.s.disk.models[0].views))
	}
	h.s.diskUndo(h.s.disk.models[0].views[0])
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
	d := h.s.disk.models[0].views[0]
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

func TestDiskMultiImportIsOneUndoStep(t *testing.T) {
	root, _ := diskFixture(t)
	for _, n := range []string{"a1.prg", "a2.seq", "a3.bin"} {
		if err := os.WriteFile(filepath.Join(root, "data", n), []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := newHarness(t, root, nil)
	h.s.openPath(filepath.Join(root, "game.d64"))
	h.frame()
	d := h.s.disk.cur
	var paths []string
	for _, n := range []string{"a1.prg", "a2.seq", "a3.bin", "missing.prg"} {
		paths = append(paths, filepath.Join(root, "data", n))
	}
	h.s.dlg.chooseFiles = func() ([]string, error) { return paths, nil }
	h.s.diskImportDialog(d)
	h.waitFor("import", func() bool { return len(d.ents) == 6 })
	if len(d.undo) != 1 || !strings.Contains(h.s.status, "3 of 4") {
		t.Errorf("%d undo steps, status %q", len(d.undo), h.s.status)
	}
	if d.ents[4].Type != disk.SEQ {
		t.Errorf("a2.seq is %v", d.ents[4].Type)
	}
	h.s.diskUndo(d)
	if len(d.ents) != 3 || d.modified() {
		t.Errorf("one undo left %d entries", len(d.ents))
	}
	// Nothing importable: the image stays as it is.
	paths = []string{filepath.Join(root, "nope")}
	h.s.diskImportDialog(d)
	h.waitFor("failed import", func() bool { return strings.Contains(h.s.status, "Disk:") })
	if len(d.undo) != 0 {
		t.Error("a failed import made an undo step")
	}
}

func TestExplorerMultiSelectAndDrag(t *testing.T) {
	root, files := diskFixture(t)
	for _, n := range []string{"b1.prg", "b2.prg"} {
		if err := os.WriteFile(filepath.Join(root, "data", n), []byte(n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := newHarness(t, root, nil)
	img := filepath.Join(root, "game.d64")
	h.waitFor("the folder", func() bool { return h.s.expFind(img) != nil })
	n := h.s.expFind(img)
	h.s.expToggle(n)
	h.waitFor("entries", func() bool { return n.loaded && len(n.kids) == 3 })
	data := h.s.expFind(filepath.Join(root, "data"))
	h.s.expToggle(data)
	h.waitFor("data", func() bool { return data.loaded && len(data.kids) >= 3 })
	h.frame()
	e := &h.s.exp
	click := func(node *node, mods key.Modifiers) {
		// Finished listings move rows when they are applied, so let the
		// explorer go quiet and aim at the row only then.
		h.waitFor("a quiet explorer", func() bool { return !data.loading && !n.loading })
		h.frame()
		h.s.exp.flatten()
		if i := h.s.exp.indexOf(node); i < 0 {
			h.t.Fatalf("row %q is not in the explorer", node.name)
		}
		p := h.rowPos(node)
		h.router.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Modifiers: mods, Position: f32.Pt(float32(p.X), float32(p.Y))})
		h.frame()
		h.router.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Modifiers: mods, Position: f32.Pt(float32(p.X), float32(p.Y))})
		h.frame()
		h.frame()
	}
	// Ctrl or Cmd click adds, Shift click takes a range.
	b1, b2 := h.s.expFind(filepath.Join(root, "data", "b1.prg")), h.s.expFind(filepath.Join(root, "data", "b2.prg"))
	click(b1, 0)
	click(b2, key.ModShortcut)
	if len(e.multi) != 2 || !e.multi[b1] || !e.multi[b2] {
		t.Fatalf("selection %v", e.multi)
	}
	// Drag the two onto the image: one undo step.
	from, to := h.rowPos(b2), h.rowPos(n)
	h.pointerAt(pointer.Press, from)
	h.pointerAt(pointer.Move, to)
	h.pointerAt(pointer.Release, to)
	d, _, _ := h.s.findDiskTab(img)
	if d == nil || len(d.ents) != 5 || len(d.undo) != 1 {
		t.Fatalf("after the drop: %+v", d)
	}
	// Shift click selects the range of entries; dragging them to a folder
	// exports all.
	click(n.kids[0], 0)
	click(n.kids[2], key.ModShift)
	if len(e.multi) != 3 {
		t.Fatalf("range selection %d", len(e.multi))
	}
	out := h.s.expFind(filepath.Join(root, "data"))
	from, to = h.rowPos(n.kids[1]), h.rowPos(out)
	h.pointerAt(pointer.Press, from)
	h.pointerAt(pointer.Move, to)
	h.pointerAt(pointer.Release, to)
	for _, name := range []string{"alpha.prg", "beta.prg", "gamma.prg"} {
		name := name
		h.waitFor("the folder to list "+name, func() bool { return h.s.expFind(filepath.Join(root, "data", name)) != nil })
		if _, err := os.Stat(filepath.Join(root, "data", name)); err != nil {
			t.Errorf("%s was not exported", name)
		}
	}
	got, _ := os.ReadFile(filepath.Join(root, "data", "alpha.prg"))
	if !bytes.Equal(got, files["alpha"]) {
		t.Error("exported data differs")
	}
	// A plain click collapses the selection.
	click(b1, 0)
	if len(e.multi) != 0 || e.sel != b1 {
		sel := "<none>"
		if e.sel != nil {
			sel = e.sel.name
		}
		t.Errorf("plain click on b1.prg: selection is %q, %d multi-selected", sel, len(e.multi))
	}
}

func TestDiskNewPartitionAndREL(t *testing.T) {
	root := t.TempDir()
	makeImage(t, filepath.Join(root, "n.d81"), disk.D81, nil, nil)
	h := newHarness(t, root, nil)
	h.s.openPath(filepath.Join(root, "n.d81"))
	h.frame()
	d := h.s.disk.cur
	if d == nil || !d.writable() {
		t.Fatalf("tab %+v", d)
	}
	// partition: name, tracks
	h.s.diskNewPartition(d)
	h.typeText("PART")
	h.press(key.NameReturn, 0)
	h.press(key.NameDeleteBackward, 0)
	h.press(key.NameDeleteBackward, 0)
	h.typeText("5")
	h.press(key.NameReturn, 0)
	if len(d.ents) != 1 || d.ents[0].Type != disk.CBM || len(d.undo) != 1 {
		t.Fatalf("partition not created: %+v undo %d (%s)", d.ents, len(d.undo), h.s.status)
	}
	h.s.diskUndo(d)
	if len(d.ents) != 0 {
		t.Error("undo kept the partition")
	}
	// bad track count is refused with a message
	h.s.diskNewPartition(d)
	h.typeText("P")
	h.press(key.NameReturn, 0)
	h.press(key.NameDeleteBackward, 0)
	h.press(key.NameDeleteBackward, 0)
	h.typeText("1")
	h.press(key.NameReturn, 0)
	if len(d.ents) != 0 || h.s.status == "" {
		t.Errorf("bad tracks accepted: %+v", d.ents)
	}
	// REL file: one form with name, record length and records
	h.s.diskNewREL(d)
	h.frame()
	r := &h.s.disk.rel
	if !r.open || !r.creating {
		t.Fatal("no create form")
	}
	// bad record length keeps the form open with a note
	r.form[0].SetText("DATA")
	r.form[1].SetText("999")
	h.s.relFormCreate()
	if !r.creating || r.note == "" || r.field != relFieldLen || len(d.ents) != 0 {
		t.Fatalf("bad length: creating %v note %q field %d", r.creating, r.note, r.field)
	}
	r.form[1].SetText("16")
	r.form[2].SetText("10")
	h.s.relFormCreate()
	if len(d.ents) != 1 || d.ents[0].Type != disk.REL {
		t.Fatalf("REL not created: %+v (%s)", d.ents, h.s.status)
	}
	if r.creating || !r.open || r.entry != d.ents[0].Index {
		t.Fatalf("record editor did not open: creating %v open %v", r.creating, r.open)
	}
	r.open = false
	h.frame()
	h.s.diskRecords(d)
	if !r.open || r.recLen != 16 || r.records < 10 {
		t.Fatalf("record editor: len %d records %d", r.recLen, r.records)
	}
	r.ed.SetText(`"HELLO`)
	h.s.relWrite()
	rec, err := d.image().ReadRecord(d.ents[0].Index, 0)
	if err != nil || string(rec[:5]) != "HELLO" || len(d.undo) != 2 {
		t.Fatalf("record %q %v undo %d note %q", rec, err, len(d.undo), r.note)
	}
	h.s.relStep(1)
	if r.n != 1 {
		t.Errorf("step to %d", r.n)
	}
	r.ed.SetText("zz")
	h.s.relWrite()
	if r.note == "" || len(d.undo) != 2 {
		t.Error("bad hex was written")
	}
	h.frame()
	h.press(key.NameEscape, 0)
	if r.open {
		t.Error("escape did not close the editor")
	}
}

func TestParseRecord(t *testing.T) {
	for _, c := range []struct {
		in   string
		want string
		ok   bool
	}{
		{"48 45 4c", "HEL", true},
		{"$48,$45", "HE", true},
		{`"Hi`, "Hi", true},
		{"4", "", false},
		{"xx", "", false},
		{"01 02 03 04", "", false},
		{`"abcd`, "", false},
	} {
		got, err := parseRecord(c.in, 3)
		if (err == nil) != c.ok || string(got) != c.want {
			t.Errorf("%q: %q %v", c.in, got, err)
		}
	}
}

func TestDiskT64Edits(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n"})
	tp, err := disk.NewT64([]byte("TAPE"))
	if err != nil {
		t.Fatal(err)
	}
	for i, n := range []string{"one", "two"} {
		name, _ := disk.FileName(n)
		if _, err := tp.AddFile(name, []byte{0x01, 0x08, byte(i), 2, 3}); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(root, "t.t64")
	if err := os.WriteFile(path, tp.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	prg := filepath.Join(root, "new.prg")
	if err := os.WriteFile(prg, []byte{0x00, 0xC0, 9, 9, 9}, 0o644); err != nil {
		t.Fatal(err)
	}
	seq := filepath.Join(root, "data.seq")
	if err := os.WriteFile(seq, []byte("text"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, root, nil)
	h.s.openPath(path)
	h.frame()
	d := h.s.disk.cur
	if d == nil || !d.writable() || d.imgWritable() || len(d.ents) != 2 {
		t.Fatalf("tape tab %+v", d)
	}
	h.s.diskImportMany(d, []string{prg})
	if h.diskNames(d) != "one,two,new" || len(d.undo) != 1 || !d.modified() {
		t.Fatalf("import: %s undo %d", h.diskNames(d), len(d.undo))
	}
	if added, _ := d.importFiles([]string{seq}); added != 0 {
		t.Error("a SEQ file went on a tape")
	}
	d.sel = 0
	h.s.diskMove(d, 1)
	if h.diskNames(d) != "two,one,new" {
		t.Fatalf("move: %s", h.diskNames(d))
	}
	d.sel = 1
	h.s.diskDelete(d)
	if h.diskNames(d) != "two,new" {
		t.Fatalf("delete: %s", h.diskNames(d))
	}
	h.s.diskUndo(d)
	h.s.diskUndo(d)
	if h.diskNames(d) != "one,two,new" {
		t.Fatalf("undo: %s", h.diskNames(d))
	}
	h.s.diskRedo(d)
	h.s.diskRedo(d)
	if h.diskNames(d) != "two,new" {
		t.Fatalf("redo: %s", h.diskNames(d))
	}
	h.s.diskCycleType(d) // not for a tape
	if !h.s.saveDiskTab(d) || d.modified() {
		t.Fatal("not saved")
	}
	saved, _ := os.ReadFile(path)
	v, err := disk.Load(path, saved)
	if err != nil {
		t.Fatal(err)
	}
	if ents, _ := v.Entries(); len(ents) != 2 || disk.ASCII(ents[1].Name) != "new" {
		t.Errorf("saved tape: %+v", ents)
	}
	if b, _ := v.Export(1); !bytes.Equal(b, []byte{0x00, 0xC0, 9, 9, 9}) {
		t.Errorf("saved data % x", b)
	}
}

// The toolbar is in groups (selection, file, order, disk, run); a tape has
// no buttons for what only a disk image can do.
func TestDiskToolbarGroupsAndTape(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "nop\n"})
	tw := disk.NewTapWriter(disk.TapOptions{})
	hello, _ := disk.FileName("hello")
	if err := tw.AddFile(hello, []byte{0x01, 0x08, 1, 2, 3, 4}); err != nil {
		t.Fatal(err)
	}
	tape, _ := tw.Bytes()
	if err := os.WriteFile(filepath.Join(root, "t.tap"), tape, 0o644); err != nil {
		t.Fatal(err)
	}
	im, _ := disk.Create(disk.D64, disk.Options{Name: "d"})
	if err := os.WriteFile(filepath.Join(root, "d.d64"), im.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, root, nil)
	ids := func(path string) (out []string, groups []int) {
		h.s.openPath(filepath.Join(root, path))
		h.frame()
		for _, b := range h.s.diskBtns(h.s.disk.cur) {
			out = append(out, b.id)
			groups = append(groups, b.group)
		}
		return
	}
	diskIDs, groups := ids("d.d64")
	for i := 1; i < len(groups); i++ {
		if groups[i] < groups[i-1] {
			t.Fatalf("groups out of order: %v %v", diskIDs, groups)
		}
	}
	for _, want := range []string{"new", "id", "type", "lock", "sep", "run", "import"} {
		if !slices.Contains(diskIDs, want) {
			t.Errorf("disk lacks %q: %v", want, diskIDs)
		}
	}
	tapeIDs, _ := ids("t.tap")
	for _, bad := range []string{"new", "id", "type", "lock", "sep"} {
		if slices.Contains(tapeIDs, bad) {
			t.Errorf("tape has %q: %v", bad, tapeIDs)
		}
	}
	if !slices.Contains(tapeIDs, "export") || !slices.Contains(tapeIDs, "run") {
		t.Errorf("tape lost its buttons: %v", tapeIDs)
	}
}

func TestRelFormKeys(t *testing.T) {
	root := t.TempDir()
	makeImage(t, filepath.Join(root, "n.d81"), disk.D81, nil, nil)
	h := newHarness(t, root, nil)
	h.s.openPath(filepath.Join(root, "n.d81"))
	h.frame()
	d := h.s.disk.cur
	h.s.diskNewREL(d)
	h.frame()
	h.frame()
	h.press(key.NameTab, 0)
	h.frame()
	r := &h.s.disk.rel
	if r.field != relFieldLen {
		t.Fatalf("Tab moved to field %d", r.field)
	}
	h.press(key.NameTab, key.ModShift)
	h.frame()
	if r.field != relFieldName {
		t.Fatalf("Shift+Tab moved to field %d", r.field)
	}
	h.press(key.NameEscape, 0)
	if r.open || r.creating || len(d.ents) != 0 {
		t.Error("escape did not cancel the form")
	}
}

func TestDiskBuiltByTargetAndAddToTarget(t *testing.T) {
	root := writeProject(t, map[string]string{
		"pagezero.toml": "name = \"demo\"\n[[targets]]\nname = \"main\"\nsources = [\"src/a.asm\"]\n" +
			"[[targets]]\nname = \"disk\"\noutput = \"build/disk.d64\"\nprograms = [{ target = \"main\" }]\n",
		"src/a.asm":    "nop\n",
		"data/lvl.bin": "XYZ",
	})
	if err := os.MkdirAll(filepath.Join(root, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	makeImage(t, filepath.Join(root, "build", "disk.d64"), disk.D64, nil, nil)
	makeImage(t, filepath.Join(root, "own.d64"), disk.D64, nil, nil)
	h := newHarness(t, root, nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.s.openPath(filepath.Join(root, "build", "disk.d64"))
	h.frame()
	built := h.s.disk.cur
	if got := h.s.diskBuiltBy(built); got != "disk" {
		t.Fatalf("built by %q", got)
	}
	h.frame() // draws the banner
	h.s.openPath(filepath.Join(root, "own.d64"))
	h.frame()
	if got := h.s.diskBuiltBy(h.s.disk.cur); got != "" {
		t.Errorf("a hand-made image is said to be built by %q", got)
	}

	// The explorer offers the target for a project file, not for a folder
	// or an image.
	n := &node{name: "lvl.bin", path: filepath.Join(root, "data", "lvl.bin")}
	items := h.s.diskTargetItems(n)
	if len(items) != 1 || !strings.Contains(items[0].label, "disk") {
		t.Fatalf("items %+v", items)
	}
	items[0].act()
	text, _ := os.ReadFile(filepath.Join(root, "pagezero.toml"))
	if !strings.Contains(string(text), `files = [{ path = "data/lvl.bin" }]`) {
		t.Fatalf("toml:\n%s", text)
	}
	if tg, _ := h.s.ws.Project.Target("disk"); len(tg.Files) != 1 {
		t.Errorf("project not reloaded: %+v", tg.Files)
	}
	// Again: said, not repeated.
	items[0].act()
	if !strings.Contains(h.s.status, "already") {
		t.Errorf("status %q", h.s.status)
	}
	if again, _ := os.ReadFile(filepath.Join(root, "pagezero.toml")); string(again) != string(text) {
		t.Error("the second add changed the file")
	}
	if got := h.s.diskTargetItems(&node{name: "data", path: filepath.Join(root, "data"), dir: true}); len(got) != 0 {
		t.Error("a folder was offered")
	}
}

// TestDiskToolbarWrapsInPolish checks that the longer Polish labels never run
// past the pane: what does not fit in a row goes to the next one.
func TestDiskToolbarWrapsInPolish(t *testing.T) {
	pl, err := i18n.New("pl")
	if err != nil {
		t.Fatal(err)
	}
	var btns []diskBtn
	for i, id := range []string{"run", "run_disk", "back", "import", "export", "rename", "delete", "undo", "redo", "save", "up", "down", "sep", "new", "name", "id", "type", "lock"} {
		btns = append(btns, diskBtn{id: id, label: pl.T("disk_btn_" + id), group: i / 4})
	}
	textW := func(l string) int { return len([]rune(l)) * 7 }
	for _, width := range []int{600, 1020, 1280} {
		places := diskBarPlaces(btns, width, 8, 4, textW)
		for i, p := range places {
			if p.x+p.w > width {
				t.Errorf("width %d: button %q ends at %d", width, btns[i].label, p.x+p.w)
			}
		}
		if width == 600 && places[len(places)-1].row == 0 {
			t.Errorf("width 600: no wrap")
		}
	}
}
