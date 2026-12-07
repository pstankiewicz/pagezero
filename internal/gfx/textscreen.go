package gfx

// Text screen size.
const (
	Cols  = 40
	Rows  = 25
	Cells = Cols * Rows
)

// TextMode is the VIC-II text mode of a screen.
type TextMode uint8

// The text modes.
const (
	// TextStandard: any of 256 characters, colour 0-15 per cell, one
	// background colour ($D021).
	TextStandard TextMode = iota
	// TextMulticolour: a colour 8-15 in colour RAM makes the cell
	// multicolour (colour 0-7 for the 11 pixels); backgrounds $D021-$D023.
	TextMulticolour
	// TextECM: 64 characters, the top two bits of the screen byte select one
	// of four backgrounds ($D021-$D024).
	TextECM
)

func (m TextMode) String() string {
	switch m {
	case TextMulticolour:
		return "text-mc"
	case TextECM:
		return "text-ecm"
	}
	return "text-standard"
}

// Cell is one text cell. Bg (0-3) is only used in ECM, where Code is 0-63.
type Cell struct {
	Code, Colour, Bg uint8
}

// TextScreen is a 40x25 text screen: screen codes, colour RAM and the
// background registers. As a Canvas a pixel is a cell and a value is
// screenByte | colour<<8; in ECM the screen byte is Bg<<6|Code.
type TextScreen struct {
	Core
}

const tsMode = 0

// NewTextScreen returns a screen of spaces in light blue on blue, light blue
// border (the C64 power-on look).
func NewTextScreen(mode TextMode) *TextScreen {
	s := &TextScreen{}
	s.init(PartScreen, PartColour, PartRegs)
	s.parts[PartScreen] = make([]byte, Cells)
	s.parts[PartColour] = make([]byte, Cells)
	s.parts[PartRegs] = []byte{14, 6, 0, 0, 0}
	s.parts[PartMeta] = []byte{byte(mode)}
	for i := range s.parts[PartScreen] {
		s.parts[PartScreen][i] = 32
		s.parts[PartColour][i] = 14
	}
	return s
}

// NewTextScreenFrom makes a screen from 1000 screen bytes, 1000 colour bytes
// (only the low nibble is meaningful) and the registers border, bg0..bg3.
func NewTextScreenFrom(mode TextMode, screen, colour []byte, regs [5]byte) (*TextScreen, error) {
	if mode > TextECM {
		return nil, ErrRange
	}
	s := NewTextScreen(mode)
	if err := s.replace(PartScreen, screen); err != nil {
		return nil, err
	}
	if err := s.replace(PartColour, colour); err != nil {
		return nil, err
	}
	for i, r := range regs {
		s.parts[PartRegs][i] = r // raw: upper nibbles are kept
	}
	s.markAll(PartRegs)
	s.ClearChanges()
	return s, nil
}

// Mode returns the text mode.
func (s *TextScreen) Mode() TextMode { return TextMode(s.parts[PartMeta][tsMode]) }

// SetMode changes the mode; the bytes stay (in ECM the top two bits of the
// screen bytes become the background selects).
func (s *TextScreen) SetMode(m TextMode) error {
	if m > TextECM {
		return ErrRange
	}
	s.poke(PartMeta, tsMode, byte(m))
	return nil
}

// Border returns the border colour.
func (s *TextScreen) Border() uint8 { return s.parts[PartRegs][0] & 15 }

// SetBorder sets the border colour (0-15).
func (s *TextScreen) SetBorder(c uint8) error {
	if c > 15 {
		return ErrRange
	}
	s.poke(PartRegs, 0, c)
	return nil
}

// Background returns background colour i (0-3; 0 is $D021, 1 and 2 are the
// multicolour colours $D022/$D023, 3 is $D024, ECM only).
func (s *TextScreen) Background(i int) uint8 {
	if i < 0 || i > 3 {
		return 0
	}
	return s.parts[PartRegs][1+i] & 15
}

// SetBackground sets background colour i (0-3) to c (0-15).
func (s *TextScreen) SetBackground(i int, c uint8) error {
	if i < 0 || i > 3 || c > 15 {
		return ErrRange
	}
	s.poke(PartRegs, 1+i, c)
	return nil
}

// Cell returns the cell at (x, y).
func (s *TextScreen) Cell(x, y int) (Cell, bool) {
	if x < 0 || y < 0 || x >= Cols || y >= Rows {
		return Cell{}, false
	}
	i := y*Cols + x
	b, col := s.parts[PartScreen][i], s.parts[PartColour][i]&15
	if s.Mode() == TextECM {
		return Cell{Code: b & 63, Bg: b >> 6, Colour: col}, true
	}
	return Cell{Code: b, Colour: col}, true
}

// CheckCell says whether a cell can be shown in the current mode.
func (s *TextScreen) CheckCell(x, y int, c Cell) error {
	if x < 0 || y < 0 || x >= Cols || y >= Rows || c.Colour > 15 {
		return ErrRange
	}
	if s.Mode() == TextECM {
		if c.Code > 63 {
			return constraint("gfx_rule_ecm_chars", "ECM mode has only 64 characters (code 0-63)", "")
		}
		if c.Bg > 3 {
			return constraint("gfx_rule_ecm_bg", "ECM has four backgrounds (0-3)", "")
		}
	} else if c.Bg != 0 {
		return constraint("gfx_rule_bg_ecm", "background select needs ECM mode", "")
	}
	return nil
}

// SetCell sets a cell.
func (s *TextScreen) SetCell(x, y int, c Cell) error {
	if err := s.CheckCell(x, y, c); err != nil {
		return err
	}
	b := c.Code
	if s.Mode() == TextECM {
		b |= c.Bg << 6
	}
	s.Begin()
	s.poke(PartScreen, y*Cols+x, b)
	s.poke(PartColour, y*Cols+x, c.Colour)
	s.End()
	return nil
}

// IsMulticolour reports whether the cell at (x, y) is drawn multicolour
// (multicolour mode and colour 8-15).
func (s *TextScreen) IsMulticolour(x, y int) bool {
	c, ok := s.Cell(x, y)
	return ok && s.Mode() == TextMulticolour && c.Colour >= 8
}

// EffectiveColour is the colour of the 11 pixels: the colour RAM nibble, or
// for a multicolour cell that nibble & 7.
func (s *TextScreen) EffectiveColour(x, y int) uint8 {
	c, ok := s.Cell(x, y)
	if !ok {
		return 0
	}
	if s.IsMulticolour(x, y) {
		return c.Colour & 7
	}
	return c.Colour
}

// Canvas interface: one pixel is one cell.

func (s *TextScreen) Kind() string     { return s.Mode().String() }
func (s *TextScreen) Size() (int, int) { return Cols, Rows }
func (s *TextScreen) PixelW() int      { return 1 }

func (s *TextScreen) At(x, y int) int {
	if x < 0 || y < 0 || x >= Cols || y >= Rows {
		return -1
	}
	i := y*Cols + x
	return int(s.parts[PartScreen][i]) | int(s.parts[PartColour][i]&15)<<8
}

func (s *TextScreen) Check(x, y, v int) error {
	if x < 0 || y < 0 || x >= Cols || y >= Rows || v < 0 || v > 0xFFF {
		return ErrRange
	}
	return nil
}

func (s *TextScreen) Set(x, y, v int) error {
	if err := s.Check(x, y, v); err != nil {
		return err
	}
	if s.At(x, y) == v {
		return nil // leaves unused upper colour nibbles alone
	}
	s.Begin()
	s.poke(PartScreen, y*Cols+x, byte(v))
	s.poke(PartColour, y*Cols+x, byte(v>>8))
	s.End()
	return nil
}

func (s *TextScreen) Write(x, y, w, h int, vals []int) error { return writeEach(s, x, y, w, h, vals) }

// ScreenCode returns the screen code of a typed character, or -1: the upper
// case set has @ A-Z [ pound ] and space..? as codes 0-63 (lower case
// letters type as upper case); the lower case set has a-z at 1-26 and A-Z at
// 65-90. reverse adds 128. Ported from the plugin's screenCode.
func ScreenCode(ch rune, lowerSet, reverse bool) int {
	code := -1
	switch {
	case ch == '@':
		code = 0
	case ch >= 'A' && ch <= 'Z':
		if lowerSet {
			code = int(ch)
		} else {
			code = int(ch) - 64
		}
	case ch >= 'a' && ch <= 'z':
		code = int(ch) - 96
	case ch == '[':
		code = 27
	case ch == '£':
		code = 28
	case ch == ']':
		code = 29
	case ch >= 32 && ch <= 63:
		code = int(ch)
	}
	if code < 0 {
		return -1
	}
	if reverse {
		code |= 128
	}
	return code
}
