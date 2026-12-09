package gfxfile

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/gfx"
)

// ctmFile builds a synthetic file of a version by hand, from the layouts in
// the format descriptions, independently of the writer.
func ctmFile(v int) []byte {
	chars := []byte{ // 3 characters
		0x18, 0x3C, 0x66, 0x7E, 0x66, 0x66, 0x66, 0x00,
		0xFF, 0x81, 0x81, 0x81, 0x81, 0x81, 0x81, 0xFF,
		0x55, 0xAA, 0x55, 0xAA, 0x55, 0xAA, 0x55, 0xAA,
	}
	tiles := []byte{0, 0, 1, 0, 2, 0, 1, 0, 2, 0, 0, 0, 1, 0, 1, 0} // 2 tiles of 2x2, 16 bit
	cell := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	m := []byte{0, 1, 1, 0, 1, 1} // 3x2 map
	b := []byte("CTM")
	b = append(b, byte(v))
	switch v {
	case 1:
		// 4x4 tiles: use one tile of 16 cells
		b = append(b, 6, 2, 3, 14, 1 /*method per tile*/, 1 /*mc*/, 3, 0, 2, 0, 2, 0 /*chars-1, tiles-1 (1 tile)*/)
		b[len(b)-1] = 0
		b = append(b, 0xA1, 0xA2, 0xA3, 0xA4)
		b = append(b, chars...)
		for i := 0; i < 16; i++ {
			b = append(b, byte(i%3))
		}
		b = append(b, 7)                // tile colour (method 1)
		b = append(b, 0, 0, 0, 0, 0, 0) // map 3x2
	case 2:
		b = append(b, 6, 2, 3, 14, 2 /*per cell*/, 0, 3, 0, 2, 0, 2, 0, 1 /*tiles-1*/, 2 /*size*/, 0xB1, 0xB2)
		for i := 0; i < 3; i++ {
			b = append(b, chars[i*8:i*8+8]...)
			b = append(b, byte(i+1)) // material
		}
		b = append(b, tiles...)
		b = append(b, cell...)
		b = append(b, m...)
	case 3, 4:
		hdr := []byte{6, 2, 3, 14, 2, 1}
		if v == 3 {
			hdr = append(hdr, 3, 0, 2, 0, 2, 0, 1, 2, 0, 0xC1) // map w,h; chars-1; tiles-1; size; charex; reserved
		} else {
			hdr = append(hdr, 2, 0, 1, 2, 2, 3, 0, 2, 0, 0, 1, 2, 3, 4)
			// chars-1 (2), tiles-1, tw, th, mapw, maph, charex, reserved(4)
		}
		b = append(b, hdr...)
		b = append(b, chars...)
		if v == 4 {
			b = append(b, 0x1E, 0x2F, 0x30)
		}
		b = append(b, tiles...)
		b = append(b, cell...)
		b = append(b, m...)
	case 5:
		b = append(b, 6, 2, 3, 14, 2 /*per char*/, 1|4 /*tilesys, mc*/, 2, 0, 1, 0, 2, 2, 3, 0, 2, 0)
		b = append(b, chars...)
		b = append(b, 0x1E, 0x2F, 0x30)
		b = append(b, tiles...)
		b = append(b, 0, 0, 1, 0, 1, 0, 0, 0, 1, 0, 1, 0)
	case 6, 7:
		if v == 6 {
			b = append(b, 6, 2, 3, 14, 1 /*per tile*/, 1|2)
		} else {
			b = append(b, 6, 2, 3, 9, 14, 1, 1 /*mc*/, 1)
		}
		b = append(b, 0xDA, 0xB0, 2, 0)
		b = append(b, chars...)
		b = append(b, 0xDA, 0xB1, 0x1E, 0x2F, 0x30)
		b = append(b, 0xDA, 0xB2, 1, 0, 2, 2)
		b = append(b, tiles...)
		b = append(b, 0xDA, 0xB3, 5, 6)
		b = append(b, 0xDA, 0xB4, 9, 8)
		b = append(b, 0xDA, 0xB5)
		b = append(b, 'a', 0, 'b', 0)
		b = append(b, 0xDA, 0xB6, 3, 0, 2, 0)
		b = append(b, 0, 0, 1, 0, 1, 0, 1, 0, 0, 0, 1, 0)
	}
	return b
}

func TestCTMVersionsRoundTrip(t *testing.T) {
	for v := 1; v <= 7; v++ {
		b := ctmFile(v)
		tm, err := ReadCTM(b)
		if err != nil {
			t.Fatalf("v%d: %v", v, err)
		}
		if tm.Version() != v {
			t.Errorf("v%d: version %d", v, tm.Version())
		}
		out, err := WriteCTM(tm)
		if err != nil {
			t.Fatalf("v%d write: %v", v, err)
		}
		if !bytes.Equal(out, b) {
			t.Errorf("v%d: written back differently\n got %x\nwant %x", v, out, b)
		}
	}
}

func TestCTMContents(t *testing.T) {
	tm, err := ReadCTM(ctmFile(7))
	if err != nil {
		t.Fatal(err)
	}
	if tm.Chars() != 3 || tm.Tiles() != 2 || tm.Mode() != gfx.TileMulti || tm.Method() != gfx.ColourPerTile {
		t.Errorf("chars %d tiles %d mode %v method %d", tm.Chars(), tm.Tiles(), tm.Mode(), tm.Method())
	}
	if w, h := tm.MapSize(); w != 3 || h != 2 {
		t.Errorf("map %dx%d", w, h)
	}
	if tm.TileColour(0) != 5 || tm.TileTag(1) != 8 || tm.TileName(0) != "a" || tm.TileName(1) != "b" {
		t.Errorf("tile data %d %d %q %q", tm.TileColour(0), tm.TileTag(1), tm.TileName(0), tm.TileName(1))
	}
	if tm.TileCell(1, 0, 0) != 2 || tm.TileCell(0, 1, 0) != 1 {
		t.Errorf("tile cells")
	}
	if tm.MapCell(2, 0) != 1 || tm.MapCell(0, 1) != 1 {
		t.Errorf("map cells")
	}
	if c := tm.Colours(); c != [5]uint8{6, 2, 3, 9, 14} {
		t.Errorf("colours %v", c)
	}
	v2, _ := ReadCTM(ctmFile(2))
	if v2.CharAttr(1)>>4 != 2 {
		t.Errorf("material of char 1 is %d", v2.CharAttr(1)>>4)
	}
	v1, _ := ReadCTM(ctmFile(1))
	if w, h := v1.TileSize(); w != 4 || h != 4 || v1.Chars() != 3 {
		t.Errorf("v1 %dx%d tiles, %d chars", w, h, v1.Chars())
	}
	// colour method 2 means per tile cell in version 4 and per character in 5
	v4, _ := ReadCTM(ctmFile(4))
	if v4.CellAttr(0, 0, 0) != 1 {
		t.Errorf("v4 cell attribute %d", v4.CellAttr(0, 0, 0))
	}
}

func TestCTMCharEx(t *testing.T) {
	// version 5, expanded: no tile data in the file
	b := []byte("CTM")
	b = append(b, 5, 6, 2, 3, 14, 0 /*global*/, 1|2 /*tilesys, charex*/, 3, 0 /*4 chars*/, 0, 0 /*1 tile*/, 2, 2, 1, 0, 1, 0)
	for i := 0; i < 4; i++ {
		b = append(b, 1, 2, 3, 4, 5, 6, 7, byte(i))
	}
	b = append(b, 0, 0, 0, 0)
	b = append(b, 0, 0)
	tm, err := ReadCTM(b)
	if err != nil {
		t.Fatal(err)
	}
	if tm.TileCell(0, 1, 1) != 3 || !tm.CharEx() {
		t.Errorf("expanded tile: cell %d", tm.TileCell(0, 1, 1))
	}
	out, err := WriteCTM(tm)
	if err != nil || !bytes.Equal(out, b) {
		t.Errorf("not written back: %v", err)
	}
	// an edit makes the tile data real
	if err := tm.SetTileCell(0, 0, 0, 2); err != nil {
		t.Fatal(err)
	}
	out, err = WriteCTM(tm)
	if err != nil || len(out) != len(b)+8 || out[9]&2 != 0 {
		t.Errorf("edited expanded file: %d bytes, flags %02X, %v", len(out), out[9], err)
	}
	if again, err := ReadCTM(out); err != nil || again.TileCell(0, 0, 0) != 2 {
		t.Errorf("edited file does not read back: %v", err)
	}
}

func TestCTMRefusals(t *testing.T) {
	good := ctmFile(7)
	cases := map[string][]byte{
		"empty":     nil,
		"no magic":  []byte("XXXX0000"),
		"version 0": append([]byte("CTM\x00"), good[4:]...),
		"version 9": append([]byte("CTM\x09"), good[4:]...),
		"trailing":  append(append([]byte(nil), good...), 0),
		"bad mark":  func() []byte { b := append([]byte(nil), good...); b[12] = 0x00; return b }(),
		"mode 3":    func() []byte { b := append([]byte(nil), good...); b[10] = 3; return b }(),
		"method 3":  func() []byte { b := append([]byte(nil), good...); b[9] = 3; return b }(),
	}
	for v := 1; v <= 7; v++ {
		f := ctmFile(v)
		for _, n := range []int{4, 5, 11, len(f) / 2, len(f) - 1} {
			cases[strings.Repeat("v", 1)+string(rune('0'+v))+" cut "+string(rune('a'+n%26))] = f[:n]
		}
	}
	for name, b := range cases {
		if _, err := ReadCTM(b); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	// a header that promises far more than the file has must not allocate
	huge := append([]byte("CTM\x07"), 0, 0, 0, 0, 0, 0, 0, 0)
	huge = append(huge, 0xDA, 0xB0, 0xFF, 0xFF)
	if _, err := ReadCTM(huge); err == nil {
		t.Error("a header with 65536 characters and no data was accepted")
	}
	big := append([]byte("CTM\x07"), 0, 0, 0, 0, 0, 0, 0, 0)
	big = append(big, 0xDA, 0xB0, 0, 0, 1, 2, 3, 4, 5, 6, 7, 8, 0xDA, 0xB1, 0, 0xDA, 0xB2, 0xFF, 0xFF, 0xFF, 0xFF, 0xDA, 0xB3)
	big[11] = 1 // tile system
	if _, err := ReadCTM(big); err == nil {
		t.Error("65536 tiles of 255x255 cells with no data were accepted")
	}
}

func TestCTMEveryTruncationAndFlip(t *testing.T) {
	for v := 1; v <= 7; v++ {
		f := ctmFile(v)
		for n := 0; n < len(f); n++ {
			if _, err := ReadCTM(f[:n]); err == nil {
				t.Fatalf("v%d: cut to %d bytes was accepted", v, n)
			}
		}
		for i := range f {
			g := append([]byte(nil), f...)
			g[i] ^= 0xFF
			if tm, err := ReadCTM(g); err == nil {
				// whatever reads must also write and read again
				if out, err := WriteCTM(tm); err == nil {
					if _, err := ReadCTM(out); err != nil {
						t.Fatalf("v%d byte %d flipped: written file does not read: %v", v, i, err)
					}
				}
			}
		}
	}
}

func FuzzReadCTM(f *testing.F) {
	for v := 1; v <= 7; v++ {
		f.Add(ctmFile(v))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		tm, err := ReadCTM(b)
		if err != nil {
			return
		}
		out, err := WriteCTM(tm)
		if err != nil {
			return
		}
		if _, err := ReadCTM(out); err != nil {
			t.Fatalf("written file does not read: %v", err)
		}
	})
}

func TestCTMConvertVersions(t *testing.T) {
	tm, err := ReadCTM(ctmFile(5))
	if err != nil {
		t.Fatal(err)
	}
	// method 2 is per character in 5: version 4 cannot say that
	if err := tm.SetVersion(4); err == nil {
		t.Error("per-character colours went to version 4")
	}
	if err := tm.SetMethod(gfx.ColourGlobal); err != nil {
		t.Fatal(err)
	}
	for _, v := range []int{7, 6, 5} {
		if err := tm.SetVersion(v); err != nil {
			t.Fatalf("version %d: %v", v, err)
		}
		out, err := WriteCTM(tm)
		if err != nil {
			t.Fatal(err)
		}
		back, err := ReadCTM(out)
		if err != nil {
			t.Fatalf("v%d: %v", v, err)
		}
		if back.Chars() != 3 || back.Tiles() != 2 || back.TileCell(1, 0, 0) != 2 || back.CharAttr(2) != 0x30 {
			t.Errorf("v%d: data changed", v)
		}
	}
	// the extended colour mode is version 7 only
	_ = tm.SetMode(gfx.TileECM)
	if err := tm.SetVersion(6); err == nil {
		t.Error("ECM went to version 6")
	}
}

// TestCTMSamples reads the CharPad projects of a folder the user names (they
// are never part of the repository) and writes each back byte for byte:
//
//	PAGEZERO_GFX_SAMPLES=/path/to/pictures go test ./internal/gfx/gfxfile -run CTMSamples -v
//
// PAGEZERO_CTM_SAMPLES names a folder of its own and is read first. A file of
// version 8 or 9 (CharPad Pro) is refused on purpose, as no layout of it is
// documented; the test logs it and goes on.
func TestCTMSamples(t *testing.T) {
	dir := os.Getenv("PAGEZERO_CTM_SAMPLES")
	if dir == "" {
		dir = os.Getenv("PAGEZERO_GFX_SAMPLES")
	}
	if dir == "" {
		t.Skip("set PAGEZERO_GFX_SAMPLES (or PAGEZERO_CTM_SAMPLES) to a folder of CharPad .ctm files")
	}
	versions := map[int]int{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(path), ".ctm") {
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
		name := filepath.Base(filepath.Dir(path)) + "/" + filepath.Base(path)
		tm, err := ReadCTM(b)
		if len(b) >= 4 && IsCTM(b) && b[3] > 7 {
			if err == nil {
				t.Errorf("%s: version %d was read, but no layout is documented", name, b[3])
			} else {
				t.Logf("%s: version %d is not read (%v)", name, b[3], err)
			}
			return nil
		}
		if err != nil {
			t.Errorf("%s: %v", name, err)
			return nil
		}
		versions[tm.Version()]++
		out, err := WriteCTM(tm)
		if err != nil || !bytes.Equal(out, b) {
			t.Errorf("%s: not written back as read (%v)", name, err)
		}
		// every map cell must draw
		w, h := tm.MapSize()
		pix, pw, ph := tm.RenderMap(0, 0, min(w, 8), min(h, 8))
		if len(pix) != pw*ph {
			t.Errorf("%s: render", name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("read and wrote back %v (version: files)", versions)
	if len(versions) == 0 {
		t.Skip("no readable .ctm files in " + dir)
	}
}
