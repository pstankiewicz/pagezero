package ui

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"pagezero/internal/disk"
	"pagezero/internal/ide"
)

const tomlOne = "[[targets]]\nsources = [\"main.asm\"]\nassembler = \"acme\"\n"

func TestNewDiskImageCommand(t *testing.T) {
	root := writeProject(t, map[string]string{"main.asm": "nop\n", "pagezero.toml": tomlOne})
	h := newHarness(t, filepath.Join(root, "main.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })

	// Enter makes a .d64; the name and the ID are asked after the path.
	h.s.runCommand(ide.CmdFileNewDisk)
	a := h.s.gfx.ask
	if a == nil || len(a.buttons) != 4 {
		t.Fatalf("no format question: %+v", a)
	}
	a.submit("disks/game")
	h.s.gfx.ask.submit("MY GAME")
	h.s.gfx.ask.submit("zx")
	p := filepath.Join(root, "disks", "game.d64")
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	v, err := disk.Load(p, data)
	if err != nil {
		t.Fatal(err)
	}
	if got := disk.ASCII(v.Title()); got != "MY GAME" {
		t.Fatalf("disk name %q", got)
	}
	if d, _, _ := h.s.findDiskTab(p); d == nil {
		t.Fatalf("not opened in the Disk tab; status %q", h.s.status)
	}

	// A taken name gets a number, and another format has its extension.
	h.s.runCommand(ide.CmdFileNewDisk)
	h.s.gfx.ask.ed.SetText("disks/game")
	answer(t, h, "d81")
	h.s.gfx.ask.submit("DISK")
	h.s.gfx.ask.submit("01")
	if _, err := os.Stat(filepath.Join(root, "disks", "game.d81")); err != nil {
		t.Fatal(err)
	}
	h.s.runCommand(ide.CmdFileNewDisk)
	h.s.gfx.ask.submit("disks/game.d64")
	h.s.gfx.ask.submit("X")
	h.s.gfx.ask.submit("00")
	if _, err := os.Stat(filepath.Join(root, "disks", "game-2.d64")); err != nil {
		t.Fatal(err)
	}

	// A T64 tape has a name and no ID.
	h.s.runCommand(ide.CmdFileNewDisk)
	h.s.gfx.ask.ed.SetText("disks/tape")
	answer(t, h, "t64")
	h.s.gfx.ask.submit("MY TAPE")
	tp := filepath.Join(root, "disks", "tape.t64")
	data, err = os.ReadFile(tp)
	if err != nil {
		t.Fatalf("no tape: %v (%s)", err, h.s.status)
	}
	if v, err := disk.Load(tp, data); err != nil || disk.ASCII(v.Title()) != "MY TAPE" {
		t.Fatalf("tape %v", err)
	}
	if d, _, _ := h.s.findDiskTab(tp); d == nil {
		t.Fatal("tape not opened")
	}

	// A bad name is refused and nothing is written.
	h.s.runCommand(ide.CmdFileNewDisk)
	h.s.gfx.ask.submit("disks/bad")
	h.s.gfx.ask.submit(`A"B`)
	if _, err := os.Stat(filepath.Join(root, "disks", "bad.d64")); err == nil {
		t.Fatal("image written for a bad name")
	}

	// A path outside the project is refused.
	h.s.runCommand(ide.CmdFileNewDisk)
	h.s.gfx.ask.submit("../outside")
	if _, err := os.Stat(filepath.Join(filepath.Dir(root), "outside.d64")); err == nil {
		t.Fatal("image escaped the project")
	}
}

// A view VICE cannot start a file of (here a partition is pretended) runs the
// PRG alone, taken off the image.
func TestDiskRunEntryExtractsPRG(t *testing.T) {
	root, files := diskFixture(t)
	if err := os.WriteFile(filepath.Join(root, "pagezero.toml"), []byte(tomlOne), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, filepath.Join(root, "main.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	if !h.s.openPath(filepath.Join(root, "game.d64")) {
		t.Fatalf("not opened: %s", h.s.status)
	}
	d := h.s.disk.cur
	d.sel = 1 // beta
	d.trail = []int{0}
	h.s.diskRunEntry(d)
	if h.s.disk.runDir == "" {
		t.Fatalf("nothing extracted; status %q", h.s.status)
	}
	got, err := os.ReadFile(filepath.Join(h.s.disk.runDir, "run.prg"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, files["beta"]) {
		t.Fatalf("extracted %v", got)
	}
	first := h.s.disk.runDir
	h.s.diskRunEntry(d)
	if _, err := os.Stat(first); err == nil && first != h.s.disk.runDir {
		t.Fatal("the folder of the previous run is left")
	}
	h.s.cleanRunDir()

	// Nothing selected: a message, no extraction.
	d.sel = -1
	h.s.diskRunEntry(d)
	if h.s.disk.runDir != "" || h.s.status != h.s.tr.T("disk_run_no_prg") {
		t.Fatalf("status %q", h.s.status)
	}
}

// Run on a PRG autostarts the image with that file chosen (VICE counts the
// directory from 1), so the program can load the others; the image is
// saved first.
func TestDiskRunEntryAutostartsImageWithIndex(t *testing.T) {
	root, _ := diskFixture(t)
	if err := os.WriteFile(filepath.Join(root, "pagezero.toml"), []byte(tomlOne), 0o644); err != nil {
		t.Fatal(err)
	}
	deps, _ := fakeDeps(t, true)
	type start struct {
		path  string
		entry uint16
	}
	var mu sync.Mutex
	var got []start
	deps.StartEntry = func(_ context.Context, _ ide.Session, path string, entry uint16) error {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, start{path, entry})
		return nil
	}
	h := newHarness(t, filepath.Join(root, "main.asm"), deps)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	img := filepath.Join(root, "game.d64")
	if !h.s.openPath(img) {
		t.Fatalf("not opened: %s", h.s.status)
	}
	d := h.s.disk.cur
	d.sel = 2 // gamma, the third file
	h.s.diskRunEntry(d)
	h.waitFor("autostart", func() bool { mu.Lock(); defer mu.Unlock(); return len(got) == 1 })
	if got[0].path != img || got[0].entry != 3 {
		t.Fatalf("autostart %+v", got[0])
	}
	if h.s.disk.runDir != "" {
		t.Fatal("a PRG was extracted although VICE can start the image")
	}
}

func TestDiskRunDirRemovedOnClose(t *testing.T) {
	root, _ := diskFixture(t)
	if err := os.WriteFile(filepath.Join(root, "pagezero.toml"), []byte(tomlOne), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, filepath.Join(root, "main.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	if !h.s.openPath(filepath.Join(root, "game.d64")) {
		t.Fatalf("not opened: %s", h.s.status)
	}
	d := h.s.disk.cur
	d.sel = 1
	d.trail = []int{0} // the fallback extracts the PRG
	h.s.diskRunEntry(d)
	dir := h.s.disk.runDir
	if dir == "" {
		t.Fatalf("nothing extracted; status %q", h.s.status)
	}
	h.s.dropDisk(d)
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("run folder left after the disk tab closed")
	}
	if h.s.disk.runDir != "" {
		t.Fatal("runDir not cleared")
	}
}

// A disk image opened with no project runs: a stand-in project is made for
// the folder of the image.
func TestDiskRunWithoutProject(t *testing.T) {
	root, _ := diskFixture(t)
	deps, _ := fakeDeps(t, true)
	type start struct {
		path  string
		entry uint16
	}
	var mu sync.Mutex
	var got []start
	deps.StartEntry = func(_ context.Context, _ ide.Session, path string, entry uint16) error {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, start{path, entry})
		return nil
	}
	h := newHarness(t, "", deps)
	img := filepath.Join(root, "game.d64")
	if !h.s.openPath(img) {
		t.Fatalf("not opened: %s", h.s.status)
	}
	if h.s.ws.Project != nil {
		t.Skip("the harness made a project")
	}
	d := h.s.disk.cur
	d.sel = 0
	h.s.diskRunEntry(d)
	h.waitFor("autostart", func() bool { mu.Lock(); defer mu.Unlock(); return len(got) == 1 })
	if got[0].path != img || got[0].entry != 1 {
		t.Fatalf("autostart %+v (status %q)", got[0], h.s.status)
	}
}
