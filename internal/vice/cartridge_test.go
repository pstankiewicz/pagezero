package vice

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCartridgeArgs(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	crt := write("tsb.dat", append([]byte("C64 CARTRIDGE   "), make([]byte, 64)...)) // by header, not by name
	raw := write("sb.bin", make([]byte, 16384))
	odd := write("odd.bin", make([]byte, 100))

	if got, err := (Cartridge{Path: crt}).args(); err != nil || !slices.Equal(got, []string{"-cartcrt", crt}) {
		t.Errorf("crt: %v %v", got, err)
	}
	sb := Cartridge{Path: raw, RawOption: "-cartsimon", RawSize: 16384}
	if got, err := sb.args(); err != nil || !slices.Equal(got, []string{"-cartsimon", raw}) {
		t.Errorf("raw: %v %v", got, err)
	}
	if _, err := (Cartridge{Path: raw}).args(); err == nil {
		t.Error("a raw image without a raw option")
	}
	if _, err := (Cartridge{Path: odd, RawOption: "-cartsimon", RawSize: 16384}).args(); err == nil {
		t.Error("wrong raw size")
	}
	if _, err := (Cartridge{Path: "rel.crt"}).args(); err == nil {
		t.Error("relative path")
	}
	if got, err := (Cartridge{}).args(); err != nil || got != nil {
		t.Errorf("none: %v %v", got, err)
	}
	// In the command line, before the user's extra arguments.
	c := Config{Cartridge: Cartridge{Path: crt}, ExtraArgs: []string{"-joydev1", "0"}}
	a := c.args(1, 0, Program{})
	i := slices.Index(a, "-cartcrt")
	if i < 0 || a[i+1] != crt || slices.Index(a, "-joydev1") < i {
		t.Errorf("args %v", a)
	}
	if err := (&Config{Exe: "/x", Cartridge: Cartridge{Path: odd}}).validate(); err == nil {
		t.Error("validate must reject an unusable cartridge")
	}
}
