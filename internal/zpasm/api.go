// Package zpasm is PageZero's built-in 6502 assembler.
//
// It reads the ACME and the 64tass dialect (see docs/zpasm.md for the
// supported subset), knows all 256 opcodes of the NMOS 6502 including the
// undocumented ones, and is built for the editor: Assemble works on
// in-memory buffers, is linear in the size of the source, and returns for
// every emitting source line its address, bytes and cycle count together with
// the macro or loop expansion it came from.
//
// Everything is deterministic and uses no regular expressions: a 5000 line
// source assembles in a few milliseconds.
package zpasm

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"pagezero/internal/m6502"
	"pagezero/internal/project"
)

// Dialect is the source syntax.
type Dialect uint8

const (
	// ACME is the syntax of the ACME cross assembler.
	ACME Dialect = iota
	// Tass64 is the syntax of the 64tass assembler.
	Tass64
)

func (d Dialect) String() string {
	if d == Tass64 {
		return "64tass"
	}
	return "acme"
}

// IsTass64Directive reports whether name (with its leading dot, as in
// ".byte") is a directive of the 64tass dialect.
func IsTass64Directive(name string) bool {
	return len(name) > 1 && name[0] == '.' && isDirectiveName(name)
}

// ParseDialect converts "acme" or "64tass" to a Dialect.
func ParseDialect(s string) (Dialect, bool) {
	switch strings.ToLower(s) {
	case "acme":
		return ACME, true
	case "64tass", "tass64", "tass":
		return Tass64, true
	}
	return 0, false
}

// Severity of a diagnostic.
type Severity uint8

const (
	SevError Severity = iota
	SevWarning
)

func (s Severity) String() string {
	if s == SevWarning {
		return "warning"
	}
	return "error"
}

// Diagnostic is an error or a warning with its place. File is the
// project-relative slash path; Line and Col are 1-based. Col counts bytes of
// the line (a letter such as "ż" takes two), like the editor's squiggles and
// the jump to a problem, which place a caret by byte offset; a tab is one.
// Very long lines saturate the column at 65535.
type Diagnostic struct {
	File     string
	Line     int
	Col      int
	Severity Severity
	Message  string
}

func (d Diagnostic) String() string {
	if d.File == "" {
		return fmt.Sprintf("%s: %s", d.Severity, d.Message)
	}
	return fmt.Sprintf("%s:%d:%d: %s: %s", d.File, d.Line, d.Col, d.Severity, d.Message)
}

// Source gives the assembler the files of a project. Names are
// project-relative, slash separated and already checked to stay inside the
// project. The assembler keeps the returned bytes until it is done: a Source
// must hand out a slice that it does not reuse or change afterwards.
type Source interface {
	ReadFile(name string) ([]byte, error)
}

// StringSource is an optional extension of Source: a source that holds its
// files as strings returns them without copying. The string must not change
// while the assembly runs.
type StringSource interface {
	ReadString(name string) (string, error)
}

// MapSource is a Source over in-memory buffers (path -> contents), for the
// editor and for tests.
type MapSource map[string]string

// ReadString implements StringSource.
func (m MapSource) ReadString(name string) (string, error) {
	if s, ok := m[name]; ok {
		return s, nil
	}
	return "", fs.ErrNotExist
}

// ReadFile implements Source.
func (m MapSource) ReadFile(name string) ([]byte, error) {
	if s, ok := m[name]; ok {
		return []byte(s), nil
	}
	return nil, fs.ErrNotExist
}

// Options controls one assembly.
type Options struct {
	Dialect Dialect
	// Entry is the project-relative path of the main source file.
	Entry string
	// Files supplies the sources (the entry and everything it includes).
	Files Source
	// Defines are numeric symbols defined before assembly (like acme -D).
	Defines map[string]int64
	// MaxPasses bounds the passes (default 16).
	MaxPasses int
	// MaxStatements bounds the statements executed in one pass, which
	// stops runaway loops (default 4000000).
	MaxStatements int
	// MaxFileSize bounds one source file (default 4 MB).
	MaxFileSize int
	// CPU is the processor the source is for at its start (the machine's:
	// the 65C02 on the Commander X16); !cpu and .cpu change it. A file
	// for the NMOS 6502 that does not name "65c02" anywhere reads the
	// 65C02's mnemonics (STZ, BRA, ...) as labels, as before.
	CPU m6502.Variant
}

// MaxLiveSource bounds the total source text (the entry and everything it
// includes) that live uses of the assembler read on every edit: the gutter
// columns and the 6502 preview. One run takes roughly a hundred bytes of
// memory per source byte, and the window must stay within its memory budget.
// A larger program gets no live view; building it is not limited by this.
const MaxLiveSource = 256 << 10

// ItemKind tells what an Item contains.
type ItemKind uint8

const (
	ItemInstr ItemKind = iota // a 6502 instruction
	ItemData                  // data bytes (!byte, .text, !fill, !binary ...)
)

// Expansion says that an item was produced by a macro call or by one
// iteration of a loop.
type Expansion struct {
	Parent *Expansion // the enclosing expansion, or nil
	Kind   string     // "macro", "for", "rept", "while", "include"
	Name   string     // macro name, or loop variable
	File   string     // where the macro was called or the loop starts
	Line   int
	Col    int
	Iter   int // iteration number of a loop (0-based)
}

// Item is what one executed source line produced: the instruction or data
// bytes at an address. A line inside a macro or loop gives one Item per
// expansion; Exp names it.
type Item struct {
	File string // project-relative path of the source line
	Line int
	Col  int
	// Addr is the address the bytes are for (the logical address, that of
	// !pseudopc / .logical blocks); PAddr is where they are in memory.
	Addr  int
	PAddr int
	// Bytes are the emitted bytes. The slice is shared; do not change it.
	Bytes []byte
	// Cycles is the base cycle count of an instruction (0 for data) and
	// Extra tells whether it can take more: m6502.ExtraPage (+1 when an
	// indexed access crosses a page) or m6502.ExtraBranch (+1 when taken,
	// +1 more when the target is on another page).
	Cycles   int
	Mnemonic string // upper case, for instructions
	Exp      *Expansion
	// the small fields together, to keep the struct small: there is one
	// Item per emitting line
	Kind   ItemKind
	Extra  m6502.Extra
	Opcode byte
}

// CyclesText is the gutter text of the cycles: "4", "4+" or "2+".
func (it *Item) CyclesText() string {
	if it.Kind != ItemInstr {
		return ""
	}
	s := m6502.CyclesString(int(it.Cycles))
	if it.Extra != m6502.ExtraNone {
		s += "+"
	}
	return s
}

// ExpansionPath returns the chain of expansions of an item, outermost first.
func (it *Item) ExpansionPath() []*Expansion {
	var rev []*Expansion
	for e := it.Exp; e != nil; e = e.Parent {
		rev = append(rev, e)
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

// Label is a symbol of the assembled program.
type Label struct {
	Name  string
	Value int64
	// Addr is true for labels (addresses); false for constants.
	Addr bool
	// Local is set for labels that are local to a zone, procedure, macro
	// expansion or to the stretch after a global label.
	Local bool
	File  string
	Line  int
}

// Result is the outcome of an assembly.
type Result struct {
	Dialect Dialect
	// Diagnostics are the errors and warnings; the assembly succeeded when
	// there is no error.
	Diagnostics []Diagnostic
	// Items lists the emitting lines in the order they were assembled.
	Items []Item
	// Labels lists the symbols sorted by address and name.
	Labels []Label
	// Files lists the source files that were read, entry first.
	Files []string
	// Passes is the number of passes the assembly took.
	Passes int
	// Start and End delimit the memory written: [Start, End). Empty when
	// nothing was assembled.
	Start, End int
	mem        []byte
	byLine     map[lineKey][]int
}

type lineKey struct {
	file string
	line int
}

// OK reports whether the assembly had no error.
func (r *Result) OK() bool {
	for _, d := range r.Diagnostics {
		if d.Severity == SevError {
			return false
		}
	}
	return true
}

// Errors counts the error diagnostics.
func (r *Result) Errors() int {
	n := 0
	for _, d := range r.Diagnostics {
		if d.Severity == SevError {
			n++
		}
	}
	return n
}

// Image returns the memory from Start to End as one byte slice (gaps are
// zero). Do not change it.
func (r *Result) Image() []byte {
	if r.End <= r.Start {
		return nil
	}
	return r.mem[r.Start:r.End]
}

// PRG returns the image with its load address in front, or nil when nothing
// was assembled.
func (r *Result) PRG() []byte {
	img := r.Image()
	if img == nil {
		return nil
	}
	out := make([]byte, 0, len(img)+2)
	out = append(out, byte(r.Start), byte(r.Start>>8))
	return append(out, img...)
}

// ItemsAt returns the items a source line produced (several for a line in
// a macro or loop). file is a project-relative slash path.
func (r *Result) ItemsAt(file string, line int) []Item {
	if r.byLine == nil {
		r.byLine = make(map[lineKey][]int, len(r.Items))
		for i := range r.Items {
			k := lineKey{r.Items[i].File, r.Items[i].Line}
			r.byLine[k] = append(r.byLine[k], i)
		}
	}
	idx := r.byLine[lineKey{file, line}]
	out := make([]Item, len(idx))
	for i, k := range idx {
		out[i] = r.Items[k]
	}
	return out
}

// Assemble assembles opt.Entry. It always returns a Result; look at its
// Diagnostics for errors.
func Assemble(opt Options) *Result {
	a := newAsm(&opt)
	return a.assemble()
}

// ---- paths ----

var errEscape = errors.New("the path leaves the project folder")

// resolveInclude resolves the path of an include, as written in the source
// (slash or backslash separated), against the including file's folder. The
// result is a clean project-relative slash path.
func resolveInclude(dir, written string) (string, error) {
	p := strings.ReplaceAll(written, `\`, "/")
	if p == "" {
		return "", errors.New("empty file name")
	}
	if strings.HasPrefix(p, "/") || len(p) >= 2 && p[1] == ':' {
		return "", errEscape
	}
	joined := path.Clean(path.Join(dir, p))
	if joined == ".." || strings.HasPrefix(joined, "../") || joined == "." {
		return "", errEscape
	}
	if err := project.CheckRelPath(joined); err != nil {
		return "", err
	}
	return joined, nil
}
