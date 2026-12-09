package ide

import (
	"os"
	"path/filepath"
	"testing"

	"pagezero/internal/vice"
)

func TestWindowStoreRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "vice-window.json")
	if g := LoadWindow(p, "c64"); g.Valid() {
		t.Fatalf("missing file: %+v", g)
	}
	want := vice.Geometry{X: -30, Y: 40, W: 720, H: 638}
	if err := SaveWindow(p, "c64", want); err != nil {
		t.Fatal(err)
	}
	if err := SaveWindow(p, "vic20", vice.Geometry{X: 1, Y: 2, W: 800, H: 600}); err != nil {
		t.Fatal(err)
	}
	if g := LoadWindow(p, "c64"); g != want {
		t.Fatalf("got %+v", g)
	}
	if g := LoadWindow(p, "vic20"); g.W != 800 {
		t.Fatalf("vic20 %+v", g)
	}
	// An implausible size is not stored, a damaged file is ignored.
	if err := SaveWindow(p, "c64", vice.Geometry{W: 1, H: 1}); err != nil {
		t.Fatal(err)
	}
	if g := LoadWindow(p, "c64"); g != want {
		t.Fatalf("bad size overwrote: %+v", g)
	}
	if err := os.WriteFile(p, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if g := LoadWindow(p, "c64"); g.Valid() {
		t.Fatalf("damaged file: %+v", g)
	}
	if err := SaveWindow(p, "c64", want); err != nil {
		t.Fatal(err)
	}
	if g := LoadWindow(p, "c64"); g != want {
		t.Fatalf("after repair: %+v", g)
	}
	if LoadWindow("", "c64").Valid() || SaveWindow("", "c64", want) != nil {
		t.Fatal("empty path must do nothing")
	}
}
