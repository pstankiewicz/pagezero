package gfxfile

import (
	"bytes"

	"pagezero/internal/gfx"
)

// CharPad .ctm files, versions 1 to 7.
//
// The layouts follow the file format descriptions of CharPad (Subchrist
// Software), "CTM File Format, Version 1" to "Version 7", as shipped with
// CharPad 1.0, 1.7, 1.8, 2.0-2.7 (the Free Edition 2.7.2 help): versions 1-4
// have a fixed header with tile data and 8-bit maps (versions 1-3 have square
// tiles of at most 5x5 cells, version 4 any rectangle up to 5x5, version 2
// stores a material byte after the 8 rows of each character, version 4 has
// one attribute byte per character); version 5 has a 20 byte header, 16-bit
// maps and tile counts; versions 6 and 7 have a short header and blocks
// that start with a marker (0xDA, 0xBn), tile colours, tags and names, and
// version 7 adds the extended colour mode and a fifth colour. Newer files
// (CharPad Pro, versions 8 and 9) are not read.
//
// A file is read into a gfx.TileMap that keeps what the editor does not
// show (reserved bytes, unknown flag bits, the version), so that a file
// written again is byte-identical when nothing was changed. Files with bytes
// after the map are refused: the formats do not have any.

// CTMMagic starts every file.
var ctmMagic = [3]byte{'C', 'T', 'M'}

// IsCTM reports whether b starts like a CharPad file.
func IsCTM(b []byte) bool { return len(b) >= 4 && [3]byte(b[:3]) == ctmMagic }

type ctmReader struct {
	b   []byte
	pos int
	err error
}

func (r *ctmReader) take(n int) []byte {
	if r.err != nil {
		return nil
	}
	if n < 0 || n > len(r.b)-r.pos {
		r.err = bad("CharPad", "the file ends before its data (needs %d more bytes at %d)", n, r.pos)
		return nil
	}
	s := r.b[r.pos : r.pos+n]
	r.pos += n
	return s
}

func (r *ctmReader) u8() int {
	if s := r.take(1); s != nil {
		return int(s[0])
	}
	return 0
}

func (r *ctmReader) u16() int {
	if s := r.take(2); s != nil {
		return int(s[0]) | int(s[1])<<8
	}
	return 0
}

// marker reads a block marker of versions 6 and 7: 0xDA and 0xBn.
func (r *ctmReader) marker() {
	if s := r.take(2); s != nil && (s[0] != 0xDA || s[1]>>4 != 0xB) {
		r.err = bad("CharPad", "bad block marker %02X %02X at %d", s[0], s[1], r.pos-2)
	}
}

// widen turns one byte per cell into 16 bit little endian cells.
func widen(b []byte) []byte {
	out := make([]byte, 2*len(b))
	for i, v := range b {
		out[2*i] = v
	}
	return out
}

// sequence is the tile data of an expanded character set: 0, 1, 2, ...
func sequence(n int) []byte {
	out := make([]byte, 2*n)
	for i := 0; i < n; i++ {
		out[2*i], out[2*i+1] = byte(i), byte(i>>8)
	}
	return out
}

// ReadCTM reads a CharPad project.
func ReadCTM(b []byte) (*gfx.TileMap, error) {
	if len(b) > MaxInput {
		return nil, bad("CharPad", "file too large")
	}
	if !IsCTM(b) {
		return nil, bad("CharPad", "not a CTM file")
	}
	v := int(b[3])
	if v < gfx.TileVersionMin || v > gfx.TileVersionMax {
		return nil, bad("CharPad", "version %d is not supported (versions 1 to 7 are)", v)
	}
	r := &ctmReader{b: b, pos: 4}
	d := gfx.TileMapData{Version: byte(v)}
	switch {
	case v <= 4:
		readCTMOld(r, &d, v)
	case v == 5:
		readCTM5(r, &d)
	default:
		readCTM67(r, &d, v)
	}
	if r.err != nil {
		return nil, r.err
	}
	if r.pos != len(b) {
		return nil, bad("CharPad", "%d bytes follow the map", len(b)-r.pos)
	}
	if d.Mode > byte(gfx.TileECM) {
		return nil, bad("CharPad", "screen mode %d", d.Mode)
	}
	if d.Method > 2 {
		return nil, bad("CharPad", "colouring method %d", d.Method)
	}
	t := gfx.NewTileMapEmpty()
	if err := t.Load(d); err != nil {
		return nil, bad("CharPad", "%v", err)
	}
	return t, nil
}

// fits checks that n more bytes are in the file, before anything of that size
// is allocated: a header cannot make the reader allocate more than the file.
func (r *ctmReader) fits(n int) bool {
	if r.err != nil {
		return false
	}
	if n < 0 || n > len(r.b)-r.pos {
		r.err = bad("CharPad", "the header promises more data than the file has")
		return false
	}
	return true
}

func readCTMOld(r *ctmReader, d *gfx.TileMapData, v int) {
	copy(d.Colours[:4], r.take(4))
	d.Colours[gfx.TileChar], d.Colours[gfx.TileBg4] = d.Colours[3], 0
	d.Method = byte(r.u8())
	mc := r.u8()
	d.Flags = byte(mc)
	if mc != 0 {
		d.Mode = byte(gfx.TileMulti)
	}
	var nc, nt, tw, th, mw, mh int
	switch v {
	case 1, 2, 3:
		mw, mh = r.u16(), r.u16()
		if v == 1 {
			nc, nt = r.u8()+1, r.u8()+1
			tw, th = 4, 4
			copy(d.Reserved[:], r.take(4))
		} else {
			nc, nt = r.u16()+1, r.u8()+1
			tw = r.u8()
			th = tw
			if v == 2 {
				copy(d.Reserved[:2], r.take(2))
			} else {
				d.CharEx = r.u8() != 0
				copy(d.Reserved[:1], r.take(1))
			}
		}
	case 4:
		nc, nt = r.u16()+1, r.u8()+1
		tw, th = r.u8(), r.u8()
		mw, mh = r.u16(), r.u16()
		d.CharEx = r.u8() != 0
		copy(d.Reserved[:], r.take(4))
	}
	if r.err != nil {
		return
	}
	if tw < 1 || th < 1 {
		r.err = bad("CharPad", "tile size %dx%d", tw, th)
		return
	}
	cells := tw * th
	d.TileSystem, d.TileW, d.TileH, d.MapW, d.MapH = true, tw, th, mw, mh
	// characters
	if v == 2 {
		if !r.fits(nc * 9) {
			return
		}
		d.Chars = make([]byte, 0, nc*8)
		d.CharAttr = make([]byte, nc)
		for i := 0; i < nc; i++ {
			c := r.take(9)
			d.Chars = append(d.Chars, c[:8]...)
			d.CharAttr[i] = c[8] << 4 // the material is the high nibble
			if c[8] > 15 {
				r.err = bad("CharPad", "material %d", c[8])
				return
			}
		}
	} else {
		if !r.fits(nc * 8) {
			return
		}
		d.Chars = append([]byte(nil), r.take(nc*8)...)
		d.CharAttr = make([]byte, nc)
		if v == 4 {
			if !r.fits(nc) {
				return
			}
			copy(d.CharAttr, r.take(nc))
		}
	}
	// tile data
	switch {
	case v == 1:
		if !r.fits(nt * cells) {
			return
		}
		d.Tiles = widen(r.take(nt * cells))
	case d.CharEx && v >= 3:
		d.Tiles = sequence(nt * cells)
	default:
		if !r.fits(2 * nt * cells) {
			return
		}
		d.Tiles = append([]byte(nil), r.take(2*nt*cells)...)
	}
	// cell attributes and tile colours
	switch v {
	case 1:
		if d.Method == 2 {
			if !r.fits(nt * cells) {
				return
			}
			d.CellAttr = append([]byte(nil), r.take(nt*cells)...)
		}
		if d.Method == 1 {
			if !r.fits(nt) {
				return
			}
			d.TileColour = append([]byte(nil), r.take(nt)...)
		}
	case 2:
		if d.Method == 1 {
			if !r.fits(nt) {
				return
			}
			d.TileColour = append([]byte(nil), r.take(nt)...)
		}
		if d.Method == 2 {
			if !r.fits(nt * cells) {
				return
			}
			d.CellAttr = append([]byte(nil), r.take(nt*cells)...)
		}
	default:
		if !r.fits(nt * cells) {
			return
		}
		d.CellAttr = append([]byte(nil), r.take(nt*cells)...)
		if d.Method == 1 {
			if !r.fits(nt) {
				return
			}
			d.TileColour = append([]byte(nil), r.take(nt)...)
		}
	}
	if !r.fits(mw * mh) {
		return
	}
	d.Map = widen(r.take(mw * mh))
}

func readCTM5(r *ctmReader, d *gfx.TileMapData) {
	copy(d.Colours[:4], r.take(4))
	d.Colours[gfx.TileChar], d.Colours[gfx.TileBg4] = d.Colours[3], 0
	d.Method = byte(r.u8())
	flags := r.u8()
	d.Flags = byte(flags)
	d.TileSystem, d.CharEx = flags&1 != 0, flags&2 != 0
	if flags&4 != 0 {
		d.Mode = byte(gfx.TileMulti)
	}
	nc, nt := r.u16()+1, r.u16()+1
	tw, th := r.u8(), r.u8()
	mw, mh := r.u16(), r.u16()
	if r.err != nil {
		return
	}
	if d.TileSystem && (tw < 1 || th < 1) {
		r.err = bad("CharPad", "tile size %dx%d", tw, th)
		return
	}
	d.TileW, d.TileH, d.MapW, d.MapH, d.HdrTiles = tw, th, mw, mh, nt-1
	if !r.fits(nc * 9) {
		return
	}
	d.Chars = append([]byte(nil), r.take(nc*8)...)
	d.CharAttr = append([]byte(nil), r.take(nc)...)
	cells := tw * th
	switch {
	case !d.TileSystem:
		// the file has no tile data, whatever the header says
	case d.CharEx:
		d.Tiles = sequence(nt * cells)
	default:
		if !r.fits(2 * nt * cells) {
			return
		}
		d.Tiles = append([]byte(nil), r.take(2*nt*cells)...)
	}
	if d.TileSystem && d.Method == 1 {
		if !r.fits(nt) {
			return
		}
		d.TileColour = append([]byte(nil), r.take(nt)...)
	}
	if !r.fits(2 * mw * mh) {
		return
	}
	d.Map = append([]byte(nil), r.take(2*mw*mh)...)
}

func readCTM67(r *ctmReader, d *gfx.TileMapData, v int) {
	if v == 7 {
		copy(d.Colours[:], r.take(5))
		d.Method = byte(r.u8())
		d.Mode = byte(r.u8())
		d.Flags = byte(r.u8())
		d.TileSystem = d.Flags&1 != 0
	} else {
		copy(d.Colours[:4], r.take(4))
		d.Colours[gfx.TileChar], d.Colours[gfx.TileBg4] = d.Colours[3], 0
		d.Method = byte(r.u8())
		d.Flags = byte(r.u8())
		d.TileSystem = d.Flags&2 != 0
		if d.Flags&1 != 0 {
			d.Mode = byte(gfx.TileMulti)
		}
	}
	r.marker()
	nc := r.u16() + 1
	if !r.fits(nc * 8) {
		return
	}
	d.Chars = append([]byte(nil), r.take(nc*8)...)
	r.marker()
	if !r.fits(nc) {
		return
	}
	d.CharAttr = append([]byte(nil), r.take(nc)...)
	d.TileW, d.TileH = 1, 1
	if d.TileSystem {
		r.marker()
		nt := r.u16() + 1
		tw, th := r.u8(), r.u8()
		if r.err != nil {
			return
		}
		if tw < 1 || th < 1 {
			r.err = bad("CharPad", "tile size %dx%d", tw, th)
			return
		}
		d.TileW, d.TileH = tw, th
		if !r.fits(2 * nt * tw * th) {
			return
		}
		d.Tiles = append([]byte(nil), r.take(2*nt*tw*th)...)
		if d.Method == 1 {
			r.marker()
			if !r.fits(nt) {
				return
			}
			d.TileColour = append([]byte(nil), r.take(nt)...)
		}
		r.marker()
		if !r.fits(nt) {
			return
		}
		d.TileTag = append([]byte(nil), r.take(nt)...)
		r.marker()
		start := r.pos
		for i := 0; i < nt && r.err == nil; i++ {
			end := bytes.IndexByte(r.b[r.pos:], 0)
			if end < 0 || end > 255 {
				r.err = bad("CharPad", "tile name %d is not terminated", i)
				return
			}
			r.pos += end + 1
		}
		d.TileNames = append([]byte{}, r.b[start:r.pos]...)
	}
	r.marker()
	d.MapW, d.MapH = r.u16(), r.u16()
	if !r.fits(2 * d.MapW * d.MapH) {
		return
	}
	d.Map = append([]byte(nil), r.take(2*d.MapW*d.MapH)...)
}

// ---- writing ----

type ctmWriter struct{ b []byte }

func (w *ctmWriter) u8(v int)      { w.b = append(w.b, byte(v)) }
func (w *ctmWriter) u16(v int)     { w.b = append(w.b, byte(v), byte(v>>8)) }
func (w *ctmWriter) put(b []byte)  { w.b = append(w.b, b...) }
func (w *ctmWriter) marker(n *int) { w.b = append(w.b, 0xDA, 0xB0|byte(*n&15)); *n++ }
func flag(on bool, bit byte) byte {
	if on {
		return bit
	}
	return 0
}

func b2i(on bool) int {
	if on {
		return 1
	}
	return 0
}

func narrow(b []byte) []byte {
	out := make([]byte, len(b)/2)
	for i := range out {
		out[i] = b[2*i]
	}
	return out
}

// isSequence reports whether tile data is 0, 1, 2, ...
func isSequence(b []byte) bool { return bytes.Equal(b, sequence(len(b)/2)) }

// WriteCTM writes the project in the file format version it has.
func WriteCTM(t *gfx.TileMap) ([]byte, error) {
	v := t.Version()
	if err := t.CheckVersion(v); err != nil {
		return nil, err
	}
	d := t.Data()
	nc, nt := len(d.Chars)/8, 0
	cells := d.TileW * d.TileH
	if cells > 0 {
		nt = len(d.Tiles) / (2 * cells)
	}
	multi := d.Mode == byte(gfx.TileMulti)
	w := &ctmWriter{b: []byte{'C', 'T', 'M', byte(v)}}
	switch {
	case v <= 4:
		w.put(d.Colours[:4])
		w.b[len(w.b)-1] = d.Colours[gfx.TileChar]
		w.u8(int(d.Method))
		mc := d.Flags
		if multi != (mc != 0) {
			mc = byte(b2i(multi))
		}
		w.u8(int(mc))
		charex := d.CharEx && isSequence(d.Tiles)
		switch v {
		case 1, 2, 3:
			w.u16(d.MapW)
			w.u16(d.MapH)
			if v == 1 {
				w.u8(nc - 1)
				w.u8(nt - 1)
				w.put(d.Reserved[:4])
			} else {
				w.u16(nc - 1)
				w.u8(nt - 1)
				w.u8(d.TileW)
				if v == 2 {
					w.put(d.Reserved[:2])
				} else {
					w.u8(b2i(charex))
					w.put(d.Reserved[:1])
				}
			}
		case 4:
			w.u16(nc - 1)
			w.u8(nt - 1)
			w.u8(d.TileW)
			w.u8(d.TileH)
			w.u16(d.MapW)
			w.u16(d.MapH)
			w.u8(b2i(charex))
			w.put(d.Reserved[:])
		}
		if v == 2 {
			for i := 0; i < nc; i++ {
				w.put(d.Chars[i*8 : i*8+8])
				w.u8(int(d.CharAttr[i] >> 4))
			}
		} else {
			w.put(d.Chars)
			if v == 4 {
				w.put(d.CharAttr)
			}
		}
		switch {
		case v == 1:
			w.put(narrow(d.Tiles))
		case !(charex && v >= 3):
			w.put(d.Tiles)
		}
		cellAttr := d.CellAttr
		if len(cellAttr) != nt*cells {
			cellAttr = make([]byte, nt*cells)
			copy(cellAttr, d.CellAttr)
		}
		tileCol := padTo(d.TileColour, nt)
		switch v {
		case 1:
			if d.Method == 2 {
				w.put(cellAttr)
			}
			if d.Method == 1 {
				w.put(tileCol)
			}
		case 2:
			if d.Method == 1 {
				w.put(tileCol)
			}
			if d.Method == 2 {
				w.put(cellAttr)
			}
		default:
			w.put(cellAttr)
			if d.Method == 1 {
				w.put(tileCol)
			}
		}
		w.put(narrow(d.Map))
	case v == 5:
		w.put(d.Colours[:4])
		w.b[len(w.b)-1] = d.Colours[gfx.TileChar]
		w.u8(int(d.Method))
		charex := d.CharEx && isSequence(d.Tiles)
		fl := d.Flags &^ 7
		fl |= flag(d.TileSystem, 1) | flag(charex, 2) | flag(multi, 4)
		w.u8(int(fl))
		w.u16(nc - 1)
		if d.TileSystem {
			w.u16(nt - 1)
		} else {
			w.u16(d.HdrTiles)
		}
		w.u8(d.TileW)
		w.u8(d.TileH)
		w.u16(d.MapW)
		w.u16(d.MapH)
		w.put(d.Chars)
		w.put(d.CharAttr)
		if d.TileSystem && !charex {
			w.put(d.Tiles)
		}
		if d.TileSystem && d.Method == 1 {
			w.put(padTo(d.TileColour, nt))
		}
		w.put(d.Map)
	default:
		n := 0
		if v == 7 {
			w.put(d.Colours[:])
			w.u8(int(d.Method))
			w.u8(int(d.Mode))
			w.u8(int(d.Flags&^1 | flag(d.TileSystem, 1)))
		} else {
			w.put(d.Colours[:4])
			w.b[len(w.b)-1] = d.Colours[gfx.TileChar]
			w.u8(int(d.Method))
			w.u8(int(d.Flags&^3 | flag(multi, 1) | flag(d.TileSystem, 2)))
		}
		w.marker(&n)
		w.u16(nc - 1)
		w.put(d.Chars)
		w.marker(&n)
		w.put(d.CharAttr)
		if d.TileSystem {
			w.marker(&n)
			w.u16(nt - 1)
			w.u8(d.TileW)
			w.u8(d.TileH)
			w.put(d.Tiles)
			if d.Method == 1 {
				w.marker(&n)
				w.put(padTo(d.TileColour, nt))
			}
			w.marker(&n)
			w.put(padTo(d.TileTag, nt))
			w.marker(&n)
			names := d.TileNames
			cnt := bytes.Count(names, []byte{0})
			w.put(names)
			for ; cnt < nt; cnt++ {
				w.u8(0)
			}
		}
		w.marker(&n)
		w.u16(d.MapW)
		w.u16(d.MapH)
		w.put(d.Map)
	}
	return w.b, nil
}

func padTo(b []byte, n int) []byte {
	if len(b) >= n {
		return b[:n]
	}
	return append(append([]byte(nil), b...), make([]byte, n-len(b))...)
}
