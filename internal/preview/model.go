// Package preview builds the listings of the 6502 panel: for a source file,
// the machine code (or the BASIC program bytes) it turns into, with
// addresses, bytes and cycles, and a two-way map between source lines and
// listing rows.
//
// The package has no UI. A [Provider] makes a [Listing] from in-memory
// sources; a [Service] runs providers off the UI goroutine, debounced and
// only while the panel is visible. [SumRows] and [RasterBudget] work on
// the rows.
package preview

import (
	"pagezero/internal/m6502"
	"pagezero/internal/zpasm"
)

// Caps that keep a pathological source from filling the memory.
const (
	// MaxRows is the most rows a listing keeps; the rest is dropped and
	// Listing.Truncated is set.
	MaxRows = 50000
	// MaxSource is the largest entry file a provider reads.
	MaxSource = 4 << 20
	// MaxAsmSource is the most source text one assembly of the live preview
	// reads, over the entry and its includes. It is the cap of the gutter.
	MaxAsmSource = zpasm.MaxLiveSource
	// MaxDiags is the most diagnostics a listing keeps.
	MaxDiags = 50
	// MaxRowBytes is the most bytes a row keeps for display; Row.Size
	// always has the real count.
	MaxRowBytes = 256
)

// NoAddr is Row.Addr of a row without an address.
const NoAddr = -1

// Kind tells what a row is.
type Kind uint8

const (
	KindInstr  Kind = iota // a 6502 instruction
	KindData               // data bytes
	KindBasic              // a line of a BASIC program
	KindHeader             // load address, end marker and the like
)

// SrcLine is a place in a source file. File is project-relative with
// slashes; Line is 1-based.
type SrcLine struct {
	File string
	Line int
}

// Row is one line of a listing.
type Row struct {
	Kind Kind
	// Addr is the address of the first byte, or NoAddr.
	Addr int
	// Bytes are the first MaxRowBytes bytes of the row (a slice shared with
	// the producer, never changed); Size is the number of bytes in all.
	Bytes []byte
	Size  int
	// Cycles is the base cycle count of an instruction; Extra says that it
	// can take more (+1 for a page crossing, +1 or +2 for a branch).
	Cycles int
	Extra  m6502.Extra
	// Text is the instruction, directive or BASIC line, ready to show.
	Text string
	// Note is what the row came from beyond its line: "macro delay",
	// "for i=3", or the link pointer of a BASIC line.
	Note string
	// File and Line are the source line of the row (Line 0: none). Also
	// lists further lines the row came from (a packed BASIC line holds
	// several structured BASIC lines).
	File string
	Line int
	Also []SrcLine
	// Runtime names the cc65 runtime routine a JSR or JMP goes to (pushax,
	// incsp2, ...); empty for any other row. See RuntimeHelp.
	Runtime string
}

// Span is the rows [From, To) of a listing.
type Span struct{ From, To int }

// Len is the number of rows in the span.
func (s Span) Len() int { return s.To - s.From }

// Listing is the result of one preview build.
type Listing struct {
	Rows []Row
	// SummaryBytes is the size of the program or image in bytes, 0 when
	// unknown. Start and End delimit its addresses, [Start, End); End 0
	// means unknown.
	SummaryBytes int
	Start, End   int
	// Diags are the errors and warnings of the build, as "file:line: text",
	// at most MaxDiags.
	Diags []string
	// DiagKeys is parallel to Diags: the message key and values of the
	// diagnostics PageZero words itself, so the UI can translate them. Loc is
	// the "file:line: " the text starts with.
	DiagKeys  []DiagKey
	Errors    int // number of errors among all diagnostics
	Truncated bool
	// Funcs are the functions of a compiled listing (C), for the comparison
	// of compilers; nil for the other providers.
	Funcs []FuncStat
	// Tool and Optimize say which compiler made a C listing and with which
	// optimisation level (default, none, size, speed); empty for the rest.
	Tool, Optimize string

	byLine map[SrcLine][]int
}

// Add appends a row, keeping the caps. It reports false when the listing is
// full.
func (l *Listing) Add(r Row) bool {
	if len(l.Rows) >= MaxRows {
		l.Truncated = true
		return false
	}
	l.Rows = append(l.Rows, r)
	return true
}

// DiagKey names a diagnostic message for translation (see the BASIC
// message keys in internal/lang/basic and internal/lang/sbasic).
type DiagKey struct {
	Loc  string
	Key  string
	Args []string
}

// AddDiag records a diagnostic text, keeping the cap.
func (l *Listing) AddDiag(text string, isError bool) { l.AddDiagKey(text, DiagKey{}, isError) }

// AddDiagKey records a diagnostic text with the key of its message.
func (l *Listing) AddDiagKey(text string, k DiagKey, isError bool) {
	if isError {
		l.Errors++
	}
	if len(l.Diags) < MaxDiags {
		l.Diags = append(l.Diags, text)
		l.DiagKeys = append(l.DiagKeys, k)
	}
}

// Index builds the line map. Call it once after the last Add.
func (l *Listing) Index() {
	l.byLine = make(map[SrcLine][]int, len(l.Rows))
	for i := range l.Rows {
		r := &l.Rows[i]
		if r.Line > 0 {
			k := SrcLine{r.File, r.Line}
			l.byLine[k] = append(l.byLine[k], i)
		}
		for _, a := range r.Also {
			if a.Line > 0 && a != (SrcLine{r.File, r.Line}) {
				l.byLine[a] = append(l.byLine[a], i)
			}
		}
	}
}

// RowsOfLine returns the rows a source line produced, as spans of
// consecutive rows in ascending order. A line in a macro or a loop gives
// several spans.
func (l *Listing) RowsOfLine(file string, line int) []Span {
	idx := l.byLine[SrcLine{file, line}]
	var out []Span
	for _, i := range idx {
		if n := len(out); n > 0 && out[n-1].To == i {
			out[n-1].To = i + 1
			continue
		}
		out = append(out, Span{i, i + 1})
	}
	return out
}

// FirstRowOfLine returns the first row of a source line.
func (l *Listing) FirstRowOfLine(file string, line int) (int, bool) {
	if idx := l.byLine[SrcLine{file, line}]; len(idx) > 0 {
		return idx[0], true
	}
	return 0, false
}

// LineOfRow returns the source line of a row.
func (l *Listing) LineOfRow(i int) (SrcLine, bool) {
	if i < 0 || i >= len(l.Rows) || l.Rows[i].Line <= 0 {
		return SrcLine{}, false
	}
	return SrcLine{l.Rows[i].File, l.Rows[i].Line}, true
}

// RowsOfLines returns the indexes of the rows that belong to the lines
// from..to (1-based, inclusive) of a file, in ascending order and without
// repeats.
func (l *Listing) RowsOfLines(file string, from, to int) []int {
	if from > to {
		from, to = to, from
	}
	var out []int
	for i := range l.Rows {
		if rowIn(&l.Rows[i], file, from, to) {
			out = append(out, i)
		}
	}
	return out
}

func rowIn(r *Row, file string, from, to int) bool {
	if r.File == file && r.Line >= from && r.Line <= to {
		return true
	}
	for _, a := range r.Also {
		if a.File == file && a.Line >= from && a.Line <= to {
			return true
		}
	}
	return false
}
