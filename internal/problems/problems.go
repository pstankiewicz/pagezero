// Package problems holds the list behind the Problems panel: the diagnostics
// of the last build, in a stable order, with a selection that F8 and Shift+F8
// move. It has no UI code, so it is tested on its own.
package problems

import (
	"slices"
	"strings"

	"pagezero/internal/toolchain"
)

// Problem is one diagnostic. File is a project-relative slash path and may be
// empty; Line and Col are 1-based and 0 when unknown.
type Problem = toolchain.Diagnostic

// MaxProblems bounds the list: a tool that prints thousands of messages must
// not make the panel slow. The counts still include every message.
const MaxProblems = 2000

// List is the ordered problems and the selection.
type List struct {
	base  []Problem // from Set: the last build
	extra []Problem // from SetExtra: a language server, kept across builds
	items []Problem
	// filter, when set, keeps only the problems it accepts in items; the
	// counts below still include every problem.
	filter func(Problem) bool
	// unfiltered is every problem while a filter is set (nil otherwise).
	unfiltered []Problem
	sel        int // index of the selected problem, -1 for none

	// Counts of all problems given to Set, including those over MaxProblems.
	Errors, Warnings, Infos int
	// Dropped is how many problems were left out because of MaxProblems.
	Dropped int
}

// New returns an empty list.
func New() *List { return &List{sel: -1} }

// Set replaces the problems of the last build. They are sorted: errors first,
// then warnings, then infos; inside a severity by file, line and column. The
// selection is cleared. The problems of SetExtra stay in the list.
func (l *List) Set(ps []Problem) {
	l.base = slices.Clone(ps)
	l.merge()
	l.sel = -1
}

// SetExtra replaces a second set of problems that lives next to the build's:
// the diagnostics of the language server, which change while the user types.
// Set does not touch them. The selection follows its problem when it is still
// in the list.
func (l *List) SetExtra(ps []Problem) {
	var cur *Problem
	if l.sel >= 0 && l.sel < len(l.items) {
		c := l.items[l.sel]
		cur = &c
	}
	l.extra = slices.Clone(ps)
	l.merge()
	l.sel = -1
	if cur != nil {
		l.sel = l.find(*cur)
	}
}

// find returns the index of the problem c in the list: the same problem when
// it is there; else the problem with the same file, tool, severity and message
// that is nearest to its old line (it moved when the user edited above it);
// else -1.
func (l *List) find(c Problem) int {
	if i := slices.Index(l.items, c); i >= 0 {
		return i
	}
	best, bestD := -1, 0
	for i, p := range l.items {
		if p.File != c.File || p.Tool != c.Tool || p.Severity != c.Severity || p.Message != c.Message {
			continue
		}
		d := p.Line - c.Line
		if d < 0 {
			d = -d
		}
		if best < 0 || d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

// The assistant's problem for a missing start address, and the start of the
// assembler's error message for it.
const (
	noOriginTool = "assist"
	noOriginKey  = "mc_no_origin"
	noStartMsg   = "No start address"
)

func (l *List) merge() {
	// A problem that both the build and the editor report (the BASIC
	// assistant runs in both) is listed once, as the editor has it: the
	// editor's is about the text as it is now.
	type same struct {
		file, key, arg string
		line, col      int
	}
	live := make(map[same]bool, len(l.extra))
	for _, p := range l.extra {
		if p.Key != "" {
			live[same{p.File, p.Key, p.Arg, p.Line, p.Col}] = true
		}
	}
	l.items = make([]Problem, 0, len(l.base)+len(l.extra))
	// A missing start address is listed once. The assembler's error is
	// English (it is the tool's own text); the assistant's entry for the same
	// fault is localised and has the quick fix. So when both exist for a file
	// the assistant's entry stays, with the severity of the error, and the
	// assembler's line is left out. With no assistant entry (the editor has
	// not looked yet) the assembler's error is listed with the assistant's
	// key, so the panel words it in the language of the interface.
	noStart := map[string]bool{}
	for _, p := range l.base {
		if p.Tool != noOriginTool && strings.HasPrefix(p.Message, noStartMsg) {
			noStart[p.File] = true
		}
	}
	isOrigin := func(p Problem) bool { return p.Tool == noOriginTool && p.Key == noOriginKey }
	hasAssist := map[string]bool{}
	for _, ps := range [][]Problem{l.base, l.extra} {
		for _, p := range ps {
			if isOrigin(p) {
				hasAssist[p.File] = true
			}
		}
	}
	promote := func(p Problem) Problem {
		if isOrigin(p) && noStart[p.File] {
			p.Severity = toolchain.Error
		}
		return p
	}
	for _, p := range l.base {
		if p.Tool != noOriginTool && strings.HasPrefix(p.Message, noStartMsg) {
			if hasAssist[p.File] {
				continue
			}
			p.Key, p.Arg = noOriginKey, ""
		}
		if p.Key == "" || !live[same{p.File, p.Key, p.Arg, p.Line, p.Col}] {
			l.items = append(l.items, promote(p))
		}
	}
	for _, p := range l.extra {
		l.items = append(l.items, promote(p))
	}
	slices.SortStableFunc(l.items, compare)
	l.Errors, l.Warnings, l.Infos, l.Dropped = 0, 0, 0, 0
	for _, p := range l.items {
		switch p.Severity {
		case toolchain.Error:
			l.Errors++
		case toolchain.Warning:
			l.Warnings++
		default:
			l.Infos++
		}
	}
	l.unfiltered = nil
	if l.filter != nil {
		l.unfiltered = slices.Clone(l.items)
		l.items = slices.DeleteFunc(l.items, func(p Problem) bool { return !l.filter(p) })
	}
	if len(l.items) > MaxProblems {
		l.Dropped = len(l.items) - MaxProblems
		l.items = l.items[:MaxProblems]
	}
}

// SetFilter lists only the problems f accepts (nil lists all); the counts
// stay those of all problems. The selection is cleared.
func (l *List) SetFilter(f func(Problem) bool) {
	l.filter = f
	l.merge()
	l.sel = -1
}

// Each calls f for every problem, whatever the filter hides.
func (l *List) Each(f func(Problem)) {
	all := l.items
	if l.filter != nil {
		all = l.unfiltered
	}
	for _, p := range all {
		f(p)
	}
}

// Filtered reports whether a filter is set.
func (l *List) Filtered() bool { return l.filter != nil }

func compare(a, b Problem) int {
	if a.Severity != b.Severity {
		return int(a.Severity) - int(b.Severity)
	}
	if c := strings.Compare(a.File, b.File); c != 0 {
		return c
	}
	if a.Line != b.Line {
		return a.Line - b.Line
	}
	return a.Col - b.Col
}

// Len is the number of listed problems.
func (l *List) Len() int { return len(l.items) }

// At returns problem i.
func (l *List) At(i int) Problem { return l.items[i] }

// Selected returns the index of the selected problem, or -1.
func (l *List) Selected() int { return l.sel }

// Select selects problem i; an index out of range clears the selection.
func (l *List) Select(i int) {
	if i < 0 || i >= len(l.items) {
		i = -1
	}
	l.sel = i
}

// Next selects the next problem, wrapping round at the end. With no selection
// it selects the first. It reports false when the list is empty.
func (l *List) Next() (Problem, bool) {
	if len(l.items) == 0 {
		return Problem{}, false
	}
	l.sel = (l.sel + 1) % len(l.items)
	return l.items[l.sel], true
}

// Prev selects the previous problem, wrapping round at the start. With no
// selection it selects the last. It reports false when the list is empty.
func (l *List) Prev() (Problem, bool) {
	if len(l.items) == 0 {
		return Problem{}, false
	}
	if l.sel <= 0 {
		l.sel = len(l.items) - 1
	} else {
		l.sel--
	}
	return l.items[l.sel], true
}

// Move changes the selection by delta without wrapping (arrow keys in the
// panel). With no selection it selects the first problem.
func (l *List) Move(delta int) {
	if len(l.items) == 0 {
		return
	}
	if l.sel < 0 {
		l.sel = 0
		return
	}
	l.sel = min(max(l.sel+delta, 0), len(l.items)-1)
}

// Current returns the selected problem.
func (l *List) Current() (Problem, bool) {
	if l.sel < 0 || l.sel >= len(l.items) {
		return Problem{}, false
	}
	return l.items[l.sel], true
}

// MapFiles renames the files of all problems: f gives the new name of a file
// and whether it changed. The order and the selection stay as they are.
func (l *List) MapFiles(f func(string) (string, bool)) {
	for _, ps := range [][]Problem{l.base, l.extra, l.items, l.unfiltered} {
		for i := range ps {
			if n, ok := f(ps[i].File); ok {
				ps[i].File = n
			}
		}
	}
}
