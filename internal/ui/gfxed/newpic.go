package gfxed

import "pagezero/internal/gfx"

// NewFLI makes an empty FLI, AFLI or IFLI picture with no file.
func NewFLI(tr Translator, mode gfx.FLIMode) (*Editor, error) {
	return NewEditor(tr, gfx.NewFLI(mode))
}

// NewNUFLIEditor makes an empty NUFLI picture with no file: black on white
// in every cell with the underlay in grey.
func NewNUFLIEditor(tr Translator) (*Editor, error) {
	return NewEditor(tr, gfx.NewNUFLI(1, 0, 11))
}

// NewTiles makes an empty tile/map project with no file: tiles of tw x th
// characters (0 for no tile system) and a map of mw x mh cells.
func NewTiles(tr Translator, mode gfx.TileMode, tw, th, mw, mh int) (*Editor, error) {
	m, err := gfx.NewTileMap(mode, tw, th, mw, mh)
	if err != nil {
		return nil, err
	}
	return NewEditor(tr, m)
}

// NewCharsetProject makes a tile/map project that is a charset with colours:
// no tiles, multicolour mode and a colour per character (a colour of 8 to 15
// makes a character multicolour, 0 to 7 hires), with a map of mw x mh
// characters.
func NewCharsetProject(tr Translator, mw, mh int) (*Editor, error) {
	m, err := gfx.NewTileMap(gfx.TileMulti, 0, 0, mw, mh)
	if err != nil {
		return nil, err
	}
	if err := m.SetMethod(gfx.ColourPerChar); err != nil {
		return nil, err
	}
	if err := m.SetCharAttr(0, byte(m.Colours()[gfx.TileChar])); err != nil {
		return nil, err
	}
	m.ClearHistory()
	return NewEditor(tr, m)
}

// OwnFormat reports whether the file name is one of the formats that hold a
// whole picture or project with its own layout (CharPad, FLI family, NUFLI),
// which are edited as the file and not as a range of raw bytes.
func OwnFormat(path string) bool {
	switch FormatOfPath(path) {
	case FormatCTM, FormatFLI, FormatNUFLI:
		return true
	}
	return false
}
