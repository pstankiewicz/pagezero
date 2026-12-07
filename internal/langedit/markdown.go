package langedit

import "strings"

// HoverLine is a line of a hover as it is drawn in a monospace font.
type HoverLine struct {
	Text string
	Bold bool // the line starts with **bold** text
}

const (
	maxHoverLines = 40
	maxHoverCols  = 100
)

// Lines turns the hover's markdown into drawable lines: ** and ` are removed
// (a line that starts bold is drawn bold), a blank line is kept between
// paragraphs, and a table becomes aligned columns (its separator row is
// dropped). The result is at most 40 lines of 100 columns.
func (h Hover) Lines() []HoverLine {
	rows := strings.Split(h.Markdown, "\n")
	var out []HoverLine
	for i := 0; i < len(rows) && len(out) < maxHoverLines; i++ {
		r := rows[i]
		if strings.HasPrefix(r, "|") {
			j := i
			for j < len(rows) && strings.HasPrefix(rows[j], "|") {
				j++
			}
			out = appendTable(out, rows[i:j])
			i = j - 1
			continue
		}
		out = append(out, HoverLine{Text: clipCols(plain(r)), Bold: strings.HasPrefix(r, "**")})
	}
	if len(out) > maxHoverLines {
		out = out[:maxHoverLines]
	}
	return out
}

func plain(s string) string {
	s = strings.ReplaceAll(s, "**", "")
	return strings.ReplaceAll(s, "`", "")
}

func clipCols(s string) string {
	n := 0
	for i := range s {
		if n == maxHoverCols {
			return s[:i] + "…"
		}
		n++
	}
	return s
}

func appendTable(out []HoverLine, rows []string) []HoverLine {
	type row struct {
		cells []string
		bold  bool
	}
	var tbl []row
	var width []int
	for _, r := range rows {
		cells := strings.Split(strings.Trim(r, "| "), "|")
		if len(cells) > 0 && strings.Trim(cells[0], "- ") == "" {
			continue // the separator row
		}
		bold := strings.Contains(r, "**")
		for i := range cells {
			cells[i] = strings.TrimSpace(plain(cells[i]))
			for len(width) <= i {
				width = append(width, 0)
			}
			width[i] = max(width[i], len([]rune(cells[i])))
		}
		tbl = append(tbl, row{cells, bold})
	}
	for k, r := range tbl {
		var b strings.Builder
		if k > 0 && r.bold {
			b.WriteString("> ")
		} else {
			b.WriteString("  ")
		}
		for i, c := range r.cells {
			b.WriteString(c)
			if i < len(r.cells)-1 {
				b.WriteString(strings.Repeat(" ", width[i]-len([]rune(c))+2))
			}
		}
		out = append(out, HoverLine{Text: clipCols(strings.TrimRight(b.String(), " ")), Bold: k == 0})
	}
	return out
}
