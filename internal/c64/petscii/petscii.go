// Package petscii maps PETSCII codes and C64 screen codes to Unicode for the
// memory view (hex column plus a text column) and for string values.
//
// The tables are written by hand from the layout of the C64 character set.
// Graphics characters use Unicode block elements, box drawing and "Symbols
// for Legacy Computing" where a counterpart exists. The C64 has a few line
// glyphs (horizontal and vertical lines at other rows and columns than the
// centre) that Unicode has no exact twin for; they are shown as the closest
// plain line. Codes that print nothing (control codes) map to Placeholder.
//
// There are two character sets on the C64 and the caller says which one is
// active: the upper case / graphics set (lower == false, the power-on set)
// and the lower case / upper case set (lower == true).
package petscii

import "strings"

// Placeholder stands for a code that has no glyph: PETSCII control codes and
// anything the tables do not cover.
const Placeholder = '·'

// Graphic placeholder for the one screen code the tables cannot name.
const unknownGraphic = '□'

// screenSet1 and screenSet2 are the glyphs of screen codes $00-$7F in the
// upper case / graphics set and in the lower case / upper case set. Codes
// $80-$FF are the same glyphs reversed.
var screenSet1, screenSet2 = buildScreenSets()

func buildScreenSets() (s1, s2 [128]rune) {
	// $00-$1F: @, letters, [ £ ] ↑ ←
	for i, r := range [...]rune{'@', '[', '£', ']', '↑', '←'} {
		at := i
		if i > 0 {
			at = 26 + i
		}
		s1[at], s2[at] = r, r
	}
	for i := 0; i < 26; i++ {
		s1[1+i] = rune('A' + i)
		s2[1+i] = rune('a' + i)
	}
	// $20-$3F: space, digits and punctuation as in ASCII.
	for i := 0x20; i < 0x40; i++ {
		s1[i], s2[i] = rune(i), rune(i)
	}
	// $40-$5F: shifted letters. Graphics in set 1, capital letters in set 2.
	for i, g := range shifted {
		s1[0x40+i] = g
		s2[0x40+i] = g
	}
	for i := 0; i < 26; i++ {
		s2[0x41+i] = rune('A' + i)
	}
	s2[0x5E], s2[0x5F] = '◥', unknownGraphic
	// $60-$7F: Commodore-key graphics, the same in both sets.
	for i, g := range commodore {
		s1[0x60+i] = g
		s2[0x60+i] = g
	}
	return s1, s2
}

// shifted is screen codes $40-$5F (PETSCII $60-$7F and $C0-$DF) in set 1.
var shifted = [32]rune{
	'─', '♠', '│', '─', '─', '─', '─', '│', // $40-$47
	'│', '╮', '╰', '╯', '└', '╲', '╱', '┌', // $48-$4F
	'┐', '●', '─', '♥', '│', '╭', '╳', '○', // $50-$57
	'♣', '│', '♦', '┼', '\U0001FB8C', '│', 'π', '◥', // $58-$5F
}

// commodore is screen codes $60-$7F (PETSCII $A0-$BF and $E0-$FE).
var commodore = [32]rune{
	' ', '▌', '▄', '▔', '▁', '▎', '▒', '▕', // $60-$67
	'\U0001FB8F', '◤', '\U0001FB87', '├', '▗', '└', '┐', '▂', // $68-$6F
	'┌', '┴', '┬', '┤', '▏', '▍', '\U0001FB88', '\U0001FB82', // $70-$77
	'\U0001FB83', '▃', '✓', '▖', '▝', '┘', '▘', '▚', // $78-$7F
}

// ScreenCode returns the glyph of a screen code and whether it is drawn
// reversed (codes $80-$FF).
func ScreenCode(code byte, lower bool) (r rune, reverse bool) {
	if lower {
		return screenSet2[code&0x7F], code&0x80 != 0
	}
	return screenSet1[code&0x7F], code&0x80 != 0
}

// ToScreenCode converts a PETSCII code to the screen code that prints it.
// Control codes ($00-$1F, $80-$9F) print nothing and give ok == false.
func ToScreenCode(p byte) (code byte, ok bool) {
	switch {
	case p < 0x20, p >= 0x80 && p < 0xA0:
		return 0, false
	case p < 0x40:
		return p, true
	case p < 0x60:
		return p - 0x40, true
	case p < 0x80:
		return p - 0x20, true
	case p < 0xC0:
		return p - 0x40, true
	case p < 0xFF:
		return p - 0x80, true
	}
	return 0x5E, true // $FF is the same as $DE
}

// Rune returns the character for a PETSCII code, or Placeholder when it is a
// control code. Reversed video is not expressed here; use ToScreenCode.
func Rune(p byte, lower bool) rune {
	sc, ok := ToScreenCode(p)
	if !ok {
		return Placeholder
	}
	r, _ := ScreenCode(sc, lower)
	return r
}

// String converts PETSCII bytes to a Unicode string, control codes as
// Placeholder.
func String(b []byte, lower bool) string {
	var sb strings.Builder
	sb.Grow(len(b) * 2)
	for _, c := range b {
		sb.WriteRune(Rune(c, lower))
	}
	return sb.String()
}

// ScreenString converts screen codes to a Unicode string; reversed characters
// are not distinguished.
func ScreenString(b []byte, lower bool) string {
	var sb strings.Builder
	sb.Grow(len(b) * 2)
	for _, c := range b {
		r, _ := ScreenCode(c, lower)
		sb.WriteRune(r)
	}
	return sb.String()
}

var controlNames = map[byte]string{
	0x03: "STOP", 0x05: "WHT", 0x08: "LOCK", 0x09: "UNLOCK", 0x0D: "RETURN",
	0x0E: "LOWER", 0x11: "DOWN", 0x12: "RVS ON", 0x13: "HOME", 0x14: "DEL",
	0x1C: "RED", 0x1D: "RIGHT", 0x1E: "GRN", 0x1F: "BLU",
	0x81: "ORG", 0x8D: "SHIFT-RETURN", 0x8E: "UPPER", 0x90: "BLK", 0x91: "UP",
	0x92: "RVS OFF", 0x93: "CLR", 0x94: "INST", 0x95: "BRN", 0x96: "LRED",
	0x97: "DGRY", 0x98: "GRY", 0x99: "LGRN", 0x9A: "LBLU", 0x9B: "LGRY",
	0x9C: "PUR", 0x9D: "LEFT", 0x9E: "YEL", 0x9F: "CYN",
}

// ControlName names a PETSCII control code as BASIC listings write it
// ("CLR", "RED", "RETURN"); ok is false for codes without a name.
func ControlName(p byte) (name string, ok bool) {
	name, ok = controlNames[p]
	return name, ok
}
