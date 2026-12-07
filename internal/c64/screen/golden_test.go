package screen

import (
	"bytes"
	"flag"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// The golden images are made from the synthetic memory built below, never
// from a C64 ROM. Regenerate them with: go test ./internal/c64/screen -update
var update = flag.Bool("update", false, "rewrite the golden images")

// syntheticGlyph is the test font: 8 bytes derived from the character number,
// so every glyph differs and the pictures show whether lines, bits and colours
// land in the right places. It looks nothing like the real character set.
func syntheticGlyph(n int) [8]byte {
	var g [8]byte
	if n == 0 {
		return g // blank, like a space
	}
	for r := range g {
		v := byte(n*53+r*29) ^ byte(n>>1)*17
		if r == 0 || r == 7 {
			v |= byte(n)
		}
		g[r] = v
	}
	return g
}

func fillFont(m *machine) {
	for n := 0; n < 256; n++ {
		g := syntheticGlyph(n)
		if n*8+8 <= len(m.rom) {
			copy(m.rom[n*8:], g[:])
		}
	}
}

// busyScreen fills the screen matrix and colour RAM with varied values.
func busyScreen(m *machine, base int) {
	for i := 0; i < 1000; i++ {
		m.ram[base+i] = byte(i*7 + i/40)
		m.col[i] = byte(i/3 + i/40)
	}
}

func scene(name string) *machine {
	m := newMachine()
	fillFont(m)
	m.setReg(0xD020, 14)
	m.setReg(0xD021, 6)
	m.setReg(0xD022, 2)
	m.setReg(0xD023, 5)
	m.setReg(0xD024, 8)
	m.setReg(0xD018, 0x14) // screen $0400, charset $1000 (the synthetic ROM)
	busyScreen(m, 0x0400)
	switch name {
	case "text":
	case "multicolour_text":
		m.setReg(0xD016, 0xD8)
	case "extended_text":
		m.setReg(0xD011, 0x5B)
	case "hires_bitmap":
		m.setReg(0xD011, 0x3B)
		m.setReg(0xD018, 0x18)
		for i := 0; i < 8000; i++ {
			m.ram[0x2000+i] = byte(i*31+i/8) ^ byte(i>>5)
		}
	case "multicolour_bitmap":
		m.setReg(0xD011, 0x3B)
		m.setReg(0xD016, 0xD8)
		m.setReg(0xD018, 0x18)
		for i := 0; i < 8000; i++ {
			m.ram[0x2000+i] = byte(i*31+i/8) ^ byte(i>>5)
		}
	case "scrolled_narrow":
		m.setReg(0xD011, 0x10|5) // 24 rows, Y scroll 5
		m.setReg(0xD016, 0xC0|3) // 38 columns, X scroll 3
	case "invalid_mode":
		m.setReg(0xD011, 0x7B)
	case "sprites":
		m.setReg(0xD011, 0x1B)
		for i := 0; i < 1000; i++ { // blank except a band of text
			m.ram[0x0400+i] = 0
			if i/40 >= 9 && i/40 < 15 {
				m.ram[0x0400+i] = byte(i*7 + i/40)
			}
		}
		m.setReg(0xD015, 0xFF)
		m.setReg(0xD025, 4)
		m.setReg(0xD026, 13)
		m.setReg(0xD01C, 0b00110011) // multicolour: 0, 1, 4, 5
		m.setReg(0xD01D, 0b00001100) // wide: 2, 3
		m.setReg(0xD017, 0b01010000) // tall: 4, 6
		m.setReg(0xD01B, 0b10000010) // behind the text: 1, 7
		var msb byte
		for n := 0; n < 8; n++ {
			x := 20 + n*40
			if x > 255 {
				msb |= 1 << n
			}
			m.setReg(0xD000+2*n, byte(x))
			m.setReg(0xD001+2*n, byte(45+n*22))
			m.setReg(0xD027+n, byte(1+n))
			m.ram[0x07F8+n] = byte(0x80 + n)
			for i := 0; i < 63; i++ {
				m.ram[0x2000+n*64+i] = byte(0xF0>>(i%4)) ^ byte(n*i)
			}
		}
		m.setReg(0xD010, msb)
	}
	return m
}

func TestGolden(t *testing.T) {
	names := []string{
		"text", "multicolour_text", "extended_text", "hires_bitmap",
		"multicolour_bitmap", "scrolled_narrow", "invalid_mode", "sprites",
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			got := Render(scene(name).snap())
			path := filepath.Join("testdata", name+".png")
			if *update {
				var buf bytes.Buffer
				if err := png.Encode(&buf, got); err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll("testdata", 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			f, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			img, err := png.Decode(f)
			if err != nil {
				t.Fatal(err)
			}
			want := image.NewNRGBA(img.Bounds())
			for y := 0; y < want.Rect.Dy(); y++ {
				for x := 0; x < want.Rect.Dx(); x++ {
					want.Set(x, y, img.At(x, y))
				}
			}
			if !bytes.Equal(got.Pix, want.Pix) {
				t.Fatalf("%s differs from the golden image (rerun with -update to regenerate)", path)
			}
		})
	}
}
