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
	Key        string // the identity, see VarKeyIn
	// Short is the identity by the first two characters (VarKey). It is Key
	// in every dialect but BASIC 65.
	Short string
	// Doubt marks a name that may be part of a literal or other syntax the
	// scanner does not know for sure (after & or @, glued to a hex number):
	// it is listed, but Rename Symbol never changes it and refuses to touch
	// a variable it could be.
	Doubt bool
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

// VarKeyIn is the identity of a variable in dialect d. BASIC V2 and every
// dialect built on it (also the X16's, and BASIC 3.5 and 7.0) keep two
// characters. For BASIC 65 it is not certain how many characters count, so
// the identity is the whole name, and Rename Symbol refuses when names differ
// only after the second character (see VarOcc.Short).
func VarKeyIn(d *Dialect, name string, suffix byte, array, fn bool) string {
	if d.orV2() != BASIC65 {
		return VarKey(name, suffix, array, fn)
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

// RenameDialect says Rename Symbol can read the variables of the dialect:
// every dialect of the package (BASIC V2, Simons' BASIC, TSB, BASIC 3.5 and
// 7.0, the X16's and BASIC 65), with the checks in ScanVars and VarKeyIn.
func RenameDialect(d *Dialect) bool {
	d = d.orV2()
	for _, x := range Dialects() {
		if x == d {
			return true
		}
	}
	return false
}

// runEnd is the end of the run of bytes that satisfy ok from i.
func runEnd(row []byte, i int, ok func(byte) bool) int {
	for i < len(row) && ok(row[i]) {
		i++
	}
	return i
}

func isHexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func isBinDigit(c byte) bool { return c == '0' || c == '1' }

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
			lit := 0 // end of a $hex or %binary literal that the tokens run into
			for _, t := range toks {
				if lit > 0 {
					if t.Start < lit {
						// Part of the literal. A name that runs on past it
						// ($FFG) is a name from the end of the literal.
						if t.Kind == syntax.Plain && t.End > lit {
							v := varOcc(row, syntax.Token{Start: lit, End: t.End, Kind: syntax.Plain}, pos, line, false, d)
							v.Doubt = true
							out = append(out, v)
						}
						continue
					}
					lit = 0
				}
				if literalDialect(d) && t.Kind == syntax.Operator && t.End == t.Start+1 {
					switch row[t.Start] {
					case '$':
						lit = runEnd(row, t.End, isHexDigit)
					case '%':
						lit = runEnd(row, t.End, isBinDigit)
					}
					if lit == t.End {
						lit = 0
					}
				}
				switch t.Kind {
				case syntax.Keyword:
					afterFn = strings.EqualFold(string(row[t.Start:t.End]), "fn")
				case syntax.Plain:
					v := varOcc(row, t, pos, line, afterFn, d)
					// A name glued to & or @ may be a literal or a label.
					v.Doubt = literalDialect(d) && t.Start > 0 && (row[t.Start-1] == '&' || row[t.Start-1] == '@')
					out = append(out, v)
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
	v.Short = VarKey(v.Name, suffix, v.Array, fn)
	v.Key = VarKeyIn(d, v.Name, suffix, v.Array, fn)
	return v
}

// literalDialect says d writes numbers as $hex and %binary, which the
// lexer reads as an operator and a name: the X16 and BASIC 65.
func literalDialect(d *Dialect) bool {
	d = d.orV2()
	return d == X16 || d == BASIC65
}

// ReservedVar says key is a variable BASIC V2 owns (TI, TI$, ST). DS and DS$
// are ordinary variables there; see ReservedVarIn for the other dialects.
func ReservedVar(key string) bool {
	switch key {
	case "TI", "TI$", "ST":
		return true
	}
	return false
}

// ReservedVarIn is ReservedVar for dialect d, by the two character identity
// (VarOcc.Short): BASIC V2, the X16 and the extensions on V2 own TI, TI$ and
// ST. BASIC 3.5 and 7.0 also own DS and DS$; BASIC 65 also DS, DS$, EL, ER
// and DT$ (a name is refused when it starts with these, as the ROM would
// read it, and when it is not certain it does not).
func ReservedVarIn(d *Dialect, short string) bool {
	switch d.orV2() {
	case BASIC35, BASIC7:
		if short == "DS" || short == "DS$" {
			return true
		}
	case BASIC65:
		switch short {
		case "DS", "DS$", "EL", "ER", "DT$":
			return true
		}
	}
	return ReservedVar(short)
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
