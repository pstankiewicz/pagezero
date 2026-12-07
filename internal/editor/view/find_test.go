package view

import (
	"gioui.org/io/key"

	"strings"
	"testing"

	"pagezero/internal/search"
)

func matcher(t *testing.T, p string, o search.Options) *search.Matcher {
	t.Helper()
	m, err := search.Compile(p, o)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func template(t *testing.T, m *search.Matcher, r string) *search.Template {
	t.Helper()
	tp, err := m.Template(r, false)
	if err != nil {
		t.Fatal(err)
	}
	return tp
}

func TestFindNextPrevWrap(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("|foo bar foo\nfoo")
	m := matcher(t, "foo", search.Options{Case: true})
	for i, want := range []string{"[foo] bar foo\nfoo", "foo bar [foo]\nfoo", "foo bar foo\n[foo]"} {
		found, wrapped := h.ed.FindNext(m)
		if !found || wrapped && i != 0 {
			t.Fatalf("step %d: found=%v wrapped=%v", i, found, wrapped)
		}
		h.check(want)
	}
	found, wrapped := h.ed.FindNext(m)
	if !found || !wrapped {
		t.Fatalf("no wrap: %v %v", found, wrapped)
	}
	h.check("[foo] bar foo\nfoo")
	if _, wrapped = h.ed.FindPrev(m); !wrapped {
		t.Fatal("previous from the first match did not wrap")
	}
	h.check("foo bar foo\n[foo]")
	h.ed.FindPrev(m)
	h.check("foo bar [foo]\nfoo")
	if f, _ := h.ed.FindNext(matcher(t, "zzz", search.Options{})); f {
		t.Fatal("found a missing word")
	}
}

func TestFindOptions(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("|Foo foo foobar")
	h.ed.FindNext(matcher(t, "foo", search.Options{Case: true, Word: true}))
	h.check("Foo [foo] foobar")
	h.setMarked("|a1 a22 a333")
	h.ed.FindNext(matcher(t, `a\d{3}`, search.Options{Regex: true}))
	h.check("a1 a22 [a333]")
	h.setMarked("|żółć ŻÓŁĆ")
	if n := h.ed.SelectAllMatches(matcher(t, "żółć", search.Options{})); n != 2 {
		t.Fatalf("unicode case folding: %d matches", n)
	}
}

func TestFindFromAndSeed(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("ab ab ab|")
	h.ed.FindFrom(matcher(t, "ab", search.Options{}), 1)
	h.check("ab [ab] ab")
	h.setMarked("ab foo_1 ab|")
	h.ed.SetCaret(5)
	if s, ml := h.ed.FindSeed(); s != "foo_1" || ml {
		t.Fatalf("seed %q %v", s, ml)
	}
	h.setMarked("[ab foo]\nx")
	if s, ml := h.ed.FindSeed(); s != "ab foo" || ml {
		t.Fatalf("seed %q %v", s, ml)
	}
	h.setMarked("[ab\nfoo]")
	if _, ml := h.ed.FindSeed(); !ml {
		t.Fatal("a multi-line selection is not reported")
	}
}

func TestSelectAllMatchesAndTypeOver(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("|cat dog cat\ncat")
	if n := h.ed.SelectAllMatches(matcher(t, "cat", search.Options{})); n != 3 {
		t.Fatalf("%d matches", n)
	}
	if h.ed.CaretCount() != 3 {
		t.Fatalf("%d carets", h.ed.CaretCount())
	}
	h.check("[cat] dog [cat]\n[cat]")
	h.typeText("bird")
	h.check("bird| dog bird|\nbird|")
	h.press("Z", key.ModShortcut)
	h.check("[cat] dog [cat]\n[cat]")
}

func TestReplaceNextAndUndo(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("|x1 x2 x3")
	m := matcher(t, `x(\d)`, search.Options{Regex: true})
	tp := template(t, m, "<$1>")
	// The first step only selects.
	if r, f, _ := h.ed.ReplaceNext(tp); r || !f {
		t.Fatalf("first: replaced=%v found=%v", r, f)
	}
	h.check("[x1] x2 x3")
	if r, f, _ := h.ed.ReplaceNext(tp); !r || !f {
		t.Fatalf("second: replaced=%v found=%v", r, f)
	}
	h.check("<1> [x2] x3")
	h.ed.ReplaceNext(tp)
	h.ed.ReplaceNext(tp)
	if h.text() != "<1> <2> <3>" {
		t.Fatalf("got %q", h.text())
	}
	h.press("Z", key.ModShortcut)
	if h.text() != "<1> <2> x3" {
		t.Fatalf("one undo step undoes one replacement: %q", h.text())
	}
}

func TestReplaceAllOneUndoGroup(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("a|b a b\na b")
	m := matcher(t, "b", search.Options{})
	if n := h.ed.ReplaceAll(template(t, m, "XY")); n != 3 {
		t.Fatalf("replaced %d", n)
	}
	if h.text() != "aXY a XY\na XY" {
		t.Fatalf("got %q", h.text())
	}
	h.press("Z", key.ModShortcut)
	if h.text() != "ab a b\na b" {
		t.Fatalf("one undo did not restore everything: %q", h.text())
	}
	h.check("a|b a b\na b")
	h.press("Z", key.ModShortcut|key.ModShift)
	if h.text() != "aXY a XY\na XY" {
		t.Fatalf("redo: %q", h.text())
	}
}

func TestReplaceAllRegexGroupsAndNewline(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("|lda #1\nsta $d020\n")
	m := matcher(t, `^(\w+) (.*)$`, search.Options{Regex: true})
	h.ed.ReplaceAll(template(t, m, `$1\n\t$2`))
	if h.text() != "lda\n\t#1\nsta\n\t$d020\n" {
		t.Fatalf("got %q", h.text())
	}
}

func TestFindWithCRLFBuffer(t *testing.T) {
	// The buffer holds LF; a file that had CRLF is found and saved as CRLF.
	h := newHarness(t, "")
	h.setMarked("|a\nfoo\nb")
	h.ed.Buf.SetEOL(1) // CRLF
	h.ed.FindNext(matcher(t, "foo$", search.Options{Regex: true}))
	h.check("a\n[foo]\nb")
	h.ed.ReplaceAll(template(t, matcher(t, "foo", search.Options{}), "x\ny"))
	var sb strings.Builder
	if err := h.ed.Buf.Encode(&sb); err != nil || sb.String() != "a\r\nx\r\ny\r\nb" {
		t.Fatalf("encoded %q %v", sb.String(), err)
	}
}

func TestFindScope(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("[a a]\na a")
	lo, hi := h.ed.Selection()
	h.ed.SetFindScope(lo, hi)
	m := matcher(t, "a", search.Options{})
	if n := h.ed.ReplaceAll(template(t, m, "bb")); n != 2 {
		t.Fatalf("replaced %d", n)
	}
	if h.text() != "bb bb\na a" {
		t.Fatalf("got %q", h.text())
	}
	if _, hi2, ok := h.ed.FindScope(); !ok || hi2 != 5 {
		t.Fatalf("the scope did not follow the edit: %d %v", hi2, ok)
	}
	h.ed.SetCaret(0)
	for i := 0; i < 5; i++ {
		h.ed.FindNext(matcher(t, "b", search.Options{}))
		if s, _ := h.ed.Selection(); s > 4 {
			t.Fatalf("left the scope: %d", s)
		}
	}
	h.ed.ClearFindScope()
	if n := h.ed.SelectAllMatches(matcher(t, "a", search.Options{})); n != 2 {
		t.Fatalf("whole text: %d", n)
	}
}

func TestMatchListerAndHighlight(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("|a a\na")
	m := matcher(t, "a", search.Options{})
	l := h.ed.MatchLister(m)()
	if len(l.Spans) != 3 || l.Spans[2].Start != 4 {
		t.Fatalf("%+v", l)
	}
	h.ed.SetFind(m)
	h.ed.SetMinimap(true)
	h.frame()
	if got := h.ed.visibleMatches(h.ed.Buf.Lines()); len(got) != 3 {
		t.Fatalf("visible matches %v", got)
	}
	h.ed.SetFind(nil)
	h.frame()
	if h.ed.visibleMatches(h.ed.Buf.Lines()) != nil || h.ed.find.hasSnap {
		t.Fatal("clearing the finder left state behind")
	}
}

func TestHighlightOnlyVisibleLines(t *testing.T) {
	h := newHarness(t, "")
	h.setMarked("|" + strings.Repeat("x\n", 5000))
	h.ed.SetFind(matcher(t, "x", search.Options{}))
	h.frame()
	if n := len(h.ed.visibleMatches(h.ed.Buf.Lines())); n == 0 || n > 200 {
		t.Fatalf("%d spans for one screen", n)
	}
}
