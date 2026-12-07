package gfxfile

import (
	"bytes"
	"testing"

	"pagezero/internal/gfx"
)

// Files made by other tools carry bytes the models cannot express (upper
// nibbles of colour bytes, padding, unused flag bits). Open + save must not
// change them, and an edit may change only the bytes it touches.

func diffs(a, b []byte) []int {
	var d []int
	if len(a) != len(b) {
		return []int{-1}
	}
	for i := range a {
		if a[i] != b[i] {
			d = append(d, i)
		}
	}
	return d
}

func inSet(d []int, ok func(int) bool) bool {
	for _, i := range d {
		if !ok(i) {
			return false
		}
	}
	return true
}

// editCell0 changes a pixel of cell 0 to another colour the cell already
// holds, so the edit cannot conflict; it reports whether a pixel changed.
func editCell0(m *gfx.Bitmap) bool {
	w := 8
	if m.Multi() {
		w = 4
	}
	for y := 0; y < 8; y++ {
		for x := 0; x < w; x++ {
			if c := m.At(x, y); c != m.At(0, 0) {
				return m.Set(0, 0, c) == nil
			}
		}
	}
	return false
}

func TestForeignKoala(t *testing.T) {
	f := append([]byte{0x00, 0x60}, seed(10001, 21)...) // random colour RAM nibbles, bg
	f[2+10000] = 0xA3
	m, load, err := ReadKoala(f)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := WriteKoala(m, load)
	same(t, "koala foreign", f, out)
	if !editCell0(m) {
		t.Fatal("no pixel to edit")
	}
	out, _ = WriteKoala(m, load)
	d := diffs(f, out)
	if len(d) == 0 || !inSet(d, func(i int) bool { return (i >= 2 && i < 10) || i == 2+8000 || i == 2+9000 }) {
		t.Fatalf("diffs outside cell 0: %v", d)
	}
	if out[2+9000]&0xF0 != f[2+9000]&0xF0 {
		t.Fatal("upper nibble of colour RAM lost by an edit")
	}
}

func TestForeignOCP(t *testing.T) {
	f := append([]byte{0x00, 0x20}, seed(10016, 22)...)
	f[2+9000], f[2+9001] = 0xF7, 0xE9 // border, background with upper nibbles
	m, load, err := ReadOCP(f)
	if err != nil {
		t.Fatal(err)
	}
	out, _ := WriteOCP(m, load)
	same(t, "ocp foreign", f, out)
	if !editCell0(m) {
		t.Fatal("no pixel to edit")
	}
	out, _ = WriteOCP(m, load)
	d := diffs(f, out)
	if len(d) == 0 || !inSet(d, func(i int) bool { return (i >= 2 && i < 10) || i == 2+8000 || i == 2+9016 }) {
		t.Fatalf("diffs outside cell 0: %v", d)
	}
	if out[2+9016]&0xF0 != f[2+9016]&0xF0 {
		t.Fatal("upper nibble lost")
	}
	// an edit of the border changes only that byte
	m2, _, _ := ReadOCP(f)
	m2.SetBorder(3)
	out, _ = WriteOCP(m2, load)
	if d := diffs(f, out); len(d) != 1 || d[0] != 2+9000 {
		t.Fatalf("border edit changed %v", d)
	}
}

func TestForeignArtStudio(t *testing.T) {
	for _, n := range []int{ArtLen, ArtShortLen} {
		f := append([]byte{0x00, 0x20}, seed(n-2, 23)...)
		m, load, err := ReadArtStudio(f)
		if err != nil {
			t.Fatal(err)
		}
		out, _ := WriteArtStudio(m, load)
		same(t, "art foreign", f, out)
		if !editCell0(m) {
			t.Fatal("no pixel to edit")
		}
		out, _ = WriteArtStudio(m, load)
		d := diffs(f, out)
		if len(d) == 0 || !inSet(d, func(i int) bool { return (i >= 2 && i < 10) || i == 2+8000 }) {
			t.Fatalf("len %d: diffs outside cell 0: %v", n, d)
		}
	}
}

func TestForeignScreenAndCharset(t *testing.T) {
	f := seed(2000, 24) // colour bytes with upper nibbles
	s, err := ReadScreenBin(f, gfx.TextStandard)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "screen foreign", f, WriteScreenBin(s, true))
	cur, _ := s.Cell(5, 0)
	s.SetCell(5, 0, gfx.Cell{Code: cur.Code ^ 1, Colour: cur.Colour})
	if d := diffs(f, WriteScreenBin(s, true)); len(d) == 0 || !inSet(d, func(i int) bool { return i == 5 || i == 1000+5 }) {
		t.Fatalf("%v", d)
	}
	// setting a cell to what it shows does not touch the raw colour byte
	s2, _ := ReadScreenBin(f, gfx.TextStandard)
	s2.Set(7, 0, s2.At(7, 0))
	same(t, "no-op set", f, WriteScreenBin(s2, true))

	c := append([]byte{0x00, 0x08}, seed(2048, 25)...)
	cs, load, err := Read64C(c, false)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "64c foreign", c, Write64C(cs, load))
}

func foreignSPD() []byte {
	n, na := 3, 2
	b := []byte{'S', 'P', 'D', 1, byte(n - 1), byte(na - 1), 0xF6, 0xE2, 0xD7}
	data := seed(64*n, 26)
	for i := 0; i < n; i++ {
		data[i*64+63] = 0
	}
	flags := []byte{0x80 | 0x10 | 0x60 | 0x03, 0x60 | 0x05, 0x02}
	for i := 0; i < n; i++ {
		data[i*64+63] = flags[i]
	}
	b = append(b, data...)
	b = append(b, 0, 9)                 // starts
	b = append(b, 2, 1)                 // ends
	b = append(b, 0, 7)                 // timers (0 = 1)
	b = append(b, 0x80|0x20|0x05, 0x31) // second entry is not valid
	return b
}

func TestForeignSPD(t *testing.T) {
	f := foreignSPD()
	s, err := ReadSPD(f)
	if err != nil {
		t.Fatal(err)
	}
	out, err := WriteSPD(s)
	if err != nil {
		t.Fatal(err)
	}
	same(t, "spd foreign", f, out)
	// one pixel: only its sprite byte differs
	s.Sprite(1).Set(0, 0, 1-s.Sprite(1).At(0, 0))
	out, _ = WriteSPD(s)
	if d := diffs(f, out); len(d) != 1 || d[0] != 9+64 {
		t.Fatalf("diffs %v", d)
	}
	// a colour edit changes that colour's byte, keeps unused flag bits
	s2, _ := ReadSPD(f)
	s2.Sprite(1).SetColour(9)
	out, _ = WriteSPD(s2)
	d := diffs(f, out)
	if len(d) != 1 || d[0] != 9+64+63 || out[d[0]]&0x60 != 0x60 || out[d[0]]&15 != 9 {
		t.Fatalf("diffs %v", d)
	}
	// headerless
	old := append([]byte{0xF6, 0xE2, 0xD7}, seed(64*2, 27)...)
	o, err := ReadSPD(old)
	if err != nil {
		// colour bytes above 15 are not accepted as a headerless file
		old[0], old[1], old[2] = 6, 2, 7
		if o, err = ReadSPD(old); err != nil {
			t.Fatal(err)
		}
	}
	out, _ = WriteSPD(o)
	same(t, "spd headerless", old, out)
	if !bytes.Equal(out[:3], old[:3]) {
		t.Fatal("header")
	}
}
