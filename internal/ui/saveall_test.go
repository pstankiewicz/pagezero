package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/document"
)

// outsideLinkRig opens a link of the demo project to a read-only file
// outside it. The tab is clean.
func outsideLinkRig(t *testing.T) (*harness, *openDoc, string) {
	t.Helper()
	h, root := saveRig(t)
	real := filepath.Join(t.TempDir(), "shared.asm")
	must(t, os.WriteFile(real, []byte("shared\n"), 0o444))
	link := filepath.Join(root, "src", "lnk.asm")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	if !h.s.openPath(link) {
		t.Fatal("open link")
	}
	return h, h.s.docByPath(link), real
}

func editDoc(t *testing.T, od *openDoc, text string) {
	t.Helper()
	_, err := od.doc.Buf.Edit(0, 0, []byte(text), buffer.Other)
	must(t, err)
}

func TestSaveAllAsksLinkAndReadOnly(t *testing.T) {
	h, od, real := outsideLinkRig(t)
	editDoc(t, od, "; mine\n")
	if h.s.saveAll() || h.s.modal == nil {
		t.Fatal("Save All wrote without asking")
	}
	if !strings.Contains(h.s.modal.title, "Save ") || !strings.Contains(h.s.modal.msg, "outside the project") ||
		!strings.Contains(h.s.modal.msg, "read-only") {
		t.Fatalf("one question with both reasons expected: %q / %q", h.s.modal.title, h.s.modal.msg)
	}
	if b, _ := os.ReadFile(real); string(b) != "shared\n" {
		t.Fatalf("written before the answer: %q", b)
	}
	answerModal(h, 0)
	if b, _ := os.ReadFile(real); string(b) != "; mine\nshared\n" {
		t.Fatalf("target %q", b)
	}
	if h.s.saveAll() != true || h.s.modal != nil {
		t.Fatal("asked again")
	}
}

func TestSaveAllCancelStops(t *testing.T) {
	h, od, real := outsideLinkRig(t)
	editDoc(t, od, "; mine\n")
	if h.s.saveAll() {
		t.Fatal("saved")
	}
	h.s.modal = nil // Cancel
	if b, _ := os.ReadFile(real); string(b) != "shared\n" || !od.doc.Buf.Modified() {
		t.Fatal("Cancel wrote or cleaned the tab")
	}
}

// A read-only file, a link out of the project and an Undo past a reload make
// one question that lists all three.
func TestSaveThreeReasonsOneQuestion(t *testing.T) {
	h, od, real := outsideLinkRig(t)
	must(t, os.Chmod(real, 0o644))
	extOutside(t, real, "two\n")
	must(t, os.Chmod(real, 0o444))
	extFocus(h)
	if string(od.doc.Buf.Bytes()) != "two\n" {
		t.Fatalf("not reloaded: %q", od.doc.Buf.Bytes())
	}
	if _, ok := od.doc.Buf.Undo(); !ok {
		t.Fatal("no undo")
	}
	if h.s.saveDoc(od) || h.s.modal == nil {
		t.Fatal("expected the question")
	}
	msg := h.s.modal.msg
	if n := strings.Count(msg, "\n"); n != 2 || !strings.Contains(msg, "outside the project") ||
		!strings.Contains(msg, "read-only") || !strings.Contains(msg, "changed outside the editor") {
		t.Fatalf("three lines expected: %q", msg)
	}
	if len(h.s.modal.btns) != 2 {
		t.Fatal("Save and Cancel expected")
	}
	answerModal(h, 0)
	if h.s.modal != nil || od.doc.Buf.Modified() {
		t.Fatalf("one answer should save: modal=%v", h.s.modal != nil)
	}
	if b, _ := os.ReadFile(real); string(b) != "shared\n" {
		t.Fatalf("target %q", b)
	}
}

func TestSaveAllAfterUndoOfReloadAsks(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	extOutside(t, path, "two\n")
	extFocus(h)
	if _, ok := od.doc.Buf.Undo(); !ok {
		t.Fatal("no undo")
	}
	if h.s.saveAll() || h.s.modal == nil || !strings.Contains(h.s.modal.msg, "overwrites the version changed outside the editor") {
		t.Fatal("expected the question")
	}
	if b, _ := os.ReadFile(path); string(b) != "two\n" {
		t.Fatalf("written before answer: %q", b)
	}
	answerModal(h, 0)
	if b, _ := os.ReadFile(path); string(b) != "one\n" {
		t.Fatalf("disk %q", b)
	}
}

func TestSaveAllMixedEOLNotice(t *testing.T) {
	h, od, _ := extRig(t, "a\nb\r\nc\n")
	editDoc(t, od, "Z")
	if !h.s.saveAll() {
		t.Fatal("save failed")
	}
	if h.s.toastByKey("mixed-eol") == nil {
		t.Fatal("no notice")
	}
}

// Save All resets the reload mark, so a later Undo and Save do not ask about
// an outside change that is not there.
func TestSaveAllResetsReloadMark(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	extOutside(t, path, "two\n")
	extFocus(h)
	editDoc(t, od, "x")
	if !h.s.saveAll() || h.s.modal != nil {
		t.Fatal("Save All asked or failed")
	}
	for i := 0; i < 2; i++ {
		od.doc.Buf.Undo()
	}
	if !h.s.saveDoc(od) || h.s.modal != nil {
		t.Fatalf("wrong question after Save All: %v", h.s.modal != nil)
	}
}

// Every guardedWriteFile error is plain text.
func TestGuardedWriteErrorsArePlain(t *testing.T) {
	h, root := saveRig(t)
	link := filepath.Join(root, "src", "dead.asm")
	if err := os.Symlink(filepath.Join(root, "nope.asm"), link); err != nil {
		t.Skip(err)
	}
	err := h.s.guardedWriteFile(link, []byte("x"), 0o644)
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, e := range []error{err, document.ErrBrokenLink, document.ErrTooLarge} {
		if txt := h.s.osErrText(e); strings.Contains(txt, "document:") {
			t.Fatalf("raw error text %q", txt)
		}
	}
}

// docSaveCalls counts the direct Save calls on a document (x.doc.Save() or
// doc.Save()) of every function in a source, keyed "file:func".
func docSaveCalls(fset *token.FileSet, name string, src any, into map[string]int) error {
	f, err := parser.ParseFile(fset, name, src, 0)
	if err != nil {
		return err
	}
	for _, decl := range f.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		ast.Inspect(fd, func(nd ast.Node) bool {
			ce, ok := nd.(*ast.CallExpr)
			if !ok || len(ce.Args) != 0 {
				return true
			}
			fn, ok := ce.Fun.(*ast.SelectorExpr)
			if !ok || fn.Sel.Name != "Save" {
				return true
			}
			switch x := fn.X.(type) {
			case *ast.Ident:
				if x.Name == "doc" {
					into[name+":"+fd.Name.Name]++
				}
			case *ast.SelectorExpr:
				if x.Sel.Name == "doc" {
					into[name+":"+fd.Name.Name]++
				}
			}
			return true
		})
	}
	return nil
}

// Every save of an open document goes through saveDoc (its checks, history
// and after-steps). A direct Document.Save elsewhere fails this test unless
// it is listed with a reason; stale entries fail too.
func TestNoSaveOutsideSavePipeline(t *testing.T) {
	allow := map[string]writerAllow{
		"dialogs.go:saveDoc": {1, "the pipeline itself"},
	}
	ents, err := os.ReadDir(".")
	must(t, err)
	counts := map[string]int{}
	fset := token.NewFileSet()
	for _, e := range ents {
		n := e.Name()
		if strings.HasSuffix(n, ".go") && !strings.HasSuffix(n, "_test.go") {
			must(t, docSaveCalls(fset, n, nil, counts))
		}
	}
	for _, p := range writerProblems(counts, allow) {
		t.Error(strings.Replace(p, "writes files directly: use guardedWrite or list it in TestNoUnguardedWriters",
			"calls Document.Save directly: use saveDoc or list it in TestNoSaveOutsideSavePipeline", 1))
	}
}

func TestNoSaveOutsideSavePipelineCatchesStrayCall(t *testing.T) {
	const src = `package ui
func a(od *openDoc) { od.doc.Save() }
func b(doc *D) { doc.Save() }
func c(f *F) { f.Save() }
`
	counts := map[string]int{}
	must(t, docSaveCalls(token.NewFileSet(), "x.go", src, counts))
	if counts["x.go:a"] != 1 || counts["x.go:b"] != 1 || counts["x.go:c"] != 0 {
		t.Fatalf("counts %v", counts)
	}
}
