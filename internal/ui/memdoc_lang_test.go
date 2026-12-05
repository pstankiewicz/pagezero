package ui

import (
	"strings"
	"testing"
)

func TestStructuredBasicAndProg8Hover(t *testing.T) {
	sbas := "const border = $d020\npoke border, 5\nsys $c000\n"
	h := memProject(t, "en", map[string]string{"main.sbas": sbas}, "main.sbas")
	hover := func(word string) string {
		h.s.ed.HideHover()
		h.s.hover(h.s.cur, h.s.ed, h.at(word))
		return h.s.ed.HoverText()
	}
	if got := hover("border, 5"); !strings.Contains(got, "EXTCOL") {
		t.Errorf("sbas const: %q", got)
	}
	if got := hover("$c000"); !strings.Contains(got, "$C000") {
		t.Errorf("sbas sys: %q", got)
	}

	p8 := "main {\n    sub start() {\n        c64.EXTCOL = 1\n        poke($d021, 2)\n    }\n}\n"
	h = memProject(t, "en", map[string]string{"main.p8": p8}, "main.p8")
	hover = func(word string) string {
		h.s.ed.HideHover()
		h.s.hover(h.s.cur, h.s.ed, h.at(word))
		return h.s.ed.HoverText()
	}
	if got := hover("c64.EXTCOL"); !strings.Contains(got, "EXTCOL") || !strings.Contains(got, "$D020") {
		t.Errorf("prog8 name: %q", got)
	}
	if got := hover("$d021"); !strings.Contains(got, "BGCOL0") {
		t.Errorf("prog8 poke: %q", got)
	}
}

func TestKickAssemblerSymbols(t *testing.T) {
	src := "BasicUpstart2(start)\n.const border = $d020\n.label vic = $d000\nstart: lda #1\n sta border\n sta vic+$21\n sta [$d000]\n"
	h := memProject(t, "en", map[string]string{"main.asm": src}, "main.asm")
	refs := h.s.memRefs(h.s.cur, h.at("border\n sta vic"))
	if len(refs) == 0 || !refs[0].Known || refs[0].Addr != 0xD020 {
		t.Errorf("kick const: %+v", refs)
	}
	refs = h.s.memRefs(h.s.cur, h.at("vic+$21"))
	if len(refs) == 0 || !refs[0].Known || refs[0].Addr != 0xD021 {
		t.Errorf("kick label: %+v", refs)
	}
}
