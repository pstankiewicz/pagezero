package ui

import (
	"strings"
	"testing"

	"gioui.org/io/key"
)

func TestF1BasicKeywordAndInsertExample(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.bas": "10 print \"x\"\n20 poke 1,2\n"}, "main.bas")
	h.at("poke")
	h.press(key.NameF1, 0)
	if !h.s.help.visible || h.s.help.title != "POKE" || h.s.help.example == "" {
		t.Fatalf("F1 on poke: %v %q %q", h.s.help.visible, h.s.help.title, h.s.help.example)
	}
	if !strings.Contains(h.s.help.md, "$97") || !strings.Contains(h.s.help.md, "pO") {
		t.Errorf("page: %q", h.s.help.md)
	}
	before := h.s.doc.Buf.Len()
	h.s.insertHelpExample()
	if h.s.doc.Buf.Len() <= before || !strings.Contains(string(h.s.doc.Buf.Bytes()), "53280") {
		t.Errorf("example not inserted: %q", h.s.doc.Buf.Bytes())
	}
}

func TestF1OpcodeInDialectOfFile(t *testing.T) {
	h := memProject(t, "pl", map[string]string{"main.asm": "* = $c000\n  lda #1\n  jmp (vec)\nvec !word 0\n"}, "main.asm")
	h.at("jmp")
	h.press(key.NameF1, 0)
	if h.s.help.title != "JMP" || !strings.Contains(h.s.help.md, "$xxFF") {
		t.Fatalf("F1 on jmp: %q %q", h.s.help.title, h.s.help.md)
	}
	h.at("!word")
	h.press(key.NameF1, 0)
	if h.s.help.title != "!word" || h.s.help.example == "" {
		t.Errorf("F1 on !word: %q", h.s.help.title)
	}
}

func TestF1DialectKeyword(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.sbs": "10 hires 0,1\n20 plot 10,10,1\n30 low col 1,2,3\n"}, "main.sbs")
	for w, title := range map[string]string{"hires": "HIRES", "plot": "PLOT", "low": "LOW COL"} {
		h.at(w)
		h.press(key.NameF1, 0)
		if h.s.help.title != title || !strings.Contains(h.s.help.md, "Simons") || h.s.help.example == "" {
			t.Errorf("F1 on %s: %q %q", w, h.s.help.title, h.s.help.md)
		}
	}
}

func TestF1OnOriginStar(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": "* = $c000\n  lda #1\n"}, "main.asm")
	for _, w := range []string{"* =", "="} {
		h.at(w)
		h.press(key.NameF1, 0)
		if !h.s.help.visible || !strings.Contains(h.s.help.md, "program counter") {
			t.Errorf("F1 on %q: %q", w, h.s.help.md)
		}
		h.s.help.visible = false
	}
}

func TestF1OnDialectSigils(t *testing.T) {
	// The memory cell wins when the constant is an address; the page of the
	// sign is what helpRefAt finds for the rest.
	src := "10 print $c123,%00001111\n20 a$=\"$ff\"\n30 @ ....AAAA\n"
	h := memProject(t, "en", map[string]string{"main.sbs": src}, "main.sbs")
	od := h.s.fgroup().cur().od
	for _, c := range []struct {
		at    string
		title string
	}{{"$c123", "$"}, {"c123", "$"}, {"%0000", "%"}, {"@ ", "@"}, {"a$", ""}, {"$ff", ""}} {
		off := h.at(c.at)
		d, ok := h.s.helpRefAt(od, off)
		if c.title == "" && ok || c.title != "" && d.Title != c.title {
			t.Errorf("helpRefAt on %q: %q %v", c.at, d.Title, ok)
		}
	}
}

// An opcode example inserted into an empty file brings its start address; a
// file that has one above the caret gets the example without it.
func TestInsertOpcodeExampleOrigin(t *testing.T) {
	h := memProject(t, "en", map[string]string{"main.asm": " inc $d020\n"}, "main.asm")
	h.at("inc")
	h.press(key.NameF1, 0)
	if !strings.HasPrefix(h.s.help.example, "* = $c000\n") {
		t.Fatalf("example: %q", h.s.help.example)
	}
	h2 := memProject(t, "en", map[string]string{"main.asm": "* = $0801\n inc $d020\n"}, "main.asm")
	h2.at("inc")
	h2.press(key.NameF1, 0)
	h2.s.insertHelpExample()
	if got := string(h2.s.doc.Buf.Bytes()); strings.Count(got, "* =") != 1 {
		t.Errorf("a second origin was inserted: %q", got)
	}
}
