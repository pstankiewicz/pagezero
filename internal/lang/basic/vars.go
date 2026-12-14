package basic

import (
	"strings"

	"pagezero/internal/syntax"
)

// Reading the variables of a BASIC source, for Rename Symbol. The ROM only
// tells variables apart by their first two letters or digits, the type
// suffix ($ or %) and whether they are an array, so that is the identity.

// VarOcc is one use of a variable name in a source.
type VarOcc struct {
	// Start and End are the byte range of the name without its type suffix.
	Start, End int
	Line       int    // 0-based source line
	Col        int    // byte column of Start in its line
	Name       string // the name as written, without the suffix
	Suffix     byte   // '$', '%' or 0
	Array      bool   // followed by "("
	Fn         bool   // the name of a DEF FN function (after FN)
	Key        string // the identity, see VarKey
}

// VarKey is the identity of a variable: the first two characters of name in
// upper case, the type suffix, "(" for an array. A function name (after FN)
// is a different kind of name and has its own keys.
func VarKey(name string, suffix byte, array, fn bool) string {
	if len(name) > 2 {
		name = name[:2]
	}
	k := strings.ToUpper(name)
	if suffix != 0 {
		k += string(suffix)
	}
	if array {
		k += "("
	}
	if fn {
		k = "FN " + k
	}
	return k
}

// RenameDialect says variables of the dialect can be told apart reliably:
// BASIC V2, its extensions (Simons' BASIC, TSB) and BASIC 3.5 and 7.0. The X16
// and MEGA65 allow other forms of names and numbers.
func RenameDialect(d *Dialect) bool {
	d = d.orV2()
	return d != X16 && d != BASIC65
}

// ScanVars lists the variable names of src in source order, the way the ROM
// crunches the text: keywords are found anywhere outside strings, REM and
// DATA (so FORI=1TO10 holds I, and TOTAL is TO and TAL), line numbers and
// jump targets are no names. A #dialect directive in src overrides def. It
// is linear in the size of src. Lines end at LF; a CR before it is ignored.
func ScanVars(src []byte, def *Dialect) []VarOcc {
	d := ResolveDialect(src, def)
	lx := Lexer{Dialect: d}
	var out []VarOcc
	var toks []syntax.Token
	line := 0
	for pos := 0; pos <= len(src); line++ {
		end := pos
		for end < len(src) && src[end] != '\n' {
			end++
		}
		row := src[pos:end]
		if n := len(row); n > 0 && row[n-1] == '\r' {
			row = row[:n-1]
		}
		if !isDirectiveLine(row) {
			toks, _ = lx.Lex(row, 0, toks[:0])
			afterFn := false
			for _, t := range toks {
				switch t.Kind {
				case syntax.Keyword:
					afterFn = strings.EqualFold(string(row[t.Start:t.End]), "fn")
				case syntax.Plain:
					out = append(out, varOcc(row, t, pos, line, afterFn, d))
					afterFn = false
				default:
					afterFn = false
				}
			}
		}
		pos = end + 1
	}
	return out
}

func varOcc(row []byte, t syntax.Token, base, line int, fn bool, d *Dialect) VarOcc {
	e := t.End
	var suffix byte
	if c := row[e-1]; c == '$' || c == '%' {
		suffix = c
		e--
	}
	v := VarOcc{Start: base + t.Start, End: base + e, Line: line, Col: t.Start, Name: string(row[t.Start:e]), Suffix: suffix, Fn: fn}
	if !fn {
		i := t.End
		for i < len(row) && row[i] == ' ' {
			i++
		}
		v.Array = i < len(row) && row[i] == '('
	}
	v.Key = VarKey(v.Name, suffix, v.Array, fn)
	return v
}

// ReservedVar says key is a variable the system owns (TI, TI$, ST, DS, DS$).
func ReservedVar(key string) bool {
	switch key {
	case "TI", "TI$", "ST", "DS", "DS$":
		return true
	}
	return false
}

// KeywordIn reports a keyword of the dialect inside name (at any position),
// which the ROM would crunch out of a variable name.
func KeywordIn(d *Dialect, name string) (string, bool) {
	b := []byte(name)
	for i := range b {
		if text, _, ok := MatchWord(d.orV2(), b[i:]); ok {
			return strings.ToUpper(text), true
		}
	}
	return "", false
}
