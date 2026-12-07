package gfxfile

import (
	"bytes"
	"path/filepath"
	"strings"

	"pagezero/internal/gfx"
)

// FLIFormat is a file format of the FLI family, as the C64 editors save it.
//
// The layouts (offsets in the file, counted with the 2-byte load address)
// follow RECOIL by Piotr Fusik (MIT, see THIRD_PARTY_NOTICES.md), which
// decodes the files of the original editors, and were checked against
// sample files from csdb.dk when they are present (see TestFLISamples).
// Every file is a memory image of the editor: screen s is the 8 x $400 block
// s, 1000 bytes and 24 spare; bitmaps are 8000 bytes.
type FLIFormat uint8

// The FLI formats.
const (
	// FLIDesigner is FLI Designer 1.1 and 2.0 (.fli): 17409 bytes from $3C00:
	// colour RAM at 2, screens at $402, bitmap at $2402. The background is
	// black.
	FLIDesigner FLIFormat = iota
	// FLIDesignerShort is the same without the 191 bytes after the bitmap
	// (.fd2, 17218 bytes).
	FLIDesignerShort
	// FLIGraph is Blackmail's FLI Graph 2.2 (.bml, also .fli): 17474 bytes
	// from $3B00: the background of each of the 200 lines at 2, colour RAM
	// at $102, screens at $502, bitmap at $2502.
	FLIGraph
	// AFLIEditor is the AFLI-editor 2.0 by Topaz Beerline (.afl): 16385
	// bytes from $4000: screens at 2, bitmap at $2002.
	AFLIEditor
	// Gunpaint is the IFLI of Gunpaint (.gun, .ifl): 33603 bytes from $4000:
	// screens of frame 1 at 2, its bitmap at $2002, colour RAM at $4002,
	// screens of frame 2 at $4402 and its bitmap at $6402. The line
	// backgrounds sit in spare bytes: lines 0-176 at $3F51, lines 177-196 at
	// $47EA, and lines 197-199 share the byte of line 196.
	Gunpaint
	// Funpaint is the IFLI of Funpaint 2 (.fun, .fp2): an 18-byte header
	// ("FUNPAINT (MT) ", a packed flag and the RLE escape byte) and 33694
	// bytes in all when not packed: screens of frame 1 at $12, its bitmap at
	// $2012, colour RAM at $4012, screens of frame 2 at $43FA, its bitmap
	// at $63FA. The background is black. A packed file is RLE: the escape
	// byte, a count and a value repeat the value.
	Funpaint
	// FLIDesigner2 is the FLI Designer 2 file that loads at $3FF0 (.fli):
	// the layout of FLIDesigner from another load address, which tells the
	// two apart.
	FLIDesigner2
	// HiresFLI is Crest's Hires FLI Designer (.hfc, .hfd): 16386 bytes from
	// $4000: bitmap at 2, screens at $2002. Its displayer covers the FLI bug
	// with a sprite: every screen points sprites at $5FC0, which holds $FF.
	// RECOIL shows its pictures 112 lines high; the file holds 200 lines and
	// PageZero keeps them all.
	HiresFLI
	numFLIFormats
)

type fliLayout struct {
	name    string
	ext     []string
	mode    gfx.FLIMode
	size    []int // accepted lengths; the first is written
	load    uint16
	screens [2]int
	bitmap  [2]int
	colour  int  // -1: none
	lineBg  bool // a background per line
	sig     string
	sigAt   int
}

var fliLayouts = [numFLIFormats]fliLayout{
	FLIDesigner:      {"FLI Designer", []string{".fli"}, gfx.FLIMulti, []int{17409}, 0x3C00, [2]int{0x402}, [2]int{0x2402}, 2, false, "", 0},
	FLIDesignerShort: {"FLI Designer", []string{".fd2"}, gfx.FLIMulti, []int{17218}, 0x3C00, [2]int{0x402}, [2]int{0x2402}, 2, false, "", 0},
	FLIGraph:         {"FLI Graph", []string{".bml", ".fli"}, gfx.FLIMulti, []int{17474, 17665, 17666}, 0x3B00, [2]int{0x502}, [2]int{0x2502}, 0x102, true, "", 0},
	AFLIEditor:       {"AFLI-editor", []string{".afl"}, gfx.AFLI, []int{16385}, 0x4000, [2]int{2}, [2]int{0x2002}, -1, false, "", 0},
	Gunpaint:         {"Gunpaint", []string{".gun", ".ifl"}, gfx.IFLI, []int{33603, 33602}, 0x4000, [2]int{2, 0x4402}, [2]int{0x2002, 0x6402}, 0x4002, true, "GUNPAINT (JZ)   ", 0x3EA},
	Funpaint:         {"Funpaint", []string{".fun", ".fp2"}, gfx.IFLI, []int{funpaintLen}, 0x3FF0, [2]int{0x12, 0x43FA}, [2]int{0x2012, 0x63FA}, 0x4012, false, "FUNPAINT (MT) ", 2},
	FLIDesigner2:     {"FLI Designer 2", []string{".fli"}, gfx.FLIMulti, []int{17409}, 0x3FF0, [2]int{0x402}, [2]int{0x2402}, 2, false, "", 0},
	HiresFLI:         {"Hires FLI Designer", []string{".hfc", ".hfd"}, gfx.AFLI, []int{16386}, 0x4000, [2]int{0x2002}, [2]int{2}, -1, false, "", 0},
}

// hiresFLISprite is where a Hires FLI Designer file keeps the sprite that
// covers the FLI bug, and hiresFLIPointer the screens' pointer to it.
const (
	hiresFLISprite  = 0x1FC2
	hiresFLIPointer = 0x7F
)

const (
	funpaintLen    = 33694
	funpaintHeader = 18
)

func (f FLIFormat) String() string {
	if f < numFLIFormats {
		return fliLayouts[f].name
	}
	return "FLI"
}

// Mode is the display mode of the format's pictures.
func (f FLIFormat) Mode() gfx.FLIMode { return fliLayouts[f].mode }

// Ext is the usual file name extension of the format.
func (f FLIFormat) Ext() string { return fliLayouts[f].ext[0] }

// gunpaintBg is the offset of the background of line y in a Gunpaint file.
func gunpaintBg(y int) int {
	switch {
	case y < 177:
		return 0x3F51 + y
	case y < 197:
		return 0x47EA - 177 + y
	}
	return 0x47FD
}

// lineBgOff is the offset of the background of line y.
func (l *fliLayout) lineBgOff(y int) int {
	if l.colour == 0x102 { // FLI Graph
		return 2 + y
	}
	return gunpaintBg(y)
}

// fliOrigin is what the reader keeps for the writer: the file as read and
// its unpacked image, so that bytes the model does not hold come back.
type fliOrigin struct {
	format   FLIFormat
	file     []byte // as read (packed for a packed Funpaint)
	unpacked []byte
}

// DetectFLI picks the format of a file from its name and contents: the
// length, then the extension and the signatures.
func DetectFLI(name string, b []byte) (FLIFormat, bool) {
	ext := strings.ToLower(filepath.Ext(strings.ReplaceAll(name, `\`, "/")))
	if len(b) >= funpaintHeader && string(b[2:2+len(fliLayouts[Funpaint].sig)]) == fliLayouts[Funpaint].sig {
		return Funpaint, true
	}
	var hit []FLIFormat
	for f := FLIFormat(0); f < numFLIFormats; f++ {
		for _, n := range fliLayouts[f].size {
			if len(b) == n {
				hit = append(hit, f)
			}
		}
	}
	if len(hit) > 1 && len(b) >= 2 {
		// FLI Designer files of one length differ in the load address.
		load := uint16(b[0]) | uint16(b[1])<<8
		var same []FLIFormat
		for _, f := range hit {
			if fliLayouts[f].load == load {
				same = append(same, f)
			}
		}
		if len(same) > 0 {
			hit = same
		} else {
			hit = without(hit, FLIDesigner2)
		}
	}
	for _, f := range hit {
		for _, e := range fliLayouts[f].ext {
			if e == ext {
				return f, true
			}
		}
	}
	if len(hit) == 1 {
		return hit[0], true
	}
	if ext == ".bml" && len(b) >= 5 && len(b) < fliLayouts[FLIGraph].size[0] {
		return FLIGraph, true // packed
	}
	return 0, false
}

func without(fs []FLIFormat, x FLIFormat) []FLIFormat {
	var out []FLIFormat
	for _, f := range fs {
		if f != x {
			out = append(out, f)
		}
	}
	return out
}

// ReadFLIFile reads a file of the given format.
func ReadFLIFile(b []byte, format FLIFormat) (*gfx.FLI, error) {
	if format >= numFLIFormats {
		return nil, bad("FLI", "unknown format %d", format)
	}
	l := &fliLayouts[format]
	if len(b) > MaxInput {
		return nil, bad(l.name, "file of %d bytes is too long", len(b))
	}
	img := b
	if format == Funpaint {
		var err error
		if img, err = funpaintUnpack(b); err != nil {
			return nil, err
		}
	} else if format == FLIGraph && len(b) < l.size[0] {
		var err error
		if img, err = fliGraphUnpack(b); err != nil {
			return nil, err
		}
	} else if err := checkLen(l.name, b, l.size...); err != nil {
		return nil, err
	}
	n := l.mode.Frames()
	var d gfx.FLIData
	for fr := 0; fr < n; fr++ {
		for s := 0; s < gfx.FLIScreens; s++ {
			o := l.screens[fr] + s*0x400
			d.Screens = append(d.Screens, img[o:o+1000]...)
		}
		d.Bitmap = append(d.Bitmap, img[l.bitmap[fr]:l.bitmap[fr]+8000]...)
	}
	if l.colour >= 0 {
		d.Colour = append([]byte(nil), img[l.colour:l.colour+1000]...)
	}
	if l.lineBg {
		d.LineBg = make([]byte, 200)
		for y := range d.LineBg {
			d.LineBg[y] = img[l.lineBgOff(y)] & 15
		}
		d.Background = d.LineBg[0]
		if format == Gunpaint {
			d.TiedFrom = 196
		}
	}
	m, err := gfx.NewFLIFrom(l.mode, d)
	if err != nil {
		return nil, bad(l.name, "%v", err)
	}
	m.Origin = &fliOrigin{format: format, file: append([]byte(nil), b...), unpacked: append([]byte(nil), img...)}
	return m, nil
}

// WriteFLIFile writes the picture in a format of its mode. A picture read
// from a file of the same format keeps the bytes the model does not hold;
// one that was not changed is written exactly as it was read (a packed
// Funpaint stays packed; a changed one is written unpacked). It fails when
// the format cannot hold the picture's backgrounds.
func WriteFLIFile(m *gfx.FLI, format FLIFormat) ([]byte, error) {
	if format >= numFLIFormats {
		return nil, bad("FLI", "unknown format %d", format)
	}
	l := &fliLayouts[format]
	if m.Mode() != l.mode {
		return nil, bad(l.name, "holds %v pictures, not %v", l.mode, m.Mode())
	}
	if l.mode.Multi() && !l.lineBg {
		for y := 0; y < 200; y++ {
			if m.LineBackground(y) != 0 {
				return nil, bad(l.name, "the background is always black; line %d has colour %d", y, m.LineBackground(y))
			}
		}
	}
	var img []byte
	org, _ := m.Origin.(*fliOrigin)
	if org != nil && org.format == format {
		img = append([]byte(nil), org.unpacked...)
	} else {
		img = make([]byte, l.size[0])
		img[0], img[1] = byte(l.load), byte(l.load>>8)
		copy(img[l.sigAt:], l.sig)
		if format == HiresFLI {
			for s := 0; s < gfx.FLIScreens; s++ {
				for k := 0; k < 8; k++ {
					img[l.screens[0]+s*0x400+0x3F8+k] = hiresFLIPointer
				}
			}
			for k := 0; k < 64; k++ {
				img[hiresFLISprite+k] = 0xFF
			}
		}
	}
	scr, bmp, col := m.Bytes(gfx.PartScreen), m.Bytes(gfx.PartData), m.Bytes(gfx.PartColour)
	for fr := 0; fr < l.mode.Frames(); fr++ {
		for s := 0; s < gfx.FLIScreens; s++ {
			o := (fr*gfx.FLIScreens + s) * 1000
			copy(img[l.screens[fr]+s*0x400:], scr[o:o+1000])
		}
		copy(img[l.bitmap[fr]:], bmp[fr*8000:(fr+1)*8000])
	}
	if l.colour >= 0 {
		copy(img[l.colour:], col)
	}
	if l.lineBg {
		for y := 0; y < 200; y++ {
			o := l.lineBgOff(y)
			img[o] = img[o]&0xF0 | m.LineBackground(y)
		}
	}
	if org != nil && org.format == format && bytes.Equal(img, org.unpacked) {
		return append([]byte(nil), org.file...), nil
	}
	if format == Funpaint {
		img[16] = 0 // not packed
	}
	return img, nil
}

// funpaintUnpack returns the unpacked image of a Funpaint file.
func funpaintUnpack(b []byte) ([]byte, error) {
	const name = "Funpaint"
	sig := fliLayouts[Funpaint].sig
	if len(b) < funpaintHeader || string(b[2:2+len(sig)]) != sig {
		return nil, bad(name, "no %q signature", sig)
	}
	if b[16] == 0 {
		if err := checkLen(name, b, funpaintLen); err != nil {
			return nil, err
		}
		return b, nil
	}
	out := make([]byte, funpaintLen)
	copy(out, b[:funpaintHeader])
	esc := b[17]
	o, i := funpaintHeader, funpaintHeader
	for o < funpaintLen {
		if i >= len(b) {
			return nil, bad(name, "packed data ends early")
		}
		v, n := b[i], 1
		i++
		if v == esc {
			if i+1 >= len(b) {
				return nil, bad(name, "packed data ends inside a run")
			}
			n, v = int(b[i]), b[i+1]
			i += 2
		}
		if o+n > funpaintLen {
			return nil, bad(name, "packed data overflows the picture")
		}
		for k := 0; k < n; k++ {
			out[o+k] = v
		}
		o += n
	}
	// The packer may end with empty runs (the escape byte and a count of
	// 0, the value cut off at the end of the file); anything else is data
	// that does not fit.
	for i < len(b) {
		if b[i] != esc || (i+1 < len(b) && b[i+1] != 0) {
			return nil, bad(name, "%d bytes after the packed picture", len(b)-i)
		}
		i += 3
	}
	return out, nil
}

// uifUnpack undoes the RLE that FLI Graph and the NUFLI Editor pack with:
// the stream is read backwards from the end of the file down to its third
// byte, the escape byte followed by a count (0: 256) and a value repeats
// the value, and the output is filled from out's end back to out[0]. It
// reads no more than the file and writes no more than out.
func uifUnpack(name string, b []byte, esc byte, out []byte) error {
	in := len(b)
	next := func() (byte, bool) {
		if in <= 2 {
			return 0, false
		}
		in--
		return b[in], true
	}
	for o := len(out) - 1; o >= 0; {
		v, ok := next()
		if !ok {
			return bad(name, "packed data ends early")
		}
		n := 1
		if v == esc {
			c, ok1 := next()
			v, ok = next()
			if !ok1 || !ok {
				return bad(name, "packed data ends inside a run")
			}
			n = int(c)
			if n == 0 {
				n = 256
			}
		}
		for ; n > 0 && o >= 0; n-- {
			out[o] = v
			o--
		}
	}
	return nil
}

// fliGraphUnpack returns the unpacked image of a packed FLI Graph file
// (the escape byte in the third byte), with the load address $3B00.
func fliGraphUnpack(b []byte) ([]byte, error) {
	const name = "FLI Graph"
	if len(b) < 5 {
		return nil, bad(name, "packed file of %d bytes", len(b))
	}
	out := make([]byte, fliLayouts[FLIGraph].size[0])
	out[0], out[1] = 0x00, 0x3B
	if err := uifUnpack(name, b, b[2], out[2:]); err != nil {
		return nil, err
	}
	return out, nil
}
