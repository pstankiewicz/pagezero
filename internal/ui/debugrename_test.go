package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/ide"
	"pagezero/internal/project"
)

// stopAt simulates a stop at addr the way a session does: the position comes
// from the address map.
func stopAt(t *testing.T, h *harness, addr uint16) *debugger.Stop {
	t.Helper()
	loc, ok := h.s.buildInfo().LineAt(addr)
	if !ok {
		t.Fatalf("no line at $%04X", addr)
	}
	return &debugger.Stop{PC: addr, File: loc.File, Line: loc.Line, HasLine: true}
}

func TestRenameFollowsStopsOfTheBuild(t *testing.T) {
	h := memProject(t, "en", map[string]string{
		"main.asm":     "start\n\tlda #1\n\tsta $d020\n",
		"lib/util.asm": "util\n\tinx\n\trts\n",
	}, "main.asm")
	root := h.s.ws.Project.Root
	b := debuginfo.NewBuilder(debuginfo.Resolver{Root: root})
	b.AddLine(debuginfo.Line{File: "main.asm", Line: 2, Start: 0xC000, End: 0xC002})
	b.AddLine(debuginfo.Line{File: "lib/util.asm", Line: 2, Start: 0xC100, End: 0xC101})
	h.s.infoOverride = b.Info()

	// File rename.
	from, to := filepath.Join(root, "main.asm"), filepath.Join(root, "start.asm")
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	h.s.renamePath(from, to)
	h.s.showStop(stopAt(t, h, 0xC000))
	if !strings.HasSuffix(h.s.doc.Path, "start.asm") || h.s.execDoc == nil || h.s.execDoc.doc.Path != to {
		t.Fatalf("stop not shown in start.asm: doc %q exec %v status %q", h.s.doc.Path, h.s.execDoc, h.s.status)
	}
	if r := h.s.buildInfo().AddrsOf("start.asm", 2); len(r) != 1 || r[0].Start != 0xC000 {
		t.Fatalf("breakpoint address: %v", r)
	}
	if r := h.s.buildInfo().AddrsOf("main.asm", 2); len(r) != 0 {
		t.Fatalf("old name still resolves: %v", r)
	}

	// Folder rename and its undo.
	lib, code := filepath.Join(root, "lib"), filepath.Join(root, "code")
	if err := os.Rename(lib, code); err != nil {
		t.Fatal(err)
	}
	h.s.renamePath(lib, code)
	h.s.showStop(stopAt(t, h, 0xC100))
	if h.s.execDoc == nil || h.s.execDoc.doc.Path != filepath.Join(code, "util.asm") {
		t.Fatalf("folder rename: exec %v status %q", h.s.execDoc, h.s.status)
	}
	if err := os.Rename(code, lib); err != nil {
		t.Fatal(err)
	}
	h.s.renamePath(code, lib)
	h.s.showStop(stopAt(t, h, 0xC100))
	if h.s.execDoc == nil || h.s.execDoc.doc.Path != filepath.Join(lib, "util.asm") {
		t.Fatalf("undo: exec %v status %q", h.s.execDoc, h.s.status)
	}
}

func TestStopInFileThatIsGoneSaysRebuild(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "start\n\tnop\n"}, "main.asm")
	if h.s.showSource("gone.asm", 1) {
		t.Fatal("shown")
	}
	if !strings.Contains(h.s.status, "gone.asm") || !strings.Contains(h.s.status, "Rebuild to update the debug info") {
		t.Fatalf("status %q", h.s.status)
	}
}

func TestRenameFolderUpdatesVarsOutAndGameTestSnapshot(t *testing.T) {
	h, root := tomlRig(t, tomlMain, map[string]string{
		"src/main.asm":              "nop\n",
		"src/lib/util.asm":          "rts\n",
		"gen/start.vsf":             "x",
		"vars.toml":                 "# vars\nout = \"gen/vars\"\n",
		"tests/play.gametest.toml":  "snapshot = \"gen/start.vsf\"\nframes = 5\n",
		"tests/other.gametest.toml": "snapshot = \"keep/start.vsf\"\n",
	})
	h.renameInTree(root, "gen", "made")
	read := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if got := read("vars.toml"); got != "# vars\nout = \"made/vars\"\n" {
		t.Errorf("vars.toml: %q", got)
	}
	if got := read("tests/play.gametest.toml"); got != "snapshot = \"made/start.vsf\"\nframes = 5\n" {
		t.Errorf("play: %q", got)
	}
	if got := read("tests/other.gametest.toml"); got != "snapshot = \"keep/start.vsf\"\n" {
		t.Errorf("other: %q", got)
	}
}

func TestRenamePathsInIsConfinedToTheProject(t *testing.T) {
	root := writeProject(t, map[string]string{"vars.toml": "out = \"a/v\"\n"})
	for _, rel := range []string{"../vars.toml", "/etc/passwd", "a//b", `a\b`, ""} {
		if _, err := project.RenamePathsIn(root, rel, []string{"out"}, "a", "b"); err == nil {
			t.Errorf("%q accepted", rel)
		}
	}
	if n, err := project.RenamePathsIn(root, "vars.toml", []string{"out"}, "a", "b"); err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
}

func TestRenameSideFilesWithUnsavedTabSaysSo(t *testing.T) {
	h, root := tomlRig(t, tomlMain, map[string]string{
		"src/main.asm":             "nop\n",
		"src/lib/util.asm":         "rts\n",
		"gen/start.vsf":            "x",
		"vars.toml":                "out = \"gen/vars\"\n",
		"tests/play.gametest.toml": "snapshot = \"gen/start.vsf\"\n",
	})
	s := h.s
	s.openPath(filepath.Join(root, "tests", "play.gametest.toml"))
	h.frame()
	s.doc.Buf.Edit(0, 0, []byte("# x\n"), 0)
	h.renameInTree(root, "gen", "made")
	if want := s.tr.TF("side_follow_dirty", map[string]any{"Files": "tests/play.gametest.toml"}); !strings.Contains(s.status, want) {
		t.Fatalf("status %q, want %q", s.status, want)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "tests", "play.gametest.toml")); !strings.Contains(string(data), "gen/start.vsf") {
		t.Fatalf("file changed under the tab: %q", data)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "vars.toml")); !strings.Contains(string(data), "made/vars") {
		t.Fatalf("vars.toml: %q", data)
	}
}

func TestRenameOfTestsFolderAndVarsTomlSaysTheyAreNotUsed(t *testing.T) {
	h, root := tomlRig(t, tomlMain, map[string]string{
		"src/main.asm": "nop\n", "src/lib/util.asm": "rts\n",
		"vars.toml": "out = \"gen/vars\"\n", "tests/play.gametest.toml": "frames = 5\n",
	})
	h.renameInTree(root, "tests", "checks")
	if want := h.s.tr.TF("side_follow_moved", map[string]any{"Name": "tests/"}); h.s.status != want {
		t.Fatalf("status %q, want %q", h.s.status, want)
	}
	h.renameInTree(root, "vars.toml", "v.toml")
	if want := h.s.tr.TF("side_follow_moved", map[string]any{"Name": "vars.toml"}); h.s.status != want {
		t.Fatalf("status %q, want %q", h.s.status, want)
	}
}

// A renamed file with unsaved edits keeps them, and Save writes the new path.
func TestRenamedTabWithUnsavedEditsSavesToNewPath(t *testing.T) {
	h, root := tomlRig(t, tomlMain, map[string]string{"src/main.asm": "nop\n", "src/lib/util.asm": "rts\n"})
	s := h.s
	s.openPath(filepath.Join(root, "src", "lib", "util.asm"))
	h.frame()
	s.doc.Buf.Edit(0, 0, []byte("; edit\n"), 0)
	h.renameInTree(root, "src/lib", "inc")
	newp := filepath.Join(root, "src", "inc", "util.asm")
	if s.doc.Path != newp || !s.doc.Buf.Modified() {
		t.Fatalf("tab path %q modified %v", s.doc.Path, s.doc.Buf.Modified())
	}
	s.runCommand(ide.CmdFileSave)
	data, err := os.ReadFile(newp)
	if err != nil || string(data) != "; edit\nrts\n" {
		t.Fatalf("new file %q %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(root, "src", "lib")); err == nil {
		t.Fatal("save recreated the old folder")
	}
}
