package source

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Break forces a line break before value index At on lines that are added
// (lines that already exist keep their own breaks). Comment, if not empty,
// is written as a comment line before the new line; Note is appended to the
// new line as a trailing comment.
type Break struct {
	At      int
	Comment string
	Note    string
}

// RewriteOptions tune Segment.Rewrite.
type RewriteOptions struct {
	// EOL is the line ending of added lines; "" keeps the text's own.
	EOL string
	// LineLimit is the most characters a rebuilt line may have: 0 means the
	// dialect's limit (80 for BASIC, none otherwise), a negative value means
	// none. A changed line that would be longer gives some of its values to
	// the next line.
	LineLimit int
	// Step is the step between the numbers of added BASIC lines; 0 keeps the
	// step the block already has.
	Step int
	// Breaks are forced breaks on added lines, in ascending order of At.
	Breaks []Break
}

// Result is the outcome of a rewrite.
type Result struct {
	// Edits are sorted by offset, do not overlap and refer to the original
	// text; there are none when nothing changes.
	Edits []Edit
	// Warnings are things the caller should tell the user, such as a BASIC
	// line number that collides with the next line.
	Warnings []string
}

// perLine is the number of values on a line when the block grows: the most
// common count of its lines (a short last line does not count), 8 at least
// for a block of one short line.
func (s *Segment) perLine() int {
	var counts []int
	for _, r := range s.rows {
		if len(r.toks) > 0 {
			counts = append(counts, len(r.toks))
		}
	}
	if len(counts) == 1 {
		return max(counts[0], 8)
	}
	freq := map[int]int{}
	best, bestN := 1, 0
	for _, c := range counts[:len(counts)-1] {
		freq[c]++
		if n := freq[c]; n > bestN || n == bestN && c > best {
			best, bestN = c, n
		}
	}
	return best
}

func nextBreak(bs []Break, k, n int) int {
	for _, b := range bs {
		if b.At > k && b.At < k+n {
			return b.At - k
		}
	}
	return n
}

// Rewrite writes data into the segment: the same directive and number
// format, the same values on each line, the same indentation, comments and
// line endings. Lines whose values do not change are not touched. When data
// is longer, the last line is filled and lines are added in the established
// layout; when it is shorter, trailing lines (and the comment lines before
// them) are dropped. A C array's declared size is updated.
func (s *Segment) Rewrite(data []byte, o RewriteOptions) (Result, error) {
	var res Result
	if len(s.rows) == 0 || len(s.rows[0].toks) == 0 {
		return res, errors.New("source: the segment has no data lines")
	}
	if len(data) == 0 {
		return res, errors.New("source: a data block needs at least one value")
	}
	if len(data) > MaxValues {
		return res, ErrTooLarge
	}
	eol := o.EOL
	if eol == "" {
		eol = s.Layout.EOL
	}
	if eol != "\n" && eol != "\r\n" {
		return res, fmt.Errorf("source: invalid line ending %q", eol)
	}
	old := s.Values
	grow := len(data) > len(old)
	if s.fragile && len(data) != len(old) {
		return res, errors.New("source: a comment spans lines in this array, so its size cannot change")
	}
	d := s.Layout.Dialect
	limit := o.LineLimit
	if limit == 0 && d == BASIC {
		limit = maxBasicLine
	}
	flat := s.Tokens()
	style := s.Layout.Style
	sepNew := s.Layout.Sep
	tokText := func(g int) string {
		if g < len(old) && old[g] == data[g] {
			t := flat[g]
			return s.src[t.Start:t.End]
		}
		return style.Format(data[g])
	}
	per := s.perLine()
	lastData := 0
	for i, r := range s.rows {
		if len(r.toks) > 0 {
			lastData = i
		}
	}
	// gapLen is the length of the separator before value j of row r.
	gapLen := func(r row, j int) int {
		if j < len(r.toks) {
			return r.toks[j].Start - r.toks[j-1].End
		}
		return len(sepNew)
	}
	build := func(r row, k, n int) (string, int) {
		raw := s.src[r.start:r.end]
		var sb strings.Builder
		sb.WriteString(raw[:r.toks[0].Start-r.start])
		for j := 0; j < n; j++ {
			if j > 0 {
				if j < len(r.toks) {
					sb.WriteString(raw[r.toks[j-1].End-r.start : r.toks[j].Start-r.start])
				} else {
					sb.WriteString(sepNew)
				}
			}
			sb.WriteString(tokText(k + j))
		}
		at := sb.Len()
		sb.WriteString(raw[r.toks[len(r.toks)-1].End-r.start:])
		return sb.String(), at
	}
	// fit is the number of the want values that keep the line within limit.
	fit := func(base, k, want int, gap func(j int) int) int {
		total := base
		for j := 0; j < want; j++ {
			total += len(tokText(k + j))
			if j > 0 {
				total += gap(j)
			}
			if total > limit && j > 0 {
				return j
			}
		}
		return want
	}

	var out, pending []string
	lastOut, lastAt := -1, 0
	k, oldK := 0, 0
	for ri, r := range s.rows {
		if len(r.toks) == 0 {
			pending = append(pending, s.src[r.start:r.end])
			continue
		}
		rowK := oldK
		oldK += len(r.toks)
		if k >= len(data) {
			break
		}
		n := len(r.toks)
		if grow && ri == lastData {
			n = max(n, per)
		}
		n = min(n, len(data)-k)
		if limit > 0 {
			same := k == rowK && n == len(r.toks)
			for j := 0; same && j < n; j++ {
				same = data[k+j] == old[rowK+j]
			}
			if !same {
				head := r.toks[0].Start - r.start
				tail := r.end - r.toks[len(r.toks)-1].End
				n = fit(head+tail, k, n, func(j int) int { return gapLen(r, j) })
			}
		}
		text, at := build(r, k, n)
		out = append(out, pending...)
		pending = nil
		out = append(out, text)
		lastOut, lastAt = len(out)-1, at
		k += n
	}

	var extra []string
	if k < len(data) {
		tmpl := s.rows[lastData]
		raw := s.src[tmpl.start:tmpl.end]
		cStyle := d == C
		trailing := s.Layout.TrailingComma
		if cStyle && lastOut >= 0 {
			// the old last line gets a comma now that lines follow it; blanks
			// that only separated it from the "}" go
			t := out[lastOut]
			switch rest := strings.TrimSpace(t[lastAt:]); {
			case rest == "" || rest == ",":
				out[lastOut] = t[:lastAt] + ","
			case !trailing:
				out[lastOut] = t[:lastAt] + "," + t[lastAt:]
			}
		}
		indent := tmpl.indent
		switch {
		case d == C && (tmpl.inline || indent == "" && tmpl.start == s.Start):
			indent = defaultCIn
		case d != C && d != BASIC && tmpl.labeled && indent == "":
			indent = defaultAsmIn
		}
		mark := s.Layout.CommentMark
		if mark == "" {
			mark = ";"
			if d == KickAss {
				mark = "//"
			}
		}
		step := o.Step
		if step <= 0 {
			step = s.step
		}
		num := tmpl.num
		warnedCollide, warnedMax := false, false
		for k < len(data) {
			n := min(per, len(data)-k)
			n = min(n, nextBreak(o.Breaks, k, n))
			note := ""
			for _, b := range o.Breaks {
				if b.At != k {
					continue
				}
				if b.Comment != "" && d != BASIC {
					if cStyle {
						extra = append(extra, indent+"/* "+b.Comment+" */")
					} else {
						extra = append(extra, indent+mark+" "+b.Comment)
					}
				}
				note = b.Note
			}
			var head string
			switch {
			case d == BASIC:
				head = raw[:tmpl.toks[0].Start-tmpl.start]
				if tmpl.num >= 0 {
					num += step
					head = raw[:tmpl.numStart-tmpl.start] + strconv.Itoa(num) + raw[tmpl.numEnd-tmpl.start:tmpl.toks[0].Start-tmpl.start]
					if s.nextNum > 0 && num >= s.nextNum && !warnedCollide {
						warnedCollide = true
						res.Warnings = append(res.Warnings, fmt.Sprintf("new line number %d collides with the program's line %d; renumber the program", num, s.nextNum))
					}
					if num > 63999 && !warnedMax {
						warnedMax = true
						res.Warnings = append(res.Warnings, fmt.Sprintf("new line number %d is above 63999", num))
					}
				}
			case cStyle:
				head = indent
			default:
				head = indent + tmpl.dir + tmpl.after
			}
			tail := ""
			if cStyle && (trailing || k+n < len(data)) {
				tail = ","
			}
			if limit > 0 {
				n = fit(len(head)+len(tail), k, n, func(int) int { return len(sepNew) })
				if cStyle && (trailing || k+n < len(data)) {
					tail = ","
				} else {
					tail = ""
				}
			}
			var sb strings.Builder
			sb.WriteString(head)
			for j := 0; j < n; j++ {
				if j > 0 {
					sb.WriteString(sepNew)
				}
				sb.WriteString(tokText(k + j))
			}
			sb.WriteString(tail)
			if note != "" {
				if cStyle {
					sb.WriteString("  /* " + note + " */")
				} else if d != BASIC {
					sb.WriteString("  " + mark + " " + note)
				}
			}
			extra = append(extra, sb.String())
			k += n
		}
	}

	var edits []Edit
	if d == C && s.DeclStart >= 0 && len(data) != len(old) {
		edits = append(edits, Edit{s.DeclStart, s.DeclEnd - s.DeclStart, strconv.Itoa(len(data))})
	}
	for i := range out {
		r := s.rows[i]
		oldText := s.src[r.start:r.end]
		if out[i] != oldText {
			edits = append(edits, trimEdit(r.start, oldText, out[i]))
		}
	}
	lastRow := s.rows[len(s.rows)-1]
	if len(out) < len(s.rows) {
		cut := s.rows[len(out)-1].end
		edits = append(edits, Edit{cut, lastRow.end - cut, ""})
	}
	if len(extra) > 0 {
		text := eol + strings.Join(extra, eol)
		if d == C && lastRow.end == s.End {
			text += eol
		}
		edits = append(edits, Edit{lastRow.end, 0, text})
	}
	res.Edits = mergeTouching(edits)
	return res, nil
}

// mergeTouching joins edits where one ends exactly where the next starts.
func mergeTouching(in []Edit) []Edit {
	var out []Edit
	for _, e := range in {
		if n := len(out); n > 0 && out[n-1].Off+out[n-1].Len == e.Off {
			out[n-1].Len += e.Len
			out[n-1].Text += e.Text
			continue
		}
		out = append(out, e)
	}
	return out
}

func isContinuation(b byte) bool { return b&0xC0 == 0x80 }

// trimEdit makes the smallest edit that turns old (at off) into new: the
// common start and end are left alone, never inside a UTF-8 sequence.
func trimEdit(off int, old, new string) Edit {
	p := 0
	for p < len(old) && p < len(new) && old[p] == new[p] {
		p++
	}
	for p > 0 && (p < len(old) && isContinuation(old[p]) || p < len(new) && isContinuation(new[p])) {
		p--
	}
	q := 0
	for q < len(old)-p && q < len(new)-p && old[len(old)-1-q] == new[len(new)-1-q] {
		q++
	}
	for q > 0 && (isContinuation(old[len(old)-q]) || isContinuation(new[len(new)-q])) {
		q--
	}
	return Edit{Off: off + p, Len: len(old) - p - q, Text: new[p : len(new)-q]}
}
