package pixfont

// rect sets the pixels of columns x0..x1 and rows y0..y1 (inclusive).
func (b *Bitmap) rect(x0, y0, x1, y1 int) {
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			b[y] |= 0x80 >> uint(x)
		}
	}
}

func (b *Bitmap) set(x, y int) {
	if x >= 0 && x < Cell && y >= 0 && y < Cell {
		b[y] |= 0x80 >> uint(x)
	}
}

// art builds a bitmap from 8 strings of 8 characters ("#" is a pixel).
func art(rows ...string) Bitmap {
	var b Bitmap
	for y, row := range rows {
		for x := 0; x < len(row) && x < Cell; x++ {
			if row[x] == '#' {
				b.set(x, y)
			}
		}
	}
	return b
}

// Line pieces: two pixels wide, meeting in the middle of the cell.
const (
	segL = 1 << iota
	segR
	segU
	segD
)

func lines(seg int) Bitmap {
	var b Bitmap
	if seg&segL != 0 {
		b.rect(0, 3, 4, 4)
	}
	if seg&segR != 0 {
		b.rect(3, 3, 7, 4)
	}
	if seg&segU != 0 {
		b.rect(3, 0, 4, 4)
	}
	if seg&segD != 0 {
		b.rect(3, 3, 4, 7)
	}
	return b
}

func shade() Bitmap {
	var b Bitmap
	for y := 0; y < Cell; y++ {
		if y%2 == 0 {
			b[y] = 0xAA
		} else {
			b[y] = 0x55
		}
	}
	return b
}

func rects(spans ...[4]int) Bitmap {
	var b Bitmap
	for _, s := range spans {
		b.rect(s[0], s[1], s[2], s[3])
	}
	return b
}

func or(a, b Bitmap) Bitmap {
	for i := range a {
		a[i] |= b[i]
	}
	return a
}

func and(a, b Bitmap) Bitmap {
	for i := range a {
		a[i] &= b[i]
	}
	return a
}

// diag draws a two pixel wide diagonal; up runs from the bottom left to the
// top right.
func diag(up bool) Bitmap {
	var b Bitmap
	for y := 0; y < Cell; y++ {
		x := y
		if up {
			x = Cell - 1 - y
		}
		b.set(x, y)
		if up {
			b.set(x-1, y)
		} else {
			b.set(x+1, y)
		}
	}
	return b
}

// Graphic returns the drawn glyph of a character PETSCII uses for its
// graphics: blocks and shades, quarter blocks, lines and corners, diagonals,
// the four suits, circles and a check mark. It reports false for others.
func Graphic(r rune) (Bitmap, bool) {
	switch r {
	case '▌':
		return rects([4]int{0, 0, 3, 7}), true
	case '▄':
		return rects([4]int{0, 4, 7, 7}), true
	case '▔':
		return rects([4]int{0, 0, 7, 0}), true
	case '▁':
		return rects([4]int{0, 7, 7, 7}), true
	case '▎':
		return rects([4]int{0, 0, 1, 7}), true
	case '▏':
		return rects([4]int{0, 0, 0, 7}), true
	case '▍':
		return rects([4]int{0, 0, 2, 7}), true
	case '▕':
		return rects([4]int{7, 0, 7, 7}), true
	case '▂':
		return rects([4]int{0, 6, 7, 7}), true
	case '▃':
		return rects([4]int{0, 5, 7, 7}), true
	case '\U0001FB82':
		return rects([4]int{0, 0, 7, 1}), true
	case '\U0001FB83':
		return rects([4]int{0, 0, 7, 2}), true
	case '\U0001FB87':
		return rects([4]int{6, 0, 7, 7}), true
	case '\U0001FB88':
		return rects([4]int{5, 0, 7, 7}), true
	case '▒':
		return shade(), true
	case '\U0001FB8C':
		return and(shade(), rects([4]int{0, 0, 3, 7})), true
	case '\U0001FB8F':
		return and(shade(), rects([4]int{0, 4, 7, 7})), true
	case '▖':
		return rects([4]int{0, 4, 3, 7}), true
	case '▗':
		return rects([4]int{4, 4, 7, 7}), true
	case '▘':
		return rects([4]int{0, 0, 3, 3}), true
	case '▝':
		return rects([4]int{4, 0, 7, 3}), true
	case '▚':
		return rects([4]int{0, 0, 3, 3}, [4]int{4, 4, 7, 7}), true
	case '◤':
		var b Bitmap
		for y := 0; y < Cell; y++ {
			b[y] = byte(0xFF << uint(y+1))
		}
		return b, true
	case '◥':
		var b Bitmap
		for y := 0; y < Cell; y++ {
			b[y] = byte(0xFF >> uint(y+1))
		}
		return b, true
	case '─':
		return lines(segL | segR), true
	case '│':
		return lines(segU | segD), true
	case '┼':
		return lines(segL | segR | segU | segD), true
	case '├':
		return lines(segU | segD | segR), true
	case '┤':
		return lines(segU | segD | segL), true
	case '┬':
		return lines(segL | segR | segD), true
	case '┴':
		return lines(segL | segR | segU), true
	case '┌', '╭':
		return lines(segR | segD), true
	case '┐', '╮':
		return lines(segL | segD), true
	case '└', '╰':
		return lines(segR | segU), true
	case '┘', '╯':
		return lines(segL | segU), true
	case '╱':
		return diag(true), true
	case '╲':
		return diag(false), true
	case '╳':
		return or(diag(true), diag(false)), true
	case '●':
		return art("..####..", ".######.", "########", "########", "########", "########", ".######.", "..####.."), true
	case '○':
		return art("..####..", ".##..##.", "##....##", "##....##", "##....##", "##....##", ".##..##.", "..####.."), true
	case '♥':
		return art("........", ".##..##.", "########", "########", "########", ".######.", "..####..", "...##..."), true
	case '♠':
		return art("...##...", "..####..", ".######.", "########", "########", "...##...", "..####..", "........"), true
	case '♣':
		return art("..####..", "..####..", "########", "########", "..####..", "...##...", "..####..", "........"), true
	case '♦':
		return art("...##...", "..####..", ".######.", "########", "########", ".######.", "..####..", "...##..."), true
	case '✓':
		return art("......##", "......##", ".....##.", "##...##.", ".##.##..", "..###...", "...#....", "........"), true
	case '□':
		return art("########", "#......#", "#......#", "#......#", "#......#", "#......#", "#......#", "########"), true
	}
	return Bitmap{}, false
}
