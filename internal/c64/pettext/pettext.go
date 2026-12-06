// Package pettext is what the editor needs to show and type PETSCII inside
// the strings of a source file.
//
// BASIC text is petcat text: inside quotes "{clr}", "{red}" or "{$93}" stand
// for one PETSCII byte, a lower case letter is the C64's letter and a capital
// is its shifted (graphics) form. Scan finds those escapes in a line and the
// letters that a C64 would show as graphics, and gives each a one-cell
// private-use rune that the pixel font draws (see Bitmap).
//
// Assemblers have no common escape. In 64tass sources the same {name}
// escapes are shown (the project defines them with .edef); for the other
// dialects the editor inserts a PETSCII code as a number between two parts
// of the string (see InsertText).
package pettext

import (
	"fmt"
	"strings"
	"sync"

	"pagezero/internal/c64/petscii"
	"pagezero/internal/c64/pixfont"
	"pagezero/internal/lang/basic"
)

// Base is the first private-use rune of the cells. A cell rune is
// Base + 0x100*lower + screen code, where bit 7 of the screen code means
// reverse video.
const Base = 0xE000

// maxEscape bounds the text between the braces of an escape that Scan
// reads.
const maxEscape = 24

// IsCell reports whether r is one of the cell runes.
func IsCell(r rune) bool { return r >= Base && r < Base+0x200 }

// Cell returns the cell rune of a screen code (bit 7: reverse video) in the
// upper case / graphics set (lower false) or the lower case set.
func Cell(sc byte, lower bool) rune {
	r := rune(Base) + rune(sc)
	if lower {
		r += 0x100
	}
	return r
}

// Bitmap returns the glyph of a cell rune.
func Bitmap(r rune) (pixfont.Bitmap, bool) {
	if !IsCell(r) {
		return pixfont.Bitmap{}, false
	}
	v := int(r - Base)
	ch, _ := petscii.ScreenCode(byte(v&0x7F), v&0x100 != 0)
	b, ok := pixfont.Glyph(ch)
	if !ok {
		b, _ = pixfont.Glyph('□')
	}
	if v&0x80 != 0 {
		b = b.Reverse()
	}
	return b, true
}

// CodeCell returns the cell that shows a PETSCII byte the way a C64 shows
// it inside quotes: graphics as themselves, control codes as the reversed
// character they print in quote mode.
func CodeCell(code byte, lower bool) rune {
	if sc, ok := petscii.ToScreenCode(code); ok {
		return Cell(sc, lower)
	}
	sc := code & 0x1F
	if code >= 0x80 {
		sc |= 0x40
	}
	return Cell(sc|0x80, lower)
}

// Mode says which language's strings Scan reads.
type Mode uint8

// Modes.
const (
	None  Mode = iota
	Basic      // petcat text: quotes end at the line's end
	Asm        // {name} escapes in the strings of 64tass sources
)

// Options tell Scan what to show.
type Options struct {
	Mode Mode
	// Lower selects the lower case / upper case character set. In the
	// upper case / graphics set (false, the C64's power-on set) the letters
	// of a BASIC string show as capitals and graphics too.
	Lower bool
}

// Span is a stretch of a line, [Start, End) in bytes, that is shown as the
// single cell rune R.
type Span struct {
	Start, End int
	R          rune
}

// Scan appends the spans of line that are shown as cells. Spans are in
// order and do not overlap.
func Scan(line []byte, o Options, dst []Span) []Span {
	if o.Mode == None {
		return dst
	}
	inStr := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case c == '"':
			inStr = !inStr
		case o.Mode == Asm && !inStr && c == ';':
			return dst
		case !inStr:
		case c == '{':
			if n, code, ok := escapeAt(line, i); ok {
				dst = append(dst, Span{i, i + n, CodeCell(code, o.Lower)})
				i += n - 1
			}
		case o.Mode == Basic && !o.Lower && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'):
			dst = append(dst, Span{i, i + 1, CodeCell(TextByte(c), false)})
		}
	}
	return dst
}

// escapeAt reads a {name} escape of one byte at line[i] == '{': its length
// in bytes and the PETSCII byte.
func escapeAt(line []byte, i int) (n int, code byte, ok bool) {
	end := -1
	for j := i + 1; j < len(line) && j <= i+maxEscape; j++ {
		if line[j] == '}' {
			end = j
			break
		}
		if line[j] == '"' || line[j] == '{' {
			return 0, 0, false
		}
	}
	if end < 0 || end == i+1 {
		return 0, 0, false
	}
	out, reason := basic.ParseControlCode(line[i+1 : end])
	if reason != "" || len(out) != 1 {
		return 0, 0, false
	}
	return end - i + 1, out[0], true
}

// TextByte is the PETSCII byte of a character of petcat text: lower case
// letters are the C64's letters, capitals its shifted ones.
func TextByte(c byte) byte {
	switch {
	case c >= 'a' && c <= 'z':
		return c - 0x20
	case c >= 'A' && c <= 'Z':
		return c + 0x80
	}
	return c
}

// Escape writes a PETSCII byte as the {name} petcat reads, or {$xx} when it
// has no name.
func Escape(code byte) string {
	if name, ok := basic.ControlName(code); ok {
		return "{" + name + "}"
	}
	if name, ok := firstName()[code]; ok {
		return "{" + name + "}"
	}
	return fmt.Sprintf("{$%02x}", code)
}

var (
	firstNames     map[byte]string
	firstNamesOnce sync.Once
)

// firstName maps a byte to the first name petcat knows for it, for the
// bytes (the shifted letters) that its listing prints as numbers.
func firstName() map[byte]string {
	firstNamesOnce.Do(func() {
		firstNames = map[byte]string{}
		for _, c := range basic.ControlCodes() {
			if _, dup := firstNames[c.Code]; !dup {
				firstNames[c.Code] = c.Name
			}
		}
	})
	return firstNames
}

// InsertText is the text to put at the caret for a PETSCII byte. In BASIC it
// is the escape. In a 64tass string it is the escape too; in the strings of
// the other assemblers the string is split around the number:
// `",$93,"`, which ACME, ca65 and DASM read as a list of values. inString
// says the caret is inside a string; outside one the number alone is
// inserted in assembly. ok is false when the dialect has no way to do it
// (KickAssembler's .text takes no list of values).
func InsertText(code byte, mode Mode, dialect string, inString bool) (text string, ok bool) {
	switch mode {
	case Basic:
		return Escape(code), true
	case Asm:
		num := fmt.Sprintf("$%02x", code)
		switch strings.ToLower(dialect) {
		case "64tass":
			if inString {
				return Escape(code), true
			}
			return num, true
		case "kickass":
			if inString {
				return "", false
			}
			return num, true
		}
		if inString {
			return `",` + num + `,"`, true
		}
		return num, true
	}
	return "", false
}

// InString reports whether offset (a byte column) of the line lies inside a
// quoted string.
func InString(line []byte, col int) bool {
	in := false
	for i := 0; i < len(line) && i < col; i++ {
		if line[i] == '"' {
			in = !in
		}
	}
	return in
}

// Colours are the PETSCII codes of the colour keys: Ctrl+1 .. Ctrl+8 give
// the first eight, Cbm+1 .. Cbm+8 the next eight.
var (
	CtrlColours = [8]byte{0x90, 0x05, 0x1C, 0x9F, 0x9C, 0x1E, 0x1F, 0x9E}
	CbmColours  = [8]byte{0x81, 0x95, 0x96, 0x97, 0x98, 0x99, 0x9A, 0x9B}
)

// Keys of the C64 keyboard as the editor maps them (see KeyCode).
const (
	RvsOn  byte = 0x12
	RvsOff byte = 0x92
)

// KeyCode maps a key and the C64 modifier keys to the PETSCII byte the
// real keyboard gives: Ctrl+1..8 are the colours, Ctrl+9 and Ctrl+0 reverse
// on and off, CBM+1..8 the second row of colours, CBM+letter the Commodore
// graphic and Shift+letter the shifted graphic. name is an upper case key
// name ("A", "1"). With no C64 modifier it gives false: a plain key types
// text.
func KeyCode(name string, ctrl, cbm, shift bool) (code byte, ok bool) {
	if len(name) != 1 {
		return 0, false
	}
	c := name[0]
	switch {
	case ctrl && c >= '1' && c <= '8':
		return CtrlColours[c-'1'], true
	case ctrl && c == '9':
		return RvsOn, true
	case ctrl && c == '0':
		return RvsOff, true
	case cbm && c >= '1' && c <= '8':
		return CbmColours[c-'1'], true
	case cbm && c >= 'A' && c <= 'Z' && !shift:
		return basic.LookupControlCode("CBM-" + name)
	case shift && c >= 'A' && c <= 'Z':
		return basic.LookupControlCode("SHIFT-" + name)
	}
	return 0, false
}

// Entry is one key of the picker palette.
type Entry struct {
	Code byte
	Name string // the escape, "{clr}"
	R    rune   // the cell rune that shows it
}

// Entries lists the codes the picker offers, in PETSCII order: every code
// except $00, which ends a line in petcat, and the quote.
func Entries(lower bool) []Entry {
	out := make([]Entry, 0, 254)
	for c := 1; c < 256; c++ {
		if c == '"' {
			continue
		}
		out = append(out, Entry{Code: byte(c), Name: Escape(byte(c)), R: CodeCell(byte(c), lower)})
	}
	return out
}
