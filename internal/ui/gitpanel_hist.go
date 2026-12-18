package ui

import (
	"context"
	"strings"

	"pagezero/internal/gitrepo"
)

// The History tab as a split view: the commits at the left, the files of the
// selected commit in the middle, the diff of the selected file at the right.
// Entry 0 of the files is the message and the stat of the commit.

// histDetail is the commit shown in the two right columns.
type histDetail struct {
	hash  string // the commit d belongs to
	asked string // the commit a job was sent for
	d     *gitrepo.CommitDetail
	err   string
	sel   int // entry shown: 0 is the message, n the file n-1
	ftop  int // first entry in the files column
	dtop  int // first line in the diff column
	dleft int // first character (rune) of the lines in the diff column
	// Left edges of the columns at the last frame, for the wheel.
	filesX, diffX int
}

// entries is the number of rows of the files column.
func (h *histDetail) entries() int {
	if h.d == nil {
		return 0
	}
	return 1 + len(h.d.Files)
}

// lines are the lines of the entry shown.
func (h *histDetail) lines() []string {
	if h.d == nil {
		return nil
	}
	if h.sel <= 0 || h.sel > len(h.d.Files) {
		return h.d.Head
	}
	return h.d.Files[h.sel-1].Lines
}

func (h *histDetail) selectEntry(i int, vis int) {
	n := h.entries()
	if n == 0 {
		return
	}
	h.sel = min(max(i, 0), n-1)
	h.dtop, h.dleft = 0, 0
	if h.sel < h.ftop {
		h.ftop = h.sel
	}
	if h.sel >= h.ftop+vis {
		h.ftop = h.sel - vis + 1
	}
}

func (h *histDetail) scrollDiff(d, vis int) {
	h.dtop = min(max(h.dtop+d, 0), max(len(h.lines())-vis, 0))
}

// maxDiffLeft bounds the sideways scrolling of the diff column.
const maxDiffLeft = 4000

// scrollDiffX moves the diff column sideways by d characters; the drawing
// keeps it where the longest visible line still shows.
func (h *histDetail) scrollDiffX(d int) {
	h.dleft = min(max(h.dleft+d, 0), maxDiffLeft)
}

// diffCut returns the part of a diff line that starts at character left.
func diffCut(l string, left int) string {
	if left <= 0 {
		return l
	}
	n := 0
	for i := range l {
		if n == left {
			return l[i:]
		}
		n++
	}
	return ""
}

func (h *histDetail) scrollFiles(d, vis int) {
	h.ftop = min(max(h.ftop+d, 0), max(h.entries()-vis, 0))
}

// gitWantDetail asks for the files of the selected commit when they are not
// there yet. Jobs of the same key replace each other while queued, so moving
// quickly through the list costs one read.
func (s *state) gitWantDetail() {
	gp := &s.gp
	h := &gp.hd
	if gp.client == nil || gp.csel < 0 || gp.csel >= len(gp.commits) {
		return
	}
	hash := gp.commits[gp.csel].Hash
	if hash == h.hash || hash == h.asked {
		return
	}
	h.asked = hash
	gen, c := gp.gen, gp.client
	s.gitWorker().Submit(&gitrepo.Job{Name: "show", Key: "commitdetail", Run: func(ctx context.Context) (any, error) {
		t, trunc, err := c.Show(ctx, hash)
		if err != nil {
			return nil, err
		}
		return gitrepo.ParseCommitDetail(hash, t, trunc), nil
	}, Done: func(v any, err error) {
		if gen != gp.gen || h.asked != hash {
			return
		}
		h.asked = ""
		if err != nil {
			h.hash, h.d, h.err = hash, nil, s.gitErrText(err)
			return
		}
		d, _ := v.(*gitrepo.CommitDetail)
		h.hash, h.d, h.err = hash, d, ""
		h.sel, h.ftop, h.dtop = 0, 0, 0
		if d != nil && len(d.Files) > 0 {
			h.sel = 1
		}
	}})
}

// gitTabOutside is Tab (or Shift+Tab when back) in the list of a tab other
// than Changes. History walks the entries of its files column; at the end of
// the column, and on every other tab, the keyboard leaves the panel for the
// editor, so Tab is never swallowed (B33-P4).
func (s *state) gitTabOutside(back bool) {
	if s.gp.tab == gitTabHistory {
		h := &s.gp.hd
		n := h.entries()
		if next := h.sel + 1; !back && next < n {
			h.selectEntry(next, s.gp.visibleRows())
			return
		}
		if next := h.sel - 1; back && next >= 0 {
			h.selectEntry(next, s.gp.visibleRows())
			return
		}
	}
	s.focus = true
}

// gitOpenHistFile opens the diff shown in a tab of its own.
func (s *state) gitOpenHistFile() {
	h := &s.gp.hd
	lines := h.lines()
	if len(lines) == 0 {
		return
	}
	title := s.tr.TF("git_commit_title", map[string]any{"Hash": gitrepo.Commit{Hash: h.hash}.Short()})
	if h.sel > 0 && h.sel <= len(h.d.Files) {
		title = s.tr.TF("git_diff_title", map[string]any{"Name": baseName(h.d.Files[h.sel-1].Path)})
	}
	od := s.gitOpenText(title, strings.Join(lines, "\n")+"\n")
	if h.sel > 0 && h.sel <= len(h.d.Files) {
		f := h.d.Files[h.sel-1]
		src := assetSrc{path: f.Path, oldPath: f.OldPath, old: assetRef{rev: h.hash + "^"}, cur: assetRef{rev: h.hash}, how: "commit", hash: gitrepo.Commit{Hash: h.hash}.Short()}
		s.attachAssetDiff(od, src)
	}
}

// gitHistWheel scrolls the column under the pointer; false when the pointer
// is over the commits.
func (s *state) gitHistWheel(x, d int) bool {
	h := &s.gp.hd
	vis := s.gp.visibleRows()
	switch {
	case h.diffX > 0 && x >= h.diffX:
		h.scrollDiff(d, vis)
	case h.filesX > 0 && x >= h.filesX:
		h.scrollFiles(d, vis)
	default:
		return false
	}
	return true
}

// gitHistWheelX scrolls the diff column sideways when the pointer is over it.
func (s *state) gitHistWheelX(x, d int) bool {
	h := &s.gp.hd
	if h.diffX <= 0 || x < h.diffX {
		return false
	}
	h.scrollDiffX(d)
	return true
}
