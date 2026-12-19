package ui

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/document"
	"pagezero/internal/editor/vim"

	gioexp "gioui.org/x/explorer"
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

// docSaveCalls counts the Save calls on a *document.Document of every function
// in a type-checked package, keyed "file:func". The receiver is found by its
// type, so an alias (d := od.doc; d.Save()) is caught like od.doc.Save().
func docSaveCalls(fset *token.FileSet, files []*ast.File, info *types.Info, into map[string]int) {
	for _, f := range files {
		name := filepath.Base(fset.Position(f.Pos()).Filename)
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
				if tv, ok := info.Types[fn.X]; ok && isDocumentType(tv.Type) {
					into[name+":"+fd.Name.Name]++
				}
				return true
			})
		}
	}
}

// isDocumentType says whether t is document.Document or a pointer to it.
func isDocumentType(t types.Type) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := t.(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return false
	}
	return n.Obj().Name() == "Document" && strings.HasSuffix(n.Obj().Pkg().Path(), "/editor/document")
}

// docImporter loads the document package from source and gives every other
// import an empty package: type-checking all of Gio from source takes half a
// minute, and only the type of Document matters here.
type docImporter struct{ src types.ImporterFrom }

func (d docImporter) Import(path string) (*types.Package, error) {
	return d.ImportFrom(path, ".", 0)
}

func (d docImporter) ImportFrom(path, dir string, mode types.ImportMode) (*types.Package, error) {
	if strings.HasSuffix(path, "/editor/document") {
		return d.src.ImportFrom(path, dir, mode)
	}
	p := types.NewPackage(path, filepath.Base(path))
	p.MarkComplete()
	return p, nil
}

// typeCheck type-checks parsed files with the source of the document package.
// Other errors are ignored: the receivers that matter come from that package.
func typeCheck(fset *token.FileSet, files []*ast.File) *types.Info {
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	conf := types.Config{
		Importer:    docImporter{importer.ForCompiler(fset, "source", nil).(types.ImporterFrom)},
		Error:       func(error) {},
		FakeImportC: true,
	}
	conf.Check("pagezero/internal/ui", fset, files, info)
	return info
}

// Every save of an open document goes through saveDoc (its checks, history
// and after-steps). A direct Document.Save elsewhere fails this test unless
// it is listed with a reason; stale entries fail too.
func TestNoSaveOutsideSavePipeline(t *testing.T) {
	allow := map[string]writerAllow{
		"dialogs.go:saveDoc": {1, "the pipeline itself"},
	}
	fset := token.NewFileSet()
	ents, err := os.ReadDir(".")
	must(t, err)
	var files []*ast.File
	for _, e := range ents {
		n := e.Name()
		if strings.HasSuffix(n, ".go") && !strings.HasSuffix(n, "_test.go") {
			f, err := parser.ParseFile(fset, n, nil, 0)
			must(t, err)
			files = append(files, f)
		}
	}
	counts := map[string]int{}
	docSaveCalls(fset, files, typeCheck(fset, files), counts)
	for _, p := range writerProblems(counts, allow) {
		t.Error(strings.Replace(p, "writes files directly: use guardedWrite or list it in TestNoUnguardedWriters",
			"calls Document.Save directly: use saveDoc or list it in TestNoSaveOutsideSavePipeline", 1))
	}
}

func TestNoSaveOutsideSavePipelineCatchesStrayCall(t *testing.T) {
	const src = `package ui
import "pagezero/internal/editor/document"
type openDoc struct{ doc *document.Document }
type F struct{}
func (*F) Save() error { return nil }
func a(od *openDoc) { od.doc.Save() }
func b(doc *document.Document) { doc.Save() }
func c(f *F) { f.Save() }
func d(od *openDoc) { x := od.doc; x.Save() }
func e(od *openDoc) { var y interface{ Save() error } = od.doc; y.Save() }
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", src, 0)
	must(t, err)
	files := []*ast.File{f}
	counts := map[string]int{}
	docSaveCalls(fset, files, typeCheck(fset, files), counts)
	if counts["x.go:a"] != 1 || counts["x.go:b"] != 1 || counts["x.go:c"] != 0 || counts["x.go:d"] != 1 {
		t.Fatalf("counts %v", counts)
	}
}

// Save all of the quit question asks a name for a new file, then quits.
func TestQuitSaveAllAsksNameForUntitled(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	editDoc(t, od, "named ")
	h.s.newUntitled()
	un := h.s.cur
	_, err := un.doc.Buf.Edit(0, 0, []byte("new\n"), buffer.Other)
	must(t, err)
	out := filepath.Join(filepath.Dir(path), "fresh.asm")
	h.s.dlg.saveFile = func(string) (string, error) { return out, nil }
	t.Cleanup(func() { h.s.dlg.saveFile = nil })
	quit := false
	h.s.askUnsaved(func() { quit = true })
	answerModal(h, 0) // Save all
	if quit {
		t.Fatal("quit before the new file had a name")
	}
	h.waitFor("save as", func() bool { return un.doc.Path == out })
	h.waitFor("quit", func() bool { return quit })
	if b, _ := os.ReadFile(out); string(b) != "new\n" {
		t.Fatalf("new file %q", b)
	}
	if b, _ := os.ReadFile(path); string(b) != "named one\n" {
		t.Fatalf("named file %q", b)
	}
}

// Cancel in that Save As stops the quit; the named file is saved already.
func TestQuitSaveAllCancelledSaveAs(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	editDoc(t, od, "named ")
	h.s.newUntitled()
	un := h.s.cur
	_, err := un.doc.Buf.Edit(0, 0, []byte("new\n"), buffer.Other)
	must(t, err)
	var asked atomic.Bool // the dialog goroutine sets it
	h.s.dlg.saveFile = func(string) (string, error) { asked.Store(true); return "", gioexp.ErrUserDecline }
	t.Cleanup(func() { h.s.dlg.saveFile = nil })
	quit := false
	h.s.askUnsaved(func() { quit = true })
	answerModal(h, 0)
	h.waitFor("dialog", func() bool { return asked.Load() && !h.s.dlg.busy })
	if quit || un.doc.Path != "" || !un.doc.Buf.Modified() {
		t.Fatal("cancel did not stop the quit")
	}
	if b, _ := os.ReadFile(path); string(b) != "named one\n" {
		t.Fatalf("named file %q", b)
	}
}

// ":w!" skips the read-only question; the questions about a link out of the
// project and an outside change stay.
func TestVimBangSkipsReadOnlyQuestionOnly(t *testing.T) {
	h, root := saveRig(t)
	p := filepath.Join(root, "src", "irq.asm")
	must(t, os.Chmod(p, 0o444))
	h.s.openPath(p)
	od := h.s.docByPath(p)
	_, err := od.doc.Buf.Edit(0, 0, []byte(";"), buffer.Other)
	must(t, err)
	h.s.vimCommand(h.s.fgroup(), h.s.fgroup().cur(), vim.Command{Name: "write", Bang: true})
	if h.s.modal != nil {
		t.Fatalf("asked: %q", h.s.modal.msg)
	}
	if b, _ := os.ReadFile(p); !strings.HasPrefix(string(b), ";") {
		t.Fatalf("not saved: %q", b)
	}
	// An outside change still asks.
	_, err = od.doc.Buf.Edit(0, 0, []byte(";"), buffer.Other)
	must(t, err)
	must(t, os.Chmod(p, 0o644))
	extOutside(t, p, "theirs\n")
	h.s.vimCommand(h.s.fgroup(), h.s.fgroup().cur(), vim.Command{Name: "write", Bang: true})
	if h.s.modal == nil {
		t.Fatal("outside change not asked")
	}
}
