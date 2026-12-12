package ui

import (
	"io"
	"os"
	"pagezero/internal/theme"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gioui.org/io/transfer"

	"pagezero/internal/ide"
	"pagezero/internal/portable"
	"pagezero/internal/pzpack"
	"pagezero/internal/settings"
)

func packRig(t *testing.T, files map[string]string) *harness {
	t.Helper()
	root := writeProject(t, files)
	cfg := &ide.UserConfig{Dir: t.TempDir()}
	h := newHarnessOpts(t, Options{Config: cfg, Path: filepath.Join(root, "src", "main.asm")})
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	return h
}

func TestPortabilityCheckShowsProblemsAndQuickFix(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "* = $0810\n!source \"/Users/bob/dev/x/src/inc.asm\"\n", "src/inc.asm": "rts\n"})
	s := h.s
	root := s.ws.Project.Root
	// Point the include at this very folder's base name, so a fix exists.
	if err := os.WriteFile(filepath.Join(root, "src", "main.asm"), []byte("* = $0810\n!source \"/Users/bob/dev/"+filepath.Base(root)+"/src/inc.asm\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.runCommand(ide.CmdProjectPortability)
	h.waitFor("check", func() bool { return len(s.pk.issues) > 0 })
	if s.probs.Len() == 0 || !s.panel.visible {
		t.Fatalf("no problems shown: %d", s.probs.Len())
	}
	var sel int = -1
	for i := 0; i < s.probs.Len(); i++ {
		if p := s.probs.At(i); p.File == "src/main.asm" {
			sel = i
		}
	}
	if sel < 0 {
		t.Fatalf("%+v", s.pk.issues)
	}
	s.probs.Select(sel)
	if msg := s.problemMessage(s.probs.At(sel)); !strings.Contains(msg, "home folder") {
		t.Errorf("message %q", msg)
	}
	s.portFixSelected()
	h.waitFor("recheck", func() bool {
		for _, it := range s.pk.issues {
			if it.File == "src/main.asm" {
				return false
			}
		}
		return strings.Contains(s.status, "Fixed")
	})
	b, _ := os.ReadFile(filepath.Join(root, "src", "main.asm"))
	if !strings.Contains(string(b), `!source "inc.asm"`) {
		t.Errorf("file: %q", b)
	}
}

func TestExportAndImportCommands(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "* = $0810\n rts\n", "data/a.bin": "abc"})
	s := h.s
	out := filepath.Join(t.TempDir(), "demo.pzproj")
	s.dlg.saveFile = func(string) (string, error) { return out, nil }
	s.runCommand(ide.CmdProjectExport)
	h.waitFor("export", func() bool { return strings.HasPrefix(s.status, "Exported") })
	if _, err := os.Stat(out); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "unpacked")
	s.dlg.chooseFile = func() (string, error) { return out, nil }
	s.dlg.chooseFolder = func() (string, error) { return dest, nil }
	s.runCommand(ide.CmdProjectImport)
	h.waitFor("import", func() bool {
		return strings.HasPrefix(s.status, "Imported") || strings.HasPrefix(s.status, "Import failed")
	})
	if !strings.HasPrefix(s.status, "Imported") {
		t.Fatal(s.status)
	}
	if b, err := os.ReadFile(filepath.Join(dest, "data", "a.bin")); err != nil || string(b) != "abc" {
		t.Errorf("%v %q", err, b)
	}
	h.waitFor("opened", func() bool { return s.ws.Project != nil && filepath.Base(s.ws.Project.Root) == "unpacked" })
	// Into a folder that is not empty: refused.
	s.runCommand(ide.CmdProjectImport)
	h.waitFor("refused", func() bool { return strings.Contains(s.status, "empty folder") })
}

func TestExportWithErrorsAsksFirst(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n", "con.txt": "x"})
	s := h.s
	out := filepath.Join(t.TempDir(), "x.pzproj")
	asked := false
	s.dlg.saveFile = func(string) (string, error) { asked = true; return out, nil }
	s.runCommand(ide.CmdProjectExport)
	h.waitFor("modal", func() bool { return s.modal != nil })
	if asked {
		t.Fatal("saved before the question was answered")
	}
	s.answerModal(1) // cancel
	h.frame()
	if _, err := os.Stat(out); err == nil {
		t.Error("exported after cancel")
	}
}

func TestSettingsDialogDetectAndSave(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses an executable bit")
	}
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	bin := t.TempDir()
	exe := filepath.Join(bin, "acme")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	defer settings.SetExtraDirs(func() []string { return nil })()
	s.runCommand(ide.CmdSettingsOpen)
	h.frame()
	if !s.setd.open {
		t.Fatal("not open")
	}
	find := func(id string) int {
		for i, r := range s.setd.rows {
			if r.id == id {
				return i
			}
		}
		t.Fatal(id)
		return -1
	}
	s.settingsDetect(find("acme"))
	if got := s.userSettings().Tools.Acme; got != exe {
		t.Fatalf("detected %q, note %q", got, s.setd.note)
	}
	s.settingsDetect(find("dasm"))
	if !strings.Contains(s.setd.note, "not found") {
		t.Errorf("note %q", s.setd.note)
	}
	s.settingsSelect(find("java"))
	s.setd.ed.SetText("/opt/java/bin/java")
	s.settingsSave()
	if got := s.userSettings().Tools.Java; got != "/opt/java/bin/java" {
		t.Errorf("java %q", got)
	}
	s.settingsToggle(3) // video (after language, theme and Reduce motion)
	if !s.userSettings().Emulator.NTSC() {
		t.Error("video not switched")
	}
	t.Cleanup(func() { theme.Use(nil) })
	s.settingsToggle(1) // theme: from "follow the system" to the first
	s.settingsToggle(1) // and the next one
	if got := s.userSettings().UI.Theme; got != "pagezero-light" || tok().ID != got {
		t.Errorf("theme %q, active %q", got, tok().ID)
	}
	s.settingsToggle(0) // language
	if !s.isPolish() {
		t.Error("language not switched")
	}
	h.frame()
	s.closeSettings()
}

func TestDroppedSIDIsAdded(t *testing.T) {
	h := packRig(t, map[string]string{"pagezero.toml": musicToml, "src/main.asm": "rts\n"})
	s := h.s
	ext := filepath.Join(t.TempDir(), "Tune.sid")
	if err := os.WriteFile(ext, tunePSID(0x2000, 0x100), 0o644); err != nil {
		t.Fatal(err)
	}
	uri := "file://" + filepath.ToSlash(ext)
	if runtime.GOOS == "windows" {
		uri = "file:///" + filepath.ToSlash(ext)
	}
	list := "# a comment\r\n" + uri + "\r\nfile://otherhost/x.sid\r\nhttp://x/y.sid\r\n" + "file:///tmp/readme.txt\r\n"
	s.handleDrop(transfer.DataEvent{Type: dropMime, Open: func() io.ReadCloser { return io.NopCloser(strings.NewReader(list)) }})
	h.frame()
	if len(s.ws.Project.Music) != 1 || !s.mus.visible {
		t.Fatalf("music %+v note %q status %q", s.ws.Project.Music, s.mus.note, s.status)
	}
}

func TestParseURIList(t *testing.T) {
	got := parseURIList("# c\nfile:///a/b%20c.sid\nfile://localhost/x.sid\nfile://evil/x.sid\nftp://x/y\n\n")
	if len(got) != 2 || got[0] != "/a/b c.sid" {
		t.Errorf("%q", got)
	}
	if p, ok := fileURIPath("file:///C:/Music/a.sid", "windows"); !ok || p != `C:\Music\a.sid` {
		t.Errorf("windows: %q %v", p, ok)
	}
	var many strings.Builder
	for i := 0; i < 200; i++ {
		many.WriteString("file:///a.sid\n")
	}
	if len(parseURIList(many.String())) != maxDropFiles {
		t.Error("count not capped")
	}
	if _, ok := fileURIPath("file:///a%00b", "linux"); ok {
		t.Error("NUL accepted")
	}
}

var _ = portable.Error
var _ = pzpack.Ext
