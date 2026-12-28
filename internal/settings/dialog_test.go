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

func TestSetEmulatorRunTargetAndROMs(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.toml")
	if err := os.WriteFile(p, []byte("# mine\r\n[emulator]\r\nvideo = \"pal\"\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SetEmulatorRunTarget(p, RunTargetBuiltin); err != nil {
		t.Fatal(err)
	}
	if err := SetEmulatorROM(p, "kernal_rom", `C:\roms\kernal "901227-03".bin`); err != nil {
		t.Fatal(err)
	}
	if err := SetEmulatorROM(p, "char_rom", "/r/chargen"); err != nil {
		t.Fatal(err)
	}
	if SetEmulatorRunTarget(p, "x64") == nil || SetEmulatorROM(p, "video", "x") == nil || SetEmulatorROM(p, "basic_rom", "a\nb") == nil {
		t.Fatal("a bad value was written")
	}
	s, _, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	e := s.Emulator
	if !e.RunBuiltin() || e.KernalROM != `C:\roms\kernal "901227-03".bin` || e.CharROM != "/r/chargen" || e.BasicROM != "" || e.Video != "pal" {
		t.Fatalf("%+v", e)
	}
	if err := SetEmulatorROM(p, "kernal_rom", ""); err != nil {
		t.Fatal(err)
	}
	if s, _, _ = Load(p); s.Emulator.KernalROM != "" {
		t.Fatalf("not cleared: %+v", s.Emulator)
	}
	bad := Default()
	bad.Emulator.RunTarget = "both"
	if bad.Validate() == nil {
		t.Fatal("run_target both accepted")
	}
	if Default().Emulator.RunBuiltin() {
		t.Fatal("the built-in emulator is the default run target")
	}
}

func TestSetEmulatorSIDModel(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.toml")
	if err := os.WriteFile(p, []byte("# mine\n[emulator]\nvideo = \"pal\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if Default().Emulator.SID8580() {
		t.Fatal("the 8580 is not the default")
	}
	if err := SetEmulatorSIDModel(p, SID8580); err != nil {
		t.Fatal(err)
	}
	s, _, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Emulator.SID8580() || s.Emulator.Video != "pal" {
		t.Fatalf("%+v", s.Emulator)
	}
	if err := SetEmulatorSIDModel(p, SID6581); err != nil {
		t.Fatal(err)
	}
	if s, _, _ = Load(p); s.Emulator.SID8580() || s.Emulator.SIDModel != SID6581 {
		t.Fatalf("%+v", s.Emulator)
	}
	if SetEmulatorSIDModel(p, "6582") == nil {
		t.Fatal("a bad model was written")
	}
	bad := Default()
	bad.Emulator.SIDModel = "8581"
	if bad.Validate() == nil {
		t.Fatal("sid_model 8581 accepted")
	}
}

func TestSetEmulatorKeyboard(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.toml")
	if err := os.WriteFile(p, []byte("[emulator]\nvideo = \"pal\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if Default().Emulator.SymbolicKeys() {
		t.Fatal("symbolic by default")
	}
	if err := SetEmulatorKeyboard(p, KeyboardSymbolic); err != nil {
		t.Fatal(err)
	}
	if SetEmulatorKeyboard(p, "qwerty") == nil {
		t.Fatal("a bad value was written")
	}
	s, _, err := Load(p)
	if err != nil || !s.Emulator.SymbolicKeys() || s.Emulator.Video != "pal" {
		t.Fatalf("%+v %v", s.Emulator, err)
	}
	bad := Default()
	bad.Emulator.Keyboard = "x"
	if bad.Validate() == nil {
		t.Fatal("keyboard x accepted")
	}
}

func TestSetEmulatorSoundDevice(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.toml")
	if err := os.WriteFile(p, []byte("[emulator]\nvideo = \"pal\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if Default().Emulator.ViceSoundDevice() != "" {
		t.Fatal("VICE's own device is the default")
	}
	if err := SetEmulatorSoundDevice(p, SoundDeviceNone); err != nil {
		t.Fatal(err)
	}
	if SetEmulatorSoundDevice(p, "alsa") == nil {
		t.Fatal("a bad value was written")
	}
	s, _, err := Load(p)
	if err != nil || s.Emulator.ViceSoundDevice() != "dummy" || s.Emulator.Video != "pal" {
		t.Fatalf("%+v %v", s.Emulator, err)
	}
	bad := Default()
	bad.Emulator.SoundDevice = "x"
	if bad.Validate() == nil {
		t.Fatal("sound device x accepted")
	}
}

func TestValidateVICIIModel(t *testing.T) {
	s := Default()
	for _, m := range []string{"", "6569", "8565", "6567r56a", "6572"} {
		s.Emulator.VICIIModel = m
		if err := s.Validate(); err != nil {
			t.Errorf("%q: %v", m, err)
		}
	}
	for _, m := range []string{"6581", "8565 -x", "-8565"} {
		s.Emulator.VICIIModel = m
		if err := s.Validate(); err == nil || !strings.Contains(err.Error(), "emulator.vicii_model") {
			t.Errorf("%q accepted: %v", m, err)
		}
	}
}
