package c64emu

import (
	"bytes"
	"os"
	"testing"
)

// R64A-P1: a name the host cannot store as it is (a slash, a device name,
// spaces or dots at the ends) is saved under the host name SAVE makes, and
// LOAD of the same name reads it back.
func TestDriveFolderSaveLoadRoundTripOfHostNames(t *testing.T) {
	for _, name := range []string{"HI/LO", "CON", "NAME ", " NAME", "A.B.", `X\Y`} {
		dir := t.TempDir()
		d := &Drive{Device: 8}
		if err := d.MountFolder(dir); err != nil {
			t.Fatal(err)
		}
		prg := []byte{0x00, 0xC0, 1, 2, 3}
		if code := d.save([]byte(name), prg); code != saveOK {
			t.Fatalf("SAVE %q: %d %s", name, code, d.Status())
		}
		got, ok := d.load([]byte(name))
		if !ok || !bytes.Equal(got, prg) {
			t.Errorf("LOAD %q after SAVE: %v %s", name, ok, d.Status())
		}
		ents, _ := os.ReadDir(dir)
		if len(ents) != 1 {
			t.Errorf("%q: %d files in the folder", name, len(ents))
		}
	}
}
