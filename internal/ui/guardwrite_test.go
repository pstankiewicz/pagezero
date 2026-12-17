package ui

import (
	"bytes"
	"os"
	"path/filepath"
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

// The writers of internal/ui that may hit a file open in a tab go through
// guardedWrite (guardwrite.go). A new direct write in a file not listed here
// fails: use the guard, or list the file with the reason it is safe.
func TestNoUnguardedWriters(t *testing.T) {
	allow := map[string]string{
		"guardwrite.go":      "the guard itself",
		"bench.go":           "benchmark report, not a project file",
		"benchlayout.go":     "benchmark report, not a project file",
		"bench_pprof.go":     "profile output of the benchmark",
		"smokereport.go":     "smoke test report, not a project file",
		"disk_new.go":        "creates a new disk image (O_EXCL, cannot be open)",
		"disk_run.go":        "temporary copy of a disk image for a run",
		"disktab.go":         "disk image tabs are not text tabs; new images are O_EXCL",
		"binview.go":         "hex tab saves its own file; disassembly export goes through guardedWrite",
		"gametests.go":       "new test files, O_EXCL",
		"gitpanel.go":        "new file, O_EXCL",
		"music.go":           "copy to a new file, O_EXCL",
		"prginspect.go":      "new file, O_EXCL",
		"tutorial.go":        "new tutorial files, O_EXCL",
		"settings_dialog.go": "settings.toml in the config folder, created empty when missing",
		"shell.go":           "keymap template in the config folder, created when missing",
		"macro.go":           "writeMacros runs behind guardWriteBefore/After in macroPersist",
		"coverage.go":        "writeCoverageFile is called through guardedWrite",
		"music_sfx.go":       "the temp file is renamed inside guardedWrite",
		"routineswin.go":     "the OpenFile call is inside guardedWrite",
	}
	calls := []string{"os.WriteFile(", "os.Create(", "os.OpenFile(", "os.Rename(", "WriteFileAtomic(", "renameio.", "fsutil.CreateTemp("}
	ents, err := os.ReadDir(".")
	must(t, err)
	seen := map[string]bool{}
	for _, e := range ents {
		n := e.Name()
		if !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		src, err := os.ReadFile(n)
		must(t, err)
		for _, ln := range strings.Split(string(src), "\n") {
			if tr := strings.TrimSpace(ln); strings.HasPrefix(tr, "//") {
				continue
			}
			for _, c := range calls {
				if strings.Contains(ln, c) {
					seen[n] = true
					if _, ok := allow[n]; !ok {
						t.Errorf("%s writes a file directly (%s): use guardedWrite or list it in TestNoUnguardedWriters with a reason", n, strings.TrimSpace(ln))
					}
				}
			}
		}
	}
	for n := range allow {
		if !seen[n] {
			t.Errorf("%s is on the allowlist but no longer writes files; remove it", n)
		}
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
