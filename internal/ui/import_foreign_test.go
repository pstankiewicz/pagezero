package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/ide"
)

const importCBM = "<?xml version=\"1.0\"?>\n<!-- Project Target : C64 -->\n<Project><Executable>g.prg</Executable>" +
	"<BuildList><FileName>a.asm</FileName></BuildList><SourceFiles>" +
	"<SourceFile><Name>a.asm</Name><FileType>2</FileType><IncludeInBuild>True</IncludeInBuild></SourceFile>" +
	"</SourceFiles></Project>"

func TestImportForeignProjectCommand(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "a.asm"), []byte("nop\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(src, "G.cbmprj")
	if err := os.WriteFile(file, []byte(importCBM), 0o644); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "new")
	s.dlg.chooseFile = func() (string, error) { return file, nil }
	s.dlg.chooseFolder = func() (string, error) { return dest, nil }
	s.runCommand(ide.CmdFileImportProject)
	h.waitFor("the destination question", func() bool { return s.modal != nil && len(s.modal.btns) == 3 })
	s.answerModal(1) // Choose folder...
	h.waitFor("opened", func() bool { return s.ws.Project != nil && filepath.Base(s.ws.Project.Root) == "new" })
	if _, err := os.Stat(filepath.Join(dest, "IMPORT.md")); err != nil {
		t.Fatal(err)
	}
	// Not a project file: the status says so, nothing is made.
	bad := filepath.Join(src, "x.s64")
	_ = os.WriteFile(bad, []byte("junk junk junk"), 0o644)
	s.dlg.chooseFile = func() (string, error) { return bad, nil }
	s.dlg.chooseFolder = func() (string, error) { return filepath.Join(t.TempDir(), "n2"), nil }
	s.runCommand(ide.CmdFileImportProject)
	h.waitFor("the destination question", func() bool { return s.modal != nil })
	s.answerModal(1)
	h.waitFor("format", func() bool { return strings.HasPrefix(s.status, "Not a C64 Studio") })
}

func TestImportForeignSuggestedDestAndReport(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	root := t.TempDir()
	src := filepath.Join(root, "orig")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.asm"), []byte("nop\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(src, "G.cbmprj")
	if err := os.WriteFile(file, []byte(importCBM), 0o644); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "G-pagezero")
	if got := suggestForeignDest(file); got != want {
		t.Fatalf("suggestion %q, want %q", got, want)
	}
	// A taken name moves on to -2.
	if err := os.MkdirAll(want, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := suggestForeignDest(file); got != want+"-2" {
		t.Fatalf("taken: %q", got)
	}
	_ = os.Remove(want)
	s.dlg.chooseFile = func() (string, error) { return file, nil }
	s.dlg.chooseFolder = func() (string, error) { t.Error("the folder dialog was used"); return "", nil }
	s.runCommand(ide.CmdFileImportProject)
	h.waitFor("the question", func() bool { return s.modal != nil && len(s.modal.btns) == 3 })
	if !strings.Contains(s.modal.msg, want) {
		t.Errorf("message %q", s.modal.msg)
	}
	s.answerModal(0) // Import here: Enter on the default
	h.waitFor("opened", func() bool { return s.ws.Project != nil && s.ws.Project.Root == want })
	h.waitFor("the report toast", func() bool { return s.toastByKey("import-report") != nil })
	t1 := s.toastByKey("import-report")
	if len(t1.acts) != 1 || t1.acts[0].label != "Open report" {
		t.Fatalf("actions %+v", t1.acts)
	}
	t1.acts[0].act()
	if s.cur == nil || filepath.Base(s.cur.doc.Path) != "IMPORT.md" {
		t.Fatalf("report not opened: %v", s.cur)
	}
}

func TestFileMenuImportSubmenu(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	var file []menuItem
	for _, top := range s.menu.tops {
		if top.title == s.tr.T("menu_file") {
			file = top.items()
		}
	}
	var sub []menuItem
	for _, it := range file {
		if it.cmd == ide.CmdFilePrgToProject || it.cmd == ide.CmdFileImportProject || it.cmd == ide.CmdProjectImport {
			t.Errorf("%q is still at the top level of File", it.cmd)
		}
		if it.label == s.tr.T("menu_import") && it.sub != nil {
			sub = it.sub()
		}
	}
	got := map[ide.Command]bool{}
	for _, it := range sub {
		got[it.cmd] = true
	}
	for _, c := range []ide.Command{ide.CmdProjectImport, ide.CmdFileImportProject, ide.CmdFilePrgToProject} {
		if !got[c] {
			t.Errorf("File > Import lacks %q", c)
		}
	}
}
