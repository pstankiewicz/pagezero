package langedit

import (
	"strings"
	"testing"
)

const procSrc = "x = 1\nproc draw(x, ch$)\n  local n\n  print x; ch$; n\nend proc\nfunction twice(v)\n  return v * 2\nend function\ndraw(twice(x), \"*\")\nprint x\n"

func TestStructuredProcHoverAndHints(t *testing.T) {
	b := buf(procSrc)
	p := For("sbasic", Env{Suffix: ".sbas"})
	// x inside draw is draw's parameter, with its own BASIC name
	inside := hoverOf(t, p, b, at(procSrc, "x; ch$", 0))
	outside := hoverOf(t, p, b, at(procSrc, "x\n", 0))
	contains(t, inside, "local of draw")
	if strings.Contains(outside, "local of") || inside == outside {
		t.Errorf("inside %q, outside %q", inside, outside)
	}
	contains(t, hoverOf(t, p, b, at(procSrc, "twice(x)", 0)), "**twice**", "function", "v")
	contains(t, hoverOf(t, p, b, at(procSrc, "draw(twice", 0)), "**draw**", "proc", "x, ch$")
	// the hint of line 4 shows draw's names, the one of line 10 the global x
	h4 := strings.ToLower(hintOf(t, "sbasic", procSrc, 3))
	if !strings.Contains(h4, "ch$ → ") || strings.Contains(h4, "x → x") {
		t.Errorf("hint of line 4: %q", h4)
	}
}

func TestStructuredProcCompletionAndDefinition(t *testing.T) {
	p := For("sbasic", Env{Suffix: ".sbas"})
	src := procSrc + "tw"
	c, ok := p.Complete(buf(src), len(src))
	if !ok {
		t.Fatal("no completion")
	}
	want := map[string]bool{"twice": false, "draw": false, "select case": false, "end function": false, "repeat": false}
	for _, it := range c.Items {
		if _, ok := want[it.Label]; ok {
			want[it.Label] = true
		}
	}
	for w, found := range want {
		if !found {
			t.Errorf("%s is not offered", w)
		}
	}
	loc, why := p.Definition(buf(procSrc), at(procSrc, "twice(x)", 1))
	if why != ReasonNone || loc.Line != 5 {
		t.Errorf("definition of twice: %+v %v", loc, why)
	}
}
