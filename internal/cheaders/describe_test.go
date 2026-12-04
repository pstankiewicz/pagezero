package cheaders

import (
	"strings"
	"testing"
)

// Ported from test_hover and test_completion of test_csupport.py (C64 Studio
// plugin, MIT), which hover and complete from this index.
func TestParityHoverTexts(t *testing.T) {
	x := indexOf(hdr{"machine.h", machineH}, hdr{"_chip.h", chipH}, hdr{"io.h", ioH})
	h, ok := x.Describe("CHIP", "ctrl")
	if !ok || !strings.HasPrefix(h.Text, "CHIP.ctrl · $D004 · 53252") || !strings.Contains(h.Text, "struct __chip: Control register") || h.Addr != 0xD004 || !h.HasAddr {
		t.Errorf("CHIP.ctrl: %+v", h)
	}
	if h, ok := x.Describe("", "CHIP"); !ok || !strings.Contains(h.Text, "struct __chip at $D000") {
		t.Errorf("CHIP: %+v", h)
	}
	h, ok = x.Describe("", "COLOR_NAVY")
	if !ok || !strings.Contains(h.Text, "#define COLOR_NAVY COLOR_BLUE") || !strings.Contains(h.Text, "As a colour: blue") {
		t.Errorf("COLOR_NAVY: %+v", h)
	}
	if h, ok := x.Describe("", "say"); !ok || !strings.Contains(h.Text, "void __fastcall__ say") || !strings.Contains(h.Text, "io.h (cc65)") {
		t.Errorf("say: %+v", h)
	}
	if h, ok := x.Describe("", "SCREEN_RAM"); !ok || !h.HasAddr || h.Addr != 0x400 {
		t.Errorf("SCREEN_RAM: %+v", h)
	}
	if _, ok := x.Describe("CHIP", "nope"); ok {
		t.Error("an unknown member")
	}
	if _, ok := x.Describe("", "nothing_like_it"); ok {
		t.Error("an unknown word")
	}
	if v, ok := Number("0xD020"); !ok || v != 0xD020 {
		t.Errorf("Number = %d, %v", v, ok)
	}
	if _, ok := Number("abc"); ok {
		t.Error("a word is not a number")
	}
	if h := NumberHover(0xD020); h.Text != "$D020 · 53280" || !h.HasAddr {
		t.Errorf("NumberHover: %+v", h)
	}
}

func TestParityCompletionOfMembersAndWords(t *testing.T) {
	x := indexOf(hdr{"machine.h", machineH}, hdr{"_chip.h", chipH})
	ms := x.Members("CHIP", "c")
	if len(ms) != 2 || ms[0].Name != "ctrl" || ms[0].Addr != 0xD004 || ms[1].Name != "colors" || ms[1].Addr != 0xD007 {
		t.Errorf("members %+v", ms)
	}
	if got := x.Members("NOPE", ""); got != nil {
		t.Errorf("a member of the user's own struct: %+v", got)
	}
}
