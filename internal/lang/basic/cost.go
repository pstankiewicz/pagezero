package basic

// LineHeader is what every stored BASIC line costs besides its text: the
// link pointer (2 bytes), the line number (2) and the terminating zero (1).
const LineHeader = 5

// SpanCost is the cost of the stretch text[start:end] of the text of one
// BASIC line (petcat text after the line number): the bytes it tokenizes to,
// the characters LIST shows for it and the keyword tokens in it. The stretch
// is measured in its line, so a quote or a REM opened before start is
// honoured: the cost is the cost of text[:end] less the cost of
// text[:start]. Out-of-range bounds are clamped. It runs in time linear in
// the length of the line.
func SpanCost(d *Dialect, text []byte, start, end int) (bytes, listLen, tokens int) {
	start = min(max(start, 0), len(text))
	end = min(max(end, start), len(text))
	b1, l1, t1 := prefixCost(d, text[:end])
	if start == 0 {
		return b1, l1, t1
	}
	b0, l0, t0 := prefixCost(d, text[:start])
	return b1 - b0, l1 - l0, t1 - t0
}

// prefixCost tokenizes text as the body of a line numbered 0 and returns its
// bytes, its LIST characters without the "0 " and its tokens.
func prefixCost(d *Dialect, text []byte) (bytes, listLen, tokens int) {
	if len(text) == 0 {
		return 0, 0, 0
	}
	var ld lineDiags
	n := 0
	body, _ := tokenizeBody(d, nil, text, 0, &ld, func(uint16, int, int) { n++ })
	return len(body), listLength(d, 0, body) - 2, n
}
