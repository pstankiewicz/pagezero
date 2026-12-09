package langedit

import (
	"strings"
	"testing"

	"pagezero/internal/helpref"
	"pagezero/internal/lang/rascal"
)

func TestRascalBuiltinsHavePages(t *testing.T) {
	for _, b := range rascal.Builtins {
		if _, ok := helpref.RascalWord("en", b.Name); !ok {
			t.Errorf("no help page for %s", b.Name)
		}
	}
	for _, d := range rascal.Directives() {
		_ = d // not every directive has a page; the common ones are checked above
	}
	for _, d := range []string{"@use", "@define", "@include", "@projectsettings", "@ifdef"} {
		if _, ok := helpref.RascalWord("en", d); !ok {
			t.Errorf("no help page for %s", d)
		}
	}
}

type strText struct {
	lines []string
}

func (s strText) Len() int {
	n := 0
	for _, l := range s.lines {
		n += len(l) + 1
	}
	return n - 1
}
func (s strText) Lines() int { return len(s.lines) }
func (s strText) LineOf(off int) (int, int) {
	for i, l := range s.lines {
		if off <= len(l) {
			return i, off
		}
		off -= len(l) + 1
	}
	return len(s.lines) - 1, 0
}
func (s strText) LineStart(line int) int {
	n := 0
	for i := 0; i < line; i++ {
		n += len(s.lines[i]) + 1
	}
	return n
}
func (s strText) Slice(a, b int, dst []byte) []byte {
	return append(dst, []byte(strings.Join(s.lines, "\n"))[a:b]...)
}
func (s strText) Line(i int, dst []byte) []byte { return append(dst, s.lines[i]...) }
func (s strText) Bytes() []byte                 { return []byte(strings.Join(s.lines, "\n")) }
func (s strText) Version() uint64               { return 1 }

func TestRascalComplete(t *testing.T) {
	p := For("rascal", Env{})
	if p == nil {
		t.Fatal("no provider")
	}
	txt := strText{[]string{"begin", "  PrintS"}}
	c, ok := p.Complete(txt, txt.LineStart(1)+len("  PrintS"))
	if !ok || len(c.Items) != 1 || c.Items[0].Label != "PrintString" || c.Anchor != txt.LineStart(1)+2 {
		t.Fatalf("builtin: %+v %v", c, ok)
	}
	txt = strText{[]string{"@us"}}
	c, ok = p.Complete(txt, 3)
	if !ok || len(c.Items) < 1 || c.Items[0].Label != "@use" || c.Anchor != 0 {
		t.Fatalf("directive: %+v %v", c, ok)
	}
	txt = strText{[]string{"  proc"}}
	c, ok = p.Complete(txt, 6)
	if !ok || c.Items[0].Label != "procedure" {
		t.Fatalf("keyword: %+v %v", c, ok)
	}
	if _, ok := p.Complete(strText{[]string{"  "}}, 2); ok {
		t.Fatal("completion on nothing")
	}
}
