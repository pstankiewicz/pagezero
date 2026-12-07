package gitrepo

import (
	"errors"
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

// ParseDiff splits a diff of one file. It refuses a diff of several files, a
// binary file, and a diff without hunks.
func ParseDiff(text string) (*FileDiff, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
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
	h := -1
	for i, s := range d.Hunks {
		if line >= s {
			h = i
		}
	}
	if line < 0 || line >= len(d.Lines) {
		return -1
	}
	return h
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
	start, end := d.hunkRange(h)
	a, c, err := parseStarts(d.Lines[start])
	if err != nil {
		return "", err
	}
	var body []string
	oldN, newN, changed := 0, 0, 0
	lastKept := false
	for i := start + 1; i < end; i++ {
		l := d.Lines[i]
		if l == "" {
			l = " " // an empty context line whose space was lost
		}
		pick := sel == nil || sel[i]
		switch l[0] {
		case ' ':
			body = append(body, l)
			oldN++
			newN++
			lastKept = true
		case '+':
			switch {
			case pick:
				body = append(body, l)
				newN++
				changed++
				lastKept = true
			case reverse:
				body = append(body, " "+l[1:])
				oldN++
				newN++
				lastKept = true
			default:
				lastKept = false
			}
		case '-':
			switch {
			case pick:
				body = append(body, l)
				oldN++
				changed++
				lastKept = true
			case !reverse:
				body = append(body, " "+l[1:])
				oldN++
				newN++
				lastKept = true
			default:
				lastKept = false
			}
		case '\\':
			if lastKept {
				body = append(body, l)
			}
		default:
			return "", errPatch
		}
	}
	if changed == 0 {
		return "", errors.New("gitrepo: no changed line is selected")
	}
	_, rest, _ := strings.Cut(d.Lines[start][3:], "@@")
	head := "@@ -" + strconv.Itoa(a) + "," + strconv.Itoa(oldN) + " +" + strconv.Itoa(c) + "," + strconv.Itoa(newN) + " @@" + rest
	var b strings.Builder
	for _, l := range d.Lines[:d.HeaderEnd] {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	b.WriteString(head)
	b.WriteByte('\n')
	for _, l := range body {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	return b.String(), nil
}
