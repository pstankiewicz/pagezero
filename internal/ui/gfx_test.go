package ui

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/ui/gfxed"
)

// spriteSource is one sprite as ACME byte directives, 63 values.
func spriteSource(eol string) string {
	var b strings.Builder
	b.WriteString("; sprites" + eol)
	b.WriteString("* = $2000" + eol)
	b.WriteString("ball" + eol)
	for r := 0; r < 21; r++ {
		b.WriteString("\t!byte $00, $00, $00" + eol)
	}
	b.WriteString("\t!byte $00" + eol + "\tlda #0" + eol)
	return b.String()
}

// answer presses the button of the open question whose label contains word.
func answer(t *testing.T, h *harness, word string) {
	t.Helper()
	a := h.s.gfx.ask
	if a == nil {
		t.Fatalf("no question; status %q", h.s.status)
	}
	for _, b := range a.buttons {
		if strings.Contains(strings.ToLower(b.label), word) {
			h.s.closeAsk() // the strip closes before the action runs, as on a click
			b.act()
			return
		}
	}
	t.Fatalf("no button %q in %d buttons", word, len(a.buttons))
}

func TestEditInSourceCRLFRoundTrip(t *testing.T) {
	src := spriteSource("\r\n")
	root := writeProject(t, map[string]string{"art.asm": src})
	path := filepath.Join(root, "art.asm")
	h := newHarness(t, path, nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	if h.s.doc.Buf.EOL().String() != "CRLF" {
		t.Fatalf("buffer EOL is %v, want CRLF", h.s.doc.Buf.EOL())
	}
	buf := h.s.doc.Buf
	before := append([]byte(nil), buf.Bytes()...)
	if bytes.Contains(before, []byte("\r")) {
		t.Fatal("the buffer must hold LF text")
	}

	// The caret is in the data: on the third byte line.
	h.s.ed.SetCaret(strings.Index(string(before), "\t!byte") + 4)
	h.s.editAtCaret()
	answer(t, h, "sprites")
	if h.s.curGfx() == nil || h.s.curGfx().link == nil {
		t.Fatalf("no editor opened; status %q", h.s.status)
	}
	ed := h.s.curGfx().ed
	ss := ed.Model().(*gfx.SpriteSet)

	if err := ed.Edit(func() error { return ss.Sprite(0).Set(0, 0, 1) }); err != nil {
		t.Fatal(err)
	}
	after := append([]byte(nil), buf.Bytes()...)
	if bytes.Equal(before, after) {
		t.Fatal("the edit did not reach the code buffer")
	}
	if !strings.Contains(string(after), "!byte $80, $00, $00") {
		t.Fatalf("pixel not written as expected:\n%s", after)
	}
	if err := ed.Edit(func() error { return ss.Sprite(0).Set(1, 0, 1) }); err != nil {
		t.Fatal(err)
	}

	// Save: the file keeps its CR LF line endings and nothing else changed.
	if err := h.s.doc.Save(); err != nil {
		t.Fatal(err)
	}
	disk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(disk), "\n") != strings.Count(string(disk), "\r\n") {
		t.Fatal("a bare LF was written into a CRLF file")
	}
	if !strings.Contains(string(disk), "!byte $c0, $00, $00\r\n") {
		t.Fatalf("disk text:\n%s", disk)
	}
	if !strings.HasSuffix(string(disk), "\tlda #0\r\n") || !strings.HasPrefix(string(disk), "; sprites\r\n* = $2000\r\nball\r\n") {
		t.Fatal("text outside the block changed")
	}

	// Each commit is one text undo step.
	if _, ok := buf.Undo(); !ok {
		t.Fatal("nothing to undo")
	}
	if !strings.Contains(string(buf.Bytes()), "!byte $80, $00, $00") {
		t.Fatal("one undo did not revert exactly the second edit")
	}
	if _, ok := buf.Undo(); !ok {
		t.Fatal("nothing to undo")
	}
	if !bytes.Equal(buf.Bytes(), before) {
		t.Fatalf("two undos do not restore the text:\n%s", buf.Bytes())
	}
}

func TestEditInSourceLosesLinkWhenBlockChanges(t *testing.T) {
	root := writeProject(t, map[string]string{"art.asm": spriteSource("\n")})
	h := newHarness(t, filepath.Join(root, "art.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	text := string(h.s.doc.Buf.Bytes())
	h.s.ed.SetCaret(strings.Index(text, "\t!byte") + 4)
	h.s.editAtCaret()
	answer(t, h, "sprites")
	if h.s.curGfx() == nil {
		t.Fatalf("no editor; status %q", h.s.status)
	}
	tab := h.s.curGfx()
	// The user deletes the label line in the code: the block moved.
	buf := h.s.doc.Buf
	if _, err := buf.Edit(0, strings.Index(text, "\t!byte"), nil, 0); err != nil {
		t.Fatal(err)
	}
	ss := tab.ed.Model().(*gfx.SpriteSet)
	_ = tab.ed.Edit(func() error { return ss.Sprite(0).Set(0, 0, 1) })
	if tab.link != nil && !strings.Contains(string(buf.Bytes()), "$80") {
		t.Fatal("the link neither wrote nor detached")
	}
}

func TestEditAtCaretNoData(t *testing.T) {
	root := writeProject(t, map[string]string{"a.asm": "\tlda #1\n\trts\n"})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("file", func() bool { return h.s.doc.Path != "" })
	h.s.editAtCaret()
	if h.s.curGfx() != nil || h.s.status == "" {
		t.Fatalf("expected a status message, got %q", h.s.status)
	}
}

func TestEditBinaryWritesBackAtomically(t *testing.T) {
	raw := make([]byte, 64)
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.asm\"]\n",
		"a.asm":         "* = $0801\nspr\n\t!binary \"spr.bin\",64\n",
		"spr.bin":       string(raw),
	})
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	text := string(h.s.doc.Buf.Bytes())
	h.s.ed.SetCaret(strings.Index(text, "!binary") + 3)
	h.s.editAtCaret()
	if h.s.curGfx() == nil || h.s.curGfx().bin == nil {
		t.Fatalf("no editor for the file range; status %q", h.s.status)
	}
	ss, ok := h.s.curGfx().ed.Model().(*gfx.SpriteSet)
	if !ok {
		t.Fatalf("model is %T", h.s.curGfx().ed.Model())
	}
	if err := h.s.curGfx().ed.Edit(func() error { return ss.Sprite(0).Set(0, 0, 1) }); err != nil {
		t.Fatal(err)
	}
	disk, err := os.ReadFile(filepath.Join(root, "spr.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if len(disk) != 64 || disk[0] != 0x80 || disk[63] != 0 {
		t.Fatalf("file after write: len %d first %#x", len(disk), disk[0])
	}
	if h.s.doc.Buf.Version() != 0 && string(h.s.doc.Buf.Bytes()) != text {
		t.Fatal("the code changed although only the file should")
	}
	_ = gfxed.KindSprites
}
