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
	h.waitFor("opened", func() bool { return s.ws.Project != nil && filepath.Base(s.ws.Project.Root) == "new" })
	if _, err := os.Stat(filepath.Join(dest, "IMPORT.md")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.status, "Imported G") {
		t.Fatalf("status %q", s.status)
	}
	// Not a project file: the status says so, nothing is made.
	bad := filepath.Join(src, "x.s64")
	_ = os.WriteFile(bad, []byte("junk junk junk"), 0o644)
	s.dlg.chooseFile = func() (string, error) { return bad, nil }
	s.dlg.chooseFolder = func() (string, error) { return filepath.Join(t.TempDir(), "n2"), nil }
	s.runCommand(ide.CmdFileImportProject)
	h.waitFor("format", func() bool { return strings.HasPrefix(s.status, "Not a C64 Studio") })
}
