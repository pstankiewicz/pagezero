package ui

import (
	"fmt"
	"strings"

	"pagezero/internal/gitdiff"
)

// unifiedDiffMax bounds the lines of a diff the Local History view builds.
const unifiedDiffMax = 20000

// diffContext is the number of unchanged lines around a change.
const diffContext = 3

// diffLines cuts a text into lines without their line ends (LF, CRLF or a
// lone CR before the end); the newline after the last line starts no line.
func diffLines(text string) []string {
	if text == "" {
		return nil
	}
	out := make([]string, 0, strings.Count(text, "\n")+1)
	for len(text) > 0 {
		i := strings.IndexByte(text, '\n')
		l := text
		if i >= 0 {
			l, text = text[:i], text[i+1:]
		} else {
			text = ""
		}
		out = append(out, strings.TrimSuffix(l, "\r"))
	}
	return out
}

// unifiedDiff compares old with cur and returns the changes as the lines of
// a unified diff ("@@ -a,b +c,d @@", " " context, "-" removed from old, "+"
// added in cur). same is true when the texts hold the same lines; ok is
// false when the texts are too big to compare. The result is cut at
// unifiedDiffMax lines.
func unifiedDiff(old, cur string) (lines []string, same, ok bool) {
	r := gitdiff.Diff(old, cur)
	if r == nil {
		return nil, false, false
	}
	if !r.Changed() {
		return nil, true, true
	}
	a, b := diffLines(old), diffLines(cur)
	hs := r.Hunks
	for i := 0; i < len(hs) && len(lines) < unifiedDiffMax; {
		// Join the hunks whose context meets.
		j := i
		for j+1 < len(hs) && hs[j+1].BaseStart-(hs[j].BaseStart+hs[j].BaseLen) <= 2*diffContext {
			j++
		}
		from := max(hs[i].BaseStart-diffContext, 0)
		to := min(hs[j].BaseStart+hs[j].BaseLen+diffContext, len(a))
		curFrom := hs[i].CurStart - (hs[i].BaseStart - from)
		curTo := hs[j].CurStart + hs[j].CurLen + (to - (hs[j].BaseStart + hs[j].BaseLen))
		lines = append(lines, fmt.Sprintf("@@ -%d,%d +%d,%d @@", from+1, to-from, curFrom+1, curTo-curFrom))
		pos := from
		for k := i; k <= j; k++ {
			h := hs[k]
			for ; pos < h.BaseStart && pos < len(a); pos++ {
				lines = append(lines, " "+a[pos])
			}
			for n := 0; n < h.BaseLen && h.BaseStart+n < len(a); n++ {
				lines = append(lines, "-"+a[h.BaseStart+n])
			}
			for n := 0; n < h.CurLen && h.CurStart+n < len(b); n++ {
				lines = append(lines, "+"+b[h.CurStart+n])
			}
			pos = h.BaseStart + h.BaseLen
		}
		for ; pos < to; pos++ {
			lines = append(lines, " "+a[pos])
		}
		i = j + 1
	}
	if len(lines) > unifiedDiffMax {
		lines = lines[:unifiedDiffMax]
	}
	return lines, false, true
}
