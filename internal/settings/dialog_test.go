package settings

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSetToolKeepsTheRestOfTheFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.toml")
	orig := "# mine\n[tools]\njava = \"/old/java\" # keep\nacme = \"/x/acme\"\n\n[ui]\nlanguage = \"pl\"\n"
	if err := os.WriteFile(p, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	win := `C:\Tools\KickAss.jar`
	for id, v := range map[string]string{"java": "/new/java", "kickass_jar": win, "vice": "/v/x64sc", "vice_vic20": `C:\VICE\bin\xvic.exe`, "vice_plus4": "/v/xplus4", "vice_c128": `D:\x128.exe`, "exomizer": "/e/exomizer", "sidreloc": ""} {
		if err := SetTool(p, id, v); err != nil {
			t.Fatal(id, err)
		}
	}
	if err := SetEmulatorVideo(p, "ntsc"); err != nil {
		t.Fatal(err)
	}
	if err := SetEmulatorWarp(p, true); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "# mine") || !strings.Contains(string(b), `acme = "/x/acme"`) || !strings.Contains(string(b), `language = "pl"`) {
		t.Errorf("file changed beyond the keys:\n%s", b)
	}
	s, unknown, err := Load(p)
	if err != nil || len(unknown) != 0 {
		t.Fatalf("%v %v\n%s", err, unknown, b)
	}
	if s.Tool("vice_vic20") != `C:\VICE\bin\xvic.exe` || s.Vice["vic20"] != s.Tool("vice_vic20") || s.Vice["c64"] != "/v/x64sc" ||
		s.Vice["plus4"] != "/v/xplus4" || s.Vice["c128"] != `D:\x128.exe` || s.Tool("vice_c128") != s.Vice["c128"] {
		t.Errorf("vice: %+v", s.Vice)
	}
	if s.Tool("java") != "/new/java" || s.Tool("kickass_jar") != win || s.Tool("vice") != "/v/x64sc" || s.Tool("exomizer") != "/e/exomizer" || s.Tool("acme") != "/x/acme" {
		t.Errorf("%+v", s)
	}
	if s.Emulator.Video != "ntsc" || !s.Emulator.WarpUntilStart {
		t.Errorf("%+v", s.Emulator)
	}
}

func TestSetToolRefusesBadInput(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.toml")
	if SetTool(p, "bogus", "x") == nil || SetTool(p, "java", "a\nb") == nil || SetEmulatorVideo(p, "secam") == nil {
		t.Error("accepted bad input")
	}
	if _, err := os.Stat(p); err == nil {
		t.Error("a file was written")
	}
}

func TestDetectUsesTheSearch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses an executable bit")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "mos-c64-clang")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	restore := SetExtraDirs(func() []string { return nil })
	defer restore()
	got, err := Detect("llvm_mos")
	if err != nil || got != exe {
		t.Errorf("%q %v", got, err)
	}
	if _, err := Detect("acme"); err == nil {
		t.Error("found a program that is not there")
	}
	if _, err := Detect("nope"); err == nil {
		t.Error("unknown tool")
	}
	for _, k := range ToolKeys {
		_ = (Settings{}).Tool(k.ID) // every key is known to Tool
	}
}

// The dialog's exomizer row and the build's packer lookup are one key.
func TestExomizerKeyIsTheBuildsKey(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses an executable bit")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "myexo")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "settings.toml")
	if err := SetTool(p, "exomizer", exe); err != nil {
		t.Fatal(err)
	}
	s, _, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Resolve(s.Tools.Exomizer, "exomizer") // what internal/build/pack.go does
	if err != nil || got != exe {
		t.Errorf("%q %v", got, err)
	}
}

func TestSetEmulatorBools(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.toml")
	if err := os.WriteFile(p, []byte("# mine\n[emulator]\nvideo = \"ntsc\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, f := range []func(string, bool) error{SetEmulatorConfirmOnExit, SetEmulatorReuse, SetEmulatorRememberWindow} {
		if err := f(p, false); err != nil {
			t.Fatal(err)
		}
	}
	if err := SetEmulatorConfirmOnExit(p, true); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	s, _, err := Load(p)
	if err != nil {
		t.Fatalf("%v\n%s", err, b)
	}
	if !s.Emulator.ConfirmOnExit || s.Emulator.Reuse || s.Emulator.RememberWindow || s.Emulator.Video != "ntsc" || !strings.Contains(string(b), "# mine") {
		t.Errorf("%+v\n%s", s.Emulator, b)
	}
}
