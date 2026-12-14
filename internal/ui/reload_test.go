package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/editor/buffer"
)

// The machine selector follows the one pagezero.toml policy: a clean tab is
// reloaded, a dirty one refuses.
func TestMachineWithOpenTomlTabFollowsTomlPolicy(t *testing.T) {
	h := musicRig(t, nil)
	s := h.s
	tomlPath := filepath.Join(s.ws.Project.Root, "pagezero.toml")
	if !s.openPath(tomlPath) {
		t.Fatal("cannot open pagezero.toml")
	}
	od := s.tomlDoc()
	if od == nil {
		t.Fatal("no tab")
	}
	s.setMachine("c128", "")
	if s.ws.Project.Machine != "c128" {
		t.Fatalf("machine %q, status %q", s.ws.Project.Machine, s.status)
	}
	if got := string(od.doc.Buf.Bytes()); got != strings.ReplaceAll(readStr(t, tomlPath), "\r\n", "\n") || od.doc.Buf.Modified() {
		t.Fatalf("tab not reloaded: %q", got)
	}
	// Dirty: refused, file untouched.
	before := readStr(t, tomlPath)
	if _, err := od.doc.Buf.Edit(0, 0, []byte("# mine\n"), buffer.Other); err != nil {
		t.Fatal(err)
	}
	s.setMachine("plus4", "")
	if s.status != s.tr.T("toml_open_dirty") || readStr(t, tomlPath) != before {
		t.Fatalf("dirty tab: status %q", s.status)
	}
	s.setDriveCodeFile("src/main.asm")
	if s.status != s.tr.T("toml_open_dirty") || readStr(t, tomlPath) != before {
		t.Fatalf("drive code, dirty tab: status %q", s.status)
	}
}

// Replacing a file that is open in a tab: a clean tab shows the new text, a
// tab with unsaved changes refuses and the file stays.
func TestReplaceOverOpenTab(t *testing.T) {
	h := musicRig(t, map[string]string{"build/out.asm": "old\n"})
	s := h.s
	path := filepath.Join(s.ws.Project.Root, "build", "out.asm")
	if !s.openPath(path) {
		t.Fatal("cannot open")
	}
	od := s.docByPath(path)
	write := func(abs string) {
		if err := os.WriteFile(abs, []byte("new\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s.confirmReplace(path, "", write)
	act := modalAct(s, s.tr.T("btn_replace"))
	if act == nil {
		t.Fatal("no Replace button")
	}
	s.modal = nil
	act()
	if string(od.doc.Buf.Bytes()) != "new\n" || od.doc.Buf.Modified() {
		t.Fatalf("tab shows %q", string(od.doc.Buf.Bytes()))
	}
	// Dirty tab: refused.
	if _, err := od.doc.Buf.Edit(0, 0, []byte("mine"), buffer.Other); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("disk\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.confirmReplace(path, "", write)
	act = modalAct(s, s.tr.T("btn_replace"))
	s.modal = nil
	act()
	if readStr(t, path) != "disk\n" || !strings.Contains(s.status, "unsaved") {
		t.Fatalf("file %q, status %q", readStr(t, path), s.status)
	}
}
