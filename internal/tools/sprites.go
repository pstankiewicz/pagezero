package tools

import (
	"errors"
	"fmt"
	"pagezero/internal/plural"
	"strconv"
	"strings"

	"pagezero/internal/gfx/source"
)

// Generators for sprite code: the pointer table and its set-up code, an
// animation frame table and a multiplexer skeleton. They write text in the
// dialect of the file the result goes into; the maths of the pointers is in
// package gfx, this is only the form.

// PointerMode says what SpritePointers writes.
type PointerMode int

const (
	// PointersTable writes the table of pointer values.
	PointersTable PointerMode = iota
	// PointersImmediate writes one store per sprite (lda #ptr, sta).
	PointersImmediate
	// PointersLoop writes the table and a loop that copies it.
	PointersLoop
)

// MaxHardwareSprites is the number of sprites the VIC-II shows.
const MaxHardwareSprites = 8

// Errors of the sprite generators.
var (
	ErrNoPointers  = errors.New("there are no sprites")
	ErrNeedsAsm    = errors.New("this generator writes assembler only")
	ErrMuxCount    = errors.New("the multiplexer needs 9 to 64 sprites")
	ErrScreen      = errors.New("the screen address must be a multiple of $400 below $10000")
	ErrFirstSprite = errors.New("the first hardware sprite must be 0 to 7")
)

// SpritePointerSpec describes the sprite pointer code.
type SpritePointerSpec struct {
	Dialect source.Dialect
	Name    string
	// Pointers are the pointer values of the sprites, in order.
	Pointers []byte
	Mode     PointerMode
	// Screen is the address of screen memory (the pointers are at
	// Screen+$3F8); First is the hardware sprite the first pointer is for.
	Screen int
	First  int
}

// byteVals widens bytes for Emit.
func byteVals(b []byte) []int {
	v := make([]int, len(b))
	for i, c := range b {
		v[i] = int(c)
	}
	return v
}

func validScreen(a int) bool { return a >= 0 && a < 0x10000 && a%0x400 == 0 }

func hex2(v int) string { return hexDigits(v&0xFF, 2, "$") }
func hex4(v int) string { return hexDigits(v&0xFFFF, 4, "$") }

// comment starts a comment line in the dialect.
func comment(d source.Dialect, text string) string {
	switch d {
	case source.C:
		return "// " + text
	case source.BASIC:
		return "REM " + text
	}
	return "; " + text
}

// SpritePointers writes the pointer code for the dialect.
func SpritePointers(s SpritePointerSpec) (string, error) {
	if len(s.Pointers) == 0 {
		return "", ErrNoPointers
	}
	if !validScreen(s.Screen) {
		return "", ErrScreen
	}
	if s.First < 0 || s.First >= MaxHardwareSprites {
		return "", ErrFirstSprite
	}
	name := Name(s.Name)
	o := EmitOpts{Dialect: s.Dialect, Name: name}
	// Only the hardware sprites left after First have a pointer.
	n := min(len(s.Pointers), MaxHardwareSprites-s.First)
	base := s.Screen + 0x3F8 + s.First
	var b strings.Builder
	line := func(f string, a ...any) { fmt.Fprintf(&b, f+"\n", a...) }
	switch s.Mode {
	case PointersTable:
		return Emit(byteVals(s.Pointers), o), nil
	case PointersImmediate:
		switch s.Dialect {
		case source.C:
			line("// Sprite pointers of %s at %s", plural.Count(n, "sprite", "sprites"), hex4(s.Screen+0x3F8+s.First))
			line("#define SPRITE_POINTERS ((volatile unsigned char *)0x%04X)", base)
			for i := 0; i < n; i++ {
				line("SPRITE_POINTERS[%d] = 0x%02X;", i, s.Pointers[i])
			}
		case source.BASIC:
			for i := 0; i < n; i++ {
				line("%d POKE %d,%d", 1000+10*i, base+i, s.Pointers[i])
			}
		default:
			line("; Sprite pointers of %s at %s", plural.Count(n, "sprite", "sprites"), hex4(base))
			for i := 0; i < n; i++ {
				line("        lda #%s", hex2(int(s.Pointers[i])))
				line("        sta %s", hex4(base+i))
			}
		}
		return b.String(), nil
	}
	// The table and a loop.
	table := Emit(byteVals(s.Pointers), o)
	switch s.Dialect {
	case source.C:
		line("%s", strings.TrimRight(table, "\n"))
		line("#define SPRITE_POINTERS ((volatile unsigned char *)0x%04X)", base)
		line("for (unsigned char i = 0; i < %d; ++i) SPRITE_POINTERS[i] = %s[i];", n, name)
	case source.BASIC:
		o.FirstLine = 2000
		line("1000 FOR I=0 TO %d:READ P:POKE %d+I,P:NEXT", n-1, base)
		line("1010 GOTO 3000")
		b.WriteString(Emit(byteVals(s.Pointers[:n]), o))
		line("3000 REM CONTINUE HERE")
	default:
		line("; Copy the table to the sprite pointers at %s", hex4(base))
		line("        ldx #%d", n-1)
		line("%s_copy%s", name, labelColon(s.Dialect))
		line("        lda %s,x", name)
		line("        sta %s,x", hex4(base))
		line("        dex")
		line("        bpl %s_copy", name)
		line("        rts")
		line("")
		b.WriteString(table)
	}
	return b.String(), nil
}

func labelColon(d source.Dialect) string {
	switch d {
	case source.KickAss, source.CA65:
		return ":"
	}
	return ""
}

// AnimSpec describes an animation frame table.
type AnimSpec struct {
	Dialect source.Dialect
	Name    string
	// Frames are the pointer values in playing order.
	Frames []byte
	// Delay is the number of 50 Hz frames each picture is shown.
	Delay int
	// Loop plays from the first frame again after the last one; without it
	// the animation stops on the last frame.
	Loop bool
}

// constLine writes a named number in the dialect.
func constLine(d source.Dialect, name string, v int) string {
	return constText(d, name, strconv.Itoa(v))
}

// constText is constLine with the value already written.
func constText(d source.Dialect, name, v string) string {
	switch d {
	case source.KickAss:
		return ".const " + name + " = " + v
	case source.C:
		return "#define " + strings.ToUpper(name) + " " + v
	case source.BASIC:
		return "REM " + name + " = " + v
	}
	return name + " = " + v
}

// AnimTable writes the frame table of a sprite animation: the pointers, a
// delay for every frame, the number of frames and the loop byte, which is
// the index the player continues at after the last frame ($FF stops).
func AnimTable(a AnimSpec) (string, error) {
	if len(a.Frames) == 0 {
		return "", ErrNoPointers
	}
	if a.Delay < 1 || a.Delay > 255 {
		return "", errors.New("the delay must be 1 to 255 frames")
	}
	name := Name(a.Name)
	delays := make([]int, len(a.Frames))
	for i := range delays {
		delays[i] = a.Delay
	}
	loop := 0xFF
	if a.Loop {
		loop = 0
	}
	o := EmitOpts{Dialect: a.Dialect, PerLine: 8}
	var b strings.Builder
	switch a.Dialect {
	case source.BASIC:
		o.Name, o.FirstLine = name+"_frames", 1000
		b.WriteString(comment(a.Dialect, "ANIMATION "+strings.ToUpper(name)+": FRAME POINTERS, DELAYS, LOOP INDEX (255 STOPS)") + "\n")
		o.FirstLine = 1010
		s1 := Emit(byteVals(a.Frames), o)
		o.FirstLine = 1010 + 10*strings.Count(s1, "\n")
		s2 := Emit(delays, o)
		o.FirstLine += 10 * strings.Count(s2, "\n")
		b.WriteString(s1 + s2 + Emit([]int{loop}, o))
		return b.String(), nil
	}
	b.WriteString(comment(a.Dialect, "Animation "+name+": frame pointers, delays (50 Hz frames), loop index ($FF stops)") + "\n")
	b.WriteString(constLine(a.Dialect, name+"_count", len(a.Frames)) + "\n")
	o.Name = name + "_frames"
	b.WriteString(Emit(byteVals(a.Frames), o))
	o.Name = name + "_delay"
	b.WriteString(Emit(delays, o))
	o.Name = name + "_loop"
	b.WriteString(Emit([]int{loop}, o))
	return b.String(), nil
}

// MuxSpec describes the multiplexer skeleton.
type MuxSpec struct {
	Dialect source.Dialect
	// Count is the number of virtual sprites.
	Count int
	// Screen is the address of screen memory (the pointers are at +$3F8).
	Screen int
}

// muxSyntax holds the few things that differ between the assemblers.
type muxSyntax struct {
	label   func(string) string
	cnst    func(name, v string) string
	reserve func(n string) string
}

func muxSyntaxOf(d source.Dialect) (muxSyntax, bool) {
	ms := muxSyntax{
		label: func(n string) string { return n },
		cnst:  func(n, v string) string { return constText(d, n, v) },
	}
	switch d {
	case source.ACME, "":
		ms.reserve = func(n string) string { return "        !fill " + n + ", 0" }
	case source.Tass64:
		ms.reserve = func(n string) string { return "        .fill " + n + ", 0" }
	case source.KickAss:
		ms.label = func(n string) string { return n + ":" }
		ms.reserve = func(n string) string { return "        .fill " + n + ", 0" }
	case source.CA65:
		ms.label = func(n string) string { return n + ":" }
		ms.reserve = func(n string) string { return "        .res " + n + ", 0" }
	case source.DASM:
		ms.reserve = func(n string) string { return "        ds.b " + n + ", 0" }
	default:
		return ms, false
	}
	return ms, true
}

// muxTemplate is the code; ${NAME} is replaced by the dialect's own text and
// lines that start with "@" are labels. Instructions are indented, so DASM
// finds its labels at the first column.
const muxTemplate = `; Sprite multiplexer skeleton: a STARTING POINT, not a finished engine.
; MUX_COUNT virtual sprites share the 8 hardware sprites. Each frame:
;   1. the program sets spr_x, spr_y and spr_ptr (spr_x is the low byte of
;      X; spr_xh is 0, or 1 for X of 256 and more, and goes to $D010);
;   2. mux_sort orders the sprites by Y (an insertion sort, fast because the
;      order changes little from one frame to the next);
;   3. a raster interrupt hands the sprites to the hardware sprites in Y
;      order, MUX_LEAD lines before each one starts.
; Notes: sort and interrupt share "order": sort only while the interrupt is
; idle (for example when the last sprite was handed out), or sort a copy. A
; sprite may reuse a hardware sprite only when the sprite 8 places before it
; has ended, 21 lines (42 when Y-expanded) plus MUX_LEAD above it. Put this
; where it is not run into (after the main loop), call mux_init once and
; mux_sort once per frame. Screen memory is at MUX_SCREEN. Y is a byte, so
; a sprite starts on a line below 256; when the interrupt runs on a raster
; line of 256 or more ($D011 bit 7 set), every start line has passed and the
; next sprite is handed out at once.
${COUNT}
${SCREEN}
${LEAD}
${TOP}

@mux_init
        sei
        lda #$7f
        sta $dc0d
        sta $dd0d
        lda $dc0d
        lda $dd0d
        lda #$01
        sta $d01a
        lda $d011
        and #$7f
        sta $d011
        lda #MUX_TOP
        sta $d012
        lda #<mux_irq
        sta $0314
        lda #>mux_irq
        sta $0315
        ldx #0
@mux_init_order
        txa
        sta order,x
        inx
        cpx #MUX_COUNT
        bne mux_init_order
        lda #1
        sta mux_mask
        lda #$ff
        sta $d015
        cli
        rts

@mux_sort
        ldx #0
@mux_sort_next
        inx
        cpx #MUX_COUNT
        beq mux_sort_done
        ldy order,x
        lda spr_y,y
        sta mux_key
        sty mux_cur
        stx mux_pos
@mux_sort_scan
        ldy order-1,x
        lda spr_y,y
        cmp mux_key
        bcc mux_sort_put
        tya
        sta order,x
        dex
        bne mux_sort_scan
@mux_sort_put
        lda mux_cur
        sta order,x
        ldx mux_pos
        jmp mux_sort_next
@mux_sort_done
        rts

; The raster interrupt (through the KERNAL vector at $0314).
@mux_irq
        lda #$01
        sta $d019
@mux_irq_put
        ldx mux_next
        cpx #MUX_COUNT
        bcs mux_irq_frame
        ldy order,x
        ldx mux_slot2
        lda spr_y,y
        sta $d001,x
        lda spr_x,y
        sta $d000,x
        lda spr_xh,y
        beq mux_irq_xlow
        lda $d010
        ora mux_mask
        bne mux_irq_xset
@mux_irq_xlow
        lda mux_mask
        eor #$ff
        and $d010
@mux_irq_xset
        sta $d010
        txa
        lsr
        tax
        lda spr_ptr,y
        sta MUX_SCREEN+$03f8,x
        inc mux_next
        lda mux_slot2
        clc
        adc #2
        and #$0f
        sta mux_slot2
        lda mux_mask
        asl
        bcc mux_irq_mask
        lda #1
@mux_irq_mask
        sta mux_mask
        ldx mux_next
        cpx #MUX_COUNT
        bcs mux_irq_frame
        cpx #8
        bcc mux_irq_put
        ldy order,x
        lda spr_y,y
        sec
        sbc #MUX_LEAD
        bit $d011
        bmi mux_irq_put
        cmp $d012
        bcc mux_irq_put
        sta $d012
        jmp $ea81
@mux_irq_frame
        lda #0
        sta mux_next
        sta mux_slot2
        lda #1
        sta mux_mask
        lda #MUX_TOP
        sta $d012
        jmp $ea81

@spr_x
${RES}
@spr_xh
${RES}
@spr_y
${RES}
@spr_ptr
${RES}
@order
${RES}
@mux_next
${RES1}
@mux_slot2
${RES1}
@mux_mask
${RES1}
@mux_key
${RES1}
@mux_cur
${RES1}
@mux_pos
${RES1}
`

// MuxSkeleton writes a sprite multiplexer skeleton in an assembler dialect.
func MuxSkeleton(m MuxSpec) (string, error) {
	ms, ok := muxSyntaxOf(m.Dialect)
	if !ok {
		return "", ErrNeedsAsm
	}
	if m.Count < 9 || m.Count > 64 {
		return "", ErrMuxCount
	}
	if !validScreen(m.Screen) {
		return "", ErrScreen
	}
	var b strings.Builder
	for _, ln := range strings.Split(strings.TrimRight(muxTemplate, "\n"), "\n") {
		switch {
		case strings.HasPrefix(ln, "@"):
			b.WriteString(ms.label(ln[1:]))
		case ln == "${COUNT}":
			b.WriteString(ms.cnst("MUX_COUNT", strconv.Itoa(m.Count)))
		case ln == "${SCREEN}":
			b.WriteString(ms.cnst("MUX_SCREEN", hex4(m.Screen)))
		case ln == "${LEAD}":
			b.WriteString(ms.cnst("MUX_LEAD", "8"))
		case ln == "${TOP}":
			b.WriteString(ms.cnst("MUX_TOP", "$20"))
		case ln == "${RES}":
			b.WriteString(ms.reserve("MUX_COUNT"))
		case ln == "${RES1}":
			b.WriteString(ms.reserve("1"))
		default:
			b.WriteString(ln)
		}
		b.WriteByte('\n')
	}
	return b.String(), nil
}
