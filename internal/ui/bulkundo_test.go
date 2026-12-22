package ui

import (
	"gioui.org/io/key"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
)

// startReplaceInFiles runs a search of find in files with a replacement.
func startReplaceInFiles(h *harness, find, repl string) {
	h.t.Helper()
	h.s.openFind(true, true)
	h.frame()
	h.frame()
	b := &h.s.fb
	b.find.SetText(find)
	b.rep.SetText(repl)
	h.press(key.NameReturn, 0)
	h.waitFor("the search", func() bool { return b.ff.run != nil && b.ff.st.Done })
}

func TestReplaceAllUndoRestoresFilesOnDisk(t *testing.T) {
	h := findHarness(t, map[string]string{
		"irq.asm":      "lda start\r\nsta start\r\n",
		"lib/util.asm": "jmp start\n",
	})
	root := h.s.exp.rootPath()
	startReplaceInFiles(h, "start", "begin")
	h.s.askReplaceInFiles()
	h.s.answerModal(0)
	h.waitFor("the replacement", func() bool { return strings.HasPrefix(h.s.status, "Replaced") })
	h.frame()
	if !h.s.bulkUndoAvailable() {
		t.Fatal("no undo after Replace All")
	}
	if len(h.s.toasts.list) == 0 || len(h.s.toasts.list[len(h.s.toasts.list)-1].acts) == 0 {
		t.Fatal("the toast does not offer Undo")
	}
	// The command is enabled and restores the files and the buffer.
	if on, _ := h.s.cmdState(ide.CmdEditUndoBulk); !on {
		t.Fatal("the command is disabled")
	}
	h.s.runCommand(ide.CmdEditUndoBulk)
	if got, _ := os.ReadFile(filepath.Join(root, "irq.asm")); string(got) != "lda start\r\nsta start\r\n" {
		t.Errorf("irq.asm %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "lib/util.asm")); string(got) != "jmp start\n" {
		t.Errorf("util.asm %q", got)
	}
	if string(h.s.doc.Buf.Bytes()) != findSrc {
		t.Errorf("the open buffer is not back: %q", h.s.doc.Buf.Bytes())
	}
	if h.s.bulkUndoAvailable() {
		t.Error("the undo is still offered")
	}
}

func TestReplaceAllUndoLeavesAFileChangedSince(t *testing.T) {
	h := findHarness(t, map[string]string{"a.asm": "jmp start\n", "b.asm": "jmp start\n"})
	root := h.s.exp.rootPath()
	startReplaceInFiles(h, "start", "begin")
	h.s.askReplaceInFiles()
	h.s.answerModal(0)
	h.waitFor("the replacement", func() bool { return strings.HasPrefix(h.s.status, "Replaced") })
	if err := os.WriteFile(filepath.Join(root, "b.asm"), []byte("edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.s.undoBulk()
	if got, _ := os.ReadFile(filepath.Join(root, "a.asm")); string(got) != "jmp start\n" {
		t.Errorf("a.asm %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(root, "b.asm")); string(got) != "edited\n" {
		t.Errorf("b.asm was overwritten: %q", got)
	}
	if !strings.Contains(h.s.status, "left as they are") {
		t.Errorf("status %q", h.s.status)
	}
}

func TestReplaceOneMatchAndSkip(t *testing.T) {
	h := findHarness(t, map[string]string{"lib/util.asm": "jmp start\njsr start\n"})
	root := h.s.exp.rootPath()
	startReplaceInFiles(h, "start", "begin")
	f := &h.s.fb.ff
	// Select the first match of lib/util.asm.
	sel := -1
	for i, r := range f.rows {
		if r.hit == 0 && f.files[r.file].Rel == "lib/util.asm" {
			sel = i
		}
	}
	if sel < 0 {
		t.Fatalf("no row for lib/util.asm: %+v", f.rows)
	}
	f.sel = sel
	h.s.replaceRow(f.rows[sel])
	h.waitFor("the search again", func() bool { return f.run != nil && f.st.Done && f.want == nil })
	if got, _ := os.ReadFile(filepath.Join(root, "lib/util.asm")); string(got) != "jmp begin\njsr start\n" {
		t.Fatalf("util.asm %q: only the first match should change", got)
	}
	// The selection moved to the next match of the same file.
	r := f.rows[f.sel]
	if r.hit < 0 || f.files[r.file].Rel != "lib/util.asm" || f.files[r.file].Hits[r.hit].Line != 2 {
		t.Fatalf("selection is not on the next match: %+v", r)
	}
	// Skip leaves it alone and steps on.
	h.s.filesStep(true)
	if got, _ := os.ReadFile(filepath.Join(root, "lib/util.asm")); !strings.Contains(string(got), "jsr start") {
		t.Fatal("skip changed the file")
	}
	// The one replacement can be undone.
	h.s.undoBulk()
	if got, _ := os.ReadFile(filepath.Join(root, "lib/util.asm")); string(got) != "jmp start\njsr start\n" {
		t.Errorf("after undo: %q", got)
	}
}

func TestReplaceOneMatchInAnOpenFile(t *testing.T) {
	h := findHarness(t, nil)
	startReplaceInFiles(h, "start", "begin")
	f := &h.s.fb.ff
	sel := -1
	for i, r := range f.rows {
		if r.hit == 1 && f.files[r.file].Rel == "main.asm" {
			sel = i
		}
	}
	if sel < 0 {
		t.Fatal("no row")
	}
	h.s.replaceRow(f.rows[sel])
	if got := string(h.s.doc.Buf.Bytes()); got != strings.Replace(findSrc, "jmp start", "jmp begin", 1) {
		t.Fatalf("buffer %q", got)
	}
	h.s.undoBulk()
	if got := string(h.s.doc.Buf.Bytes()); got != findSrc {
		t.Fatalf("after undo %q", got)
	}
}

func TestReplaceOneMatchStaleMatchIsRefused(t *testing.T) {
	h := findHarness(t, map[string]string{"lib/util.asm": "jmp start\n"})
	root := h.s.exp.rootPath()
	startReplaceInFiles(h, "start", "begin")
	f := &h.s.fb.ff
	sel := -1
	for i, r := range f.rows {
		if r.hit == 0 && f.files[r.file].Rel == "lib/util.asm" {
			sel = i
		}
	}
	if err := os.WriteFile(filepath.Join(root, "lib/util.asm"), []byte("xx jmp start\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.s.replaceRow(f.rows[sel])
	if got, _ := os.ReadFile(filepath.Join(root, "lib/util.asm")); string(got) != "xx jmp start\n" {
		t.Fatalf("a stale match was replaced: %q", got)
	}
	if !strings.Contains(h.s.status, "changed") {
		t.Errorf("status %q", h.s.status)
	}
}

func TestBulkRecordDroppedOnCloseFolder(t *testing.T) {
	h := findHarness(t, map[string]string{"irq.asm": "lda start\n"})
	startReplaceInFiles(h, "start", "begin")
	h.s.askReplaceInFiles()
	h.s.answerModal(0)
	h.waitFor("the replacement", func() bool { return strings.HasPrefix(h.s.status, "Replaced") })
	if !h.s.bulkUndoAvailable() {
		t.Fatal("no undo after Replace All")
	}
	h.s.closeFolder()
	if h.s.modal != nil {
		h.s.answerModal(0)
	}
	if h.s.bulk != nil || h.s.bulkUndoAvailable() {
		t.Fatal("the bulk record survived Close Folder")
	}
}

func TestReplaceFileOnReadOnlyFileSaysSo(t *testing.T) {
	h := findHarness(t, map[string]string{"lib/util.asm": "jmp start\njsr start\n"})
	root := h.s.exp.rootPath()
	p := filepath.Join(root, "lib/util.asm")
	startReplaceInFiles(h, "start", "begin")
	if err := os.Chmod(p, 0o444); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(p, 0o644) }()
	f := &h.s.fb.ff
	sel := -1
	for i, r := range f.rows {
		if r.hit < 0 && f.files[r.file].Rel == "lib/util.asm" {
			sel = i
		}
	}
	if sel < 0 {
		t.Fatalf("no file row: %+v", f.rows)
	}
	h.s.replaceRow(f.rows[sel])
	if want := "lib/util.asm is read-only; left unchanged"; h.s.status != want {
		t.Errorf("status %q, want %q", h.s.status, want)
	}
	if got, _ := os.ReadFile(p); string(got) != "jmp start\njsr start\n" {
		t.Errorf("file changed: %q", got)
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o444 {
		t.Errorf("mode %v", st.Mode().Perm())
	}
}

func TestReplaceHitOnReadOnlyFileSaysSo(t *testing.T) {
	h := findHarness(t, map[string]string{"lib/util.asm": "jmp start\njsr start\n"})
	root := h.s.exp.rootPath()
	p := filepath.Join(root, "lib/util.asm")
	startReplaceInFiles(h, "start", "begin")
	if err := os.Chmod(p, 0o444); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(p, 0o644) }()
	f := &h.s.fb.ff
	sel := -1
	for i, r := range f.rows {
		if r.hit >= 0 && f.files[r.file].Rel == "lib/util.asm" {
			sel = i
			break
		}
	}
	if sel < 0 {
		t.Fatalf("no hit row: %+v", f.rows)
	}
	h.s.replaceRow(f.rows[sel])
	if want := "lib/util.asm is read-only; left unchanged"; h.s.status != want {
		t.Errorf("status %q, want %q", h.s.status, want)
	}
	if got, _ := os.ReadFile(p); string(got) != "jmp start\njsr start\n" {
		t.Errorf("file changed: %q", got)
	}
}
