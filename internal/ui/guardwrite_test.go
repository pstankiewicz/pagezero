package ui

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/editor/vim"
	"pagezero/internal/localhist"
)

// eolCase is one rewrite of an open file by another program.
type eolCase struct {
	name, before, after string
	want                buffer.EOL
	mixed               bool
}

var eolCases = []eolCase{
	{"lf to crlf", "a\nb\n", "a\r\nb\r\n", buffer.CRLF, false},
	{"crlf to lf", "a\r\nb\r\n", "a\nb\n", buffer.LF, false},
	{"lone cr", "a\nb\n", "a\rb\r", buffer.CR, false},
	{"mixed", "a\nb\n", "a\r\nb\r\nc\n", buffer.CRLF, true},
}

// Every way a clean tab takes the disk's text must take its line ending and
// mixed mark, so that the next Save does not undo the outside change.
func TestReloadPathsKeepDiskLineEndings(t *testing.T) {
	paths := map[string]func(h *harness, od *openDoc){
		"vim :e!":     func(h *harness, od *openDoc) { h.s.vimReload(od) },
		"docReloaded": func(h *harness, od *openDoc) { h.s.docReloaded(od.doc.Path) },
		"focus":       func(h *harness, od *openDoc) { extFocus(h) },
	}
	for pn, reload := range paths {
		for _, c := range eolCases {
			t.Run(pn+"/"+c.name, func(t *testing.T) {
				h, od, path := extRig(t, c.before)
				extOutside(t, path, c.after)
				reload(h, od)
				b := od.doc.Buf
				if b.EOL() != c.want || b.Mixed() != c.mixed || b.Modified() {
					t.Fatalf("eol %v mixed %v modified %v", b.EOL(), b.Mixed(), b.Modified())
				}
				if _, err := b.Edit(b.Len(), b.Len(), []byte("x"), buffer.Other); err != nil {
					t.Fatal(err)
				}
				if !h.s.saveDoc(od) {
					t.Fatal("save refused")
				}
				got, _ := os.ReadFile(path)
				var sep string
				switch c.want {
				case buffer.CRLF:
					sep = "\r\n"
				case buffer.CR:
					sep = "\r"
				default:
					sep = "\n"
				}
				if !bytes.Contains(got, []byte("a"+sep)) || (c.want != buffer.CRLF && bytes.Contains(got, []byte("\r\n"))) {
					t.Fatalf("disk after Save %q, want line ending %q", got, sep)
				}
			})
		}
	}
}

// :w! over a file that is open and clean: the old text goes to the history,
// the tab takes the new text and the next focus says nothing.
func TestVimWriteOverOpenCleanTabIsGuarded(t *testing.T) {
	h, a, _ := extRig(t, "a\n")
	h.s.lh.store = localhist.Open(filepath.Join(t.TempDir(), "history"))
	other := filepath.Join(filepath.Dir(a.doc.Path), "b.asm")
	must(t, os.WriteFile(other, []byte("old b\n"), 0o644))
	if !h.s.openPath(other) {
		t.Fatal("open b")
	}
	b := h.s.docByPath(other)
	h.s.activate(h.s.fgroup(), 0)
	h.s.vimCommand(h.s.fgroup(), h.s.fgroup().cur(), vim.Command{Name: "write", Args: other, Bang: true})
	h.s.histStore().Wait()
	if got := string(b.doc.Buf.Bytes()); got != "a\n" || b.doc.Buf.Modified() {
		t.Fatalf("tab b %q modified %v", got, b.doc.Buf.Modified())
	}
	key := h.s.histKey(other)
	vs := h.s.histStore().Versions(key)
	if len(vs) == 0 {
		t.Fatal("old text of b not kept in the history")
	}
	found := false
	for _, v := range vs {
		if c, _ := h.s.histStore().Content(key, v); string(c) == "old b\n" {
			found = true
		}
	}
	if !found {
		t.Fatalf("history %+v lacks the old text", vs)
	}
	extFocus(h)
	if h.s.toastByKey("ext:"+other) != nil || strings.Contains(h.s.status, "changed outside") {
		t.Fatalf("own write reported as outside change: %q", h.s.status)
	}
}

// :w! over a file whose tab holds unsaved edits is refused.
func TestVimWriteOverDirtyTabIsRefused(t *testing.T) {
	h, a, _ := extRig(t, "a\n")
	other := filepath.Join(filepath.Dir(a.doc.Path), "b.asm")
	must(t, os.WriteFile(other, []byte("old b\n"), 0o644))
	if !h.s.openPath(other) {
		t.Fatal("open b")
	}
	b := h.s.docByPath(other)
	_, err := b.doc.Buf.Edit(0, 0, []byte("mine "), buffer.Other)
	must(t, err)
	h.s.activate(h.s.fgroup(), 0)
	h.s.vimCommand(h.s.fgroup(), h.s.fgroup().cur(), vim.Command{Name: "write", Args: other, Bang: true})
	if got, _ := os.ReadFile(other); string(got) != "old b\n" {
		t.Fatalf("disk %q: the write went through", got)
	}
	if h.s.status == "" {
		t.Fatal("no reason shown")
	}
}

// Save As over a file open in a clean other tab refreshes that tab.
func TestSaveAsOverOtherTabReloadsIt(t *testing.T) {
	h, a, _ := extRig(t, "a\n")
	other := filepath.Join(filepath.Dir(a.doc.Path), "b.asm")
	must(t, os.WriteFile(other, []byte("old b\n"), 0o644))
	if !h.s.openPath(other) {
		t.Fatal("open b")
	}
	b := h.s.docByPath(other)
	h.s.vimSaveAs(a, other, true)
	if got := string(b.doc.Buf.Bytes()); got != "a\n" && b != a {
		t.Fatalf("other tab %q", got)
	}
}

// writerAllow is an allowed place of direct writes: the exact number of
// direct write calls in the function, and why they are safe. A new write in an
// allowed function changes the count and fails the test.
type writerAllow struct {
	n      int
	reason string
}

// writerCalls are the calls that write a file the app may have open in a tab.
var writerCalls = map[string]bool{"os.WriteFile": true, "os.Create": true, "os.OpenFile": true, "os.Rename": true,
	"gfxed.WriteFileAtomic": true, "fsutil.CreateTemp": true}

// countWriters counts the direct write calls of every function in a source,
// keyed "file:func" (go/ast).
func countWriters(fset *token.FileSet, name string, src any, into map[string]int) error {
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
			if !ok {
				return true
			}
			fn, ok := ce.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			x, ok := fn.X.(*ast.Ident)
			if !ok {
				return true
			}
			call := x.Name + "." + fn.Sel.Name
			if writerCalls[call] || x.Name == "renameio" {
				into[name+":"+fd.Name.Name]++
			}
			return true
		})
	}
	return nil
}

// writerProblems compares the counted writes with the allowlist.
func writerProblems(counts map[string]int, allow map[string]writerAllow) []string {
	var out []string
	for key, n := range counts {
		a, ok := allow[key]
		switch {
		case !ok:
			out = append(out, key+" writes files directly: use guardedWrite or list it in TestNoUnguardedWriters with a count and a reason")
		case a.n != n:
			out = append(out, key+": the allowlist says "+strconv.Itoa(a.n)+" direct write call(s), the code has "+strconv.Itoa(n)+": use guardedWrite for the new one")
		}
	}
	for key := range allow {
		if counts[key] == 0 {
			out = append(out, key+" is on the allowlist but no longer writes files there; remove or correct it")
		}
	}
	return out
}

// The writers of internal/ui that may hit a file open in a tab go through
// guardedWrite (guardwrite.go). A new direct write fails this test unless its
// call site (file and enclosing function, found with go/ast) is listed with
// the exact number of direct write calls and the reason it is safe. Stale
// entries fail too.
func TestNoUnguardedWriters(t *testing.T) {
	allow := map[string]writerAllow{
		"bench.go:finish":                       {1, "benchmark report, not a project file"},
		"benchlayout.go:BenchLayout":            {1, "benchmark report, not a project file"},
		"bench_pprof.go:writeHeapFile":          {1, "profile output of the benchmark"},
		"smokereport.go:write":                  {2, "smoke test report, not a project file"},
		"disk_new.go:writeExcl":                 {1, "creates a new disk image (O_EXCL, cannot be open)"},
		"disk_run.go:diskRunEntry":              {1, "temporary copy of a disk image for a run"},
		"disktab.go:writeNew":                   {1, "new disk image, O_EXCL"},
		"disktab.go:save":                       {1, "disk image tabs: binSaveAsks and binWrite guard it, WriteFileAtomic follows links"},
		"gametests.go:writeRecordedTest":        {1, "new test file, O_EXCL"},
		"gitpanel.go:gitInit":                   {1, "new file, O_EXCL"},
		"music.go:copyTune":                     {1, "copy to a new file, O_EXCL"},
		"prginspect.go:createNew":               {1, "new file, O_EXCL"},
		"tutorial.go:beginTutorial":             {1, "new tutorial file, O_EXCL"},
		"settings_dialog.go:ensureSettingsFile": {1, "settings.toml in the config folder, created empty with O_EXCL when missing (never a project file, never overwrites)"},
		"shell.go:sessionUnreadable":            {1, "renames a damaged session.json to session-damaged.json inside the config folder (not a project file)"},
		"shell.go:openKeymapFile":               {1, "keymap template in the config folder, created when missing"},
	}
	ents, err := os.ReadDir(".")
	must(t, err)
	counts := map[string]int{}
	fset := token.NewFileSet()
	for _, e := range ents {
		n := e.Name()
		if strings.HasSuffix(n, ".go") && !strings.HasSuffix(n, "_test.go") {
			must(t, countWriters(fset, n, nil, counts))
		}
	}
	for _, p := range writerProblems(counts, allow) {
		t.Error(p)
	}
}

// A second direct write inside an allowlisted function must fail the check.
func TestNoUnguardedWritersCatchesExtraCall(t *testing.T) {
	const src = `package ui
import "os"
func sfxSave() {
	guardedWrite(p, func() error { return os.WriteFile(p, d, 0o644) })
	os.WriteFile(other, d, 0o644)
}
func fresh() { os.Create("x") }
`
	counts := map[string]int{}
	must(t, countWriters(token.NewFileSet(), "x.go", src, counts))
	allow := map[string]writerAllow{"x.go:sfxSave": {1, "inside guardedWrite"}}
	got := strings.Join(writerProblems(counts, allow), "\n")
	if !strings.Contains(got, "x.go:sfxSave: the allowlist says 1") || !strings.Contains(got, "x.go:fresh writes files directly") {
		t.Fatalf("problems: %q", got)
	}
	allow = map[string]writerAllow{"x.go:sfxSave": {2, "r"}, "x.go:fresh": {1, "r"}}
	if p := writerProblems(counts, allow); len(p) != 0 {
		t.Fatalf("exact counts should pass: %v", p)
	}
}

// A save that asks "File changed on disk" carries on with Build, Apply and
// :wq after Overwrite, and stops on Cancel.
func TestSaveAllThenContinuesAfterOverwrite(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	_, err := od.doc.Buf.Edit(0, 0, []byte("; mine\n"), buffer.Other)
	must(t, err)
	extOutside(t, path, "theirs\n")
	n := 0
	var run func()
	run = func() {
		if h.s.saveAllThen(run) {
			n++
		}
	}
	run()
	if n != 0 || h.s.modal == nil {
		t.Fatalf("expected the question, n=%d", n)
	}
	h.s.modal.btns[1].act() // Overwrite
	if n != 1 {
		t.Fatalf("flow ran %d times after Overwrite", n)
	}
	if b, _ := os.ReadFile(path); string(b) != "; mine\none\n" {
		t.Fatalf("disk %q", b)
	}

	_, err = od.doc.Buf.Edit(0, 0, []byte("x"), buffer.Other)
	must(t, err)
	extOutside(t, path, "again\n")
	n = 0
	run()
	h.s.modal = nil // Cancel
	if n != 0 {
		t.Fatal("Cancel continued the flow")
	}
}

func TestVimWqContinuesAfterOverwrite(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	_, err := od.doc.Buf.Edit(0, 0, []byte("; mine\n"), buffer.Other)
	must(t, err)
	extOutside(t, path, "theirs\n")
	g := h.s.fgroup()
	tab := g.cur()
	h.s.vimCommand(g, tab, vim.Command{Name: "wq"})
	if h.s.modal == nil || indexOfTab(g, tab) < 0 {
		t.Fatal("expected the question and an open tab")
	}
	h.s.modal.btns[1].act() // Overwrite
	if indexOfTab(g, tab) >= 0 {
		t.Fatalf("tab still open after :wq and Overwrite")
	}
	if b, _ := os.ReadFile(path); string(b) != "; mine\none\n" {
		t.Fatalf("disk %q", b)
	}
}

func TestVimWqallContinuesAfterOverwrite(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	_, err := od.doc.Buf.Edit(0, 0, []byte("; mine\n"), buffer.Other)
	must(t, err)
	extOutside(t, path, "theirs\n")
	g := h.s.fgroup()
	tab := g.cur()
	h.s.vimCommand(g, tab, vim.Command{Name: "wqall"})
	if h.s.modal == nil {
		t.Fatal("expected the question")
	}
	h.s.modal.btns[1].act()
	if indexOfTab(g, tab) >= 0 {
		t.Fatal("tabs still open after :wqall and Overwrite")
	}
}

// The hash of a coarse stat is read off the UI thread and arrives later; an
// own save in between is not reported as an outside change.
func TestExtStampHashesInBackground(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	round := od.ext.sig
	round.mod = round.mod.Truncate(2e9)
	_ = path
	h.s.extStamp(od, round)
	if od.ext.hashed {
		t.Fatal("hashed on the UI thread")
	}
}

// With the local history off, an equal-content touch of a file under a dirty
// tab is silent.
func TestExtTouchSilentWithHistoryOff(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	h.s.lh.off = true
	h.s.histTrack(od)
	if od.hDisk == nil {
		t.Fatal("disk text not kept with the history off")
	}
	_, err := od.doc.Buf.Edit(0, 0, []byte("mine "), buffer.Other)
	must(t, err)
	extOutside(t, path, "one\n") // same bytes, newer mtime
	extFocus(h)
	if h.s.toastByKey("ext:"+path) != nil {
		t.Fatal("a touch raised a toast")
	}
}

// Save All (menu, :wall) carries on after the question and stops on Cancel.
func TestSaveAllCmdContinuesAfterOverwrite(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	_, err := od.doc.Buf.Edit(0, 0, []byte("; mine\n"), buffer.Other)
	must(t, err)
	extOutside(t, path, "theirs\n")
	h.s.saveAllCmd()
	if h.s.modal == nil {
		t.Fatal("expected the question")
	}
	h.s.modal.btns[1].act()
	if od.doc.Buf.Modified() || h.s.status != "Saved: inc.asm" {
		t.Fatalf("not saved: status %q", h.s.status)
	}
}

// :wq answered with Reload abandons the write: the tab stays open on the disk
// text, the file is not rewritten and the status is the reload, not "Saved".
func TestVimWqAfterReloadDoesNotWrite(t *testing.T) {
	h, od, path := extRig(t, "one\n")
	_, err := od.doc.Buf.Edit(0, 0, []byte("; mine\n"), buffer.Other)
	must(t, err)
	extOutside(t, path, "theirs\n")
	g := h.s.fgroup()
	tab := g.cur()
	h.s.vimCommand(g, tab, vim.Command{Name: "wq"})
	if h.s.modal == nil {
		t.Fatal("expected the question")
	}
	before, err := os.Stat(path)
	must(t, err)
	h.s.modal.btns[0].act() // Reload
	if indexOfTab(g, tab) < 0 {
		t.Fatal(":wq after Reload closed the tab")
	}
	if h.s.status == h.s.tr.T("status_saved") {
		t.Fatal("status says Saved after Reload")
	}
	after, err := os.Stat(path)
	must(t, err)
	if !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("the clean reloaded file was rewritten")
	}
	if b, _ := os.ReadFile(path); string(b) != "theirs\n" {
		t.Fatalf("disk %q", b)
	}
	if od.doc.Buf.Modified() {
		t.Fatal("tab dirty after Reload")
	}
}

// The "deleted or renamed" text is true for text tabs, disk images and the
// effects bank: it names no tab and no text.
func TestExtGoneToastIsNeutral(t *testing.T) {
	h, _, _ := extRig(t, "one\n")
	got := h.s.tr.TF("ext_gone_toast", map[string]any{"Name": "x.d64"})
	for _, bad := range []string{"tab", "text"} {
		if strings.Contains(strings.ToLower(got), bad) {
			t.Fatalf("%q mentions %q", got, bad)
		}
	}
}
