package ui

import (
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/music"
	"pagezero/internal/sfx"
)

// The code the sound effects exporter and the music player writer make is
// ordinary source: its constants resolve to memory cells, its own labels do
// not turn into cells of the machine.
func TestMemoryCellsInExportedSFXAndMusicCode(t *testing.T) {
	e := sfx.New("hit")
	sfxCode, err := sfx.Export(&sfx.Bank{Effects: []sfx.Effect{e}}, sfx.Options{Target: sfx.TargetTass64, Org: 0x0900})
	if err != nil {
		t.Fatal(err)
	}
	info := &music.Info{Name: "a.sid", Format: "PSID", Load: 0x1000, End: 0x1100, Init: 0x1000, Play: 0x1003, Songs: 1, StartSong: 1}
	player := info.Player(music.Tass64, music.PlayerOptions{})
	src := sfxCode + "\n" + player + "\n\tjsr sfx_play\n\tjsr music_init\n"
	h := memProject(t, "en", map[string]string{"main.asm": src}, "main.asm")

	// SFX_ZP is the zero page pointer ($FB): a cell with documentation.
	refs := h.s.memRefs(h.s.cur, h.at("SFX_ZP\n"))
	if len(refs) == 0 || !refs[0].Known || refs[0].Addr != 0xFB {
		t.Fatalf("SFX_ZP: %+v", refs)
	}
	// F1 on it opens the help panel with that cell.
	h.press(key.NameF1, 0)
	if !h.s.help.visible || !strings.Contains(h.s.help.title, "$00FB") {
		t.Errorf("F1 on SFX_ZP: visible %v title %q", h.s.help.visible, h.s.help.title)
	}
	// A label of the exporter is the project's own: no cell of the machine
	// is guessed for it, in the hover or in the context menu.
	off := h.at("jsr sfx_play") + len("jsr ")
	h.s.ed.HideHover()
	h.s.hover(h.s.cur, h.s.ed, off)
	if got := h.s.ed.HoverText(); strings.Contains(got, "Memory") {
		t.Errorf("sfx_play: hover %q", got)
	}
	for _, r := range h.s.memRefs(h.s.cur, off) {
		// A label gets its address once the background assembly has finished;
		// that is the program's own address, not a cell of the machine.
		if r.Known && !r.Label {
			t.Errorf("sfx_play: guessed %+v", r)
		}
	}
	// A label the player writer sets to an address ("music_init = $1000")
	// resolves to that address, by its symbol.
	refs = h.s.memRefs(h.s.cur, h.at("jsr music_init\n")+len("jsr "))
	if len(refs) == 0 || !refs[0].Known || refs[0].Addr != 0x1000 {
		t.Errorf("music_init: %+v", refs)
	}
	// The SID registers the player writes are documented.
	refs = h.s.memRefs(h.s.cur, h.at("$d400")+1)
	if len(refs) == 0 || !refs[0].Known || refs[0].Addr != 0xD400 {
		t.Errorf("$d400: %+v", refs)
	}
}

// A C project (oscar64, llvm-mos style): a #define of a register and F1 on
// its use.
func TestMemoryCellsInCSource(t *testing.T) {
	src := "#define BORDER (*(volatile unsigned char *)0xD020)\nint main(void) {\n\tBORDER = 3;\n\treturn 0;\n}\n"
	h := memProject(t, "en", map[string]string{"main.c": src}, "main.c")
	h.at("BORDER = 3")
	h.press(key.NameF1, 0)
	if !h.s.help.visible || !strings.Contains(h.s.help.title, "$D020") {
		t.Fatalf("F1 in C: visible %v title %q", h.s.help.visible, h.s.help.title)
	}
}
