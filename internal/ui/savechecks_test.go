package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/editor/buffer"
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
