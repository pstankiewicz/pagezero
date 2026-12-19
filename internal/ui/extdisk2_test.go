package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/editor/buffer"
)

// extQuiet runs the focus check and fails when it says anything about the
// file: no toast, no question, no "changed outside" status, the stat tracked.
func extQuiet(t *testing.T, h *harness, od *openDoc) {
	t.Helper()
	h.s.status = ""
	extFocus(h)
	if tt := h.s.toastByKey("ext:" + od.doc.Path); tt != nil {
		t.Fatalf("false notice: %q", tt.text)
	}
	if h.s.modal != nil || od.ext.gone || strings.Contains(h.s.status, "outside") || strings.Contains(h.s.status, "reloaded") {
		t.Fatalf("false notice: status %q modal %v gone %v", h.s.status, h.s.modal != nil, od.ext.gone)
	}
	if od.ext.sig != statSig(od.doc.Path) {
		t.Fatalf("stat not tracked: %+v", od.ext.sig)
	}
	// A later edit and Save asks nothing either.
	_, err := od.doc.Buf.Edit(0, 0, []byte(";"), buffer.Other)
	must(t, err)
	extFocus(h)
	if h.s.toastByKey("ext:"+od.doc.Path) != nil {
		t.Fatal("false notice after an edit")
	}
	if !h.s.saveDoc(od) || h.s.modal != nil {
		t.Fatal("Save asked a question about a file nobody changed")
	}
}

// Every place that writes the document's file or loads its text ends with
// extTrack; none of them may leave a false "changed outside" behind.
func TestExtEveryWriterTracks(t *testing.T) {
	edit := func(t *testing.T, od *openDoc) {
		_, err := od.doc.Buf.Edit(0, 0, []byte("; e\n"), buffer.Other)
		must(t, err)
	}
	cases := []struct {
		name string
		run  func(t *testing.T, h *harness, od *openDoc, path string) *openDoc
	}{
		{"save", func(t *testing.T, h *harness, od *openDoc, _ string) *openDoc {
			edit(t, od)
			h.s.saveDoc(od)
			return od
		}},
		{"save all", func(t *testing.T, h *harness, od *openDoc, _ string) *openDoc {
			edit(t, od)
			h.s.saveAll()
			return od
		}},
		{"git save", func(t *testing.T, h *harness, od *openDoc, _ string) *openDoc {
			edit(t, od)
			h.s.gitSaveDocs()
			return od
		}},
		{"save as dialog", func(t *testing.T, h *harness, od *openDoc, path string) *openDoc {
			out := filepath.Join(filepath.Dir(path), "dlg.asm")
			h.s.dlg.saveFile = func(string) (string, error) { return out, nil }
			edit(t, od)
			h.s.saveAsDoc(od, nil)
			h.waitFor("save as", func() bool { return od.doc.Path == out })
			return od
		}},
		{"vim saveas", func(t *testing.T, h *harness, od *openDoc, path string) *openDoc {
			edit(t, od)
			if !h.s.vimSaveAs(od, "vim.asm", false) {
				t.Fatal("saveas refused")
			}
			return od
		}},
		{"vim reload", func(t *testing.T, h *harness, od *openDoc, path string) *openDoc {
			extOutside(t, path, "from disk\n")
			h.s.vimReload(od)
			return od
		}},
		{"docReloaded", func(t *testing.T, h *harness, od *openDoc, path string) *openDoc {
			extOutside(t, path, "from export\n")
			h.s.docReloaded(path)
			return od
		}},
		{"outside reload", func(t *testing.T, h *harness, od *openDoc, path string) *openDoc {
			extOutside(t, path, "from git\n")
			extFocus(h)
			h.s.status = ""
			return od
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h, od, path := extRig(t, "one\n")
			od = c.run(t, h, od, path)
			extQuiet(t, h, od)
		})
	}
}

// A touch, or a rewrite with equal bytes, says nothing; the stat is adopted.
func TestExtEqualRewriteIsSilent(t *testing.T) {
	h, od, path := extRig(t, "one\ntwo\n")
	extOutside(t, path, "one\ntwo\n")
	h.s.status = ""
	extFocus(h)
	if h.s.status != "" || od.ext.sig != statSig(path) {
		t.Fatalf("status %q sig %+v", h.s.status, od.ext.sig)
	}
	// dirty tab: touch only
	_, err := od.doc.Buf.Edit(0, 0, []byte("; mine\n"), buffer.Other)
	must(t, err)
	extOutside(t, path, "one\ntwo\n")
	extFocus(h)
	if h.s.toastByKey("ext:"+path) != nil || od.ext.sig != statSig(path) {
		t.Fatal("a touch of a dirty tab raised a toast")
	}
	if got := string(od.doc.Buf.Bytes()); got != "; mine\none\ntwo\n" {
		t.Fatalf("buffer %q", got)
	}
}

// A file system that rounds the mtime to 2 s after the save: the stat differs
// but the text is the same, so nothing is said; a real rewrite of the same
// size within the same tick is still found.
func TestExtCoarseMtime(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	_, err := od.doc.Buf.Edit(0, 0, []byte("a"), buffer.Other)
	must(t, err)
	if !h.s.saveDoc(od) {
		t.Fatal("save refused")
	}
	_, err = od.doc.Buf.Edit(0, 0, []byte("b"), buffer.Other)
	must(t, err)
	round := time.Unix(time.Now().Unix()/2*2-10, 0)
	must(t, os.Chtimes(path, round, round))
	extFocus(h)
	if h.s.toastByKey("ext:"+path) != nil {
		t.Fatal("rounded mtime raised a false conflict")
	}
	if h.s.saveDoc(od); h.s.modal != nil {
		t.Fatal("Save asked after a rounded mtime")
	}

	// same size, same (coarse) mtime, other bytes
	h2, od2, path2 := extRig(t, "one\n")
	must(t, os.Chtimes(path2, round, round))
	h2.s.extTrack(od2)
	if od2.ext.hashed {
		t.Fatal("the hash is read off the UI thread")
	}
	h2.waitFor("the hash", func() bool { return od2.ext.hashed })
	if !od2.ext.hashed {
		t.Fatal("a coarse stat is not hashed")
	}
	must(t, os.WriteFile(path2, []byte("two\n"), 0o644))
	must(t, os.Chtimes(path2, round, round))
	extFocus(h2)
	if got := string(od2.doc.Buf.Bytes()); got != "two\n" {
		t.Fatalf("outside rewrite not seen: %q", got)
	}
}

// An outside rename to a file with the same content offers to follow it.
func TestExtRenameOffersFollow(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	to := filepath.Join(filepath.Dir(path), "inc2.asm")
	other := filepath.Join(filepath.Dir(path), "other.asm") // same size, other bytes
	must(t, os.WriteFile(other, []byte("two\n"), 0o644))
	must(t, os.Rename(path, to))
	extFocus(h)
	tt := h.s.toastByKey("ext:" + path)
	if tt == nil || len(tt.acts) != 1 || !strings.Contains(tt.acts[0].label, "inc2.asm") {
		t.Fatalf("toast %+v", tt)
	}
	tt.acts[0].act()
	if od.doc.Path != to || od.ext.gone {
		t.Fatalf("path %q gone %v", od.doc.Path, od.ext.gone)
	}
	extQuiet(t, h, od)
}

// No same-content file: no offer.
func TestExtRenameWithoutMatchOffersNothing(t *testing.T) {
	h, _, path := extRig(t, "one\n")
	must(t, os.Remove(path))
	extFocus(h)
	if tt := h.s.toastByKey("ext:" + path); tt == nil || len(tt.acts) != 0 {
		t.Fatalf("toast %+v", tt)
	}
}

// Overwrite after the question during Save All of a quit continues the quit;
// so does the question of a closing tab.
func TestExtOverwriteContinuesQuitAndClose(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	_, err := od.doc.Buf.Edit(0, 0, []byte("; mine\n"), buffer.Other)
	must(t, err)
	extOutside(t, path, "theirs\n")
	quit := false
	h.s.askUnsaved(func() { quit = true })
	h.s.modal.btns[0].act() // Save All
	if quit || h.s.modal == nil {
		t.Fatal("expected the changed-on-disk question")
	}
	h.s.modal.btns[1].act() // Overwrite
	if !quit {
		t.Fatal("the quit did not continue")
	}
	if b, _ := os.ReadFile(path); string(b) != "; mine\none\n" {
		t.Fatalf("disk %q", b)
	}

	// Cancel does not continue.
	_, err = od.doc.Buf.Edit(0, 0, []byte("x"), buffer.Other)
	must(t, err)
	extOutside(t, path, "again\n")
	quit = false
	h.s.askUnsaved(func() { quit = true })
	h.s.modal.btns[0].act()
	h.s.modal = nil // Cancel only closes the box
	if quit {
		t.Fatal("Cancel continued the quit")
	}

	// close tab
	g := h.s.fgroup()
	tab := g.cur()
	h.s.closeTab(g, g.active)
	h.s.modal.btns[0].act() // Save
	if h.s.modal == nil || indexOfTab(g, tab) < 0 {
		t.Fatal("expected the question, tab still open")
	}
	h.s.modal.btns[1].act() // Overwrite
	if indexOfTab(g, tab) >= 0 {
		t.Fatal("tab not closed after Overwrite")
	}
}
