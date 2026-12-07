package cheaders

import (
	"fmt"
	"strings"
)

// Hover is the answer to a hover on a word: plain text, and the C64 address
// it is about when there is one (a register member, a macro that is an
// address, a number), so the caller can add what the C64 keeps there.
type Hover struct {
	Text    string
	Addr    int64
	HasAddr bool
}

var colourNames = [16]string{
	"black", "white", "red", "cyan", "purple", "green", "blue", "yellow",
	"orange", "brown", "light red", "dark grey", "grey", "light green", "light blue", "light grey",
}

// hexNum writes v as the 6502 world does: $D020 · 53280.
func hexNum(v int64) string {
	if v >= 0 && v <= 0xFFFF {
		return fmt.Sprintf("$%04X · %d", v, v)
	}
	return fmt.Sprintf("$%X · %d", v, v)
}

// Describe says what a word is. qualifier is the name before a '.' in front
// of it ("VIC" in VIC.bordercolor), or "". A word the headers do not know
// gives false, so the caller can try something else.
func (x *Index) Describe(qualifier, word string) (Hover, bool) {
	if qualifier != "" {
		if addr, doc, strct, ok := x.FieldAt(qualifier, word); ok {
			t := qualifier + "." + word + " · " + hexNum(addr) + "\n" + strct
			if doc != "" {
				t += ": " + doc
			}
			return Hover{Text: t, Addr: addr, HasAddr: true}, true
		}
		return Hover{}, false
	}
	if b, ok := x.Bases[word]; ok {
		return Hover{Text: word + ": struct " + b.Struct + " at " + hexNum(b.Addr), Addr: b.Addr, HasAddr: true}, true
	}
	e, ok := x.Lookup(word)
	if !ok {
		return Hover{}, false
	}
	parts := []string{e.Signature}
	h := Hover{}
	if e.Kind == KindMacro && e.HasValue {
		line := "= " + hexNum(e.Value)
		if strings.HasPrefix(e.Name, "COLOR_") && e.Value >= 0 && e.Value < 16 {
			line += "\nAs a colour: " + colourNames[e.Value]
		} else if e.Value > 15 && e.Value <= 0xFFFF {
			h.Addr, h.HasAddr = e.Value, true
		}
		parts = append(parts, line)
	}
	if e.Doc != "" {
		parts = append(parts, e.Doc)
	}
	parts = append(parts, e.Header+" (cc65)")
	h.Text = strings.Join(parts, "\n\n")
	return h, true
}

// Number reads a C integer literal (decimal, 0x hex, with u/l suffixes).
func Number(word string) (int64, bool) {
	if word == "" || word[0] < '0' || word[0] > '9' {
		return 0, false
	}
	return number(word, true)
}

// NumberHover describes a literal in the 6502 way: "$D020 · 53280".
func NumberHover(v int64) Hover {
	return Hover{Text: hexNum(v), Addr: v, HasAddr: v >= 0 && v <= 0xFFFF}
}
