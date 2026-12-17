package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/localhist"
)

// saveRig opens the demo project and one file of it.
func saveRig(t *testing.T) (*harness, string) {
	t.Helper()
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	return h, root
}

func linkRig(t *testing.T, h *harness, target, link string) *openDoc {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	if !h.s.openPath(link) {
		t.Fatal("open link")
	}
	od := h.s.docByPath(link)
	if od == nil {
		t.Fatal("no doc")
	}
	_, err := od.doc.Buf.Edit(0, 0, []byte("; mine\n"), buffer.Other)
	must(t, err)
	return od
}

func TestSaveThroughLinkInsideRoot(t *testing.T) {
	h, root := saveRig(t)
	real, link := filepath.Join(root, "src", "irq.asm"), filepath.Join(root, "src", "lnk.asm")
	od := linkRig(t, h, real, link)
	if !h.s.saveDoc(od) || h.s.modal != nil {
		t.Fatalf("save asked or failed: %q", h.s.status)
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatal("link replaced")
	}
	if b, _ := os.ReadFile(real); !strings.HasPrefix(string(b), "; mine\n") {
		t.Fatalf("target %q", b)
	}
}

func TestSaveThroughLinkOutsideRootAsks(t *testing.T) {
	h, root := saveRig(t)
	real := filepath.Join(t.TempDir(), "shared.asm")
	must(t, os.WriteFile(real, []byte("shared\n"), 0o644))
	link := filepath.Join(root, "src", "lnk.asm")
	od := linkRig(t, h, real, link)
	if h.s.saveDoc(od) || h.s.modal == nil {
		t.Fatal("expected the question")
	}
	if b, _ := os.ReadFile(real); string(b) != "shared\n" {
		t.Fatalf("written before the answer: %q", b)
	}
	if !strings.Contains(h.s.modal.msg, "links to a file outside the project") {
		t.Fatalf("msg %q", h.s.modal.msg)
	}
	h.s.modal = nil
	if b, _ := os.ReadFile(real); string(b) != "shared\n" {
		t.Fatal("Cancel wrote")
	}
	h.s.saveDoc(od)
	answerModal(h, 0) // Save
	if b, _ := os.ReadFile(real); string(b) != "; mine\nshared\n" {
		t.Fatalf("target %q", b)
	}
	// Once per tab.
	_, err := od.doc.Buf.Edit(0, 0, []byte(";"), buffer.Other)
	must(t, err)
	if !h.s.saveDoc(od) || h.s.modal != nil {
		t.Fatalf("asked twice: %v %q", h.s.modal != nil, h.s.status)
	}
}

func TestSaveBrokenLinkSaysSo(t *testing.T) {
	h, root := saveRig(t)
	od := h.s.docByPath(filepath.Join(root, "src", "main.asm"))
	if od == nil {
		h.s.openPath(filepath.Join(root, "src", "main.asm"))
		od = h.s.docByPath(filepath.Join(root, "src", "main.asm"))
	}
	link := filepath.Join(root, "src", "gone.asm")
	if err := os.Symlink(filepath.Join(root, "nope.asm"), link); err != nil {
		t.Skip(err)
	}
	od.doc.Path = link
	if h.s.saveDoc(od) || h.s.modal != nil || !strings.Contains(h.s.status, "link to a missing file") {
		t.Fatalf("status %q", h.s.status)
	}
	if _, err := os.Stat(filepath.Join(root, "nope.asm")); err == nil {
		t.Fatal("created the target")
	}
	n := h.s.toastByKey("save-fail")
	if n == nil || len(n.acts) != 1 || n.acts[0].label != h.s.tr.T("save_as_action") || !strings.Contains(n.text, "link to a missing file") {
		t.Fatalf("toast %+v", n)
	}
}

func TestSaveReadOnlyFileAsksOnce(t *testing.T) {
	h, root := saveRig(t)
	p := filepath.Join(root, "src", "irq.asm")
	must(t, os.Chmod(p, 0o444))
	h.s.openPath(p)
	od := h.s.docByPath(p)
	_, err := od.doc.Buf.Edit(0, 0, []byte(";"), buffer.Other)
	must(t, err)
	if h.s.saveDoc(od) || h.s.modal == nil || !strings.Contains(h.s.modal.msg, "is read-only. Save anyway?") {
		t.Fatal("expected the question")
	}
	answerModal(h, 0)
	if b, _ := os.ReadFile(p); !strings.HasPrefix(string(b), ";") {
		t.Fatalf("not saved: %q", b)
	}
	if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o444 {
		t.Fatalf("mode %v", fi.Mode())
	}
	_, err = od.doc.Buf.Edit(0, 0, []byte(";"), buffer.Other)
	must(t, err)
	if !h.s.saveDoc(od) || h.s.modal != nil {
		t.Fatalf("asked twice: %v %q", h.s.modal != nil, h.s.status)
	}
}

func TestSaveUnwritableFolderMessage(t *testing.T) {
	if os.Getuid() == 0 || filepath.Separator == '\\' {
		t.Skip("permissions not enforced")
	}
	h, od, path := extRig(t, "one\n")
	dir := filepath.Dir(path)
	_, err := od.doc.Buf.Edit(0, 0, []byte(";"), buffer.Other)
	must(t, err)
	must(t, os.Chmod(dir, 0o555))
	defer os.Chmod(dir, 0o755)
	if h.s.saveDoc(od) {
		t.Fatal("saved into a read-only folder")
	}
	if !strings.Contains(h.s.status, "Cannot write to folder "+dir) || !strings.Contains(h.s.status, "Save As") {
		t.Fatalf("status %q", h.s.status)
	}
	if tt := h.s.toastByKey("save-fail"); tt == nil || len(tt.acts) != 1 {
		t.Fatal("no Save As action")
	}
	if !od.doc.Buf.Modified() {
		t.Fatal("tab lost its edits")
	}
}

func TestSaveFileNotWritableMessage(t *testing.T) {
	h, od, _ := extRig(t, "one\n")
	h.s.saveFailed(od, os.ErrPermission)
	if !strings.Contains(h.s.status, "the file is not writable") || strings.Contains(h.s.status, "folder") {
		t.Fatalf("status %q", h.s.status)
	}
}

// An outside reload keeps every caret and selection.
func TestReloadKeepsCarets(t *testing.T) {
	h, od, path := extRig(t, "aaa\nbbb\nccc\nddd\n")
	od.ed.SetCarets([]buffer.Sel{{Anchor: 4, Head: 4}, {Anchor: 8, Head: 11}, {Anchor: 13, Head: 13}})
	extOutside(t, path, "aaa\nbbb\nccc\nddd\neee\n")
	extFocus(h)
	got := od.ed.Carets()
	if len(got) != 3 || got[1].Anchor != 8 || got[1].Head != 11 {
		t.Fatalf("carets %v", got)
	}
}

// Undo past a reload, then Save: asks before it replaces the outside version.
func TestSaveAfterUndoOfReloadAsks(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	extOutside(t, path, "two\n")
	extFocus(h)
	if string(od.doc.Buf.Bytes()) != "two\n" {
		t.Fatal("not reloaded")
	}
	if _, ok := od.doc.Buf.Undo(); !ok {
		t.Fatal("no undo")
	}
	if h.s.saveDoc(od) || h.s.modal == nil || !strings.Contains(h.s.modal.msg, "overwrites the version changed outside the editor") {
		t.Fatal("expected the question")
	}
	if b, _ := os.ReadFile(path); string(b) != "two\n" {
		t.Fatalf("written before answer: %q", b)
	}
	answerModal(h, 0) // Overwrite
	if b, _ := os.ReadFile(path); string(b) != "one\n" {
		t.Fatalf("disk %q", b)
	}
}

// Saving a mixed-ending file says what it did, once per tab.
func TestSaveMixedEndingsNotice(t *testing.T) {
	h, od, path := extRig(t, "a\nb\r\nc\n")
	_ = path
	_, err := od.doc.Buf.Edit(0, 0, []byte("Z"), buffer.Other)
	must(t, err)
	if !h.s.saveDoc(od) {
		t.Fatal("save failed")
	}
	tt := h.s.toastByKey("mixed-eol")
	if tt == nil || !strings.Contains(tt.text, "Mixed line endings were saved as LF.") {
		t.Fatal("no notice")
	}
	h.s.closeToast(tt, false)
	_, err = od.doc.Buf.Edit(0, 0, []byte("Y"), buffer.Other)
	must(t, err)
	h.s.saveDoc(od)
	if h.s.toastByKey("mixed-eol") != nil {
		t.Fatal("notice twice")
	}
}

// answerModal presses a button the way the window does: the box closes first.
func answerModal(h *harness, i int) {
	m := h.s.modal
	h.s.modal = nil
	m.btns[i].act()
}

// The messages that promise a kept version say so only when the local
// history keeps it (on, and the file not over the cap).
func TestKeptPromiseFollowsLocalHistory(t *testing.T) {
	for _, off := range []bool{false, true} {
		h, od, path := extRig(t, "one\n")
		h.s.lh.off = off
		extOutside(t, path, "two\n")
		extFocus(h)
		if _, ok := od.doc.Buf.Undo(); !ok {
			t.Fatal("no undo")
		}
		if h.s.saveDoc(od) || h.s.modal == nil {
			t.Fatal("expected the question")
		}
		msg := h.s.modal.msg
		if has := strings.Contains(msg, "kept in local history"); has == off || strings.Contains(msg, "will not be kept") != off {
			t.Errorf("off=%v: %q", off, msg)
		}
		h.s.modal = nil

		// Save over a newer file, with unsaved edits.
		h2, od2, path2 := extRig(t, "one\n")
		h2.s.lh.off = off
		_, err := od2.doc.Buf.Edit(0, 0, []byte("; mine\n"), buffer.Other)
		must(t, err)
		extOutside(t, path2, "theirs\n")
		if h2.s.saveDoc(od2) || h2.s.modal == nil {
			t.Fatal("expected the question")
		}
		msg = h2.s.modal.msg
		if has := strings.Contains(msg, "local history keeps it"); has == off || strings.Contains(msg, "will not be kept") != off {
			t.Errorf("newer, off=%v: %q", off, msg)
		}
		h2.s.modal.btns[0].act() // Reload (lose my edits)
		if has := strings.Contains(h2.s.status, "are in local history"); has == off || strings.Contains(h2.s.status, "were not kept") != off {
			t.Errorf("reload, off=%v: %q", off, h2.s.status)
		}
	}
}

// A file over the history cap is not kept either.
func TestKeptPromiseFileOverCap(t *testing.T) {
	h, od, _ := extRig(t, "one\n")
	if !h.s.histKeeps(od) {
		t.Fatal("small file with history on must be kept")
	}
	big := strings.Repeat("a", localhist.MaxFileBytes+1)
	_, err := od.doc.Buf.Edit(0, 0, []byte(big), buffer.Other)
	must(t, err)
	if h.s.histKeeps(od) {
		t.Fatal("a tab text over the cap is not kept")
	}
	// The save questions look at the file on disk, not at the tab text.
	if !h.s.histKeepsFile(od) || h.s.undoMsg(od) != h.s.tr.T("save_undo_msg") {
		t.Fatal("a small file on disk is kept whatever the tab holds")
	}
}

// The save questions follow the file on disk: a large or binary outside
// version is not kept even when the tab text is small.
func TestKeptPromiseOutsideVersionLarge(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	if !h.s.histKeepsFile(od) {
		t.Fatal("small file must be kept")
	}
	extOutside(t, path, strings.Repeat("a", localhist.MaxFileBytes+1))
	if h.s.histKeepsFile(od) || h.s.undoMsg(od) != h.s.tr.T("save_undo_msg_off") ||
		h.s.saveNewerMsg(od, map[string]any{"Name": "inc.asm"}) != h.s.tr.TF("ext_save_newer_msg_off", map[string]any{"Name": "inc.asm"}) {
		t.Fatal("a large outside version is not kept")
	}
	extOutside(t, path, "bin\x00ary")
	if h.s.histKeepsFile(od) {
		t.Fatal("a binary outside version is not kept")
	}
}
