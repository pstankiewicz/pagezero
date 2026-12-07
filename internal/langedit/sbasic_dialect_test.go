package langedit

import "testing"

func TestStructuredDialectHoverAndCompletion(t *testing.T) {
	src := "#dialect simons\nhires 0,1\non error goto oops\noops:\n  end proc\n"
	b := buf(src)
	p := For("sbasic", Env{Suffix: ".sbas"})
	contains(t, hoverOf(t, p, b, at(src, "hires", 1)), "**HIRES**", "Simons' BASIC", "token $64 $01")
	contains(t, hoverOf(t, p, b, at(src, "on error", 1)), "**ON ERROR**", "token $64 $43")
	c, ok := p.Complete(buf(src+"hir"), len(src)+3)
	if !ok {
		t.Fatal("no completion")
	}
	hires, loop := false, 0
	for _, it := range c.Items {
		if it.Label == "hires" {
			hires = true
		}
		if it.Label == "loop" {
			loop++ // only structured BASIC's own
		}
	}
	if !hires || loop != 1 {
		t.Errorf("hires %v, loop offered %d times", hires, loop)
	}
}
