package ui

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/gfx"
	"pagezero/internal/localhist"
)

// A !binary range file that holds a zero byte is kept in the local history,
// as a binary safety copy, before the first write.
func TestGfxBinaryRangeKeepsFileWithNULInHistory(t *testing.T) {
	orig := append([]byte{0, 0, 0}, bytes.Repeat([]byte{'A'}, 61)...)
	root := writeProject(t, map[string]string{
		"pagezero.toml": "[[targets]]\nsources = [\"a.asm\"]\n",
		"a.asm":         "* = $0801\nspr\n\t!binary \"spr.bin\",64\n",
		"spr.bin":       string(orig),
	})
	spr := filepath.Join(root, "spr.bin")
	h := newHarness(t, filepath.Join(root, "a.asm"), nil)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.s.lh.store = localhist.Open(filepath.Join(t.TempDir(), "history"))
	text := string(h.s.doc.Buf.Bytes())
	h.s.ed.SetCaret(strings.Index(text, "!binary") + 3)
	h.s.editAtCaret()
	tab := h.s.curGfx()
	if tab == nil || tab.bin == nil {
		t.Fatalf("no range tab; status %q", h.s.status)
	}
	ss := tab.ed.Model().(*gfx.SpriteSet)
	must(t, tab.ed.Edit(func() error { return ss.Sprite(0).Set(0, 0, 1) }))
	if bytes.Equal(mustRead(t, spr), orig) {
		t.Fatal("not written")
	}
	d, ok := histBinary(h, spr)
	if !ok || !bytes.Equal(d, orig) {
		t.Fatalf("no binary copy of the original (ok %v)", ok)
	}
}

// A clean text tab whose file another program replaced with binary content
// keeps that content in the history as a binary version.
func TestOutsideBinaryContentIsKeptAsBinaryVersion(t *testing.T) {
	h, _, path := extRig(t, "one\ntwo\n")
	h.s.lh.store = localhist.Open(filepath.Join(t.TempDir(), "history"))
	bin := []byte{'A', 'B', 0, 0x0D, 0x0A, 'C', 0xFF}
	extOutside(t, path, string(bin))
	extFocus(h)
	d, ok := histBinary(h, path)
	if !ok || !bytes.Equal(d, bin) {
		t.Fatalf("no binary version (ok %v)", ok)
	}
}
