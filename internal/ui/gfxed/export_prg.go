package gfxed

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"

	"pagezero/internal/gfx"
	"pagezero/internal/gfx/display"
	"pagezero/internal/gfx/gfxfile"
	"pagezero/internal/gfx/source"
)

// fontCharset is the character set a text screen is shown with: the one
// selected for it.
func (e *Editor) fontCharset() (*gfx.Charset, error) {
	data := e.fontData()
	if data == nil {
		return nil, errors.New(e.tr.T("gfx_no_font"))
	}
	return gfx.NewCharsetFrom(append([]byte(nil), data[:gfx.CharsetBytes]...), false)
}

// charsetScreen is a text screen that shows all 256 characters of a charset
// in rows of 16, for its displayer.
func charsetScreen(cs *gfx.Charset) (*gfx.TextScreen, error) {
	screen, colour := make([]byte, gfx.Cells), make([]byte, gfx.Cells)
	for i := range colour {
		colour[i] = 1
	}
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			screen[y*gfx.Cols+x+2] = byte(y*16 + x)
		}
	}
	bg, _, mc1, mc2 := cs.Colours()
	mode := gfx.TextStandard
	if cs.Multi() {
		mode = gfx.TextMulticolour
		for i := range colour {
			colour[i] = 8 | 1
		}
	}
	return gfx.NewTextScreenFrom(mode, screen, colour, [5]byte{bg, bg, mc1, mc2, 0})
}

// PRG builds a program that shows the asset on a C64: a BASIC start line,
// the display code and the data. A text screen is shown with the character
// set selected for it, which becomes part of the program. A set read from the
// user's character ROM goes into the user's own file only; PRGNote says so.
func (e *Editor) PRG() ([]byte, error) {
	switch e.Kind {
	case KindBitmap:
		return display.Bitmap(e.bm)
	case KindScreen:
		cs, err := e.fontCharset()
		if err != nil {
			return nil, err
		}
		return display.Text(e.ts, cs)
	case KindCharset:
		ts, err := charsetScreen(e.cs)
		if err != nil {
			return nil, err
		}
		return display.Text(ts, e.cs)
	case KindSprites:
		pl := e.SpritePlacements()
		if len(pl) == 0 {
			return nil, errors.New(e.tr.T("gfx_prg_no_sprites"))
		}
		bg, _, _ := e.ss.Colours()
		return display.Sprites(e.ss, pl, bg, bg)
	case KindTiles:
		tw, th := 1, 1
		if e.tm.TileSystem() {
			tw, th = e.tm.TileSize()
		}
		return display.TileMap(e.tm, e.tiles.mapX*tw, e.tiles.mapY*th)
	case KindFLI:
		return display.FLI(e.fl)
	case KindNUFLI:
		return display.NUFLI(e.nf)
	}
	return nil, errors.New("no displayer for this kind of graphics")
}

// ExportPRG writes the displayer program of the asset to path.
func (e *Editor) ExportPRG(path string) error {
	b, err := e.PRG()
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, b)
}

// CName makes a C identifier from a file name: letters, digits and
// underscores, not starting with a digit.
func CName(path string) string {
	base := filepath.Base(strings.ReplaceAll(path, "\\", "/"))
	base = strings.TrimSuffix(base, filepath.Ext(base))
	var b []byte
	for i := 0; i < len(base) && len(b) < gfxfile.MaxCName; i++ {
		c := base[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '_':
			b = append(b, c)
		case c >= '0' && c <= '9':
			if len(b) == 0 {
				b = append(b, '_')
			}
			b = append(b, c)
		default:
			b = append(b, '_')
		}
	}
	if len(b) == 0 {
		return "screen"
	}
	return string(b)
}

// ExportC writes a text screen as C source: the screen codes, the colours and
// the macros of the mode. The character set is part of it only when it is a
// set of the user's own (never one read from the ROM). Lines end with CR LF
// on Windows.
func (e *Editor) ExportC(path string) error {
	if e.Kind != KindScreen {
		return errors.New("only a text screen is exported as C source")
	}
	opt := gfxfile.COptions{Name: CName(path), CRLF: runtime.GOOS == "windows"}
	if e.fontIdx < len(e.fonts) && !e.fonts[e.fontIdx].ROM {
		if cs, err := e.fontCharset(); err == nil {
			opt.Charset = cs
		}
	}
	b, err := gfxfile.WriteTextScreenC(e.ts, opt)
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, b)
}

// ExportAsm writes a text screen as an assembly include for the dialect: the
// mode and colours as constants and the screen and colour RAM data as rows of
// bytes under labels. Lines end with CR LF on Windows.
func (e *Editor) ExportAsm(path string, d source.Dialect) error {
	if e.Kind != KindScreen {
		return errors.New("only a text screen is exported as an assembly include")
	}
	b, err := gfxfile.WriteTextScreenAsm(e.ts, gfxfile.AsmOptions{Name: CName(path), Dialect: d, CRLF: runtime.GOOS == "windows"})
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, b)
}

// PRGNote is a line to show after a program was exported when there is
// something to know about it: a text screen drawn with a character set read
// from the ROM carries a copy of that ROM set. "" for none.
func (e *Editor) PRGNote() string {
	if e.Kind == KindScreen && e.fontIdx < len(e.fonts) && e.fonts[e.fontIdx].ROM && e.fontData() != nil {
		return e.tr.T("gfx_prg_rom_note")
	}
	return ""
}
