package langedit

import "strings"

// WrappedLines is Lines for a panel that has room: paragraphs are wrapped at
// width columns instead of cut, and the last column of a table wraps under
// itself. At most maxLines lines are returned.
func (h Hover) WrappedLines(width, maxLines int) []HoverLine {
	if width < 20 {
		width = 20
	}
	rows := strings.Split(h.Markdown, "\n")
	var out []HoverLine
	for i := 0; i < len(rows) && len(out) < maxLines; i++ {
		r := strings.TrimRight(rows[i], "\r")
		if strings.HasPrefix(r, "|") {
			j := i
			for j < len(rows) && strings.HasPrefix(rows[j], "|") {
				j++
			}
			out = appendWrappedTable(out, rows[i:j], width)
			i = j - 1
			continue
		}
		if strings.HasPrefix(r, "    ") { // code: kept as it is, cut at the width
			rr := []rune(r)
			out = append(out, HoverLine{Text: string(rr[:min(len(rr), width)])})
			continue
		}
		bold := strings.HasPrefix(r, "**")
		text := plain(r)
		if text == "" {
			out = append(out, HoverLine{})
			continue
		}
		for _, l := range wrapWords(text, width) {
			out = append(out, HoverLine{Text: l, Bold: bold})
		}
	}
	if len(out) > maxLines {
		out = out[:maxLines]
	}
	return out
}

// wrapWords breaks text at spaces into lines of at most width runes; a word
// longer than that is cut.
func wrapWords(text string, width int) []string {
	var out []string
	for _, para := range strings.Split(text, "\n") {
		line := ""
		n := 0
		for _, w := range strings.Fields(para) {
			wr := []rune(w)
			for len(wr) > width {
				if n > 0 {
					out = append(out, line)
					line, n = "", 0
				}
				out = append(out, string(wr[:width]))
				wr = wr[width:]
			}
			switch {
			case n == 0:
				line, n = string(wr), len(wr)
			case n+1+len(wr) <= width:
				line, n = line+" "+string(wr), n+1+len(wr)
			default:
				out = append(out, line)
				line, n = string(wr), len(wr)
			}
		}
		out = append(out, line)
	}
	return out
}

func appendWrappedTable(out []HoverLine, rows []string, width int) []HoverLine {
	type row struct {
		cells []string
		bold  bool
	}
	var tbl []row
	var w []int
	for _, r := range rows {
		cells := strings.Split(strings.Trim(r, "| "), "|")
		if len(cells) > 0 && strings.Trim(cells[0], "- ") == "" {
			continue
		}
		bold := strings.Contains(r, "**")
		for i := range cells {
			cells[i] = strings.TrimSpace(plain(cells[i]))
			for len(w) <= i {
				w = append(w, 0)
			}
			w[i] = max(w[i], len([]rune(cells[i])))
		}
		tbl = append(tbl, row{cells, bold})
	}
	if len(w) == 0 {
		return out
	}
	// The last column takes the room that is left, at least 20 columns.
	lead := 2
	for _, x := range w[:len(w)-1] {
		lead += x + 2
	}
	last := max(width-lead, 20)
	for k, r := range tbl {
		var b strings.Builder
		if k > 0 && r.bold {
			b.WriteString("> ")
		} else {
			b.WriteString("  ")
		}
		for i := 0; i < len(r.cells)-1; i++ {
			b.WriteString(r.cells[i])
			b.WriteString(strings.Repeat(" ", w[i]-len([]rune(r.cells[i]))+2))
		}
		parts := wrapWords(r.cells[len(r.cells)-1], last)
		if len(parts) == 0 {
			parts = []string{""}
		}
		out = append(out, HoverLine{Text: strings.TrimRight(b.String()+parts[0], " "), Bold: k == 0})
		for _, p := range parts[1:] {
			out = append(out, HoverLine{Text: strings.Repeat(" ", lead) + p, Bold: k == 0})
		}
	}
	return out
}
