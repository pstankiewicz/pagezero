package settings

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestHardwareSettings(t *testing.T) {
	port, folder := "/dev/cu.usbmodem1101", "/Volumes/KFF"
	if runtime.GOOS == "windows" {
		port, folder = "COM5", `E:\`
	}
	path := filepath.Join(t.TempDir(), "settings.toml")
	if err := os.WriteFile(path, []byte("# mine\n[ui]\nlanguage = \"pl\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"teensyrom_port": port, "teensyrom_storage": "usb", "sd_folder": folder} {
		if err := SetHardwareString(path, k, v); err != nil {
			t.Fatalf("%s: %v", k, err)
		}
	}
	if err := SetHardwareDrive(path, 10); err != nil {
		t.Fatal(err)
	}
	set, _, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	h := set.Hardware
	if h.TeensyROMPort != port || h.StorageName() != "usb" || h.SDFolder != folder || h.DriveNumber() != 10 {
		t.Errorf("%+v", h)
	}
	if b, _ := os.ReadFile(path); !strings.Contains(string(b), "# mine") || !strings.Contains(string(b), `language = "pl"`) {
		t.Errorf("other lines changed:\n%s", b)
	}
	// Clearing writes an empty value.
	if err := SetHardwareString(path, "sd_folder", ""); err != nil {
		t.Fatal(err)
	}
}

func TestHardwareValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.toml")
	for _, c := range []struct{ k, v string }{
		{"teensyrom_port", "/etc/passwd"}, {"teensyrom_port", "COM0"}, {"teensyrom_storage", "tape"},
		{"sd_folder", "relative/dir"}, {"sd_folder", "/"}, {"sd_folder", "/a/../b"}, {"nope", "x"},
	} {
		if err := SetHardwareString(path, c.k, c.v); err == nil {
			t.Errorf("%s=%q accepted", c.k, c.v)
		}
	}
	for _, n := range []int{0, 7, 12} {
		if SetHardwareDrive(path, n) == nil {
			t.Errorf("drive %d accepted", n)
		}
	}
	// A file with a bad value is refused when read.
	bad := filepath.Join(t.TempDir(), "s.toml")
	_ = os.WriteFile(bad, []byte("[hardware]\ndrive = 3\n"), 0o644)
	if _, _, err := Load(bad); err == nil {
		t.Error("drive 3 loaded")
	}
	if (Hardware{}).DriveNumber() != 8 || (Hardware{}).StorageName() != "sd" {
		t.Error("defaults")
	}
}
