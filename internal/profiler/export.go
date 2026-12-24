package profiler

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// csvField quotes a field when it needs it. A field that starts with a
// character a spreadsheet takes for a formula is prefixed with an apostrophe,
// so a label named "=cmd" cannot run anything when the file is opened.
func csvField(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		s = "'" + s
	}
	if strings.ContainsAny(s, ",\"\r\n") {
		s = `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

// WriteCSV writes the hottest routines, then the hottest lines, as CSV with
// a header row each, separated by an empty line.
func WriteCSV(w io.Writer, a *Analysis) error {
	var b strings.Builder
	b.WriteString("routine,address,file,line,cycles,percent,calls,project,player\n")
	for _, h := range a.Hot {
		fmt.Fprintf(&b, "%s,$%04X,%s,%s,%d,%.2f,%d,%t,%t\n", csvField(h.Name), h.Addr, csvField(h.File), lineText(h.Line, h.HasLine),
			h.Cycles, h.Percent, h.Calls, h.Project, h.Player)
	}
	b.WriteString("\nfile,line,cycles,percent\n")
	type fl struct {
		file   string
		line   int
		cycles uint64
	}
	var rows []fl
	for f, m := range a.Heat {
		for l, c := range m {
			rows = append(rows, fl{f, l, c})
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].cycles != rows[j].cycles {
			return rows[i].cycles > rows[j].cycles
		}
		if rows[i].file != rows[j].file {
			return rows[i].file < rows[j].file
		}
		return rows[i].line < rows[j].line
	})
	for _, r := range rows {
		pct := 0.0
		if a.Total > 0 {
			pct = 100 * float64(r.cycles) / float64(a.Total)
		}
		fmt.Fprintf(&b, "%s,%d,%d,%.2f\n", csvField(r.file), r.line, r.cycles, pct)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func lineText(line int, ok bool) string {
	if !ok {
		return ""
	}
	return strconv.Itoa(line)
}

// WriteText writes the hottest routines as a table for people.
func WriteText(w io.Writer, a *Analysis, limit int) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%d cycles", a.Total)
	if a.Sampled {
		fmt.Fprintf(&b, " (sampled: %d windows of the CPU history)", a.Windows)
	}
	b.WriteString("\n")
	for i, h := range a.Hot {
		if limit > 0 && i >= limit {
			break
		}
		where := ""
		if h.HasLine {
			where = h.File + ":" + strconv.Itoa(h.Line)
		}
		fmt.Fprintf(&b, "%-24s %10d %6.2f%%  %s\n", h.Name, h.Cycles, h.Percent, where)
	}
	_, err := io.WriteString(w, b.String())
	return err
}
