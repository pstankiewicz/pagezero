package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/gfx/source"
	"pagezero/internal/ide"
)

func readStr(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Every export and Save As strip asks before it replaces a file; Cancel is
// the default and leaves the file alone.
func TestExportsNeverReplaceSilently(t *testing.T) {
	h, root := gfxExportWindow(t)
	s := h.s
	s.newGfx("assets/hero", s.gfxNewKinds()[0])
	if s.curGfx() == nil {
		t.Fatal("no graphics tab")
	}
	mk := func(rel string) string {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("MINE"), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	// Export PRG onto an existing file.
	prg := mk("build/hero.prg")
	s.disp.Do(ide.CmdGfxExportPRG)
	s.gfx.ask.submit("build/hero.prg")
	if s.modal == nil || s.modal.title != s.tr.T("modal_replace_title") {
		t.Fatalf("no Replace question; status %q", s.status)
	}
	if got := s.modal.btns[s.modal.sel]; !got.cancel {
		t.Fatalf("default button %q is not Cancel", got.label)
	}
	if readStr(t, prg) != "MINE" {
		t.Fatal("file replaced before the answer")
	}
	// Cancel keeps it.
	for _, b := range s.modal.btns {
		if b.cancel {
			s.modal = nil
		}
	}
	if readStr(t, prg) != "MINE" {
		t.Fatal("cancel replaced the file")
	}
	// A free name is offered and used.
	s.disp.Do(ide.CmdGfxExportPRG)
	s.gfx.ask.submit("build/hero.prg")
	var useName, replace func()
	for _, b := range s.modal.btns {
		switch {
		case b.label == s.tr.T("btn_replace"):
			replace = b.act
		case b.label == s.tr.TF("btn_use_name", map[string]any{"Name": "hero-2.prg"}):
			useName = b.act
		}
	}
	if useName == nil || replace == nil {
		t.Fatalf("buttons: %+v", s.modal.btns)
	}
	s.modal = nil
	useName()
	if readStr(t, prg) != "MINE" {
		t.Fatal("numbered name replaced the file")
	}
	if b, err := os.ReadFile(filepath.Join(root, "build", "hero-2.prg")); err != nil || len(b) < 10 {
		t.Fatalf("hero-2.prg: %d bytes, %v", len(b), err)
	}
	// Replace does replace.
	replace()
	if readStr(t, prg) == "MINE" {
		t.Fatal("Replace did not write")
	}
	// PNG export asks too.
	png := mk("build/hero.png")
	s.modal = nil
	s.disp.Do(ide.CmdGfxExportPNG)
	s.gfx.ask.submit("build/hero.png")
	if s.modal == nil || readStr(t, png) != "MINE" {
		t.Fatal("PNG export did not ask")
	}
	// Save As onto another asset asks; onto the tab's own file it does not.
	other := mk("assets/other.spd")
	s.modal = nil
	s.askSaveGfxAs(s.curGfx(), nil)
	s.gfx.ask.submit("assets/other.spd")
	if s.modal == nil || readStr(t, other) != "MINE" {
		t.Fatal("Save As did not ask")
	}
	s.modal = nil
}

func TestSaveAsOwnFileDoesNotAsk(t *testing.T) {
	h, root := gfxExportWindow(t)
	s := h.s
	s.newGfx("assets/hero", s.gfxNewKinds()[0])
	own := filepath.Join(root, "assets", "hero.spd")
	if _, err := os.Stat(own); err != nil {
		if err := s.curGfx().ed.SavePath(own); err != nil {
			t.Fatal(err)
		}
	}
	s.askSaveGfxAs(s.curGfx(), nil)
	s.gfx.ask.submit("assets/hero.spd")
	if s.modal != nil {
		t.Fatalf("asked about the tab's own file: %q", s.modal.msg)
	}
}

func TestFreeName(t *testing.T) {
	d := t.TempDir()
	a := filepath.Join(d, "x.prg")
	for _, p := range []string{a, filepath.Join(d, "x-2.prg")} {
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := freeName(a); got != filepath.Join(d, "x-3.prg") {
		t.Fatalf("got %q", got)
	}
}

// The pointers tool inserts first: a refused caret writes no file, and an
// existing file is not replaced.
func TestPointersToolWritesNothingWhenInsertFails(t *testing.T) {
	h, root := gfxExportWindow(t)
	s := h.s
	s.newGfx("assets/hero", s.gfxNewKinds()[0])
	s.disp.Do(ide.CmdGfxExportPointers)
	h.frame()
	if s.td == nil {
		t.Fatal("no dialog")
	}
	s.td.fields[5].ed.SetText("build/hero_ptr.s")
	h.frame()
	out := filepath.Join(root, "build", "hero_ptr.s")
	s.cur, s.ed = nil, nil // nothing to insert into
	if s.insertSpritePointers("x") {
		t.Skip("an insert target was still found")
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatal("file written although the insert failed")
	}
}

func TestIncludeLine(t *testing.T) {
	for _, c := range []struct {
		d    source.Dialect
		want string
	}{
		{source.ACME, "!source \"a/b.inc\"\n"},
		{source.Tass64, ".include \"a/b.inc\"\n"},
		{source.KickAss, "#import \"a/b.inc\"\n"},
		{source.CA65, ".include \"a/b.inc\"\n"},
		{source.DASM, "\tinclude \"a/b.inc\"\n"},
	} {
		if got := includeLine(c.d, "a/b.inc"); got != c.want {
			t.Errorf("%v: %q", c.d, got)
		}
	}
	if includeLine(source.ACME, `a"b.inc`) != "" {
		t.Error("unsafe name accepted")
	}
}

func TestAsmExportOffersIncludeLine(t *testing.T) {
	h := musicRig(t, nil)
	s := h.s
	s.newGfx("assets/title", s.gfxNewKinds()[len(s.gfxNewKinds())-1])
	s.disp.Do(ide.CmdGfxExportAsm)
	s.gfx.ask.submit("assets/title.inc")
	var ins func()
	for _, tt := range s.toasts.list {
		for _, ac := range tt.acts {
			if ac.label == s.tr.T("gfx_act_include") {
				ins = ac.act
			}
		}
	}
	if ins == nil {
		t.Fatalf("no include action: %v", toastLabels(s))
	}
	ins()
	if !strings.Contains(string(s.doc.Buf.Slice(0, s.doc.Buf.Len(), nil)), `.include "../assets/title.inc"`) {
		t.Fatalf("buffer: %q (%q)", s.doc.Buf.Slice(0, s.doc.Buf.Len(), nil), s.status)
	}
}

// pagezero.toml edited on disk while its tab holds unsaved changes is
// refused; a clean tab is reloaded.
func TestTomlEditWithOpenTab(t *testing.T) {
	h := musicRig(t, nil)
	s := h.s
	root := s.ws.Project.Root
	tune := filepath.Join(t.TempDir(), "Title.sid")
	if err := os.WriteFile(tune, tunePSID(0x2000, 0x100), 0o644); err != nil {
		t.Fatal(err)
	}
	tomlPath := filepath.Join(root, "pagezero.toml")
	if !s.openPath(tomlPath) {
		t.Fatal("cannot open pagezero.toml")
	}
	od := s.tomlDoc()
	if od == nil {
		t.Fatal("tab not found")
	}
	// Dirty: refused, nothing copied, file untouched.
	before := readStr(t, tomlPath)
	if _, err := od.doc.Buf.Edit(0, 0, []byte("# mine\n"), buffer.Other); err != nil {
		t.Fatal(err)
	}
	if got := s.musicAddPath(tune); got != "" || s.mus.note != s.tr.T("toml_open_dirty") {
		t.Fatalf("added %q, note %q", got, s.mus.note)
	}
	if readStr(t, tomlPath) != before {
		t.Fatal("pagezero.toml was written under a dirty tab")
	}
	ents, _ := os.ReadDir(root)
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".sid") {
			t.Fatalf("tune copied: %v", e.Name())
		}
	}
	// Clean: written and the tab shows the new text.
	od.doc.Buf.MarkSaved()
	if _, err := od.doc.Buf.Edit(0, od.doc.Buf.Len(), []byte(before), buffer.Other); err != nil {
		t.Fatal(err)
	}
	od.doc.Buf.MarkSaved()
	if got := s.musicAddPath(tune); got == "" {
		t.Fatalf("not added: %q", s.mus.note)
	}
	now := readStr(t, tomlPath)
	if now == before {
		t.Fatal("no entry written")
	}
	if got := string(od.doc.Buf.Slice(0, od.doc.Buf.Len(), nil)); got != strings.ReplaceAll(now, "\r\n", "\n") {
		t.Fatalf("tab shows stale text:\n%s", got)
	}
	if od.doc.Buf.Modified() {
		t.Fatal("reloaded tab is dirty")
	}
}

// A narrow disk toolbar wraps: every button has a place and none runs past
// the width.
func TestDiskBarWrapsInsteadOfDropping(t *testing.T) {
	var btns []diskBtn
	for i := 0; i < 20; i++ {
		btns = append(btns, diskBtn{id: string(rune('a' + i)), label: "Button", group: i / 5})
	}
	tw := func(string) int { return 40 }
	wide := diskBarPlaces(btns, 4000, 8, 4, tw)
	if wide[len(wide)-1].row != 0 {
		t.Fatal("wide bar wrapped")
	}
	const width = 400
	pl := diskBarPlaces(btns, width, 8, 4, tw)
	if len(pl) != len(btns) {
		t.Fatalf("%d places for %d buttons", len(pl), len(btns))
	}
	if pl[len(pl)-1].row == 0 {
		t.Fatal("narrow bar did not wrap")
	}
	for i, p := range pl {
		if p.x+p.w > width {
			t.Errorf("button %d ends at %d, past %d", i, p.x+p.w, width)
		}
		if i > 0 && p.row < pl[i-1].row {
			t.Errorf("button %d moved up a row", i)
		}
	}
}

// R65C-R3: the include action goes into the document it was made for, not
// into whatever is shown when it is clicked; it is dropped when that document
// is closed.
func TestIncludeActionStaysWithItsDocument(t *testing.T) {
	for _, closeIt := range []bool{false, true} {
		h := musicRig(t, map[string]string{"lib/other.asm": "; other\n"})
		s := h.s
		s.newGfx("assets/title", s.gfxNewKinds()[len(s.gfxNewKinds())-1])
		first := s.cur
		s.disp.Do(ide.CmdGfxExportAsm)
		s.gfx.ask.submit("assets/title.inc")
		var ins func()
		for _, tt := range s.toasts.list {
			for _, ac := range tt.acts {
				if ac.label == s.tr.T("gfx_act_include") {
					ins = ac.act
				}
			}
		}
		if ins == nil || first == nil {
			t.Fatalf("no include action: %v", toastLabels(s))
		}
		if !s.openPath(filepath.Join(s.ws.Project.Root, "lib", "other.asm")) {
			t.Fatal("cannot open the other file")
		}
		other := s.cur
		if other == first {
			t.Fatal("the other file is not shown")
		}
		if closeIt {
			g := s.fgroup()
			for i, tb := range g.tabs {
				if tb.od == first {
					s.closeTab(g, i)
				}
			}
		}
		ins()
		text := func(od *openDoc) string { return string(od.doc.Buf.Slice(0, od.doc.Buf.Len(), nil)) }
		if strings.Contains(text(other), "include") {
			t.Fatalf("closeIt=%v: the line went into the other file: %q", closeIt, text(other))
		}
		if !closeIt && !strings.Contains(text(first), `.include "../assets/title.inc"`) {
			t.Fatalf("the line did not go into its own file: %q", text(first))
		}
	}
}
