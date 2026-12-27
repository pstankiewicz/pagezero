package basic

import (
	"bytes"
	"strconv"
	"strings"

	"pagezero/internal/syntax"
)

// A build-time estimate of the memory a BASIC V2 program leaves free: the
// program text, the simple variable table (7 bytes a name) and the arrays
// (from their DIM statements) against the room between the start of BASIC and
// its top. Strings are not counted: their length is only known at run time.

// MemoryDefaultLimit is the room of a C64 program loaded at $0801 with the top
// of BASIC at $A000: 38911 bytes (what FRE(0) shows after NEW).
const MemoryDefaultLimit = 38911

// LowMemory is the free space below which a build warns.
const LowMemory = 2048

// Bytes of the variable and array tables of BASIC V2.
const (
	varEntry      = 7 // name (2), value (5)
	arrayHeader   = 5 // name (2), offset (2), dimensions (1)
	arrayPerDim   = 2 // the size of each dimension
	implicitElems = 11
	memoryCap     = 1 << 24 // sizes past this are the same answer: far too big
)

// MemoryEstimate is the estimate of one program. The sizes are in bytes.
type MemoryEstimate struct {
	Program   int // the tokenized program, without the 2-byte load address
	Variables int // simple variables, 7 bytes each
	Arrays    int // arrays with constant DIM sizes, and implicit ones
	Free      int // Limit - Program - Variables - Arrays; negative when it does not fit
	Limit     int // the room: the top of BASIC minus the load address
	Top       int // the top of BASIC the limit uses
	// TopKnown is false when the program pokes 55 or 56 with a value the build
	// cannot read: Limit then assumes the default top.
	TopKnown bool
	// TopMoved says the program sets the top of BASIC itself (constant POKE 55
	// and 56); Top is then the address it sets.
	TopMoved bool
	// Unknown names the arrays whose DIM sizes are not constants, as written:
	// their elements are not counted (their headers are).
	Unknown []string
	// Implicit is the part of Arrays that comes from arrays used without a DIM.
	Implicit int
	// Redim says an array is DIMmed more than once (maybe in different
	// branches): only the first is counted, so the estimate is uncertain.
	Redim bool
	// DimUncertain says the DIMs cannot be added up: the program has a CLR after a DIM, or
	// a DIM that is not reached straight from its start (after an IF, GOTO,
	// GOSUB, ON, END, STOP, RUN or RETURN), so arrays may not exist together.
	DimUncertain bool
	// Vars and ArrayCount count the distinct simple variables and arrays.
	Vars, ArrayCount int
}

// EstimateMemory estimates the memory of a tokenized program. src is the
// program text, prgSize the length of the PRG (with its load address), load
// the address it is loaded at and top the default top of BASIC (the
// dialect's MemoryEnd). A program that sets the top with POKE 55,n:POKE 56,n
// (constants) moves it. It is linear in the size of src.
func EstimateMemory(src []byte, d *Dialect, prgSize, load, top int) MemoryEstimate {
	d = ResolveDialect(src, d)
	s := memScan(src, d)
	est := MemoryEstimate{
		Program: max(prgSize-2, 0), Variables: len(s.simple) * varEntry,
		Unknown: s.unknown, Vars: len(s.simple), ArrayCount: len(s.declared) + len(s.implicit),
		Top: top, TopKnown: !s.topBad,
	}
	for _, a := range s.declared {
		est.Arrays += a.size
	}
	for k, a := range s.implicit {
		if _, ok := s.declared[k]; !ok {
			est.Arrays += a.size
			est.Implicit += a.size
		} else {
			est.ArrayCount--
		}
	}
	if s.hasLo || s.hasHi {
		lo, hi := top&0xff, top>>8
		if s.hasLo {
			lo = s.lo
		}
		if s.hasHi {
			hi = s.hi
		}
		if nt := hi<<8 | lo; nt != top {
			est.Top, est.TopMoved = nt, true
		}
	}
	est.Redim = s.redim
	est.DimUncertain = s.clr || s.uncertain
	est.Limit = est.Top - load
	est.Free = est.Limit - est.Program - est.Variables - est.Arrays
	return est
}

type memArray struct {
	size int
	name string // as written, with its suffix
}

type memScanner struct {
	row      []byte
	toks     []syntax.Token
	simple   map[string]bool
	declared map[string]memArray // by DIM, first one wins
	implicit map[string]memArray // used with no DIM before or after
	unknown  []string
	lo, hi   int
	hasLo    bool
	hasHi    bool
	topBad   bool
	redim    bool
	d        *Dialect
	// uncertain: the DIMs cannot be added up: a CLR, or a DIM that is not
	// reached straight from the start of the program.
	uncertain bool
	branched  bool // a GOTO, GOSUB, IF or ON was seen on an earlier line
	clr       bool // a CLR after a DIM: the arrays before it are gone
	dimSeen   bool
}

func memScan(src []byte, d *Dialect) *memScanner {
	s := &memScanner{simple: map[string]bool{}, declared: map[string]memArray{}, implicit: map[string]memArray{}, d: d}
	lx := Lexer{Dialect: d}
	for pos := 0; pos <= len(src); {
		end := bytes.IndexByte(src[pos:], '\n')
		if end < 0 {
			end = len(src)
		} else {
			end += pos
		}
		row := src[pos:end]
		pos = end + 1
		if n := len(row); n > 0 && row[n-1] == '\r' {
			row = row[:n-1]
		}
		if isDirectiveLine(row) {
			continue
		}
		s.row = row
		s.toks, _ = lx.Lex(row, 0, s.toks[:0])
		s.line()
	}
	return s
}

func (s *memScanner) text(i int) string { return string(s.row[s.toks[i].Start:s.toks[i].End]) }

func (s *memScanner) isKw(i int, w string) bool {
	return i < len(s.toks) && s.toks[i].Kind == syntax.Keyword && strings.EqualFold(s.text(i), w)
}

func (s *memScanner) isOp(i int, c byte) bool {
	return i < len(s.toks) && s.toks[i].Kind == syntax.Operator && s.toks[i].End == s.toks[i].Start+1 && s.row[s.toks[i].Start] == c
}

// closer is the index of the ")" that closes the "(" at i (len(toks) when
// the line ends first).
func (s *memScanner) closer(i int) int {
	depth := 0
	for ; i < len(s.toks); i++ {
		switch {
		case s.isOp(i, '('):
			depth++
		case s.isOp(i, ')'):
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return len(s.toks)
}

// dims splits what stands between the "(" at i and the ")" at e into
// dimensions: each is a plain number (its value) or -1 (not a constant).
func (s *memScanner) dims(i, e int) []int {
	var out []int
	start, depth := i+1, 0
	cut := func(to int) {
		if to-start == 1 && s.toks[start].Kind == syntax.Number {
			if f, err := strconv.ParseFloat(s.text(start), 64); err == nil && f >= 0 && f < memoryCap {
				out = append(out, int(f))
				return
			}
		}
		out = append(out, -1)
	}
	for j := i + 1; j < e; j++ {
		switch {
		case s.isOp(j, '('):
			depth++
		case s.isOp(j, ')'):
			depth--
		case depth == 0 && s.isOp(j, ','):
			cut(j)
			start = j + 1
		}
	}
	cut(min(e, len(s.toks)))
	return out
}

// nameAt is the name of the variable token at i, without its suffix, and the
// suffix ($, % or 0).
func (s *memScanner) nameAt(i int) (string, byte) {
	t := s.toks[i]
	e := t.End
	var suf byte
	if c := s.row[e-1]; c == '$' || c == '%' {
		suf = c
		e--
	}
	return string(s.row[t.Start:e]), suf
}

func elemSize(suffix byte) int {
	switch suffix {
	case '%':
		return 2
	case '$':
		return 3
	}
	return 5
}

// arrayOf sizes an array with dimensions ds; declared false is an implicit
// array, 11 elements a dimension. unknown says a dimension is not constant.
func arrayOf(name string, suffix byte, ds []int, declared bool) (a memArray, unknown bool) {
	a.name = name
	if suffix != 0 {
		a.name += string(suffix)
	}
	a.size = arrayHeader + arrayPerDim*len(ds)
	elems := 1
	for _, n := range ds {
		if !declared {
			n = implicitElems - 1
		}
		if n < 0 {
			return a, true
		}
		elems = min(elems*(n+1), memoryCap)
	}
	a.size += min(elems*elemSize(suffix), memoryCap)
	return a, false
}

func (s *memScanner) line() { s.scan(0, len(s.toks)) }

// scan reads the tokens from i up to (not including) end.
func (s *memScanner) scan(i, end int) {
	for ; i < end; i++ {
		switch t := s.toks[i]; {
		case s.isKw(i, "dim"):
			if s.branched {
				s.uncertain = true
			}
			s.dimSeen = true
			i = s.dimList(i + 1)
		case s.isKw(i, "clr"):
			// A CLR before every DIM frees nothing (POKE 56 then CLR is the
			// usual way to move the top).
			s.clr = s.clr || s.dimSeen
		case s.isKw(i, "if"), s.isKw(i, "goto"), s.isKw(i, "gosub"), s.isKw(i, "on"), s.isKw(i, "go"),
			s.isKw(i, "end"), s.isKw(i, "stop"), s.isKw(i, "run"), s.isKw(i, "return"):
			s.branched = true
		case s.isKw(i, "fn"):
			// DEF FN and a call: the function has an entry in the variable table.
			if i+1 < len(s.toks) && s.toks[i+1].Kind == syntax.Plain {
				name, suf := s.nameAt(i + 1)
				s.simple[VarKey(name, suf, false, true)] = true
				i++
			}
		case s.isKw(i, "poke"):
			s.poke(i + 1)
		case t.Kind == syntax.Plain:
			name, suf := s.nameAt(i)
			if s.isOp(i+1, '(') {
				key := VarKey(name, suf, true, false)
				if _, ok := s.implicit[key]; !ok {
					a, _ := arrayOf(name, suf, s.dims(i+1, s.closer(i+1)), false)
					s.implicit[key] = a
				}
				continue
			}
			if k := VarKey(name, suf, false, false); !ReservedVarIn(s.d, k) {
				s.simple[k] = true
			}
		}
	}
}

// dimList reads the arrays of a DIM statement whose list starts at token i,
// and returns the index of the last token it read.
func (s *memScanner) dimList(i int) int {
	for i < len(s.toks) && s.toks[i].Kind == syntax.Plain && s.isOp(i+1, '(') {
		name, suf := s.nameAt(i)
		e := s.closer(i + 1)
		a, unknown := arrayOf(name, suf, s.dims(i+1, e), true)
		s.scan(i+2, min(e, len(s.toks))) // the names in the sizes are variables too
		key := VarKey(name, suf, true, false)
		if _, ok := s.declared[key]; ok {
			s.redim = true
		} else {
			s.declared[key] = a
			if unknown {
				s.unknown = append(s.unknown, a.name)
			}
		}
		i = e + 1
		if !s.isOp(i, ',') {
			break
		}
		i++
	}
	return i - 1
}

// poke reads POKE 55,n and POKE 56,n (the low and the high byte of the top
// of BASIC) with the token at i after POKE. A value that is not a number
// makes the top unknown.
func (s *memScanner) poke(i int) {
	if i >= len(s.toks) || s.toks[i].Kind != syntax.Number {
		return
	}
	addr := s.text(i)
	if addr != "55" && addr != "56" {
		return
	}
	if !s.isOp(i+1, ',') || i+2 >= len(s.toks) || s.toks[i+2].Kind != syntax.Number ||
		(i+3 < len(s.toks) && !s.isOp(i+3, ':')) {
		s.topBad = true
		return
	}
	v, err := strconv.ParseFloat(s.text(i+2), 64)
	if err != nil || v < 0 || v > 255 {
		s.topBad = true
		return
	}
	// A second POKE of the same byte (lowered at the start, restored at the
	// end): which one counts depends on the flow, so the top is not known.
	if addr == "55" {
		s.topBad = s.topBad || s.hasLo
		s.lo, s.hasLo = int(v), true
	} else {
		s.topBad = s.topBad || s.hasHi
		s.hi, s.hasHi = int(v), true
	}
}

// Certain says the program does not fit for sure: its text alone is over the
// limit, or the total is over it with the top known, no array DIMmed twice, no
// CLR after a DIM or a DIM behind a branch (DimUncertain) and the implicit arrays left out. Otherwise a negative Free is only a warning.
func (e MemoryEstimate) Certain() bool {
	if e.Free >= 0 {
		return false
	}
	return e.Program > e.Limit || (e.TopKnown && !e.Redim && !e.DimUncertain && e.Free+e.Implicit < 0)
}
