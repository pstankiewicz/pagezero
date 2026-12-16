package routines

import (
	"fmt"
	"strings"
)

// Dialect is the assembler syntax a routine is written out in. The values
// are the names project targets use (see package music's Dialect).
type Dialect string

// The dialects. The master text is 64tass syntax, which the built-in
// assembler reads in its 64tass mode.
const (
	ACME    Dialect = "acme"
	Tass64  Dialect = "64tass"
	KickAss Dialect = "kickass"
)

// Dialects lists them in the order the window shows.
func Dialects() []Dialect { return []Dialect{ACME, Tass64, KickAss} }

// Name is the name shown to the user.
func (d Dialect) Name() string {
	switch d {
	case Tass64:
		return "64tass"
	case KickAss:
		return "KickAssembler"
	}
	return "ACME"
}

// DialectFor maps the assembler of a project target to a dialect. The
// built-in assembler and ACME give ACME; ca65, DASM and the compilers have
// no routines.
func DialectFor(assembler string) (Dialect, bool) {
	switch assembler {
	case "", "auto", "zpasm", "zpasm-acme", "acme":
		return ACME, true
	case "zpasm-64tass", "64tass":
		return Tass64, true
	case "kickass":
		return KickAss, true
	}
	return "", false
}

// comment is the line comment of the dialect.
func (d Dialect) comment() string {
	if d == KickAss {
		return "//"
	}
	return ";"
}

// Convert writes master text (64tass syntax) in dialect d. The master uses
// a small subset on purpose: labels at the start of a line without a colon,
// "name = value" constants, the data directives .byte, .word and .fill,
// ";" comments and no strings. A line is converted by looking at its first
// words only, in one pass.
func Convert(d Dialect, src string) string {
	if d == Tass64 {
		return src
	}
	lines := strings.Split(src, "\n")
	for i, ln := range lines {
		lines[i] = convertLine(d, ln)
	}
	return strings.Join(lines, "\n")
}

func isIdentStart(c byte) bool { return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func isIdentChar(c byte) bool  { return isIdentStart(c) || c >= '0' && c <= '9' }

func convertLine(d Dialect, ln string) string {
	code, cmt := ln, ""
	if i := strings.IndexByte(ln, ';'); i >= 0 {
		code, cmt = ln[:i], d.comment()+ln[i+1:]
	}
	// A label starts in the first column.
	label, rest := "", code
	if code != "" && isIdentStart(code[0]) {
		j := 1
		for j < len(code) && isIdentChar(code[j]) {
			j++
		}
		label, rest = code[:j], code[j:]
	}
	trimmed := strings.TrimLeft(rest, " \t")
	lead := rest[:len(rest)-len(trimmed)]
	if label != "" && strings.HasPrefix(trimmed, "=") && !strings.HasPrefix(trimmed, "==") {
		if d == KickAss {
			return ".label " + label + " " + trimmed + trailer(code, cmt)
		}
		return label + lead + trimmed + trailer(code, cmt)
	}
	for _, dir := range []string{".byte", ".word", ".fill"} {
		if strings.HasPrefix(trimmed, dir) && (len(trimmed) == len(dir) || trimmed[len(dir)] == ' ' || trimmed[len(dir)] == '\t') {
			if d == ACME {
				trimmed = "!" + trimmed[1:]
			}
			break
		}
	}
	if label != "" && d == KickAss {
		label += ":"
	}
	out := label + lead + trimmed
	if strings.TrimSpace(code) == "" {
		out = code
	}
	return out + trailer(code, cmt)
}

// trailer is the comment of a line, keeping the blanks before it.
func trailer(_, cmt string) string { return cmt }

// Header returns the comment lines that start every inserted or written
// routine text: its name and the zero page it uses.
func Header(r Routine, d Dialect, zp int) string {
	c := d.comment()
	var b strings.Builder
	fmt.Fprintf(&b, "%s ---- Game routine: %s (%s) ----\n", c, r.TitleEN, r.ID)
	if r.ZPSize > 0 {
		fmt.Fprintf(&b, "%s Zero page: %s (%d bytes). Change %s below to move it.\n", c, ZPRange(zp, r.ZPSize), r.ZPSize, r.ZPConst())
	}
	return b.String()
}

// zpLabel is the name of the constant that holds the zero page base: the
// first "name = @ZP@" line of the code.
func (r Routine) zpLabel() string {
	for _, ln := range strings.Split(r.Code, "\n") {
		if i := strings.Index(ln, "= "+ZPPlaceholder); i > 0 {
			return strings.TrimSuffix(strings.TrimSpace(ln[:i]), "_zp")
		}
	}
	return r.ID
}

// ZPConst is the name of the constant that holds the zero page base.
func (r Routine) ZPConst() string { return r.zpLabel() + "_zp" }

// Source is the text of the routine in dialect d with the zero page at zp:
// a comment header, then the code. It is what Insert at Cursor puts in the
// editor and what lib/<id>.asm holds.
func Source(r Routine, d Dialect, zp int) string {
	code := strings.ReplaceAll(r.Code, ZPPlaceholder, ZPText(zp))
	return Header(r, d, zp) + Convert(d, code)
}

// FileName is the project-relative path of the routine's source.
func FileName(r Routine) string { return "lib/" + r.ID + ".asm" }

// TestFileName is the project-relative path of the routine's test file.
func TestFileName(r Routine) string { return "lib/" + r.ID + "_test.asm" }

func include(d Dialect, name string) string {
	switch d {
	case Tass64:
		return `.include "` + name + `"`
	case KickAss:
		return `#import "` + name + `"`
	}
	return `!source "` + name + `"`
}

// TestSource is the text of the test file: it places the routine at
// TestOrigin, includes lib/<id>.asm (the file next to it) and holds the
// "@test" lines. The directives work with the labels of the routine, so they
// are right for any zero page base.
func TestSource(r Routine, d Dialect, zp int) string {
	c := d.comment()
	var b strings.Builder
	fmt.Fprintf(&b, "%s Unit tests of %s. Run them with Build > Run 6502 Tests.\n", c, FileName(r))
	fmt.Fprintf(&b, "* = $%04X\n", TestOrigin)
	b.WriteString(include(d, r.ID+".asm") + "\n")
	b.WriteString(Convert(d, strings.ReplaceAll(r.Test, ZPPlaceholder, ZPText(zp))))
	return b.String()
}
