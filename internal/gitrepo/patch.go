package gitrepo

import (
	"errors"
	"sort"
	"strconv"
	"strings"
)

// FileDiff is the unified diff of one file, split into lines, with the
// positions of its hunks. It is what hunk and line staging work on.
type FileDiff struct {
	// Lines are the lines of the diff without their newlines.
	Lines []string
	// HeaderEnd is the number of header lines before the first hunk.
	HeaderEnd int
	// Hunks are the indexes in Lines of the "@@" lines.
	Hunks []int
}

var errPatch = errors.New("gitrepo: this diff cannot be applied in parts")

// ErrWholeFileOnly says that a part of a deleted file cannot be unstaged or
// discarded: the file is missing from the place the patch goes to, and git
// apply cannot create a file from a partial reversed patch. The whole file
// can still be unstaged or discarded.
var ErrWholeFileOnly = errors.New("gitrepo: only the whole deleted file can be restored")

// ParseDiff splits a diff of one file. It refuses a diff of several files, a
// binary file, and a diff without hunks. The text must be the raw bytes of
// git's output (Client.DiffRaw), never the cleaned text shown on screen: a
// patch made from the shown text would lose carriage returns and bytes.
func ParseDiff(text string) (*FileDiff, error) {
	// The text is the raw output of git: carriage returns and any bytes stay
	// as they are, because the patch is built from these lines.
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return nil, errPatch
	}
	d := &FileDiff{Lines: strings.Split(text, "\n"), HeaderEnd: -1}
	files := 0
	for i, l := range d.Lines {
		switch {
		case strings.HasPrefix(l, "diff --git ") && d.HeaderEnd < 0:
			files++
		case strings.HasPrefix(l, "Binary files ") || strings.HasPrefix(l, "GIT binary patch"):
			return nil, errPatch
		case strings.HasPrefix(l, "@@ "):
			if d.HeaderEnd < 0 {
				d.HeaderEnd = i
			}
			d.Hunks = append(d.Hunks, i)
		case d.HeaderEnd >= 0 && strings.HasPrefix(l, "diff --git "):
			return nil, errPatch // a second file
		}
	}
	if files != 1 || len(d.Hunks) == 0 || d.HeaderEnd <= 0 {
		return nil, errPatch
	}
	return d, nil
}

// HunkAt returns the index of the hunk that holds line, or -1 for a line of
// the header.
func (d *FileDiff) HunkAt(line int) int {
	if line < 0 || line >= len(d.Lines) {
		return -1
	}
	return sort.SearchInts(d.Hunks, line+1) - 1
}

// ParseDiffCut is ParseDiff for output that git was cut short at a size
// limit: the last line may be partial, so the text ends at the last newline
// and the last hunk, which may be incomplete, is left out.
func ParseDiffCut(text string) (*FileDiff, error) {
	if i := strings.LastIndexByte(text, '\n'); i >= 0 {
		text = text[:i+1]
	} else {
		return nil, errPatch
	}
	d, err := ParseDiff(text)
	if err != nil {
		return nil, err
	}
	if len(d.Hunks) < 2 {
		return nil, errPatch
	}
	last := d.Hunks[len(d.Hunks)-1]
	d.Lines = d.Lines[:last]
	d.Hunks = d.Hunks[:len(d.Hunks)-1]
	return d, nil
}

// hunkRange is the lines of hunk h, the "@@" line first.
func (d *FileDiff) hunkRange(h int) (int, int) {
	end := len(d.Lines)
	if h+1 < len(d.Hunks) {
		end = d.Hunks[h+1]
	}
	return d.Hunks[h], end
}

// HunkLines returns the first and last line (exclusive) of hunk h.
func (d *FileDiff) HunkLines(h int) (int, int) { return d.hunkRange(h) }

// parseStarts reads the two start numbers of "@@ -a,b +c,d @@".
func parseStarts(l string) (a, c int, err error) {
	f := strings.Fields(l)
	if len(f) < 3 || f[0] != "@@" || !strings.HasPrefix(f[1], "-") || !strings.HasPrefix(f[2], "+") {
		return 0, 0, errPatch
	}
	num := func(s string) (int, error) {
		s, _, _ = strings.Cut(s[1:], ",")
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || n > 1<<30 {
			return 0, errPatch
		}
		return n, nil
	}
	if a, err = num(f[1]); err != nil {
		return
	}
	c, err = num(f[2])
	return
}

// Patch makes a patch of hunk h. When sel is not nil only the changed lines
// whose indexes (in Lines) are in it are part of the patch; the others stay
// as they are. reverse says the patch is going to be applied backwards
// (unstage, discard): the lines left out then differ in what they turn into.
func (d *FileDiff) Patch(h int, sel map[int]bool, reverse bool) (string, error) {
	if h < 0 || h >= len(d.Hunks) {
		return "", errPatch
	}
	return d.build(h, h, func(i int) bool { return sel == nil || sel[i] }, reverse)
}

// PatchRange makes one patch of all the hunks that hold a changed line with an
// index in first..last (indexes in Lines). Only those lines are part of the
// patch. It walks the diff once, so a selection of a whole big diff is cheap.
func (d *FileDiff) PatchRange(first, last int, reverse bool) (string, error) {
	if first > last || last < 0 || first >= len(d.Lines) {
		return "", errPatch
	}
	first, last = max(first, 0), min(last, len(d.Lines)-1)
	h0, h1 := d.HunkAt(first), d.HunkAt(last)
	if h0 < 0 {
		h0 = 0
	}
	if h1 < h0 {
		return "", errPatch
	}
	return d.build(h0, h1, func(i int) bool { return i >= first && i <= last }, reverse)
}

// entry is one body line of a hunk: its kind (' ', '+', '-'), its text and
// whether a "\ No newline at end of file" marker follows it.
type entry struct {
	kind  byte
	idx   int
	text  string
	noEOL bool
}

// build makes the patch of the hunks h0..h1 with the changed lines for which
// pick is true. Hunks without such a line are left out.
//
// Terms: "cur" is the side that exists now (the old side of a forward patch,
// the new side of a reversed one), "res" is what the apply produces. A line
// that is only in cur and is not picked stays; a line only in res stays out
// unless picked. A line without a final newline can only be the last line of
// the result: where a line is followed by another one in the result, it gets
// its newline, which a lone context line cannot express, so it is written as
// a pair, the old line with its marker and the new one without.
func (d *FileDiff) build(h0, h1 int, pick func(int) bool, reverse bool) (string, error) {
	curKind, resKind := byte('-'), byte('+')
	if reverse {
		curKind, resKind = '+', '-'
	}
	var b strings.Builder
	header, err := d.partialHeader(pick, reverse)
	if err != nil {
		return "", err
	}
	for _, l := range header {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	hunks, changed, cum := 0, 0, 0
	var ents []entry
	var body []string
	for h := h0; h <= h1; h++ {
		start, end := d.hunkRange(h)
		a, c, err := parseStarts(d.Lines[start])
		if err != nil {
			return "", err
		}
		ents = ents[:0]
		for i := start + 1; i < end; i++ {
			l := d.Lines[i]
			if l == "" {
				l = " " // an empty context line whose space was lost
			}
			switch l[0] {
			case ' ', '+', '-':
				ents = append(ents, entry{kind: l[0], idx: i, text: l[1:]})
			case '\\':
				if len(ents) == 0 {
					return "", errPatch
				}
				ents[len(ents)-1].noEOL = true
			default:
				return "", errPatch
			}
		}
		// Which lines are in the result, and which one is the last of them.
		lastRes, ch := -1, 0
		for k, e := range ents {
			in := true
			switch e.kind {
			case curKind:
				in = !pick(e.idx)
				if !in {
					ch++
				}
			case resKind:
				in = pick(e.idx)
				if in {
					ch++
				}
			}
			if in {
				lastRes = k
			}
		}
		if ch == 0 {
			continue
		}
		body = body[:0]
		curN, resN := 0, 0
		for k, e := range ents {
			mark := func() {
				if e.noEOL {
					body = append(body, "\\ No newline at end of file")
				}
			}
			switch e.kind {
			case ' ':
				if e.noEOL && k != lastRes {
					return "", errPatch
				}
				body = append(body, " "+e.text)
				mark()
				curN++
				resN++
			case curKind:
				switch {
				case pick(e.idx):
					body = append(body, string(curKind)+e.text)
					mark()
					curN++
				case !e.noEOL || k == lastRes:
					body = append(body, " "+e.text)
					mark()
					curN++
					resN++
				default:
					// The line stays but gets a newline.
					cl := string(curKind) + e.text
					rl := string(resKind) + e.text
					if reverse {
						body = append(body, rl)
						body = append(body, cl)
					} else {
						body = append(body, cl)
					}
					mark()
					if !reverse {
						body = append(body, rl)
					}
					curN++
					resN++
				}
			case resKind:
				if pick(e.idx) {
					body = append(body, string(resKind)+e.text)
					if k == lastRes {
						mark()
					}
					resN++
				}
			}
		}
		cs := a
		if reverse {
			cs = c
		}
		first := cs
		if curN == 0 {
			first++
		}
		rs := first + cum
		if resN == 0 {
			rs--
		}
		cum += resN - curN
		os, ns := cs, rs
		on, nn := curN, resN
		if reverse {
			os, ns, on, nn = rs, cs, resN, curN
		}
		_, rest, _ := strings.Cut(d.Lines[start][3:], "@@")
		b.WriteString("@@ -" + strconv.Itoa(os) + "," + strconv.Itoa(on) + " +" + strconv.Itoa(ns) + "," + strconv.Itoa(nn) + " @@" + rest + "\n")
		for _, l := range body {
			b.WriteString(l)
			b.WriteByte('\n')
		}
		hunks++
		changed += ch
	}
	if hunks == 0 || changed == 0 {
		return "", errors.New("gitrepo: no changed line is selected")
	}
	return b.String(), nil
}

// partialHeader returns the header lines of the patch. They are the header of
// the diff, except when the diff makes or deletes the whole file and only some
// of its lines are picked: git apply refuses a partial patch with "new file
// mode" or "deleted file mode" ("depends on old contents"), so the header is
// rewritten as a change of an existing file.
//
//   - New file (staged, or intent-to-add), going backwards or forwards onto an
//     entry that exists (the index entry, the empty intent-to-add entry or the
//     work file): "--- /dev/null" becomes "--- a/<path>". The result is the
//     file with only the picked or only the unpicked lines. A partial pick
//     always leaves at least one line, so the file never ends up empty; to
//     remove it, pick every line (the header then stays as git wrote it).
//   - Deleted file going forward (stage a part of a deletion): the index still
//     has the file, "+++ /dev/null" becomes "+++ b/<path>", and the file stays
//     in the index with the lines that are not deleted.
//   - Deleted file going backwards: the file is missing where the patch goes,
//     so a part cannot be restored; ErrWholeFileOnly.
func (d *FileDiff) partialHeader(pick func(int) bool, reverse bool) ([]string, error) {
	head := d.Lines[:d.HeaderEnd]
	isNew, isDel := false, false
	for _, l := range head {
		isNew = isNew || strings.HasPrefix(l, "new file mode ")
		isDel = isDel || strings.HasPrefix(l, "deleted file mode ")
	}
	if !isNew && !isDel {
		return head, nil
	}
	partial := false
	for i := d.HeaderEnd; i < len(d.Lines) && !partial; i++ {
		if l := d.Lines[i]; l != "" && (l[0] == '+' || l[0] == '-') && !pick(i) {
			partial = true
		}
	}
	if !partial {
		return head, nil
	}
	if isDel && reverse {
		return nil, ErrWholeFileOnly
	}
	out := make([]string, 0, len(head))
	var oldName, newName string
	for _, l := range head {
		switch {
		case strings.HasPrefix(l, "--- "):
			oldName = l[4:]
		case strings.HasPrefix(l, "+++ "):
			newName = l[4:]
		}
	}
	for _, l := range head {
		switch {
		case strings.HasPrefix(l, "new file mode "), strings.HasPrefix(l, "deleted file mode "), strings.HasPrefix(l, "index "):
			// dropped: the file exists on both sides now
		case l == "--- /dev/null" && isNew:
			out = append(out, "--- "+swapSide(newName, "b/", "a/"))
		case l == "+++ /dev/null" && isDel:
			out = append(out, "+++ "+swapSide(oldName, "a/", "b/"))
		default:
			out = append(out, l)
		}
	}
	return out, nil
}

// swapSide turns a "b/path" (or quoted "\"b/path\"") name of a diff header
// into the one with the other prefix.
func swapSide(name, from, to string) string {
	switch {
	case strings.HasPrefix(name, from):
		return to + name[len(from):]
	case strings.HasPrefix(name, `"`+from):
		return `"` + to + name[len(from)+1:]
	}
	return name
}
