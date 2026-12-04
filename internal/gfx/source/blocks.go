package source

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"pagezero/internal/toolchain"
)

// Sizes of the C64's graphics data.
const (
	CharBytes    = 8
	MaxChars     = 256
	CharsetBytes = CharBytes * MaxChars
	Cols, Rows   = 40, 25
	Cells        = Cols * Rows
	SpriteBytes  = 64
	BitmapBytes  = 8000

	DefaultColor      = 14 // light blue: the C64's text after power-on
	DefaultBorder     = 14
	DefaultBackground = 6
)

// Directive is the byte directive written for new data: !byte (ACME), dc.b
// (DASM), .byte (the others).
func Directive(d Dialect) string {
	switch d {
	case ACME:
		return "!byte"
	case DASM:
		return "dc.b"
	}
	return ".byte"
}

// CommentMark is the comment mark of a dialect.
func CommentMark(d Dialect) string {
	if d == KickAss || d == C {
		return "//"
	}
	return ";"
}

// GuessDialect picks the dialect to write in when the assembler is not
// known: !byte lines (or no data directive at all) give ACME, dc.b gives
// DASM, .byte lines give KickAssembler when the text has // comments and no
// ';', else ca65's way (.byte, ; comments, name: labels), which 64tass reads
// too.
func GuessDialect(text string) Dialect {
	s, e, ok := findDirective(text)
	if !ok || text[s] == '!' {
		return ACME
	}
	if strings.EqualFold(text[s:e], "dc.b") {
		return DASM
	}
	if strings.Contains(text, "//") && !strings.Contains(text, ";") {
		return KickAss
	}
	return CA65
}

// DialectFor chooses the dialect of a file from its name and text: BASIC
// for .bas and .sbas, C for .c and .h, the detected assembler, else
// GuessDialect.
func DialectFor(path, text string) Dialect {
	base := path
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}
	ext := ""
	if i := strings.LastIndexByte(base, '.'); i >= 0 {
		ext = strings.ToLower(base[i:])
	}
	switch ext {
	case ".bas", ".sbs", ".tsb", ".sbas":
		return BASIC
	case ".c", ".h":
		return C
	}
	if k := toolchain.Detect(text, ext); k != "" {
		return Dialect(k)
	}
	return GuessDialect(text)
}

// UniqueName returns stem, or stem2, stem3 ... when the text already has
// that word (not preceded by a word character, '.' or '@', not followed by
// a word character).
func UniqueName(text, stem string) string {
	for n := 1; n < 100; n++ {
		name := stem
		if n > 1 {
			name = stem + strconv.Itoa(n)
		}
		if !hasWord(text, name) {
			return name
		}
	}
	return stem + "_new"
}

func isWordRune(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

func hasWord(text, name string) bool {
	if name == "" {
		return false
	}
	for from := 0; from < len(text); {
		i := strings.Index(text[from:], name)
		if i < 0 {
			return false
		}
		at := from + i
		end := at + len(name)
		okBefore := true
		if at > 0 {
			r, _ := utf8.DecodeLastRuneInString(text[:at])
			okBefore = !isWordRune(r) && r != '.' && r != '@'
		}
		okAfter := true
		if end < len(text) {
			r, _ := utf8.DecodeRuneInString(text[end:])
			okAfter = !isWordRune(r)
		}
		if okBefore && okAfter {
			return true
		}
		from = at + 1
	}
	return false
}

// Screen is a 40 x 25 text screen: screen codes, colour RAM, and the border
// and background colours.
type Screen struct {
	Chars, Colors      []byte
	Border, Background byte
}

// BlankScreen is a screen of spaces in light blue.
func BlankScreen() Screen {
	s := Screen{Chars: make([]byte, Cells), Colors: make([]byte, Cells), Border: DefaultBorder, Background: DefaultBackground}
	for i := range s.Chars {
		s.Chars[i], s.Colors[i] = 32, DefaultColor
	}
	return s
}

// ScreenOf reads a screen from 1000, 2000 or 2002 values (colours default
// to light blue without them).
func ScreenOf(values []byte) Screen {
	s := Screen{Border: DefaultBorder, Background: DefaultBackground}
	s.Chars = append([]byte(nil), values[:min(len(values), Cells)]...)
	for len(s.Chars) < Cells {
		s.Chars = append(s.Chars, 32)
	}
	if len(values) > Cells {
		for _, v := range values[Cells:min(len(values), 2*Cells)] {
			s.Colors = append(s.Colors, v&0x0F)
		}
	}
	for len(s.Colors) < Cells {
		s.Colors = append(s.Colors, DefaultColor)
	}
	if len(values) >= 2*Cells+2 {
		s.Border, s.Background = values[2*Cells]&0x0F, values[2*Cells+1]&0x0F
	}
	return s
}

// CharsetOf returns 2048 bytes: values padded with empty characters.
func CharsetOf(values []byte) []byte {
	out := make([]byte, CharsetBytes)
	copy(out, values)
	return out
}

// Found is the data an editor works on: one or two segments of a block (a
// screen is the screen codes and the colours) and the dialect.
type Found struct {
	Segments []Segment
	Dialect  Dialect
}

// Values returns the values of all segments in order.
func (f *Found) Values() []byte {
	var out []byte
	for i := range f.Segments {
		out = append(out, f.Segments[i].Values...)
	}
	return out
}

// Start is the offset where the first segment starts.
func (f *Found) Start() int { return f.Segments[0].Start }

// End is the offset where the last segment ends.
func (f *Found) End() int { return f.Segments[len(f.Segments)-1].End }

// PickCharset reads the caret's segment as a charset: 8 to 2048 bytes, a
// multiple of 8.
func PickCharset(b *Block) (*Found, bool) {
	seg := b.Segments[b.Caret]
	n := len(seg.Values)
	if n == 0 || n%CharBytes != 0 || n > CharsetBytes {
		return nil, false
	}
	return &Found{Segments: []Segment{seg}, Dialect: b.Dialect}, true
}

// PickScreen reads the caret's segment as a screen (1000, 2000 or 2002
// bytes), or it with the segment after (1000 screen codes, then 1000 or 1002
// colours) or before it (the caret in the colours).
func PickScreen(b *Block) (*Found, bool) {
	segs, i := b.Segments, b.Caret
	size := func(k int) int { return len(segs[k].Values) }
	if i+1 < len(segs) && size(i) == Cells && (size(i+1) == Cells || size(i+1) == Cells+2) {
		return &Found{Segments: []Segment{segs[i], segs[i+1]}, Dialect: b.Dialect}, true
	}
	if i > 0 && size(i-1) == Cells && (size(i) == Cells || size(i) == Cells+2) {
		return &Found{Segments: []Segment{segs[i-1], segs[i]}, Dialect: b.Dialect}, true
	}
	if n := size(i); n == Cells || n == 2*Cells || n == 2*Cells+2 {
		return &Found{Segments: []Segment{segs[i]}, Dialect: b.Dialect}, true
	}
	return nil, false
}

// CharsetEdits writes a charset (2048 bytes or more) into the block read
// with PickCharset: as many characters as were there (a C array's declared
// size wins), in the block's layout. It returns the edits and the number of
// characters written.
func CharsetEdits(f *Found, data []byte, eol string) ([]Edit, int, error) {
	if len(f.Segments) != 1 {
		return nil, 0, errors.New("source: a charset is one segment")
	}
	seg := &f.Segments[0]
	count := len(seg.Values) / CharBytes
	if dc := seg.Declared; dc > 0 && dc%CharBytes == 0 && dc <= CharsetBytes {
		count = dc / CharBytes
	}
	count = max(1, min(count, MaxChars))
	if len(data) < count*CharBytes {
		return nil, 0, fmt.Errorf("source: %d bytes given, %d needed", len(data), count*CharBytes)
	}
	res, err := seg.Rewrite(data[:count*CharBytes], RewriteOptions{EOL: eol})
	return res.Edits, count, err
}

// ScreenEdits writes a screen into the block read with PickScreen. Two
// segments get the screen codes and the colours (and the border and
// background unless a C array holds exactly 1000); one gets all 2002 bytes
// (2000 if it held 2000; the screen codes alone for a C array declared with
// 1000, which the returned note says). An assembly block of the 1000 screen
// codes alone grows by a comment line, the colours, and the border and
// background.
func ScreenEdits(f *Found, sc Screen, eol string) ([]Edit, string, error) {
	if len(sc.Chars) != Cells || len(sc.Colors) != Cells {
		return nil, "", errors.New("source: a screen has 1000 screen codes and 1000 colours")
	}
	tail := []byte{sc.Border, sc.Background}
	first := &f.Segments[0]
	if len(f.Segments) == 2 {
		second := &f.Segments[1]
		keepTail := len(second.Values) == Cells+2 || second.Declared < 0
		if second.Declared == Cells {
			keepTail = false
		}
		colors := append([]byte(nil), sc.Colors...)
		var o2 RewriteOptions
		o2.EOL = eol
		if keepTail {
			colors = append(colors, tail...)
			o2.Breaks = []Break{{At: Cells, Note: "border, background"}}
		}
		r1, err := first.Rewrite(sc.Chars, RewriteOptions{EOL: eol})
		if err != nil {
			return nil, "", err
		}
		r2, err := second.Rewrite(colors, o2)
		if err != nil {
			return nil, "", err
		}
		return append(r1.Edits, r2.Edits...), "", nil
	}
	size := len(first.Values)
	if dc := first.Declared; dc == Cells || dc == 2*Cells || dc == 2*Cells+2 {
		size = dc
	}
	data := append([]byte(nil), sc.Chars...)
	var o RewriteOptions
	o.EOL = eol
	note := ""
	if size == Cells && first.Declared == Cells {
		note = "colours not written: the array holds 1000 screen codes only"
	} else {
		data = append(data, sc.Colors...)
		o.Breaks = []Break{{At: Cells, Comment: "colours"}}
		if size != 2*Cells {
			data = append(data, tail...)
			o.Breaks = append(o.Breaks, Break{At: 2 * Cells, Note: "border, background"})
		}
	}
	res, err := first.Rewrite(data, o)
	return res.Edits, note, err
}

// NewOptions describe a new data block.
type NewOptions struct {
	Dialect Dialect
	Name    string // the label, or the C array name
	Title   string // a comment line above the block, "" for none
	Data    []byte
	PerLine int // values on a line; 0 means 8
	// Note returns the trailing comment of data line i, "" for none.
	Note func(line int) string
	EOL  string // "" means "\n"
	// First and Step number BASIC lines (1000 and 10 when 0).
	First, Step int
}

func labelText(name string, d Dialect) string {
	if d == KickAss || d == CA65 {
		return name + ":"
	}
	return name
}

func validName(name string) bool { return isIdent(name) }

// dataLines renders data as lines in the dialect, in hex.
func dataLines(d Dialect, data []byte, per int, indent string, note func(int) string, first, step int) []string {
	per = max(per, 1)
	var out []string
	style := Style{Radix: "$", Width: 2}
	switch d {
	case C:
		style.Radix = "0x"
	case BASIC:
		style = Style{}
	}
	num := first
	for i, line := 0, 0; i < len(data); line++ {
		n := min(per, len(data)-i)
		var toks []string
		for j := 0; j < n; j++ {
			toks = append(toks, style.Format(data[i+j]))
		}
		var text string
		switch d {
		case C:
			text = indent + strings.Join(toks, ", ") + ","
		case BASIC:
			// as many values as fit in a line
			head := strconv.Itoa(num) + " data "
			for n > 1 && len(head)+len(strings.Join(toks[:n], ",")) > maxBasicLine {
				n--
			}
			text = head + strings.Join(toks[:n], ",")
			num += step
		default:
			text = indent + Directive(d) + " " + strings.Join(toks, ",")
		}
		if note != nil && d != BASIC {
			if s := note(line); s != "" {
				if d == C {
					text += "  /* " + s + " */"
				} else {
					text += "  " + CommentMark(d) + " " + s
				}
			}
		}
		out = append(out, text)
		i += n
	}
	return out
}

// NewData emits a labelled data block in the dialect, ending with a line
// break.
func NewData(o NewOptions) (string, error) {
	if len(o.Data) == 0 || len(o.Data) > MaxValues {
		return "", errors.New("source: a data block needs 1 to 65536 values")
	}
	if o.Dialect != BASIC && !validName(o.Name) {
		return "", fmt.Errorf("source: %q is not a valid name", o.Name)
	}
	eol := o.EOL
	if eol == "" {
		eol = "\n"
	}
	if eol != "\n" && eol != "\r\n" {
		return "", fmt.Errorf("source: invalid line ending %q", eol)
	}
	per := o.PerLine
	if per == 0 {
		per = 8
	}
	if per < 0 || per > 256 {
		return "", fmt.Errorf("source: %d values a line is out of range", per)
	}
	d := o.Dialect
	first, step := o.First, o.Step
	if first == 0 {
		first = 1000
	}
	if step == 0 {
		step = 10
	}
	var lines []string
	switch d {
	case C:
		indent := defaultCIn
		if o.Title != "" {
			lines = append(lines, "/* "+o.Title+" */")
		}
		lines = append(lines, fmt.Sprintf("const unsigned char %s[%d] = {", o.Name, len(o.Data)))
		lines = append(lines, dataLines(d, o.Data, per, indent, o.Note, 0, 0)...)
		lines = append(lines, "};")
	case BASIC:
		lines = dataLines(d, o.Data, per, "", nil, first, step)
	default:
		if o.Title != "" {
			lines = append(lines, CommentMark(d)+" "+o.Title)
		}
		lines = append(lines, labelText(o.Name, d))
		lines = append(lines, dataLines(d, o.Data, per, defaultAsmIn, o.Note, 0, 0)...)
	}
	return strings.Join(lines, eol) + eol, nil
}

// NewCharset emits a charset block: 8 bytes a line, a note with the
// character number on each.
func NewCharset(d Dialect, data []byte, name, eol string) (string, error) {
	if len(data) == 0 || len(data)%CharBytes != 0 || len(data) > CharsetBytes {
		return "", errors.New("source: a charset is 8 to 2048 bytes, a multiple of 8")
	}
	hex := func(i int) string {
		if d == C {
			return fmt.Sprintf("0x%02x", i)
		}
		return fmt.Sprintf("$%02x", i)
	}
	return NewData(NewOptions{
		Dialect: d, Name: name, EOL: eol, Data: data, PerLine: CharBytes,
		Title: fmt.Sprintf("C64 character set: %d characters, 8 bytes each", len(data)/CharBytes),
		Note:  hex,
	})
}

// NewSprite emits sprite data: 64 bytes a sprite, 8 bytes a line, a note on
// the first line of each sprite.
func NewSprite(d Dialect, data []byte, name, eol string) (string, error) {
	if len(data) == 0 || len(data)%SpriteBytes != 0 {
		return "", errors.New("source: sprite data is a multiple of 64 bytes")
	}
	return NewData(NewOptions{
		Dialect: d, Name: name, EOL: eol, Data: data, PerLine: 8,
		Title: fmt.Sprintf("C64 sprite data: %d sprites, 64 bytes each", len(data)/SpriteBytes),
		Note: func(line int) string {
			if line%(SpriteBytes/8) == 0 {
				return fmt.Sprintf("sprite %d", line/(SpriteBytes/8))
			}
			return ""
		},
	})
}

// NewBitmap emits bitmap data (8000 bytes for a 320 x 200 screen, or any
// multiple of 8): 8 bytes, one cell row, a line.
func NewBitmap(d Dialect, data []byte, name, eol string) (string, error) {
	if len(data) == 0 || len(data)%8 != 0 {
		return "", errors.New("source: bitmap data is a multiple of 8 bytes")
	}
	return NewData(NewOptions{
		Dialect: d, Name: name, EOL: eol, Data: data, PerLine: 8,
		Title: fmt.Sprintf("C64 bitmap: %d bytes, 8 bytes (one cell) a line", len(data)),
	})
}

// NewScreen emits a screen: name with 1000 screen codes, name_colors with
// 1000 colours and, in the same block, the border and the background colour.
func NewScreen(d Dialect, sc Screen, name, eol string) (string, error) {
	if len(sc.Chars) != Cells || len(sc.Colors) != Cells {
		return "", errors.New("source: a screen has 1000 screen codes and 1000 colours")
	}
	if eol == "" {
		eol = "\n"
	}
	if eol != "\n" && eol != "\r\n" {
		return "", fmt.Errorf("source: invalid line ending %q", eol)
	}
	if !validName(name) {
		return "", fmt.Errorf("source: %q is not a valid name", name)
	}
	title := "C64 screen: 40 x 25 screen codes, then the colours, border and background"
	indent := defaultAsmIn
	if d == C {
		indent = defaultCIn
	}
	chars := dataLines(d, sc.Chars, Cols, indent, nil, 0, 0)
	colorData := append(append([]byte(nil), sc.Colors...), sc.Border, sc.Background)
	colors := dataLines(d, colorData, Cols, indent, func(line int) string {
		if line == Rows {
			return "border, background"
		}
		return ""
	}, 0, 0)
	var lines []string
	if d == C {
		lines = []string{"/* " + title + " */", fmt.Sprintf("const unsigned char %s[%d] = {", name, Cells)}
		lines = append(lines, chars...)
		lines = append(lines, "};", fmt.Sprintf("const unsigned char %s_colors[%d] = {", name, Cells+2))
		lines = append(lines, colors...)
		lines = append(lines, "};")
	} else {
		lines = []string{CommentMark(d) + " " + title, labelText(name, d)}
		lines = append(lines, chars...)
		lines = append(lines, labelText(name+"_colors", d))
		lines = append(lines, colors...)
	}
	return strings.Join(lines, eol) + eol, nil
}
