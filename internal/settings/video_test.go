package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The video standard is one key for VICE and the built-in emulator: it goes
// to NTSC and back, next to the built-in emulator's keys, in a CRLF file,
// and leaves the other keys as they are.
func TestSetEmulatorVideoRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.toml")
	orig := "# mine\r\n[emulator]\r\nsid_model = \"8580\"\r\nkeyboard = \"symbolic\"\r\nrun_target = \"builtin\"\r\n"
	if err := os.WriteFile(p, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	if Default().Emulator.NTSC() {
		t.Fatal("NTSC is the default")
	}
	for _, v := range []string{"ntsc", "pal", "ntsc"} {
		if err := SetEmulatorVideo(p, v); err != nil {
			t.Fatal(err)
		}
		s, _, err := Load(p)
		if err != nil {
			t.Fatal(err)
		}
		e := s.Emulator
		if e.NTSC() != (v == "ntsc") || !e.SID8580() || !e.SymbolicKeys() || !e.RunBuiltin() {
			t.Fatalf("after %s: %+v", v, e)
		}
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), "# mine\r\n") || strings.Count(string(b), "video") != 1 {
		t.Fatalf("file:\n%q", b)
	}
	bad := Default()
	bad.Emulator.Video = "secam"
	if bad.Validate() == nil {
		t.Fatal("video secam accepted")
	}
}
