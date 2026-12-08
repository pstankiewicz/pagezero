package ide

import (
	"os/exec"
	"strings"
	"testing"

	"pagezero/internal/gfx"
	gfxlive "pagezero/internal/gfx/live"
	"pagezero/internal/i18n"
	"pagezero/internal/ui/gfxed"
)

// TestRealGfxLiveTiles pushes the characters of a tile project to a running
// VICE and reads them back; only the dirty byte is written. Run with
// PAGEZERO_VICE_TESTS=1 (the helpers skip otherwise).
func TestRealGfxLiveTiles(t *testing.T) {
	if _, err := exec.LookPath("acme"); err != nil {
		t.Skip("acme is not on PATH")
	}
	tr, err := i18n.New("en")
	if err != nil {
		t.Fatal(err)
	}
	m, err := gfx.NewTileMap(gfx.TileHires, 2, 2, 4, 4)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.SetGlyph(0, [8]byte{0x80, 0, 0, 0, 0, 0, 0, 0}); err != nil {
		t.Fatal(err)
	}
	m.ClearHistory()
	m.ClearChanges()
	ed, err := gfxed.NewEditor(tr, m)
	if err != nil {
		t.Fatal(err)
	}

	var chars strings.Builder
	chars.WriteString("!byte ")
	for i, b := range m.Bytes(gfx.PartData) {
		if i > 0 {
			chars.WriteString(",")
		}
		chars.WriteString("$" + string("0123456789abcdef"[b>>4]) + string("0123456789abcdef"[b&15]))
	}
	src := `* = $0801
        !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00
* = $080d
start   inc $d020
loop    jmp loop
* = $2000
` + chars.String() + "\n"
	toml := "[[targets]]\nassembler = \"acme\"\nsources = [\"main.asm\"]\n"
	r := newRealDebug(t, map[string]string{"main.asm": src}, toml)
	if !r.ctl.ToggleBreakpoint("main.asm", 5) {
		t.Fatal("breakpoint not set")
	}
	if err := r.ctl.Start(Job{Project: r.prj, Target: "main", Run: true, Debug: true}); err != nil {
		t.Fatal(err)
	}
	r.waitStop("the loop", 0)
	waitByte(t, r.ctl, spriteAt, 0x80)

	var writes []gfxlive.Write
	ed.Push = func(ws []gfxlive.Write) error {
		writes = append(writes, ws...)
		for _, w := range ws {
			if err := r.ctl.WriteMemory(w.Addr, w.Data); err != nil {
				return err
			}
		}
		return nil
	}
	ed.ResolveAddr = func(string) (int, error) { return spriteAt, nil }
	if err := ed.SetLiveAddr("chars"); err != nil {
		t.Fatal(err)
	}
	ed.SetLive(true)
	if !ed.Live {
		t.Fatalf("live is off: %q", ed.Status())
	}
	writes = nil
	if err := ed.Edit(func() error { return m.CharCanvas(0, false).Set(1, 0, 1) }); err != nil {
		t.Fatal(err)
	}
	if len(writes) != 1 || len(writes[0].Data) != 1 {
		t.Fatalf("writes %+v, want one byte", writes)
	}
	waitByte(t, r.ctl, spriteAt, 0xC0)
	if got := readMem(t, spriteAt+1, 2); got[0] != 0 || got[1] != 0 {
		t.Fatalf("neighbour bytes changed: % x", got)
	}
}
