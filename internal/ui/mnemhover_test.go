package ui

import (
	"strings"
	"testing"
)

// Hovering a mnemonic shows its flags and modes; an operand or a label
// stays as it was (V60B-R4).
func TestMnemonicHover(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "* = $c000\nstart  lda #1\n  sta $d020\n  jmp start\n"}, "main.asm")
	text := string(h.s.doc.Buf.Bytes())
	hover := func(word string, skip int) string {
		h.s.ed.HideHover()
		h.s.hover(h.s.cur, h.s.ed, strings.Index(text, word)+skip)
		return h.s.ed.HoverText()
	}
	got := hover("lda", 1)
	if !strings.Contains(got, "LDA") || !strings.Contains(got, "Flags") || !strings.Contains(got, "$A9") {
		t.Errorf("lda: %q", got)
	}
	if got := hover("start  lda", 1); strings.Contains(got, "Flags") {
		t.Errorf("label shows an opcode hover: %q", got)
	}
}

// A toast waits while the hover card is open: the card is drawn by the
// editor, under the toasts, and a toast would cover its last rows.
func TestToastWaitsForHoverCard(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "* = $c000\nstart  lda #1\n  sta $d020\n"}, "main.asm")
	text := string(h.s.doc.Buf.Bytes())
	h.s.notify(notice{kind: toastInfo, text: "hint", sticky: true, acts: []toastAct{{label: "Ok", act: func() {}}}})
	h.frame()
	h.frame()
	if h.s.toasts.rect.Empty() {
		t.Fatal("toast not drawn")
	}
	h.s.hover(h.s.cur, h.s.ed, strings.Index(text, "lda")+1)
	h.frame()
	if !h.s.toasts.rect.Empty() || !h.s.toasts.hidden {
		t.Errorf("toast over the hover card: rect %v hidden %v", h.s.toasts.rect, h.s.toasts.hidden)
	}
	h.s.ed.HideHover()
	h.frame()
	if h.s.toasts.rect.Empty() {
		t.Error("toast does not return after the card closes")
	}
}

// The hover marks the row of the mode of the operand on the line (V60B-R4).
func TestMnemonicHoverMarksTheModeOfThisLine(t *testing.T) {
	src := "* = $c000\nstart:\n  lda #1\n  sta $d020\n  sta $02\n  lda (ptr),y\n  lda $c000,x ; note\n  bne start\n  jmp (vec)\n  asl a\n  rts\n"
	h := memProject(t, "en", map[string]string{"main.asm": src}, "main.asm")
	text := string(h.s.doc.Buf.Bytes())
	hover := func(h *harness, word string) string {
		h.s.ed.HideHover()
		h.s.hover(h.s.cur, h.s.ed, strings.Index(text, word)+1)
		return h.s.ed.HoverText()
	}
	for _, c := range []struct{ word, want string }{
		{"lda #1", "> imm "},
		{"sta $d020", "> abs "},
		{"sta $02", "> zp "},
		{"lda (ptr)", "> indy "},
		{"lda $c000", "> absx "},
		{"bne", "> rel "},
		{"jmp (vec)", "> ind "},
		{"asl a", "> acc "},
		{"rts", "> imp "},
	} {
		got := hover(h, c.word)
		if !strings.Contains(got, "Flags") || strings.Count(got, "\n> ") != 1 || !strings.Contains(got, c.want) {
			t.Errorf("%s: want one marked row %q in %q", c.word, c.want, got)
		}
	}
	pl := memProject(t, "pl", map[string]string{"main.asm": src}, "main.asm")
	if got := hover(pl, "sta $d020"); !strings.Contains(got, "> abs ") {
		t.Errorf("pl: %q", got)
	}
}
