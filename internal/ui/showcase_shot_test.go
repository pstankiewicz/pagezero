package ui

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/debugger"
	"pagezero/internal/ide"
	"pagezero/internal/ide/idetest"
	"pagezero/internal/machine"
	"pagezero/internal/profiler"
)

// The showcase screenshots of the README and the manual. Everything in them
// is made here: a small space-shooter skeleton in assembler, its sprites and
// scene, a made-up tune and a made-up Git history. Nothing comes from the
// machine that runs the test (the project folders are temporary and their
// paths are not drawn). Run with PZ_SHOTS=<dir>:
//
//	PZ_SHOTS=docs/images go test ./internal/ui -run TestShowcase
const showcaseAsm = `; ---------------------------------------------------------------
; starfighter - a tiny shoot-em-up skeleton for the C64
;
; A raster interrupt moves one sprite with joystick 2 and calls a
; music player once per frame. The main loop has nothing to do.
; ---------------------------------------------------------------

SPRITE0_X   = $d000
SPRITE0_Y   = $d001
SPRITE_EN   = $d015
SPRITE_COL  = $d027
RASTER      = $d012
IRQ_STATUS  = $d019
IRQ_ENABLE  = $d01a
BORDER      = $d020
JOY2        = $dc00
SPRITE_PTR  = $07f8

MUSIC_INIT  = $1000
MUSIC_PLAY  = $1003

ship_x      = $fb           ; ship position, one byte is enough here
ship_y      = $fc
SPEED       = 2

            * = $0801
            !byte $0b,$08,$0a,$00,$9e,$32,$30,$36,$31,$00,$00,$00

start       sei
            lda #$35
            sta $01         ; I/O and RAM, no ROMs
            lda #0
            jsr MUSIC_INIT  ; song number 0
            jsr init_sprite
            jsr init_irq
            cli
main_loop   jmp main_loop   ; the interrupt does all the work

init_sprite lda #$80        ; sprite data at $2000
            sta SPRITE_PTR
            lda #14         ; light blue ship
            sta SPRITE_COL
            lda #100
            sta ship_x
            lda #200
            sta ship_y
            lda #1
            sta SPRITE_EN
            rts

init_irq    lda #$7f
            sta $dc0d       ; no CIA interrupts
            lda #$01
            sta IRQ_ENABLE  ; raster interrupt only
            lda #$fa
            sta RASTER      ; below the visible screen
            lda #<irq_handler
            sta $fffe
            lda #>irq_handler
            sta $ffff
            rts

irq_handler pha
            txa
            pha
            lda #$ff
            sta IRQ_STATUS  ; acknowledge
            inc BORDER      ; border shows the time we use
            jsr read_joystick
            jsr play_music
            dec BORDER
            pla
            tax
            pla
            rti

read_joystick
            lda JOY2
            lsr             ; bit 0 is up
            bcs +
            dec ship_y
+           lsr
            bcs +
            inc ship_y
+           lsr
            bcs +
            lda ship_x
            sec
            sbc #SPEED      ; left
            sta ship_x
+           lsr
            bcs +
            lda ship_x
            clc
            adc #SPEED      ; right
            sta ship_x
+           jmp move_ship

move_ship   lda ship_x
            sta SPRITE0_X
            lda ship_y
            sta SPRITE0_Y
            rts

play_music  jsr MUSIC_PLAY
            rts
`

// showcaseLine is the 1-based line of the first line starting with prefix.
func showcaseLine(t *testing.T, src, prefix string) int {
	t.Helper()
	for i, l := range strings.Split(src, "\n") {
		if strings.HasPrefix(l, prefix) {
			return i + 1
		}
	}
	t.Fatalf("no line starting with %q", prefix)
	return 0
}

// showcaseSource names the routines of the showcase program to the raster
// timeline; the lines are those of showcaseAsm.
type showcaseSource struct{ routines map[uint16]profiler.Routine }

func (showcaseSource) LineAt(uint16) (string, int, bool) { return "", 0, false }

func (s showcaseSource) RoutineAt(pc uint16) (profiler.Routine, bool) {
	best, ok := uint16(0), false
	for a := range s.routines {
		if a <= pc && pc-a < 0x80 && (!ok || a > best) {
			best, ok = a, true
		}
	}
	if !ok {
		return profiler.Routine{}, false
	}
	return s.routines[best], true
}

// showcaseProject writes files into a folder called name inside a temporary
// folder, so that the explorer shows a neutral project name.
func showcaseProject(t *testing.T, name string, files map[string]string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func showcaseDir(t *testing.T) string {
	t.Helper()
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("set PZ_SHOTS=<dir> to write screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

const showcaseToml = "name = \"starfighter\"\nmachine = \"c64\"\n\n[[targets]]\nname = \"main\"\nlanguage = \"asm\"\nassembler = \"zpasm\"\nsources = [\"src/main.asm\"]\n"

func showcaseFiles() map[string]string {
	return map[string]string{
		"pagezero.toml":   showcaseToml,
		"src/main.asm":    showcaseAsm,
		"src/music.asm":   "; the music player is linked from here\n",
		"assets/ship.spr": "",
		"readme.md":       "# starfighter\n\nA tiny shoot-em-up skeleton.\n",
	}
}

func TestShowcaseEditorAndDebugger(t *testing.T) {
	dir := showcaseDir(t)
	root := showcaseProject(t, "starfighter", showcaseFiles())
	deps, _ := fakeDeps(t, true)
	fake := idetest.New()
	deps.Attach = func(context.Context, ide.Session, debugger.Options) (ide.DebugSession, error) { return fake, nil }
	h := newHarness(t, filepath.Join(root, "src", "main.asm"), deps)
	h.waitFor("project", func() bool { return h.s.wsLoaded && h.s.ws.Project != nil })
	h.size = image.Pt(1440, 900)
	s := h.s
	h.frame()
	h.frame()

	// 1. The editor: the gutter shows address, cycles and bytes; the minimap
	// and the 6502 preview are on.
	s.setGuide(false, false)
	s.setMinimap(true, false)
	s.ed.SetCaret(s.doc.Buf.LineStart(showcaseLine(t, showcaseAsm, "start") - 1))
	s.disp.Do(ide.CmdTogglePreview)
	for i := 0; i < 40; i++ {
		h.frame()
		time.Sleep(5 * time.Millisecond)
	}
	h.shot(t, dir, "editor.png")
	s.disp.Do(ide.CmdTogglePreview)

	// 2. The debugger stopped at a breakpoint in the interrupt handler.
	bp := showcaseLine(t, showcaseAsm, "            jsr read_joystick")
	irq := showcaseLine(t, showcaseAsm, "irq_handler")
	s.ed.SetCaret(s.doc.Buf.LineStart(showcaseLine(t, showcaseAsm, "play_music") + 3))
	h.frame()
	s.ed.SetCaret(s.doc.Buf.LineStart(irq - 2))
	h.frame()
	s.ed.SetCaret(s.doc.Buf.LineStart(bp - 1))
	h.frame()
	h.press("F9", 0)
	r := &debugRig{harness: h, fake: fake}
	r.startDebugging()
	fake.SetRegs(debugger.Registers{A: 0xFF, X: 0x03, Y: 0x00, SP: 0xF6, P: 0x31, Port0: 0x2F, Port1: 0x35, Raster: 250, Cycle: 14, HasRaster: true})
	copy(fake.Mem[0xD000:], []byte{100, 200})
	fake.Mem[0xD010], fake.Mem[0xD011], fake.Mem[0xD012] = 0, 0x1B, 0xFA
	fake.Mem[0xD015], fake.Mem[0xD016], fake.Mem[0xD018] = 0x01, 0xC8, 0x14
	fake.Mem[0xD019], fake.Mem[0xD01A] = 0x81, 0x01
	fake.Mem[0xD020], fake.Mem[0xD021], fake.Mem[0xD027] = 0x03, 0x00, 14
	fake.Mem[0xDC00], fake.Mem[0xDC01] = 0x7F, 0xFF
	fake.Mem[0xDC0D], fake.Mem[0xDD0D] = 0x00, 0x00
	fake.Mem[0xD418], fake.Mem[0xD404] = 0x0F, 0x41
	s.dbg.tab = tabIO
	fake.StopAt(0x085E, debugger.ReasonBreakpoint, "src/main.asm", bp)
	r.waitFor("stop", func() bool { return s.dbgStatus.Stopped() && s.dbg.have })
	for i := 0; i < 20; i++ {
		h.frame()
		time.Sleep(5 * time.Millisecond)
	}
	h.shot(t, dir, "debugger.png")

	// 3. The raster timeline: routines named after the labels of the source.
	rt := map[uint16]profiler.Routine{}
	add := func(addr uint16, name string, player bool) {
		rt[addr] = profiler.Routine{Name: name, Addr: addr, File: "src/main.asm", Line: showcaseLine(t, showcaseAsm, name), HasLine: true, Project: true, Player: player}
	}
	add(0x081E, "main_loop", false)
	add(0x0853, "irq_handler", false)
	add(0x086B, "read_joystick", false)
	add(0x089A, "play_music", true)
	tm := machine.C64.PAL
	cpl := uint64(tm.CyclesPerLine)
	f := cpl * uint64(tm.Lines)
	var ents []profiler.Entry
	span := func(from, to uint64, pc uint16) {
		for c := from; c < to; c += 3 {
			ents = append(ents, profiler.Entry{PC: pc + uint16(c%7), Clock: c, Opcode: 0xD0})
		}
	}
	for k := uint64(0); k < 3; k++ {
		o := f*10 + k*f
		span(o, o+250*cpl, 0x081E)
		span(o+250*cpl, o+251*cpl+20, 0x0853)
		span(o+251*cpl+20, o+256*cpl, 0x086B)
		span(o+256*cpl, o+262*cpl, 0x089A)
		span(o+262*cpl, o+263*cpl+30, 0x0853)
		span(o+263*cpl+30, o+f, 0x081E)
	}
	tl := profiler.NewTimeline(tm)
	if _, err := tl.Add(ents, profiler.Stop{Line: 0, Cycle: 1, HasRaster: true}, showcaseSource{rt}); err != nil {
		t.Fatal(err)
	}
	info := s.ctl.Debug().Info()
	k := &s.keep
	k.tl, k.tlSess, k.tlInfo = tl, s.sessionN, info
	k.resSeen = s.ctl.Status().Result
	s.dbg.tab = tabTimeline
	for i := 0; i < 10; i++ {
		h.frame()
	}
	h.shot(t, dir, "timeline.png")
}
