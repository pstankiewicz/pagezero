package prginfo

import "strings"

// ExportName is the file name, without the extension, that the BASIC listing
// number i of a program called base is exported under: the first (BASIC V2)
// listing is base, every other one base.<dialect>.
func ExportName(base string, i int, l Listing) string {
	if i == 0 {
		return base
	}
	return base + "." + l.Dialect
}

// ExportVar is one row of the variable table of an export: a long name of a
// structured BASIC source and the two-letter name BASIC knows it by.
type ExportVar struct{ Name, Basic string }

// ExportOptions shape the text of an exported listing. The zero value is
// the text of Build > Export PRG BASIC Listing as Source.
type ExportOptions struct {
	// Upper writes every letter outside {control codes} in upper case, as a
	// C64 in its default character set shows it, for a printed type-in
	// listing. Shifted letters and graphics are not told apart, so the text
	// is for reading, not for tokenizing again.
	Upper bool
	// Vars adds a variable table after the listing (also not tokenizable).
	Vars []ExportVar
}

// ExportText is the text written for a listing: the petcat text itself,
// plus the options.
func ExportText(l Listing, o ExportOptions) string {
	text := l.Text
	if o.Upper {
		text = UpperOutsideCodes(text)
	}
	if len(o.Vars) == 0 {
		return text
	}
	var b strings.Builder
	b.WriteString(text)
	if text != "" && !strings.HasSuffix(text, "\n") {
		b.WriteByte('\n')
	}
	b.WriteString("\nVariables:\n")
	var t strings.Builder
	for _, v := range o.Vars {
		t.WriteString(v.Name + " = " + v.Basic + "\n")
	}
	if o.Upper {
		b.WriteString(UpperOutsideCodes(t.String()))
	} else {
		b.WriteString(t.String())
	}
	return b.String()
}

// UpperOutsideCodes upper-cases the ASCII letters of s except those inside
// a {control code}. A { without a closing } on the same line is a letter
// like any other. One pass.
func UpperOutsideCodes(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '{':
			end := i + 1
			for end < len(s) && s[end] != '}' && s[end] != '\n' {
				end++
			}
			if end < len(s) && s[end] == '}' {
				b.WriteString(s[i : end+1])
				i = end
				continue
			}
			b.WriteByte(c)
		case c >= 'a' && c <= 'z':
			b.WriteByte(c - 'a' + 'A')
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}
