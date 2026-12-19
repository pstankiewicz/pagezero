package view

import (
	"image"
	"sync"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"pagezero/internal/c64/pettext"
	"pagezero/internal/c64/pixfont"
	"pagezero/internal/editor/buffer"
)

// The built-in pixel font and the PETSCII cells.
//
// With PixelFont on, every character that the font has a glyph for is drawn
// from its 8 x 8 bitmap on the grid of the editor, whose cell is then 8
// pixel units wide. Without it the editor uses Go Mono, and only the cell
// runes of PETSCII (see package pettext) are drawn from bitmaps, centred in
// the cell of the text font. A bitmap is drawn as filled rectangles, one
// per run of set pixels in a row, at whole pixels.

// SetPixelFont turns the built-in C64-style font on or off.
func (e *Editor) SetPixelFont(on bool) {
	if e.PixelFont != on {
		e.PixelFont = on
		e.advance = 0 // measure again
		e.box = nil
	}
}

// SetPetscii tells the editor the PETSCII facts of its file: lang says how
// strings carry PETSCII (pettext.None for a language without), dialect is the
// assembler of an assembly file, show draws escapes and letters in strings as
// C64 characters, and lower picks the lower case character set for them.
func (e *Editor) SetPetscii(lang pettext.Mode, dialect string, show, lower bool) {
	e.PetsciiLang, e.PetsciiDialect = lang, dialect
	e.Petscii = pettext.Options{Lower: lower}
	if show {
		e.Petscii.Mode = lang
	}
	e.box = nil
}

// SetPetsciiKeys turns the C64 keyboard on or off: Ctrl+1..8 and Ctrl+9/0
// type the colour and reverse codes, Alt+letter the Commodore graphic and
// Alt+Shift+letter the shifted graphic, Alt+1..8 the second row of colours.
func (e *Editor) SetPetsciiKeys(on bool) { e.PetsciiKeys = on }

// InsertPetscii types a PETSCII code at every caret in the form the file's
// language reads (see pettext.InsertText). It reports false when the
// language has no way to carry the code at the caret.
func (e *Editor) InsertPetscii(code byte) bool {
	line, col := e.Buf.LineOf(e.prim().head)
	text := e.Buf.Line(line, nil)
	if len(text) > 4000 {
		return false
	}
	s, ok := pettext.InsertText(code, e.PetsciiLang, e.PetsciiDialect, pettext.InString(text, col))
	if !ok {
		return false
	}
	e.box = nil
	e.typeText([]byte(s), buffer.Other)
	return true
}

// PetsciiKey types the PETSCII code of a key the window would otherwise take
// as a shortcut (Ctrl+1..4 select an editor group on Windows and Linux) and
// reports whether it did.
func (e *Editor) PetsciiKey(ev key.Event) bool {
	if !e.petsciiKey(ev) {
		return false
	}
	e.dropEdit = true
	return true
}

// petsciiKey types the PETSCII code of a C64 keyboard combination.
func (e *Editor) petsciiKey(ev key.Event) bool {
	if !e.PetsciiKeys || e.PetsciiLang == pettext.None || len(ev.Name) != 1 {
		return false
	}
	alt, ctrl := ev.Modifiers.Contain(key.ModAlt), ev.Modifiers.Contain(key.ModCtrl)
	shift := ev.Modifiers.Contain(key.ModShift)
	name := string(ev.Name)
	var code byte
	var ok bool
	switch {
	case ctrl && !alt && !shift:
		code, ok = pettext.KeyCode(name, true, false, false)
	case alt && !ctrl && name[0] >= '1' && name[0] <= '8':
		code, ok = pettext.KeyCode(name, false, true, false)
	case alt && !ctrl && shift:
		code, ok = pettext.KeyCode(name, false, false, true)
	case alt && !ctrl:
		code, ok = pettext.KeyCode(name, false, true, false)
	}
	if !ok {
		return false
	}
	e.InsertPetscii(code)
	return true
}

// pixUnit is the size of one font pixel in screen pixels for the pixel font
// grid: the font fills about the height of the text.
func pixUnit(textPx, lineH int) int {
	u := (textPx*105/100 + 4) / pixfont.Cell
	for u > 1 && u*pixfont.Cell > lineH {
		u--
	}
	return max(u, 1)
}

// hasCells reports whether s holds a cell rune (UTF-8 U+E000..U+E1FF starts
// with 0xEE).
func hasCells(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == 0xEE {
			return true
		}
	}
	return false
}

// pixText draws s on the editor's grid, one rune per column, with its top
// left at (x, y) within the current transform; y is the top of the line. Runes
// without a glyph of ours go to the text font.
func (e *Editor) pixText(gtx layout.Context, l widget.Label, s string, x float32, y int, mat op.CallOp) {
	adv := float32(e.advance) / 64
	col := 0
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		px := x + float32(col)*adv
		if r != ' ' {
			if bm, ok := e.runeBitmap(r); ok {
				u := e.pixelUnit(gtx)
				span := adv
				if !e.PixelFont && pettext.IsCell(r) {
					span = adv * float32(max(e.cellCols, 1))
				}
				w := u * pixfont.Cell
				cx := int(px + (span-float32(w))/2 + 0.5)
				cy := y + (e.lineH-w)/2
				drawBitmap(gtx, bm, u, cx, cy, mat)
			} else {
				e.drawFallback(gtx, l, s[i:i+n], px, y, mat)
			}
		}
		col++
		i += n
	}
}

// runeBitmap finds the bitmap to draw for r: always for cells, for other
// characters only with the pixel font on.
func (e *Editor) runeBitmap(r rune) (pixfont.Bitmap, bool) {
	if pettext.IsCell(r) {
		return pettext.Bitmap(r)
	}
	if !e.PixelFont {
		return pixfont.Bitmap{}, false
	}
	return pixfont.Glyph(r)
}

func (e *Editor) pixelUnit(gtx layout.Context) int {
	return pixUnit(gtx.Sp(e.TextSize), e.lineH)
}

// drawFallback draws one rune with the text font in its cell.
func (e *Editor) drawFallback(gtx layout.Context, l widget.Label, s string, x float32, y int, mat op.CallOp) {
	dy := (e.lineH - gtx.Sp(e.TextSize)*13/10) / 2
	t := op.Affine(f32.AffineId().Offset(f32.Pt(x, float32(y+dy)))).Push(gtx.Ops)
	l.Layout(e.labelBox(gtx, x), e.Shaper, MonoFont, e.TextSize, s, mat)
	t.Pop()
}

// pathKey identifies the outline of one glyph at one pixel size.
type pathKey struct {
	bm uint64
	u  int
}

// pathCache keeps the outlines of glyphs, recorded once in their own Ops
// (never reset, so frames may refer to them), so drawing a glyph costs one
// call op instead of building its path again. It stops growing at
// maxCachedPaths; glyphs beyond that are built every time.
var pathCache = struct {
	sync.Mutex
	ops   op.Ops
	paths map[pathKey]clip.PathSpec
	empty map[pathKey]bool
}{paths: map[pathKey]clip.PathSpec{}, empty: map[pathKey]bool{}}

const maxCachedPaths = 8192

// glyphPath returns the outline of a glyph; ok is false for an empty one.
func glyphPath(ops *op.Ops, bm pixfont.Bitmap, u int) (spec clip.PathSpec, ok bool) {
	k := pathKey{bm.Key(), u}
	pathCache.Lock()
	defer pathCache.Unlock()
	if pathCache.empty[k] {
		return clip.PathSpec{}, false
	}
	if sp, hit := pathCache.paths[k]; hit {
		return sp, true
	}
	target := ops
	cache := len(pathCache.paths)+len(pathCache.empty) < maxCachedPaths
	if cache {
		target = &pathCache.ops
	}
	spec, ok = buildPath(target, bm, u)
	if cache {
		if ok {
			pathCache.paths[k] = spec
		} else {
			pathCache.empty[k] = true
		}
	}
	return spec, ok
}

// buildPath records the outline of a glyph: one rectangle per run of set
// pixels in a row, so nothing is drawn between whole pixels.
func buildPath(ops *op.Ops, bm pixfont.Bitmap, u int) (clip.PathSpec, bool) {
	var p clip.Path
	p.Begin(ops)
	drew := false
	for row := 0; row < pixfont.Cell; row++ {
		bits := bm[row]
		for c := 0; c < pixfont.Cell; {
			if bits&(0x80>>uint(c)) == 0 {
				c++
				continue
			}
			s := c
			for c < pixfont.Cell && bits&(0x80>>uint(c)) != 0 {
				c++
			}
			x0, x1 := float32(s*u), float32(c*u)
			y0, y1 := float32(row*u), float32((row+1)*u)
			p.MoveTo(f32.Pt(x0, y0))
			p.LineTo(f32.Pt(x1, y0))
			p.LineTo(f32.Pt(x1, y1))
			p.LineTo(f32.Pt(x0, y1))
			p.Close()
			drew = true
		}
	}
	return p.End(), drew
}

// drawBitmap paints a glyph with its top left corner at (x, y); u is the
// size of one font pixel.
func drawBitmap(gtx layout.Context, bm pixfont.Bitmap, u, x, y int, mat op.CallOp) {
	spec, ok := glyphPath(gtx.Ops, bm, u)
	if !ok {
		return
	}
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	defer clip.Outline{Path: spec}.Op().Push(gtx.Ops).Pop()
	mat.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

// DrawCell paints the glyph of a PETSCII cell rune (or of a character of the
// pixel font) with its top left corner at (x, y), u screen pixels per font
// pixel, in colour mat. It is for the picker of the window.
func DrawCell(gtx layout.Context, r rune, u, x, y int, mat op.CallOp) {
	bm, ok := pettext.Bitmap(r)
	if !ok {
		bm, ok = pixfont.Glyph(r)
	}
	if ok {
		drawBitmap(gtx, bm, u, x, y, mat)
	}
}
