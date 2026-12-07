package search

import (
	"strings"
	"testing"
	"time"
)

func compile(t *testing.T, p string, o Options) *Matcher {
	t.Helper()
	m, err := Compile(p, o)
	if err != nil {
		t.Fatalf("Compile(%q): %v", p, err)
	}
	return m
}

func spans(m *Matcher, text string) []string {
	var out []string
	all, _ := m.FindAll([]byte(text), 0)
	for _, s := range all {
		out = append(out, text[s.Start:s.End])
	}
	return out
}

func TestPlainCaseAndWord(t *testing.T) {
	text := "Foo foo FOO foobar _foo foo_bar"
	tests := []struct {
		pat  string
		o    Options
		want string
	}{
		{"foo", Options{}, "Foo|foo|FOO|foo|foo|foo"},
		{"foo", Options{Case: true}, "foo|foo|foo|foo"},
		{"foo", Options{Word: true}, "Foo|foo|FOO"},
		{"foo", Options{Case: true, Word: true}, "foo"},
		{"o.o", Options{}, ""},            // plain: the dot is a dot
		{"o.o", Options{Regex: true}, ""}, // no o?o in the text
	}
	for _, tc := range tests {
		got := strings.Join(spans(compile(t, tc.pat, tc.o), text), "|")
		if got != tc.want {
			t.Errorf("%q %+v: got %q, want %q", tc.pat, tc.o, got, tc.want)
		}
	}
}

func TestWordAtNonWordEdge(t *testing.T) {
	// A pattern that starts with a symbol has no boundary there.
	m := compile(t, "$d020", Options{Word: true})
	got := spans(m, "sta $d020\nsta $d0201\nlda #$d020")
	if strings.Join(got, "|") != "$d020|$d020" {
		t.Fatalf("got %q", got)
	}
}

func TestRegexLineAnchorsAndGroups(t *testing.T) {
	m := compile(t, `^(\w+)\s+(\w+)$`, Options{Regex: true, Case: true})
	text := "lda #1\nfoo bar\nbaz  qux\nx"
	got := spans(m, text)
	if strings.Join(got, "|") != "foo bar|baz  qux" {
		t.Fatalf("got %q", got)
	}
	tpl, err := m.Template("$2 $1", false)
	if err != nil {
		t.Fatal(err)
	}
	rs, _ := tpl.ReplaceAll([]byte(text))
	out := string(Apply([]byte(text), rs))
	if out != "lda #1\nbar foo\nqux baz\nx" {
		t.Fatalf("got %q", out)
	}
}

func TestTemplateEscapes(t *testing.T) {
	m := compile(t, `(a)(b)`, Options{Regex: true})
	tpl, _ := m.Template(`${2}x$1\n\t\\ $$ \$`, false)
	rs, _ := tpl.ReplaceAll([]byte("ab"))
	if got := string(rs[0].Text); got != "bxa\n\t\\ $ $" {
		t.Fatalf("got %q", got)
	}
	// $1x is group 1 and an x, as in other editors.
	tpl, _ = m.Template(`$1x$2y`, false)
	if rs, _ = tpl.ReplaceAll([]byte("ab")); string(rs[0].Text) != "axby" {
		t.Fatalf("$1x: got %q", rs[0].Text)
	}
	// Plain mode keeps the replacement literal.
	p := compile(t, "ab", Options{})
	ptpl, _ := p.Template(`$1\n`, false)
	rs, _ = ptpl.ReplaceAll([]byte("ab"))
	if got := string(rs[0].Text); got != `$1\n` {
		t.Fatalf("plain: got %q", got)
	}
}

func TestUnicode(t *testing.T) {
	m := compile(t, "żółć", Options{})
	got := spans(m, "ŻÓŁĆ żółć x")
	if len(got) != 2 {
		t.Fatalf("case folding of Polish letters: got %q", got)
	}
	w := compile(t, "żółć", Options{Word: true, Case: true})
	if got := spans(w, "żółćx żółć"); len(got) != 1 {
		t.Fatalf("whole word with unicode: got %q", got)
	}
	// Bytes that are not UTF-8 never panic and are matched as bytes.
	b := compile(t, "a", Options{})
	if got := spans(b, "\xff\xfea\xff"); len(got) != 1 {
		t.Fatalf("got %q", got)
	}
}

func TestCompileErrors(t *testing.T) {
	if _, err := Compile("", Options{}); err != ErrEmpty {
		t.Errorf("empty: %v", err)
	}
	if _, err := Compile(strings.Repeat("a", MaxPattern+1), Options{}); err != ErrTooLong {
		t.Errorf("long: %v", err)
	}
	if _, err := Compile("(", Options{Regex: true}); err == nil {
		t.Error("an unbalanced group compiled")
	}
	// Plain mode quotes everything.
	if _, err := Compile("(", Options{}); err != nil {
		t.Errorf("plain paren: %v", err)
	}
	// A backreference is not RE2.
	if _, err := Compile(`(a)\1`, Options{Regex: true}); err == nil {
		t.Error("a backreference compiled")
	}
}

func TestFindFromAndLast(t *testing.T) {
	text := []byte("ab ab\nab")
	m := compile(t, "ab", Options{})
	s, e, ok := m.Find(text, 1)
	if !ok || s != 3 || e != 5 {
		t.Fatalf("Find from 1: %d %d %v", s, e, ok)
	}
	s, _, ok = m.Find(text, 6)
	if !ok || s != 6 {
		t.Fatalf("Find from 6: %d %v", s, ok)
	}
	if _, _, ok = m.Find(text, 7); ok {
		t.Fatal("found past the last match")
	}
	s, _, ok = m.FindLast(text, 6)
	if !ok || s != 3 {
		t.Fatalf("FindLast before 6: %d %v", s, ok)
	}
	if _, _, ok = m.FindLast(text, 0); ok {
		t.Fatal("found before the start")
	}
}

func TestFindFromMidLineKeepsAnchors(t *testing.T) {
	// ^ must not match where the search merely starts.
	m := compile(t, "^ab", Options{Regex: true})
	text := []byte("xab\nab")
	s, _, ok := m.Find(text, 1)
	if !ok || s != 4 {
		t.Fatalf("got %d %v, want 4", s, ok)
	}
	w := compile(t, "ab", Options{Word: true})
	text = []byte("xab ab")
	s, _, ok = w.Find(text, 1)
	if !ok || s != 4 {
		t.Fatalf("whole word from mid word: got %d %v, want 4", s, ok)
	}
}

func TestEmptyMatchesAreSkipped(t *testing.T) {
	m := compile(t, "x*", Options{Regex: true})
	got := spans(m, "axxb x")
	if strings.Join(got, "|") != "xx|x" {
		t.Fatalf("got %q", got)
	}
	if _, _, ok := m.Find([]byte("abc"), 0); ok {
		t.Fatal("an empty match was returned")
	}
	// Many empty matches must not hide the real ones that follow.
	text := strings.Repeat("a", 5000) + "x"
	if s, _, ok := m.Find([]byte(text), 0); !ok || s != 5000 {
		t.Fatalf("got %d %v", s, ok)
	}
}

func TestCountCapped(t *testing.T) {
	text := []byte(strings.Repeat("a\n", MaxMatches+50))
	l := compile(t, "a", Options{}).Count(text)
	if len(l.Spans) != MaxMatches || !l.Capped {
		t.Fatalf("got %d capped=%v", len(l.Spans), l.Capped)
	}
	i, ok := l.IndexOf(l.Spans[41].Start)
	if !ok || i != 41 {
		t.Fatalf("IndexOf: %d %v", i, ok)
	}
	if _, ok := l.IndexOf(1); ok {
		t.Fatal("IndexOf found a start that is not one")
	}
}

// TestLinear checks that patterns that make backtracking engines explode, and
// texts that are all matches, take linear time.
func TestLinear(t *testing.T) {
	text := []byte(strings.Repeat("a", 200000) + "!")
	start := time.Now()
	for _, p := range []string{`(a+)+$`, `(a|aa)+$`, `(.*)*x`, `(a*)*b`} {
		m := compile(t, p, Options{Regex: true})
		m.FindAll(text, 0)
		m.Find(text, 100)
		m.FindLast(text, len(text))
	}
	dense := []byte(strings.Repeat("ab ", 300000))
	compile(t, "a", Options{}).FindAll(dense, 0)
	compile(t, "b", Options{Word: true}).Count(dense)
	if d := time.Since(start); d > 10*time.Second*speedFactor {
		t.Fatalf("took %v", d)
	}
}

func TestSameAs(t *testing.T) {
	a := compile(t, "x", Options{Case: true})
	b := compile(t, "x", Options{Case: true})
	c := compile(t, "x", Options{})
	if !a.SameAs(b) || a.SameAs(c) || a.SameAs(nil) {
		t.Fatal("SameAs")
	}
}

func TestRegexWholeWordIsUnicode(t *testing.T) {
	m := compile(t, `żó\p{L}ć|żółć`, Options{Regex: true, Word: true})
	got := spans(m, "żółćx żółć łżółć żółć_ ŻÓŁĆ")
	if strings.Join(got, "|") != "żółć|ŻÓŁĆ" {
		t.Fatalf("got %q", got)
	}
	// A match that begins with a symbol needs no boundary there.
	s := compile(t, `\$d0\d+`, Options{Regex: true, Word: true})
	if got := spans(s, "a$d020 $d020 $d020x"); strings.Join(got, "|") != "$d020|$d020" {
		t.Fatalf("symbol edge: %q", got)
	}
	// The longest alternative is tried when the first is part of a longer word.
	a := compile(t, `foo|foobar`, Options{Regex: true, Word: true})
	if got := spans(a, "foobar foo foobarx"); strings.Join(got, "|") != "foobar|foo" {
		t.Fatalf("alternatives: %q", got)
	}
	// Groups survive the check, for replacing.
	r := compile(t, `(\p{L}+)-(\p{L}+)`, Options{Regex: true, Word: true})
	tpl, _ := r.Template("$2-$1", false)
	text := []byte("ab-cd x-yż ń-q")
	rs, _ := tpl.ReplaceAll(text)
	if out := string(Apply(text, rs)); out != "cd-ab yż-x q-ń" {
		t.Fatalf("got %q", out)
	}
	if _, _, ok := r.Find([]byte("xab-cd"), 1); ok {
		t.Fatal("found a match inside a word")
	}
}

func TestRegexWholeWordStaysLinear(t *testing.T) {
	text := []byte(strings.Repeat("a", 200000) + "b")
	start := time.Now()
	m := compile(t, `a+`, Options{Regex: true, Word: true})
	if got, _ := m.FindAll(text, 0); len(got) != 0 {
		t.Fatalf("%d matches", len(got))
	}
	m.Find(text, 0)
	if time.Since(start) > 10*time.Second {
		t.Fatalf("took %v", time.Since(start))
	}
}

func TestPreserveCase(t *testing.T) {
	m := compile(t, "color", Options{})
	tpl, _ := m.Template("colour", true)
	text := []byte("color COLOR Color cOLor")
	rs, _ := tpl.ReplaceAll(text)
	if got := string(Apply(text, rs)); got != "colour COLOUR Colour colour" {
		t.Fatalf("got %q", got)
	}
	u := compile(t, "żółć", Options{})
	tu, _ := u.Template("łódź", true)
	text = []byte("żółć ŻÓŁĆ Żółć")
	rs, _ = tu.ReplaceAll(text)
	if got := string(Apply(text, rs)); got != "łódź ŁÓDŹ Łódź" {
		t.Fatalf("unicode: %q", got)
	}
	off, _ := m.Template("colour", false)
	rs, _ = off.ReplaceAll([]byte("COLOR"))
	if string(rs[0].Text) != "colour" {
		t.Fatalf("off: %q", rs[0].Text)
	}
	d := compile(t, "1", Options{})
	td, _ := d.Template("one", true)
	rs, _ = td.ReplaceAll([]byte("1"))
	if string(rs[0].Text) != "one" {
		t.Fatalf("digits: %q", rs[0].Text)
	}
	one := compile(t, "A", Options{Case: true})
	to, _ := one.Template("xyz", true)
	rs, _ = to.ReplaceAll([]byte("A"))
	if string(rs[0].Text) != "Xyz" {
		t.Fatalf("single capital: %q", rs[0].Text)
	}
}
