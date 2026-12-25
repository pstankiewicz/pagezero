package view

import (
	"strconv"
	"sync"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
)

// InfoCell is what the info columns of the gutter show for a line of
// assembler source: the address of the code, its 6502 cycles and its size.
// The zero value shows nothing.
type InfoCell struct {
	// OK says the line has code or data.
	OK bool
	// Addr is the address of the first byte.
	Addr int
	// Bytes is the number of bytes the line produces.
	Bytes int
	// Cycles is the base cycle count of an instruction; 0 shows no cycles
	// (data lines).
	Cycles int
	// Plus adds the "+" of the cycles ("4+", "2+").
	Plus bool
	// NoAddr leaves the address column empty (the source was read, not
	// assembled, so the address is not known).
	NoAddr bool

	// Basic shows the cost of a line of BASIC instead: Addr is the address
	// of its BASIC line, List the characters LIST shows for that line (in
	// the middle column, drawn in the warning colour when Warn) and Bytes
	// the bytes the source line adds. Cont marks a source line that
	// continues a BASIC line another source line started: no address and
	// no LIST length, and the bytes as "+7".
	Basic bool
	List  int
	Warn  bool
	Cont  bool
}

// The info columns, in characters of the editor font: the address as four
// hex digits, a space, the cycles ("12+" at most), a space and the byte
// count, followed by a space.
const (
	infoAddrCh   = 4
	infoCycCh    = 3
	infoBytesCh  = 4
	infoWidthCh  = infoAddrCh + 1 + infoCycCh + 1 + infoBytesCh + 1
	maxInfoAddr  = 0xFFFFF
	hexDigitsLow = "0123456789abcdef"
)

// minCodeCh is the least number of characters the text area must keep; the
// info columns are hidden for the time when they would leave less.
const minCodeCh = 60

// infoFits reports whether the info columns leave at least minCodeCh
// characters for code: textW is the width right of the minimap and gutterW the
// gutter width with the columns.
func infoFits(textW, gutterW, advance int) bool {
	return (textW-gutterW)*64 >= minCodeCh*advance
}

// infoW is the width in pixels of the info columns; 0 when they are off.
func (e *Editor) infoW() int {
	if e.Info == nil || e.infoOff {
		return 0
	}
	return infoWidthCh * int(e.gutAdv) / 64
}

// drawInfo paints the info columns of a line at pixel row y. The columns lie
// right of the line number and left of the fold column; xEnd is the pixel
// where they end.
func (e *Editor) drawInfo(tgtx layout.Context, label widget.Label, mat, warn op.CallOp, c InfoCell, y, xEnd int) {
	if !c.OK {
		return
	}
	if c.Basic {
		e.drawBasicInfo(tgtx, label, mat, warn, c, y, xEnd)
		return
	}
	ch := int(e.gutAdv)
	var buf [16]byte
	// Address: lower case hex, at least four digits.
	a := min(max(c.Addr, 0), maxInfoAddr)
	n := 0
	var hex [8]byte
	for ; a > 0 || n < infoAddrCh; a >>= 4 {
		hex[n] = hexDigitsLow[a&15]
		n++
	}
	b := buf[:0]
	for i := n - 1; i >= 0; i-- {
		b = append(b, hex[i])
	}
	x0 := xEnd - infoWidthCh*ch/64
	if !c.NoAddr {
		e.drawGutterText(tgtx, label, string(b), float32(x0), y, mat)
	}

	// Cycles, right aligned in their column.
	if c.Cycles > 0 {
		cb := strconv.AppendInt(buf[:0], int64(c.Cycles), 10)
		if c.Plus {
			cb = append(cb, '+')
		}
		x := x0 + (infoAddrCh+1+infoCycCh)*ch/64 - len(cb)*ch/64
		e.drawGutterText(tgtx, label, string(cb), float32(x), y, mat)
	}
	// Bytes, right aligned in their column.
	if c.Bytes > 0 {
		bb := strconv.AppendInt(buf[:0], int64(c.Bytes), 10)
		x := x0 + (infoAddrCh+1+infoCycCh+1+infoBytesCh)*ch/64 - len(bb)*ch/64
		e.drawGutterText(tgtx, label, string(bb), float32(x), y, mat)
	}
}

// drawBasicInfo paints the cost of a BASIC line: the address of its BASIC
// line, its LIST length and the bytes the source line adds. The texts come
// from small caches, so a frame allocates nothing for them.
func (e *Editor) drawBasicInfo(tgtx layout.Context, label widget.Label, mat, warn op.CallOp, c InfoCell, y, xEnd int) {
	ch := int(e.gutAdv)
	x0 := xEnd - infoWidthCh*ch/64
	if !c.Cont && !c.NoAddr {
		e.drawGutterText(tgtx, label, hex4Text(c.Addr), float32(x0), y, mat)
	}
	if !c.Cont && c.List > 0 {
		t := numText(c.List, false)
		x := x0 + (infoAddrCh+1+infoCycCh)*ch/64 - len(t)*ch/64
		m := mat
		if c.Warn {
			m = warn
		}
		e.drawGutterText(tgtx, label, t, float32(x), y, m)
	}
	if c.Bytes > 0 {
		t := numText(c.Bytes, c.Cont)
		x := x0 + (infoAddrCh+1+infoCycCh+1+infoBytesCh)*ch/64 - len(t)*ch/64
		e.drawGutterText(tgtx, label, t, float32(x), y, mat)
	}
}

// The texts of the BASIC info columns: numbers up to 999 (a BASIC line is
// at most 255 bytes and LIST shows at most about 250 characters), with and
// without a "+" (made at start), and addresses (made once each).
var (
	numTexts  [2][1000]string
	hexTexts  = map[int]string{}
	hexTextMu sync.Mutex
)

func init() {
	for n := range numTexts[0] {
		numTexts[0][n] = strconv.Itoa(n)
		numTexts[1][n] = "+" + numTexts[0][n]
	}
}

func numText(n int, plus bool) string {
	if n < 0 || n >= len(numTexts[0]) {
		return itoa(min(max(n, 0), 9999))
	}
	if plus {
		return numTexts[1][n]
	}
	return numTexts[0][n]
}

// maxHexTexts bounds the address cache: a frame shows a few dozen.
const maxHexTexts = 4096

func hex4Text(a int) string {
	a = min(max(a, 0), 0xFFFF)
	hexTextMu.Lock()
	defer hexTextMu.Unlock()
	if t, ok := hexTexts[a]; ok {
		return t
	}
	if len(hexTexts) >= maxHexTexts {
		clear(hexTexts)
	}
	b := [4]byte{hexDigitsLow[a>>12], hexDigitsLow[a>>8&15], hexDigitsLow[a>>4&15], hexDigitsLow[a&15]}
	t := string(b[:])
	hexTexts[a] = t
	return t
}
