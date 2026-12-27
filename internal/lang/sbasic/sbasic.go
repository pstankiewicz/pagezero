// Package sbasic compiles structured BASIC (.sbas) into numbered BASIC V2 in
// the text format of petcat: lower-case keywords, control codes such as
// {clr} in strings.
//
// The language is BASIC V2 without line numbers:
//
//   - Labels: "name:" at the start of a line. GOTO, GOSUB, ON … GOTO/GOSUB,
//     RUN, IF … THEN and RESTORE take labels, never line numbers.
//   - Keywords and names in any case; strings and DATA text are kept as
//     written. Indentation and blank lines are free; a comment starts with
//     a single quote; REM is kept (or dropped with Options.StripRem); a
//     backslash at the end of a line continues it.
//   - Long names (score, player_x$) become unique two-letter BASIC names,
//     never a keyword; TI, TI$ and ST stay as they are.
//   - const NAME = 53280 (number, $hex, %binary or string) is put in where
//     the name is used.
//   - Blocks: if … then / elseif … then / else / end if; do [while|until] …
//     loop [while|until]; while … wend; for … next (or end for); exit do,
//     exit while, exit for, exit sub; sub name(a, b$) … end sub, called with
//     call name(1, "x"), which assigns the parameters to variables and
//     does a GOSUB.
//   - include "file.sbas" pastes a file, resolved relative to the including
//     file; cycles and depth are checked.
//   - asm … end asm holds machine code as hex bytes (or, with
//     Options.Assemble, assembly). It is stored in DATA, POKEd to RAM and
//     started with SYS.
//   - data with a label, and restore label: BASIC V2 cannot restore to a
//     line, so the DATA pointer ($41/$42) is POKEd to the line's address.
//   - Statements of several source lines share a numbered line up to 80
//     characters, except at a jump target and after IF, GOTO, RETURN,
//     END, RUN, STOP and REM.
//
// The compiler is derived from c64_asm/sbasic.py of the C64 Studio plugin,
// used under the MIT License, Copyright (c) 2026 Marcin Staniszczak and
// contributors. See THIRD_PARTY_NOTICES.md at the repository root.
//
// The compiler never uses regular expressions and never reads the disk by
// itself: files come through the FS interface.
package sbasic

import (
	"fmt"
	"sort"
	"strings"

	"pagezero/internal/lang/basic"
)

// Severity of a diagnostic.
type Severity uint8

// Severities, most serious first.
const (
	Error Severity = iota
	Warning
	Info
)

func (s Severity) String() string {
	switch s {
	case Error:
		return "error"
	case Warning:
		return "warning"
	}
	return "info"
}

// Pos is a place in a source file. Line and Col count from 1; Col is a
// byte column. File is a normalized path (see NormalizePath).
type Pos struct {
	File      string
	Line, Col int
}

// Diagnostic is a problem found while compiling.
type Diagnostic struct {
	Pos
	EndCol   int // column after the last byte of the problem, 0 when unknown
	Severity Severity
	Code     string // stable identifier, see the Code* constants
	Message  string // English
	// Key and Args name the message for translation (see messages.go).
	Key  string
	Args []string
}

func (d Diagnostic) String() string {
	return fmt.Sprintf("%s:%d:%d: %s: %s", d.File, d.Line, d.Col, d.Severity, d.Message)
}

// Diagnostic codes.
const (
	CodeSyntax      = "syntax"
	CodeLabel       = "label"           // jump to a label that does not exist
	CodeDupLabel    = "duplicate-label" // label defined twice
	CodeBlock       = "block"           // unbalanced or misplaced block words
	CodeName        = "name"            // name collisions and exhausted names
	CodeConst       = "const"
	CodeFor         = "for-once"  // FOR with a bound that is not a constant
	CodeLoopJump    = "loop-jump" // a loop whose jump back searches many lines
	CodeSub         = "sub"
	CodeInclude     = "include"
	CodeDialect     = "dialect" // an unknown or misplaced #dialect line
	CodeAsm         = "asm"
	CodeLineNumber  = "line-number" // output needs a number over 63999
	CodeLong        = "long"        // tokenized line over 250 bytes
	CodeScreen      = "screen"      // listing over 80 characters
	CodeUnassigned  = "unassigned"
	CodeNumberRange = "number" // $hex or %binary over 65535
	CodeInternal    = "internal"
)

// HasErrors reports whether any diagnostic is an error.
func HasErrors(ds []Diagnostic) bool {
	for _, d := range ds {
		if d.Severity == Error {
			return true
		}
	}
	return false
}

// FS gives the compiler the files named by include. Paths are normalized:
// forward slashes, no "." or ".." segments.
type FS interface {
	ReadFile(path string) ([]byte, error)
}

// MapFS is an in-memory FS for tests and tools; keys are normalized paths.
type MapFS map[string]string

// ReadFile implements FS.
func (m MapFS) ReadFile(path string) ([]byte, error) {
	if s, ok := m[path]; ok {
		return []byte(s), nil
	}
	return nil, fmt.Errorf("%s: file not found", path)
}

// Assembler turns assembly source into machine code for the given origin.
type Assembler func(src []byte, origin int) ([]byte, error)

// Options for Compile. The zero value is usable.
type Options struct {
	Path            string    // path of the main source, for messages and include
	Root            string    // project folder: include must stay inside it ("" does not check)
	FS              FS        // files for include; nil: include is an error
	Start, Step     int       // first line number and distance, default 10 and 10
	NoPack          bool      // one statement per numbered line
	StripRem        bool      // drop REM statements
	LoadAddress     int       // where the program is loaded, default $0801
	AsmOrigin       int       // where the first asm block lives, default $C000
	Assemble        Assembler // assembler for asm blocks that are not hex bytes
	MaxIncludeDepth int       // default 16
	// Dialect is the BASIC dialect to compile for (Simons' BASIC, TSB); nil
	// is BASIC V2. A #dialect line at the top of the main file overrides it.
	Dialect *basic.Dialect
	// Defines replace the value of a numeric const of the same name (a
	// project profile's defines). A name with no const in the program becomes
	// a numeric const, as if `const name = value` stood at its top; a name
	// the program does not use is ignored.
	Defines map[string]int64
	// Overrides act as Defines, but a name the program does not use at all
	// is an error, as is one that is a string const. They win over Defines.
	Overrides map[string]int64
}

// Part says which source line a stretch of a BASIC line came from. Start
// and End are byte offsets in Line.Text.
type Part struct {
	Start, End int
	File       string
	Line       int // 1-based
}

// Line is one numbered BASIC line.
type Line struct {
	Number int
	Text   string // without the number
	Parts  []Part
}

// Ref is a use of a label.
type Ref struct {
	Label string
	Pos
	EndCol int
}

// Sub is a SUB, PROC or FUNCTION definition.
type Sub struct {
	Name   string
	Kind   string   // "sub", "proc" or "function"
	Params []string // as written, lower case, with $ or % suffix
	Locals []string // PROC and FUNCTION: the LOCAL names, the same way
	Pos
	End int // 1-based line of its END in Pos.File, 0 when it has none
}

// Owns reports whether a name (with its suffix) is a parameter or local of
// a PROC or FUNCTION: then it has its own BASIC name there.
func (s Sub) Owns(name string) bool {
	if s.Kind == "sub" {
		return false
	}
	for _, list := range [][]string{s.Params, s.Locals} {
		for _, p := range list {
			if p == name {
				return true
			}
		}
	}
	return false
}

// BasicNameAt is BasicName for a name written on a line (1-based) of a
// file: inside a PROC or FUNCTION its parameters and locals have their own
// names.
func (r *Result) BasicNameAt(file string, line int, name string) string {
	low := strings.ToLower(name)
	for _, s := range r.Subs {
		if s.File == file && s.Line <= line && (line <= s.End || s.End == 0) && s.Owns(low) {
			return r.BasicName(s.Name + "." + low)
		}
	}
	return r.BasicName(name)
}

// Result is the compiled program and everything a debugger needs to map
// it back. It is returned even when there are errors; then Text is a best
// effort and not safe to run.
type Result struct {
	Text     string            // the numbered listing, lines end in "\n"
	Lines    []Line            // the same, split
	Files    []string          // every source file read, main file first
	Names    map[string]string // long name (no suffix) -> BASIC name
	Labels   map[string]int    // label -> BASIC line number
	LabelPos map[string]Pos    // label -> where it is defined
	Consts   map[string]string // const name -> value as put in the listing
	// VarConsts maps a var const name to its value as put in the listing.
	VarConsts map[string]string
	Subs      map[string]Sub
	Refs      []Ref // every use of a label, for go to definition
	// Dialect is the dialect the listing is in: tokenize it with
	// basic.Options{Dialect: ...}. Never nil.
	Dialect *basic.Dialect

	byNumber map[int]int // line number -> index in Lines
	bySource []srcEntry  // sorted by file, line
	reverse  map[string]string
}

type srcEntry struct {
	file, line int // line 0-based
	number     int
}

// SourceOf returns the first source line of a BASIC line number.
func (r *Result) SourceOf(number int) (Pos, bool) {
	i, ok := r.byNumber[number]
	if !ok || len(r.Lines[i].Parts) == 0 {
		return Pos{}, false
	}
	p := r.Lines[i].Parts[0]
	return Pos{File: p.File, Line: p.Line, Col: 1}, true
}

// BasicLine returns the BASIC line a source line compiled into. A source
// line that produced no code (a label, a comment, ELSE, END IF) maps to
// the next one that did, so a breakpoint on it still stops somewhere.
func (r *Result) BasicLine(file string, line int) (int, bool) {
	fi := -1
	for i, f := range r.Files {
		if f == file {
			fi = i
			break
		}
	}
	if fi < 0 {
		return 0, false
	}
	i := sort.Search(len(r.bySource), func(k int) bool {
		e := r.bySource[k]
		return e.file > fi || e.file == fi && e.line >= line-1
	})
	if i < len(r.bySource) && r.bySource[i].file == fi {
		return r.bySource[i].number, true
	}
	return 0, false
}

// BasicName maps a source variable name to the name in the listing:
// "score$" -> "sc$". Unknown names come back lower-cased.
func (r *Result) BasicName(name string) string {
	low := strings.ToLower(name)
	suffix := ""
	if n := len(low); n > 0 && (low[n-1] == '$' || low[n-1] == '%') {
		suffix = low[n-1:]
		low = low[:n-1]
	}
	if short, ok := r.Names[low]; ok {
		low = short
	}
	return low + suffix
}

// SourceName maps a BASIC variable name back to the long name: "sc$" ->
// "score$".
func (r *Result) SourceName(short string) (string, bool) {
	low := strings.ToLower(short)
	suffix := ""
	if n := len(low); n > 0 && (low[n-1] == '$' || low[n-1] == '%') {
		suffix = low[n-1:]
		low = low[:n-1]
	}
	long, ok := r.reverse[low]
	if !ok {
		return "", false
	}
	return long + suffix, true
}

// NormalizePath turns a Windows or Unix path into the form the compiler
// uses: forward slashes, no empty, "." or ".." segments (".." that would
// leave a relative path stay).
func NormalizePath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	prefix := ""
	switch {
	case len(p) >= 2 && p[1] == ':' && isASCIILetter(p[0]):
		prefix, p = p[:2], p[2:]
		if strings.HasPrefix(p, "/") {
			prefix += "/"
		}
	case strings.HasPrefix(p, "//"):
		prefix = "//"
	case strings.HasPrefix(p, "/"):
		prefix = "/"
	}
	var out []string
	for _, seg := range strings.Split(p, "/") {
		switch seg {
		case "", ".":
		case "..":
			if n := len(out); n > 0 && out[n-1] != ".." {
				out = out[:n-1]
			} else if prefix == "" {
				out = append(out, "..")
			}
		default:
			out = append(out, seg)
		}
	}
	return prefix + strings.Join(out, "/")
}

func isASCIILetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// isAbs reports whether a normalized path is absolute.
func isAbs(p string) bool {
	return strings.HasPrefix(p, "/") || len(p) >= 2 && p[1] == ':'
}

func dirOf(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i+1]
	}
	return ""
}
