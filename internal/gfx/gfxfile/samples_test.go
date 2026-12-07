package gfxfile

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestFLISamples reads picture files saved by the original editors, from a
// folder the user names (they are never part of the repository):
//
//	PAGEZERO_GFX_SAMPLES=/path/to/pictures go test ./internal/gfx/gfxfile -run Samples -v
//
// Every FLI, AFLI, IFLI and NUFLI file there must read and be written back
// byte for byte.
func TestFLISamples(t *testing.T) {
	dir := os.Getenv("PAGEZERO_GFX_SAMPLES")
	if dir == "" {
		t.Skip("set PAGEZERO_GFX_SAMPLES to a folder of sample pictures")
	}
	n := 0
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil || info.Size() > MaxInput {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name := filepath.Base(path)
		if e := strings.ToLower(filepath.Ext(name)); e == ".nuf" || e == ".nup" {
			m, err := ReadNUFLI(b)
			if err != nil {
				t.Errorf("%s: %v", name, err)
				return nil
			}
			n++
			if !bytes.Equal(WriteNUFLI(m), b) {
				t.Errorf("%s: not written back as read", name)
			}
			return nil
		}
		format, ok := DetectFLI(name, b)
		if !ok {
			return nil
		}
		m, err := ReadFLIFile(b, format)
		if err != nil {
			t.Errorf("%s (%v): %v", name, format, err)
			return nil
		}
		n++
		out, err := WriteFLIFile(m, format)
		if err != nil || !bytes.Equal(out, b) {
			t.Errorf("%s (%v): not written back as read (%v)", name, format, err)
		}
		t.Logf("%s: %v, %v", name, format, m.Mode())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Skip("no FLI pictures in " + dir)
	}
}
