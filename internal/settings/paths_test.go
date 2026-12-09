package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetPathWritesEachKind(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.toml")
	orig := "# mine\r\n[tools]\r\nacme = \"/x/acme\"\r\n"
	if err := os.WriteFile(p, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	win := `C:\Program Files\VICE\bin\x64sc.exe`
	for _, kv := range [][2]string{
		{"tools.64tass", "/opt/homebrew/bin/64tass"},
		{"vice.c64", win},
		{"vice.x16", "/opt/x16emu/x16emu"},
		{"dialects.simons", "/roms/simons.crt"},
		{"images.durexforth", "/tools/durexforth.crt"},
		{"trackers.goattracker.program", "/opt/gt/goattrk2"},
		{"trackers.goattracker.exporter", "/opt/gt/gt2reloc"},
		{"sid.hvsc_path", "/data/C64Music"},
	} {
		if err := SetPath(p, kv[0], kv[1]); err != nil {
			t.Fatalf("%s: %v", kv[0], err)
		}
	}
	s, unknown, err := Load(p)
	if err != nil || len(unknown) > 0 {
		t.Fatalf("load: %v %v", err, unknown)
	}
	if s.Tools.Acme != "/x/acme" || s.Tools.Tass64 != "/opt/homebrew/bin/64tass" || s.Vice["c64"] != win || s.Vice["x16"] != "/opt/x16emu/x16emu" ||
		s.Dialects["simons"] != "/roms/simons.crt" || s.Images["durexforth"] != "/tools/durexforth.crt" ||
		s.Trackers["goattracker"].Program != "/opt/gt/goattrk2" || s.Trackers["goattracker"].Exporter != "/opt/gt/gt2reloc" ||
		s.SID.HVSCPath != "/data/C64Music" {
		t.Errorf("settings not written: %+v", s)
	}
	data, _ := os.ReadFile(p)
	if !strings.HasPrefix(string(data), "# mine") {
		t.Errorf("comment lost:\n%s", data)
	}
}

func TestSetPathRefusesOtherKeys(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.toml")
	for _, k := range []string{"", "tools", "tools.default_assembler", "ui.language", "images.basic", "trackers.foo.program",
		"trackers.goattracker.export_args", "tools.acme]\n[x", "vice.", ".acme", "lsp.disabled", "dialects.v2"} {
		if err := SetPath(p, k, "/x"); err == nil {
			t.Errorf("%q accepted", k)
		}
	}
	if err := SetPath(p, "tools.acme", "a\nb"); err == nil {
		t.Error("newline accepted")
	}
	if _, err := os.Stat(p); err == nil {
		t.Error("a refused write created the file")
	}
}

func TestImagesValidated(t *testing.T) {
	if _, _, err := Parse([]byte("[images]\nbogus = \"/x\"\n")); err == nil {
		t.Error("unknown image ID accepted")
	}
	s, _, err := Parse([]byte("[images]\ncomal80 = \"/x/comal.crt\"\n"))
	if err != nil || s.Images["comal80"] != "/x/comal.crt" {
		t.Errorf("got %v %v", s.Images, err)
	}
}
