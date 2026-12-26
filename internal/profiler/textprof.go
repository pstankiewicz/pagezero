// Package profiler turns what VICE reports about CPU time into what an
// author wants to see: the hottest routines, a heat map on the source and a
// chart of which routine runs on which raster line.
//
// Two measurements feed it, both from VICE 3.10 and both exact (no sampling):
//
//   - The profiler of the text monitor ("prof on", "prof flat", "prof disass";
//     VICE 3.8 and later) counts every CPU cycle of the running program per
//     function and per instruction. [ParseFlat] and [ParseDisass] read its
//     text; [Collect] drives it. The binary monitor cannot drive it, see
//     docs/profiler.md.
//   - The CPU history of the binary monitor (command 0x86): the last instructions
//     with the cycle counter at the start of each. [BuildTimeline] turns it
//     into raster lines, because the cycle counter and the raster beam are
//     the same clock.
//
// Everything that comes from the emulator is validated and bounded: lengths,
// digit counts and the number of lines, and the scanners are hand written and
// linear. The text is locale dependent (VICE prints thousands separators and
// decimal commas as the user's locale has them), so the numbers are read from
// the fixed columns of the tables and only their digits count.
package profiler

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

// Limits on what is read from the text monitor.
const (
	maxTextLines = 20000    // lines of one answer
	maxTextLine  = 400      // bytes of a table row; longer lines are not rows and are skipped
	maxHardLine  = 64 << 10 // bytes of any line; a longer one is an error
	maxTextBytes = 4 << 20
	maxDigits    = 19 // digits of a number: fits an int64
)

// ErrBadText is wrapped by every error about a monitor answer that does not
// have the layout of the profiler's tables.
var ErrBadText = errors.New("profiler: unexpected text from the monitor")

func badText(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrBadText, fmt.Sprintf(format, args...))
}

// FlatEntry is a line of "prof flat": a function, which VICE names by the
// address of its first instruction (called by JSR, or an interrupt vector's
// target).
type FlatEntry struct {
	Name  string // four hex digits, or "ROOT"
	Addr  uint16 // valid unless Root
	Root  bool
	Total uint64 // cycles including the callees
	Self  uint64 // cycles in the function itself
}

// FuncDetail is the answer of "prof disass": the instructions of one
// function with the cycles they took.
type FuncDetail struct {
	Name    string
	Entered uint64 // times the function was entered; 0 when the text did not say
	Total   uint64
	Self    uint64
	Stolen  uint64 // cycles the VIC took from the CPU during the function (self)
	Rows    []Row
}

// Row is one instruction of a function.
type Row struct {
	Addr   uint16
	Cycles uint64 // total cycles of all its executions
	Count  uint64 // executions
	Entry  bool   // the first instruction of the function
}

// columns returns the [start, end) rune ranges of the runs of dashes in line,
// which is the rule under the header of a table and says where the columns
// are.
func columns(line []byte) [][2]int {
	var out [][2]int
	for i := 0; i < len(line); {
		if line[i] != '-' {
			i++
			continue
		}
		j := i
		for j < len(line) && line[j] == '-' {
			j++
		}
		out = append(out, [2]int{i, j})
		i = j
	}
	return out
}

func isRule(line []byte) bool {
	return len(line) >= 3 && line[0] == '-' && line[1] == '-' && line[2] == '-'
}

// number reads the digits of line[a:b]: whatever the locale puts between
// them (a no-break space, a comma, a point, an apostrophe) is skipped. ok is
// false for no digit, more than maxDigits digits, or any other ASCII
// character (a letter, a percent sign). The columns are counted in bytes: VICE
// pads with printf, which does not know that a no-break space is two bytes
// long, so the characters of a row shift left by one for each of them while
// the rule under the header does not.
func number(line []byte, a, b int) (v uint64, ok bool) {
	a, b = max(a, 0), min(b, len(line))
	if b < a {
		return 0, false
	}
	n := 0
	for _, c := range line[a:b] {
		switch {
		case c >= '0' && c <= '9':
			n++
			if n > maxDigits {
				return 0, false
			}
			v = v*10 + uint64(c-'0')
		case c == ' ' || c == ',' || c == '.' || c == '\'' || c >= 0x80:
		default:
			return 0, false
		}
	}
	return v, n > 0
}

// splitLines cuts the text into lines, dropping carriage returns and lines
// longer than a table row, and checks the limits.
func splitLines(text []byte) ([][]byte, error) {
	if len(text) > maxTextBytes {
		return nil, badText("%d bytes of text", len(text))
	}
	var out [][]byte
	for len(text) > 0 {
		var l []byte
		if i := bytes.IndexByte(text, '\n'); i >= 0 {
			l, text = text[:i], text[i+1:]
		} else {
			l, text = text, nil
		}
		if len(l) > maxHardLine {
			return nil, badText("a line of %d bytes", len(l))
		}
		if len(l) > maxTextLine {
			continue // not a row of a table: VICE prints other text (logs, warnings) too
		}
		out = append(out, bytes.TrimRight(l, "\r"))
		if len(out) > maxTextLines {
			return nil, badText("more than %d lines", maxTextLines)
		}
	}
	return out, nil
}

// hex4 parses exactly four hex digits.
func hex4(s string) (uint16, bool) {
	if len(s) != 4 {
		return 0, false
	}
	var v uint16
	for i := 0; i < 4; i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			c -= '0'
		case c >= 'a' && c <= 'f':
			c = c - 'a' + 10
		case c >= 'A' && c <= 'F':
			c = c - 'A' + 10
		default:
			return 0, false
		}
		v = v<<4 | uint16(c)
	}
	return v, true
}

// ParseFlat reads the answer of "prof flat N":
//
//	        Total      %          Self      %
//	------------- ------ ------------- ------
//	  2 626 036  93,6%   2 626 036  93,6% 083f
//
// Lines before the rule and the monitor's prompt after the table are
// skipped; a row that does not fit the columns is an error.
func ParseFlat(text []byte) ([]FlatEntry, error) {
	lines, err := splitLines(text)
	if err != nil {
		return nil, err
	}
	var cols [][2]int
	var out []FlatEntry
	for _, l := range lines {
		if cols == nil {
			if isRule(l) {
				if cols = columns(l); len(cols) != 4 {
					return nil, badText("the flat table has %d columns", len(cols))
				}
			}
			continue
		}
		if len(bytes.TrimSpace(l)) == 0 || isPrompt(l) {
			continue
		}
		total, ok1 := number(l, cols[0][0], cols[0][1])
		self, ok2 := number(l, cols[2][0], cols[2][1])
		if !ok1 || !ok2 || len(l) <= cols[3][1] {
			return nil, badText("flat row %q", clip(string(l), 60))
		}
		name := strings.TrimSpace(string(l[cols[3][1]:]))
		e := FlatEntry{Name: name, Total: total, Self: self}
		if name == "ROOT" {
			e.Root = true
		} else if a, ok := hex4(name); ok {
			e.Addr = a
		} else {
			continue // a name this reader does not know: it only counts in the root's total
		}
		out = append(out, e)
		if len(out) > maxTextLines {
			return nil, badText("too many functions")
		}
	}
	if cols == nil {
		return nil, badText("no table in %q", clip(string(text), 60))
	}
	return out, nil
}

// isPrompt reports whether the line is only the monitor's prompt "(C:$0842) ".
func isPrompt(l []byte) bool {
	s := strings.TrimSpace(string(l))
	return strings.HasPrefix(s, "(C:$") && strings.HasSuffix(s, ")")
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// ParseDisass reads the answer of "prof disass <function>":
//
//	Function 083f
//	   ...
//	   Entered               966 times
//	   Total          1 240 828 cycles       1,26 s
//	   Self           1 240 828 cycles       1,26 s
//	   Stolen self       69 746 cycles       70,8 ms
//	       Cycles      %         Times OPC Branch% Address  Disassembly
//	------------- ------ ------------- --- ------- -------  ----------
//	       1 936   0,2%           968 2         *.C:083f   A2 FF       LDX #$FF
//
// Rows without an address (the interrupt entry) and the "..." gaps are
// skipped.
func ParseDisass(text []byte) (FuncDetail, error) {
	lines, err := splitLines(text)
	if err != nil {
		return FuncDetail{}, err
	}
	var d FuncDetail
	var cols [][2]int
	for _, l := range lines {
		s := strings.TrimSpace(string(l))
		if cols == nil {
			switch {
			case strings.HasPrefix(s, "Function "):
				d.Name = strings.TrimSpace(strings.TrimPrefix(s, "Function "))
			case strings.HasPrefix(s, "Entered"):
				d.Entered = firstNumber(strings.TrimPrefix(s, "Entered"))
			case strings.HasPrefix(s, "Total"):
				d.Total = firstNumber(strings.TrimPrefix(s, "Total"))
			case strings.HasPrefix(s, "Self"):
				d.Self = firstNumber(strings.TrimPrefix(s, "Self"))
			case strings.HasPrefix(s, "Stolen self"):
				d.Stolen = firstNumber(strings.TrimPrefix(s, "Stolen self"))
			case isRule(l):
				if cols = columns(l); len(cols) < 6 {
					return FuncDetail{}, badText("the disassembly table has %d columns", len(cols))
				}
			}
			continue
		}
		if s == "" || isPrompt(l) || s == "..." {
			continue
		}
		i := bytes.Index(l, []byte(".C:"))
		if i < 0 || i+7 > len(l) {
			continue // the interrupt entry, or another line without an address
		}
		addr, ok := hex4(string(l[i+3 : i+7]))
		if !ok {
			return FuncDetail{}, badText("address in %q", clip(s, 60))
		}
		cycles, ok1 := number(l, cols[0][0], cols[0][1])
		count, ok2 := number(l, cols[2][0], cols[2][1])
		if !ok1 || !ok2 {
			return FuncDetail{}, badText("disassembly row %q", clip(s, 60))
		}
		entry := i > 0 && l[i-1] == '*'
		d.Rows = append(d.Rows, Row{Addr: addr, Cycles: cycles, Count: count, Entry: entry})
		if len(d.Rows) > maxTextLines {
			return FuncDetail{}, badText("too many rows")
		}
	}
	if cols == nil {
		return FuncDetail{}, badText("no table in %q", clip(string(text), 60))
	}
	return d, nil
}

// firstNumber reads the first run of digits of s with the locale's
// separators in it ("   1 240 828 cycles"): the number before the first
// letter.
func firstNumber(s string) uint64 {
	r := []byte(s)
	end := 0
	for end < len(r) && !(r[end] >= 'a' && r[end] <= 'z' || r[end] >= 'A' && r[end] <= 'Z') {
		end++
	}
	v, _ := number(r, 0, end)
	return v
}
