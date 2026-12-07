// Package gitdiff computes the git change markers of the editor gutter: the
// text of a file at HEAD (read with the user's own git program, there is no
// built-in git client), a line diff of it against the buffer and a Service
// that does both off the UI goroutine.
package gitdiff

import "strings"

// Marks of a line of the buffer (Result.Cur). The values are shared with the
// view package's ChangeMark, so a Result can feed the gutter directly.
const (
	Added    uint8 = 1 << iota // a new line
	Modified                   // a line that replaces others
	DelAbove                   // lines were deleted just above this one
	DelBelow                   // lines were deleted just below this one (end of text)
	Removed                    // base side only: this line is gone from the buffer
)

// Limits of the diff. Past them the whole of the differing middle is one
// changed block, so that no input makes the diff slow or large.
const (
	// MaxBytes is the largest text, base or buffer, that is compared.
	MaxBytes = 8 << 20
	// MaxEdits bounds the edit distance Myers' algorithm explores. The trace
	// it keeps takes (MaxEdits+1)^2 * 4 bytes.
	MaxEdits = 1000
	// MaxWork bounds the steps of the algorithm (diagonals visited plus
	// lines compared along snakes).
	MaxWork = 30_000_000
	// MaxLines is the most lines of either text that are compared.
	MaxLines = 1 << 20
)

// Hunk is a run of changed lines: Base lines [BaseStart, BaseStart+BaseLen)
// became buffer lines [CurStart, CurStart+CurLen). Either length may be 0.
type Hunk struct {
	BaseStart, BaseLen int
	CurStart, CurLen   int
}

// Result is a line diff of a base text against a buffer.
type Result struct {
	// Cur has a mark for every line of the buffer, Base one for every line
	// of the base text (Modified or Removed).
	Cur, Base []uint8
	Hunks     []Hunk
	// Capped is true when a limit was reached and the differing middle of
	// the texts is reported as one changed block.
	Capped bool
}

// CurMark returns the marks of a 0-based buffer line; nil-safe.
func (r *Result) CurMark(line int) uint8 {
	if r == nil || line < 0 || line >= len(r.Cur) {
		return 0
	}
	return r.Cur[line]
}

// BaseMark returns the marks of a 0-based base line; nil-safe.
func (r *Result) BaseMark(line int) uint8 {
	if r == nil || line < 0 || line >= len(r.Base) {
		return 0
	}
	return r.Base[line]
}

// Changed reports whether the buffer differs from the base.
func (r *Result) Changed() bool { return r != nil && len(r.Hunks) > 0 }

// splitLines cuts text into lines. The newline after the last line does not
// start another (empty) one, so "a" and "a\n" have the same lines.
func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	out := make([]string, 0, strings.Count(text, "\n")+1)
	for len(text) > 0 {
		i := strings.IndexByte(text, '\n')
		if i < 0 {
			out = append(out, text)
			break
		}
		out = append(out, text[:i])
		text = text[i+1:]
	}
	return out
}

// trimCR drops a CR before the line end: the base from git may have CRLF
// (core.autocrlf) where the buffer, which keeps its line ending apart, has
// LF, and the lines are compared without the ending.
func trimCR(s string) string {
	if len(s) > 0 && s[len(s)-1] == '\r' {
		return s[:len(s)-1]
	}
	return s
}

func same(a, b string) bool { return trimCR(a) == trimCR(b) }

// Diff compares base with cur by lines. Texts over MaxBytes are not
// compared: the result is nil. The time and memory are bounded (see the
// limits above).
func Diff(base, cur string) *Result {
	if len(base) > MaxBytes || len(cur) > MaxBytes ||
		strings.Count(base, "\n") > MaxLines || strings.Count(cur, "\n") > MaxLines {
		return nil
	}
	a, b := splitLines(base), splitLines(cur)
	res := &Result{Cur: make([]uint8, max(len(b), 1)), Base: make([]uint8, len(a))}

	// The common start and end need no algorithm.
	pre := 0
	for pre < len(a) && pre < len(b) && same(a[pre], b[pre]) {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && same(a[len(a)-1-suf], b[len(b)-1-suf]) {
		suf++
	}
	ma, mb := a[pre:len(a)-suf], b[pre:len(b)-suf]
	if len(ma) == 0 && len(mb) == 0 {
		return res
	}

	delA := make([]bool, len(ma))
	insB := make([]bool, len(mb))
	switch {
	case len(ma) == 0:
		for i := range insB {
			insB[i] = true
		}
	case len(mb) == 0:
		for i := range delA {
			delA[i] = true
		}
	default:
		ids := make(map[string]int32, len(ma)+len(mb))
		intern := func(lines []string) []int32 {
			out := make([]int32, len(lines))
			for i, l := range lines {
				l = trimCR(l)
				id, ok := ids[l]
				if !ok {
					id = int32(len(ids))
					ids[l] = id
				}
				out[i] = id
			}
			return out
		}
		if !myers(intern(ma), intern(mb), delA, insB) {
			res.Capped = true
			for i := range delA {
				delA[i] = true
			}
			for i := range insB {
				insB[i] = true
			}
		}
	}

	// Lines kept by the diff pair up in order, so a run of deleted base lines
	// and the run of inserted buffer lines at the same place are one hunk.
	i, j := 0, 0
	for i < len(ma) || j < len(mb) {
		if i < len(ma) && j < len(mb) && !delA[i] && !insB[j] {
			i++
			j++
			continue
		}
		s, t := i, j
		for i < len(ma) && delA[i] {
			i++
		}
		for j < len(mb) && insB[j] {
			j++
		}
		res.addHunk(Hunk{BaseStart: pre + s, BaseLen: i - s, CurStart: pre + t, CurLen: j - t}, len(b))
	}
	return res
}

// addHunk records a hunk and its marks. Lines that replace others are
// Modified, the surplus are Added; surplus deleted lines leave a DelBelow
// mark after the last buffer line of the hunk (or DelAbove on the next line
// when the hunk has no buffer lines).
func (r *Result) addHunk(h Hunk, curLines int) {
	r.Hunks = append(r.Hunks, h)
	common := min(h.BaseLen, h.CurLen)
	for k := 0; k < h.CurLen; k++ {
		if k < common {
			r.Cur[h.CurStart+k] |= Modified
		} else {
			r.Cur[h.CurStart+k] |= Added
		}
	}
	for k := 0; k < h.BaseLen; k++ {
		if k < common {
			r.Base[h.BaseStart+k] |= Modified
		} else {
			r.Base[h.BaseStart+k] |= Removed
		}
	}
	if h.BaseLen > h.CurLen {
		switch {
		case h.CurLen > 0:
			r.Cur[h.CurStart+h.CurLen-1] |= DelBelow
		case h.CurStart < curLines:
			r.Cur[h.CurStart] |= DelAbove
		case curLines > 0:
			r.Cur[curLines-1] |= DelBelow
		default:
			r.Cur[0] |= DelAbove
		}
	}
}

// myers marks the lines of a that are not in the common subsequence of a and
// b in delA and the lines of b that are not in it in insB. It is the greedy
// O(ND) algorithm with the trace kept for the way back; it gives up (false)
// when the edit distance passes MaxEdits or the work passes MaxWork.
func myers(a, b []int32, delA, insB []bool) bool {
	n, m := len(a), len(b)
	dmax := min(n+m, MaxEdits)
	off := dmax + 1
	v := make([]int32, 2*dmax+3)
	// trace[d] is v[off-d : off+d+1] as it was after round d.
	trace := make([][]int32, 0, 64)
	work := 0
	done := -1
	for d := 0; d <= dmax && done < 0; d++ {
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || k != d && v[off+k-1] < v[off+k+1] {
				x = int(v[off+k+1])
			} else {
				x = int(v[off+k-1]) + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
				work++
			}
			work++
			v[off+k] = int32(x)
			if x >= n && y >= m {
				done = d
				break
			}
			if work > MaxWork {
				return false
			}
		}
		snap := make([]int32, 2*d+1)
		copy(snap, v[off-d:off+d+1])
		trace = append(trace, snap)
	}
	if done < 0 {
		return false
	}
	// Walk back from (n, m); the snakes between the edits are the lines kept.
	x, y := n, m
	for d := done; d > 0; d-- {
		prev := trace[d-1] // index k+(d-1)
		k := x - y
		var pk int
		if k == -d || k != d && prev[k-1+d-1] < prev[k+1+d-1] {
			pk = k + 1
		} else {
			pk = k - 1
		}
		px := int(prev[pk+d-1])
		py := px - pk
		if pk == k+1 { // a step down: b[py] was inserted
			insB[py] = true
		} else { // a step right: a[px] was deleted
			delA[px] = true
		}
		x, y = px, py
	}
	return true
}
