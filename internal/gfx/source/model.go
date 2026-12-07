package source

import (
	"errors"
	"fmt"
	"strings"
)

// Dialect names the syntax a block is written in. The assembler values are
// the toolchain kinds ("acme", "64tass", "kickass", "ca65", "dasm").
type Dialect string

// The dialects.
const (
	ACME    Dialect = "acme"
	Tass64  Dialect = "64tass"
	KickAss Dialect = "kickass"
	CA65    Dialect = "ca65"
	DASM    Dialect = "dasm"
	C       Dialect = "c"
	BASIC   Dialect = "basic" // .bas and .sbas
)

// IsAsm reports whether d is an assembler dialect (or empty, meaning an
// assembler that is not known).
func (d Dialect) IsAsm() bool { return d != C && d != BASIC }

// Limits that bound every scan.
const (
	MaxValues    = 1 << 16 // values read from one run (the C64's whole memory)
	MaxLines     = 70000   // lines of a run on each side of the caret
	maxCHeader   = 400     // bytes of a C declaration before its "{"
	maxCGap      = 600     // bytes between two C arrays read as one screen
	maxCBody     = 4 << 20 // bytes of a C initializer
	maxBasicLine = 80      // characters a BASIC line may have in the editor
	defaultAsmIn = "        "
	defaultCIn   = "    "
)

// ErrNoData is returned by Find when the caret is not in a data block.
var ErrNoData = errors.New("no data block at the caret")

// ErrTooLarge is returned when a block has more than MaxValues values.
var ErrTooLarge = errors.New("data block is too large")

// Edit replaces Len bytes at Off of the original text with Text.
type Edit struct {
	Off, Len int
	Text     string
}

// Apply returns text with the edits applied. The edits must be sorted by
// offset, must not overlap and must lie inside text, as the edits returned
// by this package are.
func Apply(text string, edits []Edit) (string, error) {
	var sb strings.Builder
	pos := 0
	for _, e := range edits {
		if e.Off < pos || e.Len < 0 || e.Off+e.Len > len(text) {
			return "", fmt.Errorf("source: edit at %d (length %d) is out of order or out of range", e.Off, e.Len)
		}
		sb.WriteString(text[pos:e.Off])
		sb.WriteString(e.Text)
		pos = e.Off + e.Len
	}
	sb.WriteString(text[pos:])
	return sb.String(), nil
}

// Token is one value as written in the source.
type Token struct {
	Start, End int // byte offsets of the text of the number
	Value      byte
}

// LineLayout describes one data line of a segment.
type LineLayout struct {
	Start, End int    // the line without its line ending
	Indent     string // blanks before the label or directive (C: before the values)
	Label      string // a label on the same line as the data
	Directive  string // as written ("!byte", ".BYTE", "dc.b", "DATA"); "" in C
	Count      int    // values on the line
	Sep        string // between the values: "," or ", "
	Comment    string // the trailing comment with the blanks before it, "" if none
	Number     int    // BASIC line number, -1 when the line has none
}

// Layout is how a segment was written, so that writing it back looks the
// same.
type Layout struct {
	Dialect       Dialect
	Directive     string // the first line's directive as written
	After         string // between the directive and the first value
	Style         Style  // the number format of the first line
	Sep           string // between the values: "," or ", "
	CommentMark   string // ";" or "//" ("/*" in C) when the block has comments, else ""
	EOL           string // the line ending of the text: "\n" or "\r\n"
	TrailingComma bool   // C: the last line ends in a comma
	Lines         []LineLayout
	// Between holds the comment and blank lines after data line i, before
	// line i+1.
	Between [][]string
}

// Segment is data lines between labels, or one C array.
type Segment struct {
	// Start and End are the offsets of the text that is replaced when
	// writing back: from the first line's directive to the end of the last
	// data line (its comment included); in C the inside of the braces.
	Start, End int
	Values     []byte
	Label      string // the label of the data (asm), the array name (C), ""
	Declared   int    // C: the size in the declaration; -1 for [] or none
	DeclStart  int    // C: the offsets of the size's digits; -1 for none
	DeclEnd    int
	Layout     Layout

	src     string
	rows    []row
	fragile bool // a comment spans lines: only a same-size rewrite is safe
	nextNum int  // BASIC: the number of the line after the block, 0 if none
	step    int  // BASIC: the step between the block's line numbers
}

// Tokens returns the value tokens of the segment in order.
func (s *Segment) Tokens() []Token {
	var out []Token
	for _, r := range s.rows {
		out = append(out, r.toks...)
	}
	return out
}

// Block is the data around the caret: one or more segments.
type Block struct {
	Dialect  Dialect
	Segments []Segment
	// Caret is the index of the caret's segment: the one the caret is in,
	// or the one below a label or blank line the caret is on.
	Caret int
}

// Values returns the values of all segments in order.
func (b *Block) Values() []byte {
	var out []byte
	for i := range b.Segments {
		out = append(out, b.Segments[i].Values...)
	}
	return out
}

// Overlapping returns the indexes of the segments that overlap the range.
func (b *Block) Overlapping(start, end int) []int {
	var out []int
	for i := range b.Segments {
		s := &b.Segments[i]
		if s.Start <= max(end, start) && start <= s.End {
			out = append(out, i)
		}
	}
	return out
}

// row is one line of a segment: a data line or a comment/blank line between
// data lines.
type row struct {
	start, end int // the line without its line ending
	toks       []Token

	// asm: the pieces of the head, and whether a label is on the line; C:
	// indent only
	indent, dir, after string
	labeled            bool
	dirAt              int  // asm: where the directive starts
	inline             bool // C: the line starts after the "{"

	// BASIC
	num              int // -1: none
	numStart, numEnd int
}

// Find returns the data block at pos (a byte offset into text) in the
// dialect: an assembler's byte directives, a C array, or BASIC DATA lines.
// It returns ErrNoData when the caret is in none.
func Find(text string, pos int, d Dialect) (*Block, error) {
	return FindRange(text, pos, pos, d)
}

// FindRange is Find for a selection from start to end: the block is the one
// at start; Block.Overlapping tells which segments the selection touches.
func FindRange(text string, start, end int, d Dialect) (*Block, error) {
	if start < 0 || end < start || end > len(text) {
		return nil, fmt.Errorf("source: range %d..%d is outside the text (%d bytes)", start, end, len(text))
	}
	var (
		segs  []Segment
		caret int
		err   error
	)
	switch d {
	case C:
		segs, caret, err = findC(text, start)
	case BASIC:
		segs, caret, err = findBasic(text, start)
	default:
		segs, caret, err = findAsm(text, start, d)
	}
	if err != nil {
		return nil, err
	}
	return &Block{Dialect: d, Segments: segs, Caret: caret}, nil
}

// detectEOL returns the line ending of the first line break in text, "\n"
// when there is none.
func detectEOL(text string) string {
	i := strings.IndexByte(text, '\n')
	if i > 0 && text[i-1] == '\r' {
		return "\r\n"
	}
	return "\n"
}

func isWordByte(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c >= 0x80
}

func isBlank(c byte) bool { return c == ' ' || c == '\t' }

func leadingBlanks(s string) string {
	i := 0
	for i < len(s) && isBlank(s[i]) {
		i++
	}
	return s[:i]
}
