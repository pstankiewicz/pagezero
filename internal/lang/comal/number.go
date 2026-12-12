package comal

import (
	"bytes"
	"strconv"
)

// The COMAL ENTER command reads a sequential file of numbered lines: the
// listing the LIST command writes to disk. A source here has no numbers; the
// build gives its lines 10, 20, 30 and so on (the step shrinks for a long
// source so that the last number is still 9999 at most), and keeps the map
// from the numbers back to the lines of the source. A source whose lines
// already carry numbers is kept as it is.

// StartNumber and DefaultStep are the numbers the lines of a plain source get.
const (
	StartNumber = 10
	DefaultStep = 10
)

// Line maps one numbered line to the line of the source it came from.
type Line struct {
	No  int // the line number in the file for the interpreter
	Src int // the 0-based line of the source
}

// Numbered is a source made ready for ENTER.
type Numbered struct {
	// Text is the numbered listing, "0010 PRINT ..." per line, LF separated.
	Text []byte
	// Lines maps the numbered lines (in file order) to the source.
	Lines []Line
	// Step is the increment between line numbers of a plain source.
	Step int
	// Already says the source had line numbers itself.
	Already bool
}

// SourceLine returns the 0-based line of the source that has the line number
// no in the file, for an interpreter message "line 0120".
func (n Numbered) SourceLine(no int) (int, bool) {
	for _, l := range n.Lines {
		if l.No == no {
			return l.Src, true
		}
	}
	return 0, false
}

// NumberError says why a source cannot be numbered. Key is a message key of
// the build (bld_cml_*), Src the 0-based source line it points to.
type NumberError struct {
	Key string
	Arg string
	Src int
	Msg string
}

func (e *NumberError) Error() string { return e.Msg }

// maxLines bounds the lines of a source that Number reads.
const maxLines = 20000

// splitLines breaks src at LF, CRLF and a lone CR.
func splitLines(src []byte) [][]byte {
	var out [][]byte
	start := 0
	for i := 0; i < len(src); i++ {
		if src[i] == '\n' || src[i] == '\r' {
			out = append(out, src[start:i])
			if src[i] == '\r' && i+1 < len(src) && src[i+1] == '\n' {
				i++
			}
			start = i + 1
		}
	}
	if start < len(src) {
		out = append(out, src[start:])
	}
	return out
}

func trimBlanks(b []byte) []byte {
	b = bytes.TrimLeft(b, " \t")
	return bytes.TrimRight(b, " \t")
}

// Number numbers a source. Blank lines are dropped (an empty line is not a
// COMAL line). In a source whose first line has a line number, every line
// that has none gets the number after the one before it.
func Number(src []byte) (Numbered, error) {
	lines := splitLines(src)
	res := Numbered{Step: DefaultStep}
	type item struct {
		src  int
		no   int // 0 for a line that is numbered by the build
		body []byte
	}
	var items []item
	for i, l := range lines {
		if i >= maxLines {
			return res, &NumberError{Key: "bld_cml_lines", Arg: strconv.Itoa(maxLines), Src: i, Msg: "too many lines"}
		}
		l = trimBlanks(l)
		if len(l) == 0 {
			continue
		}
		it := item{src: i, body: l}
		if _, e, ok := LineNumberEnd(l); ok {
			n, err := strconv.Atoi(string(l[:e]))
			if err != nil || n < 1 || n > MaxLineNumber {
				return res, &NumberError{Key: "bld_cml_number", Arg: string(l[:e]), Src: i, Msg: "line number " + string(l[:e]) + " is outside 1 to 9999"}
			}
			it.no, it.body = n, trimBlanks(l[e:])
			if len(items) == 0 {
				res.Already = true
			}
		}
		items = append(items, it)
	}
	if res.Already {
		last := 0
		for k := range items {
			if items[k].no == 0 {
				items[k].no = last + 1
			}
			last = items[k].no
			if last > MaxLineNumber {
				return res, &NumberError{Key: "bld_cml_number", Arg: strconv.Itoa(last), Src: items[k].src, Msg: "line number " + strconv.Itoa(last) + " is over 9999"}
			}
		}
	} else {
		step := DefaultStep
		for step > 1 && StartNumber+(len(items)-1)*step > MaxLineNumber {
			switch step {
			case 10:
				step = 5
			case 5:
				step = 2
			default:
				step = 1
			}
		}
		if StartNumber+(len(items)-1)*step > MaxLineNumber {
			k := (MaxLineNumber-StartNumber)/step + 1
			return res, &NumberError{Key: "bld_cml_too_long", Arg: strconv.Itoa(k), Src: items[k].src,
				Msg: "a COMAL program has 9999 numbered lines at most; line " + strconv.Itoa(items[k].src+1) + " is past them"}
		}
		res.Step = step
		for k := range items {
			items[k].no = StartNumber + k*step
		}
	}
	var out bytes.Buffer
	for _, it := range items {
		var num [4]byte
		for d, v := 3, it.no; d >= 0; d-- {
			num[d] = byte('0' + v%10)
			v /= 10
		}
		if it.no > 9999 {
			num = [4]byte{'9', '9', '9', '9'}
		}
		out.Write(num[:])
		out.WriteByte(' ')
		out.Write(it.body)
		out.WriteByte('\n')
		res.Lines = append(res.Lines, Line{No: it.no, Src: it.src})
	}
	res.Text = out.Bytes()
	return res, nil
}
