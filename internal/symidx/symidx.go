// Package symidx finds the symbols a source file defines (labels, constants,
// macros, functions, BASIC line numbers, C functions, Prog8 blocks and subs)
// and the files it includes, for the project-wide symbol list, go to
// definition, references and completion. It has no UI code and no file
// access: a caller gives it the bytes of a file.
//
// The scanners are hand-written and linear in the size of the file. Every
// limit is a constant here: a file over MaxFileBytes is not read, a line over
// MaxLine is skipped, a file gives at most MaxSymbols symbols and MaxIncludes
// includes.
package symidx

import (
	"path"
	"strings"
)

// Limits.
const (
	MaxFileBytes = 512 << 10
	MaxLine      = 4000
	MaxSymbols   = 20000
	MaxIncludes  = 256
	maxName      = 120
	maxDetail    = 80
)

// Kind is what a symbol is.
type Kind uint8

// The kinds.
const (
	KindLabel Kind = iota + 1 // an assembly label
	KindConst                 // a constant: NAME = expr, const, #define
	KindMacro                 // an assembler macro
	KindFunc                  // a function, procedure or sub
	KindLine                  // a BASIC line number
	KindBlock                 // a Prog8 block
	KindVar                   // a variable
	KindType                  // struct, union, enum, typedef
)

var kindNames = [...]string{"", "label", "const", "macro", "func", "line", "block", "var", "type"}

// String is the stable identifier of the kind; the window translates
// "sym_kind_" plus it.
func (k Kind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}
	return ""
}

// Language names.
const (
	LangAsm    = "asm"
	LangBasic  = "basic"
	LangSBasic = "sbasic"
	LangC      = "c"
	LangProg8  = "prog8"
	LangForth  = "forth"
	LangLogo   = "logo"
	LangRascal = "rascal"
	LangComal  = "comal"
	LangPascal = "pascal"
)

// Symbol is one definition.
type Symbol struct {
	Name string
	Kind Kind
	// Line and Col are 0-based; Col is a byte offset in the line.
	Line, Col int
	// Detail is a short text for the list: the value of a constant, the first
	// words of a BASIC line, the block of a Prog8 sub.
	Detail string
}

// Info is what one scan found.
type Info struct {
	Lang string
	Syms []Symbol
	// Includes are the names the file includes or imports, as written.
	Includes []string
	// Truncated says a limit cut the result.
	Truncated bool
}

// LangOf returns the language of a file from its name, or "" for a file the
// index does not read. The extension is compared without case.
func LangOf(name string) string {
	switch strings.ToLower(path.Ext(strings.ReplaceAll(name, `\`, "/"))) {
	case ".asm", ".s", ".a", ".tas", ".inc", ".a65", ".65s":
		return LangAsm
	case ".bas", ".sbs", ".tsb":
		return LangBasic
	case ".sbas":
		return LangSBasic
	case ".c", ".h":
		return LangC
	case ".p8":
		return LangProg8
	case ".fs", ".fth", ".4th":
		return LangForth
	case ".lgo", ".logo":
		return LangLogo
	case ".pas":
		return LangPascal
	case ".cml":
		return LangComal
	case ".ras", ".tru":
		return LangRascal
	}
	return ""
}

// FoldsCase says names of the language are compared without case.
func FoldsCase(lang string) bool {
	return lang == LangSBasic || lang == LangBasic || lang == LangRascal || lang == LangForth || lang == LangLogo || lang == LangComal || lang == LangPascal
}

// Scan reads a file. name is only used for its extension. A file of another
// language, or one over MaxFileBytes, gives nil.
func Scan(name string, src []byte) *Info {
	lang := LangOf(name)
	if lang == "" || len(src) > MaxFileBytes {
		return nil
	}
	in := &Info{Lang: lang}
	s := &scanner{in: in}
	switch lang {
	case LangAsm:
		scanAsm(s, src)
	case LangBasic:
		scanBasic(s, src)
	case LangSBasic:
		scanSBasic(s, src)
	case LangC:
		scanC(s, src, strings.EqualFold(path.Ext(name), ".h"))
	case LangProg8:
		scanProg8(s, src)
	case LangForth:
		scanForth(s, src)
	case LangLogo:
		scanLogo(s, src)
	case LangRascal:
		scanRascal(s, src)
	case LangPascal:
		scanPascal(s, src)
	case LangComal:
		scanComal(s, src)
	}
	return in
}

type scanner struct{ in *Info }

func (s *scanner) add(name string, k Kind, line, col int, detail string) {
	if name == "" || len(name) > maxName {
		return
	}
	if len(s.in.Syms) >= MaxSymbols {
		s.in.Truncated = true
		return
	}
	if len(detail) > maxDetail {
		detail = detail[:maxDetail]
	}
	s.in.Syms = append(s.in.Syms, Symbol{Name: name, Kind: k, Line: line, Col: col, Detail: detail})
}

func (s *scanner) include(name string) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 260 {
		return
	}
	if len(s.in.Includes) >= MaxIncludes {
		s.in.Truncated = true
		return
	}
	s.in.Includes = append(s.in.Includes, name)
}

// lines calls f for each line of src, without its line break (\n, \r\n and
// \r all break). A line over MaxLine is given cut to nothing.
func lines(src []byte, f func(n int, row string)) {
	n := 0
	start := 0
	emit := func(end int) {
		row := src[start:end]
		if len(row) > MaxLine {
			row = nil
		}
		f(n, string(row))
		n++
	}
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case '\r':
			emit(i)
			if i+1 < len(src) && src[i+1] == '\n' {
				i++
			}
			start = i + 1
		case '\n':
			emit(i)
			start = i + 1
		}
	}
	emit(len(src))
}

func isIdentStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isIdentChar(c byte) bool { return isIdentStart(c) || c >= '0' && c <= '9' }

// ident reads an identifier at s[i:]; it returns its end (i when none).
func ident(s string, i int) int {
	if i >= len(s) || !isIdentStart(s[i]) {
		return i
	}
	j := i + 1
	for j < len(s) && isIdentChar(s[j]) {
		j++
	}
	return j
}

func skipSpace(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}

// quoted returns the first "text" or 'text' of s.
func quoted(s string) (string, bool) {
	for i := 0; i < len(s); i++ {
		if s[i] == '"' || s[i] == '\'' {
			if j := strings.IndexByte(s[i+1:], s[i]); j >= 0 {
				return s[i+1 : i+1+j], true
			}
			return "", false
		}
	}
	return "", false
}

// ResolveInclude finds the project-relative file that an include of name
// written in the file from means. It tries the folder of from, then the
// project root, and asks has whether the index knows a candidate. The result
// never leaves the project: a name with "..", a drive letter or a leading
// slash resolves to nothing. Backslashes count as slashes.
func ResolveInclude(from, name string, has func(rel string) (string, bool)) (string, bool) {
	name = strings.ReplaceAll(strings.TrimSpace(name), `\`, "/")
	if name == "" || strings.HasPrefix(name, "/") || strings.ContainsAny(name, ":\x00") {
		return "", false
	}
	for _, el := range strings.Split(name, "/") {
		if el == ".." {
			return "", false
		}
	}
	name = path.Clean(name)
	if name == "." || strings.HasPrefix(name, "../") {
		return "", false
	}
	dir := path.Dir(strings.ReplaceAll(from, `\`, "/"))
	cands := []string{name}
	if dir != "." {
		cands = []string{path.Join(dir, name), name}
	}
	for _, c := range cands {
		if got, ok := has(c); ok {
			return got, true
		}
		// Prog8 imports leave the extension out.
		if path.Ext(c) == "" {
			for _, ext := range []string{".p8", ".tru", ".ras"} { // Prog8 imports and Rascal @use leave it out
				if got, ok := has(c + ext); ok {
					return got, true
				}
			}
		}
	}
	return "", false
}

// WordAt reads the name at the byte column col of a source line: letters,
// digits, underscores and non-ASCII bytes, and in assembly also "." and "@"
// (local labels). It returns "" when there is no name or it starts with a
// digit. A line over MaxLine is not read.
func WordAt(text []byte, col int, asm bool) string {
	if len(text) > MaxLine {
		return ""
	}
	isCh := func(c byte) bool {
		return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80 || asm && (c == '.' || c == '@')
	}
	col = min(max(col, 0), len(text))
	i, j := col, col
	for i > 0 && isCh(text[i-1]) {
		i--
	}
	for j < len(text) && isCh(text[j]) {
		j++
	}
	if i == j || text[i] >= '0' && text[i] <= '9' {
		return ""
	}
	return string(text[i:j])
}
