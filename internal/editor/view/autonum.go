package view

import "strconv"

// Automatic BASIC line numbers: Enter at the end of a numbered line of a
// BASIC program starts the next line with the next number and a blank (the
// AUTO command of the extended BASICs). Enter on a line that holds only its
// number takes the number away instead, and Enter inside a line splits it as
// usual. The Vim mode asks for the same numbers for o and O (see
// vimHost.AutoNumber).

const (
	maxBasicLine   = 63999 // the highest line number of C64 BASIC
	autoNumScan    = 16    // lines looked at for the next numbered line
	autoNumDigits  = 5     // digits of the highest line number
	autoNumDefault = 10
	autoNumMaxStep = 1000
)

// autoNum is the state of the automatic line numbers of one view.
type autoNum struct {
	on   bool
	step int
}

// SetAutoNumber turns the automatic BASIC line numbers on or off for this
// view; step is the distance of the numbers (1 to 1000, else 10).
func (e *Editor) SetAutoNumber(on bool, step int) {
	if step < 1 || step > autoNumMaxStep {
		step = autoNumDefault
	}
	e.autoNum = autoNum{on: on, step: step}
}

// AutoNumber reports whether the automatic BASIC line numbers are on.
func (e *Editor) AutoNumber() bool { return e.autoNum.on }

// autoOn says Enter numbers the new line: the option is on, the file is
// BASIC and there is one caret (several carets would pick the same number).
func (e *Editor) autoOn() bool {
	return e.autoNum.on && e.basicLang() && len(e.carets) == 1
}

// basicNumber reads the line number a 0-based line starts with: the number,
// the offset after the leading blanks (indentEnd) and after the digits.
func (e *Editor) basicNumber(line int) (num, indentEnd, numEnd int, ok bool) {
	if line < 0 || line >= e.Buf.Lines() {
		return 0, 0, 0, false
	}
	start, end := e.Buf.LineStart(line), e.Buf.LineEnd(line)
	p := start
	for p < end && isBlank(e.Buf.ByteAt(p)) {
		p++
	}
	indentEnd = p
	for p < end && p-indentEnd <= autoNumDigits {
		b := e.Buf.ByteAt(p)
		if b < '0' || b > '9' {
			break
		}
		num = num*10 + int(b-'0')
		p++
	}
	if p == indentEnd || p-indentEnd > autoNumDigits || num > maxBasicLine {
		return 0, 0, 0, false
	}
	return num, indentEnd, p, true
}

// pickNumber chooses a line number strictly between lo and hi: want if it
// fits, else the middle of the gap. ok is false when there is no room.
func pickNumber(lo, hi, want int) (int, bool) {
	if want > lo && want < hi {
		return want, true
	}
	if m := lo + (hi-lo)/2; m > lo && m < hi {
		return m, true
	}
	return 0, false
}

// nextNumber is the number for a line after the numbered 0-based line, which
// holds num: num plus the step, or a number between num and the next
// numbered line when that is too close.
func (e *Editor) nextNumber(line, num int) (int, bool) {
	hi := maxBasicLine + 1
	for i := line + 1; i <= line+autoNumScan; i++ {
		if f, _, _, ok := e.basicNumber(i); ok {
			hi = f
			break
		}
	}
	return pickNumber(num, hi, num+e.autoNum.step)
}

// prevNumber is the number for a line before the numbered 0-based line,
// which holds num.
func (e *Editor) prevNumber(line, num int) (int, bool) {
	lo := -1
	for i := line - 1; i >= 0 && i >= line-autoNumScan; i-- {
		if f, _, _, ok := e.basicNumber(i); ok {
			lo = f
			break
		}
	}
	return pickNumber(lo, num, num-e.autoNum.step)
}

// autoNewline is the Enter of a single caret in a numbered line: the change
// to make, or ok false for the plain Enter.
func (e *Editor) autoNewline(c cursor) (r repl, ok bool) {
	line, _ := e.Buf.LineOf(c.lo())
	start, end := e.Buf.LineStart(line), e.Buf.LineEnd(line)
	if c.hi() != end {
		return repl{}, false
	}
	num, indentEnd, numEnd, found := e.basicNumber(line)
	if !found || c.lo() < numEnd {
		return repl{}, false
	}
	empty := true
	for p := numEnd; p < c.lo(); p++ {
		if !isBlank(e.Buf.ByteAt(p)) {
			empty = false
			break
		}
	}
	if empty {
		return repl{start, c.hi(), nil}, true
	}
	n, fits := e.nextNumber(line, num)
	if !fits {
		return repl{}, false
	}
	text := append([]byte{'\n'}, e.Buf.Slice(start, indentEnd, nil)...)
	text = strconv.AppendInt(text, int64(n), 10)
	text = append(text, ' ')
	return repl{c.lo(), c.hi(), text}, true
}

// autoNumberText is the number and the blank a line opened with o (below) or
// O (above) the line that starts at offset off gets; "" for none.
func (e *Editor) autoNumberText(off int, above bool) string {
	if !e.autoNum.on || !e.basicLang() {
		return ""
	}
	line, _ := e.Buf.LineOf(off)
	num, _, _, ok := e.basicNumber(line)
	if !ok {
		return ""
	}
	var n int
	if above {
		n, ok = e.prevNumber(line, num)
	} else {
		n, ok = e.nextNumber(line, num)
	}
	if !ok {
		return ""
	}
	return strconv.Itoa(n) + " "
}
