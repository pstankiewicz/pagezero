package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/ide"
	"pagezero/internal/toolchain"
)

func TestToolTableInsertsAtCaret(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.runCommand(ide.CmdToolTable)
	h.frame()
	if s.td == nil || !strings.Contains(s.td.text, "!byte") || len(s.td.out) < 9 {
		t.Fatalf("dialog %+v", s.td)
	}
	// A bad size shows an error and nothing to insert.
	s.td.fields[2].ed.SetText("0")
	h.frame()
	if !s.td.err || s.td.text != "" {
		t.Fatalf("bad size: %q %v", s.td.note, s.td.err)
	}
	s.td.fields[2].ed.SetText("4")
	s.td.fields[3].ed.SetText("100")
	s.td.fields[4].ed.SetText("100")
	h.frame()
	want := "sine\n        !byte $64, $C8, $64, $00\n"
	if s.td.text != want {
		t.Fatalf("got %q want %q", s.td.text, want)
	}
	h.press(key.NameReturn, 0)
	h.frame()
	if s.td != nil || !strings.Contains(string(s.doc.Buf.Bytes()), want) {
		t.Fatalf("dialog open %v, text %q status %q focus %d", s.td != nil, s.doc.Buf.Bytes(), s.status, s.td.focus)
	}
}

func TestToolDialogsOpenAndCompute(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	for _, c := range []ide.Command{ide.CmdToolGradient, ide.CmdToolText, ide.CmdToolCalc} {
		s.runCommand(c)
		h.frame()
		if s.td == nil || s.td.text == "" || s.td.err {
			t.Fatalf("%s: %+v", c, s.td)
		}
		h.press(key.NameEscape, 0)
		h.frame()
		if s.td != nil {
			t.Fatalf("%s: Escape did not close", c)
		}
	}
	s.runCommand(ide.CmdToolCalc)
	h.frame()
	s.td.fields[0].ed.SetText("$ff + 1")
	s.td.fields[1].idx = 0
	h.frame()
	if !strings.Contains(s.td.note, "wraps") {
		t.Fatalf("note %q", s.td.note)
	}
}

func TestHexTabEditsAndSaves(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	p := filepath.Join(t.TempDir(), "a.prg")
	if err := os.WriteFile(p, []byte{0x01, 0x08, 0xA9, 0x00, 0x8D, 0x20, 0xD0, 0x60}, 0o644); err != nil {
		t.Fatal(err)
	}
	if !s.openBin(p, false) { // Tools > Open in Hex Editor; opening a .prg shows the inspector
		t.Fatal("not opened")
	}
	h.frame()
	cur := s.fgroup().cur()
	if cur == nil || cur.bt == nil || cur.bt.disasm {
		t.Fatalf("tab %+v", cur)
	}
	bt := cur.bt
	bt.cur = 3
	h.press("E", 0)
	h.press("5", 0)
	h.frame()
	if bt.doc.At(3) != 0xE5 || !bt.doc.Modified() {
		t.Fatalf("byte %02x", bt.doc.At(3))
	}
	h.press("Z", key.ModShortcut)
	h.frame()
	if bt.doc.At(3) != 0 {
		t.Fatalf("undo: %02x", bt.doc.At(3))
	}
	h.press(key.NameTab, 0)
	h.frame()
	if !bt.disasm || len(bt.listing().Lines) != 3 {
		t.Fatalf("disasm %v lines %v", bt.disasm, bt.list)
	}
	h.press("D", 0)
	h.frame()
	if bt.listing().Lines[0].Kind != 1 {
		t.Fatalf("mark: %+v", bt.listing().Lines[0])
	}
	bt.doc.Set(3, 1)
	if !s.saveBin(bt) {
		t.Fatal("save")
	}
	if got, _ := os.ReadFile(p); got[3] != 1 {
		t.Fatalf("file %x", got)
	}
}

func TestLintCommandFillsProblems(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	p := filepath.Join(t.TempDir(), "x.asm")
	if err := os.WriteFile(p, []byte("* = $1000\nloop lda $2010,x\n dex\n bne loop\n jsr loop\n rts\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.openPath(p)
	h.frame()
	if !isAsm(s.cur) {
		t.Skip("document is not seen as assembler")
	}
	s.runCommand(ide.CmdToolLint)
	h.frame()
	n := 0
	for i := range s.probs.Len() {
		p := s.probs.At(i)
		if p.Severity == toolchain.Warning || p.Severity == toolchain.Info {
			n++
		}
	}
	if n < 2 {
		t.Fatalf("hints %d, status %q", n, s.status)
	}
	s.runCommand(ide.CmdToolLintClear)
	h.frame()
	if len(s.lint) != 0 {
		t.Fatal("not cleared")
	}
}

func TestScrollerToolPreviewsWithAFont(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.runCommand(ide.CmdToolScroller)
	h.frame()
	td := s.td
	if td == nil || td.err || !strings.Contains(td.text, "!byte") {
		t.Fatalf("dialog %+v", td)
	}
	// 40 spaces on each side by default, the terminator $00 at the end.
	if n := len(td.codes); n != 40+len("HELLO WORLD - THIS IS A SCROLLER")+40 {
		t.Fatalf("preview codes %d", n)
	}
	// With a font (a fake one: every character is a full block) the preview runs.
	td.font = make([]byte, 2048)
	for i := range td.font {
		td.font[i] = 0xFF
	}
	td.dirty = false
	before := td.scroll
	h.frame()
	h.frame()
	if td.scroll == before {
		t.Fatal("the scroll does not move")
	}
	td.fields[6].ed.SetText("9")
	h.frame()
	if !td.err {
		t.Fatal("speed 9 accepted")
	}
}

func TestHexTabPicturePane(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	p := filepath.Join(t.TempDir(), "gfx.prg")
	if err := os.WriteFile(p, append([]byte{0x00, 0x20}, make([]byte, 9000)...), 0o644); err != nil {
		t.Fatal(err)
	}
	s.openBin(p, false)
	h.frame()
	bt := s.fgroup().cur().bt
	for range 6 {
		h.press(key.NameF2, 0)
		h.frame()
		if bt.gfx == 0 {
			t.Fatal("F2 did not turn the picture on")
		}
	}
	h.press(key.NameF2, 0)
	if bt.gfx != 0 {
		t.Fatalf("mode %d after a full cycle", bt.gfx)
	}
}

func TestBinAskOffersHexEditor(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	p := filepath.Join(t.TempDir(), "data.bin")
	if err := os.WriteFile(p, make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	s.openPath(p)
	h.frame()
	if s.gfx.ask == nil {
		t.Skip("this size is not ambiguous")
	}
	var hex *askButton
	for i := range s.gfx.ask.buttons {
		if s.gfx.ask.buttons[i].label == s.tr.T("gfx_ask_hex") {
			hex = &s.gfx.ask.buttons[i]
		}
	}
	if hex == nil {
		t.Fatal("no hex button")
	}
	hex.act()
	h.frame()
	if cur := s.fgroup().cur(); cur == nil || cur.bt == nil {
		t.Fatal("hex tab not opened")
	}
}

func TestCalcEnterCopiesAndPrefillsFromTheCaret(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.doc.Buf.Edit(0, 0, []byte("lda $d018\n"), buffer.Other)
	s.ed.SetCaret(6)
	before := string(s.doc.Buf.Bytes())
	s.runCommand(ide.CmdToolCalc)
	h.frame()
	if got := s.td.fields[0].value(); got != "$d018" {
		t.Fatalf("prefill %q", got)
	}
	h.press(key.NameReturn, 0)
	if s.td == nil {
		t.Fatal("Enter closed the calculator")
	}
	if string(s.doc.Buf.Bytes()) != before {
		t.Fatalf("Enter changed the source: %q", s.doc.Buf.Bytes())
	}
	if s.status == "" {
		t.Fatalf("status %q", s.status)
	}
	if s.td.copies[0] != "$D018" || s.td.copies[1] != "53272" {
		t.Fatalf("copies %q", s.td.copies)
	}
	// Insert stays an explicit action.
	s.toolInsert()
	if !strings.Contains(string(s.doc.Buf.Bytes()), "\n$D018") {
		t.Fatalf("Insert did nothing: %q", s.doc.Buf.Bytes())
	}
}

func TestRawFileKindIsRemembered(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	p := filepath.Join(t.TempDir(), "data.bin")
	if err := os.WriteFile(p, make([]byte, 2048), 0o644); err != nil {
		t.Fatal(err)
	}
	s.openPath(p)
	h.frame()
	if s.gfx.ask == nil {
		t.Skip("this size is not ambiguous")
	}
	s.gfx.ask.buttons[0].act()
	h.frame()
	if len(s.gfxKinds) != 1 {
		t.Fatalf("not remembered: %v", s.gfxKinds)
	}
	// Close the tab, open the file again: no question.
	for _, g := range append([]*gfxTab(nil), s.gfx.tabs...) {
		s.closeGfx(g)
	}
	s.gfx.ask = nil
	s.openPath(p)
	h.frame()
	if s.gfx.ask != nil || len(s.gfx.tabs) == 0 {
		t.Fatalf("asked again: ask %v tabs %d", s.gfx.ask != nil, len(s.gfx.tabs))
	}
}

func TestCalcInsertsInTheChosenBase(t *testing.T) {
	h := newHarness(t, "", nil)
	s := h.s
	s.doc.Buf.Edit(0, 0, []byte("lda $d018\n"), buffer.Other)
	s.ed.SetCaret(6)
	s.runCommand(ide.CmdToolCalc)
	h.frame()
	if s.td.text != "$D018" {
		t.Fatalf("default base: %q", s.td.text)
	}
	s.td.fields[3].idx = 1
	s.computeCalc(s.td)
	s.toolInsert()
	if !strings.Contains(string(s.doc.Buf.Bytes()), "\n53272") {
		t.Fatalf("decimal not inserted: %q", s.doc.Buf.Bytes())
	}
	if s.keymap.Shortcut(ide.CmdToolCalc) == "" {
		t.Fatal("the calculator has no key")
	}
}

func TestTextToolStartsFromTheSelection(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "msg !text \"Hello World\"\n"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	s := h.s
	text := string(s.doc.Buf.Bytes())
	from := strings.Index(text, "\"Hello")
	s.ed.SetCarets([]buffer.Sel{{Anchor: from, Head: from + len("\"Hello World\"")}})
	s.runCommand(ide.CmdToolText)
	h.frame()
	if s.td == nil || s.td.fields[0].ed.Text() != "Hello World" {
		t.Fatalf("text %v", s.td)
	}
	if s.td.fields[2].idx != 1 {
		t.Fatal("lower case text did not pick the lower / upper case set")
	}
	if !strings.Contains(s.td.text, "$") {
		t.Fatalf("no bytes: %q", s.td.text)
	}
}
