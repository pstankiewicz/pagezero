package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"
)

// cellCentre returns the pixel at the centre of cell (col,row) at 1024 px.
func cellCentre(col, row int) (int, int) {
	return gridOrigin + col*cellPitch + cellSize/2, gridOrigin + row*cellPitch + cellSize/2
}

func TestRender1024Colours(t *testing.T) {
	im := render(1024)
	tests := []struct {
		name     string
		col, row int
		want     color.NRGBA
	}{
		{"cell $00", 0, 0, colCellZero},
		{"unlit $01", 1, 0, colUnlit},
		{"unlit corner $FF", 15, 15, colUnlit},
		{"lit glyph top", 5, 1, colLit},
		{"lit glyph left edge", 3, 3, colLit},
		{"unlit inside glyph", 6, 6, colUnlit},
		{"lit glyph diagonal", 7, 7, colLit},
	}
	for _, tc := range tests {
		x, y := cellCentre(tc.col, tc.row)
		if got := im.NRGBAAt(x, y); got != tc.want {
			t.Errorf("%s: pixel(%d,%d) = %v, want %v", tc.name, x, y, got, tc.want)
		}
	}
	if got := im.NRGBAAt(gridOrigin+cellSize+2, gridOrigin+10); got != colBackground {
		t.Errorf("gap = %v, want %v", got, colBackground)
	}
	if got := im.NRGBAAt(0, 0); got.A != 0 {
		t.Errorf("corner alpha = %d, want 0", got.A)
	}
	if got := im.NRGBAAt(512, 0); got != colBackground {
		t.Errorf("top edge = %v, want %v", got, colBackground)
	}
}

func TestGlyphLit(t *testing.T) {
	if glyphLit(0, 0) || glyphLit(3, 1) {
		t.Error("cells outside the glyph pixels must be unlit")
	}
	if !glyphLit(5, 1) || !glyphLit(3, 3) {
		t.Error("expected glyph cells to be lit")
	}
}

func TestSmallSizeRule(t *testing.T) {
	for size, want := range map[int]bool{16: true, 24: true, 32: false, 1024: false} {
		if got := useSimplified(size); got != want {
			t.Errorf("useSimplified(%d) = %v, want %v", size, got, want)
		}
	}
	im := render(16)
	if got := im.NRGBAAt(1, 1); got != colCellZero {
		t.Errorf("16px marker = %v, want %v", got, colCellZero)
	}
	if got := im.NRGBAAt(5, 1); got != colLit {
		t.Errorf("16px glyph = %v, want %v", got, colLit)
	}
}

func TestWriteICO(t *testing.T) {
	sizes := []int{16, 32, 256}
	var imgs []*image.NRGBA
	for _, s := range sizes {
		imgs = append(imgs, render(s))
	}
	data, err := writeICO(imgs)
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	if le.Uint16(data[0:]) != 0 || le.Uint16(data[2:]) != 1 || int(le.Uint16(data[4:])) != len(sizes) {
		t.Fatalf("bad ICONDIR: % x", data[:6])
	}
	for i, s := range sizes {
		e := data[6+16*i : 6+16*(i+1)]
		w := int(e[0])
		if w == 0 {
			w = 256
		}
		if w != s {
			t.Errorf("entry %d width = %d, want %d", i, w, s)
		}
		if le.Uint16(e[4:]) != 1 || le.Uint16(e[6:]) != 32 {
			t.Errorf("entry %d planes/bitcount wrong", i)
		}
		n, off := int(le.Uint32(e[8:])), int(le.Uint32(e[12:]))
		if off+n > len(data) {
			t.Fatalf("entry %d out of range", i)
		}
		got, err := png.Decode(bytes.NewReader(data[off : off+n]))
		if err != nil {
			t.Fatalf("entry %d: %v", i, err)
		}
		if got.Bounds().Dx() != s {
			t.Errorf("entry %d PNG width = %d, want %d", i, got.Bounds().Dx(), s)
		}
	}
}
