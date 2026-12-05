package sfx

import (
	"errors"
	"fmt"
	"strings"
)

// Target is a language an effects bank can be exported to.
type Target string

// The targets. ACME and 64tass sources assemble with the built-in assembler
// (zpasm) as well as with the real ones.
const (
	TargetACME    Target = "acme"
	TargetTass64  Target = "64tass"
	TargetKickAss Target = "kickass"
	TargetCA65    Target = "ca65"
	TargetCC65    Target = "cc65"
	TargetBASIC   Target = "basic"
)

// Targets lists them in the order a menu shows them.
func Targets() []Target {
	return []Target{TargetACME, TargetTass64, TargetKickAss, TargetCA65, TargetCC65, TargetBASIC}
}

// Options of Export.
type Options struct {
	Target Target
	// Clock is the SID clock the frequencies are made for (default PAL).
	Clock int
	// Org is the address the code goes to in an assembler export; 0 or less
	// leaves the origin to the file that includes the export (always so for
	// ca65, whose segments are the linker's).
	Org int
	// ZP is the zero page address of the two pointer bytes of the assembler
	// player; 0 means $FB.
	ZP int
	// AutoPlay is the effect a BASIC export plays when it runs, or negative
	// for none.
	AutoPlay int
}

// Export errors.
var (
	ErrNoEffects = errors.New("sfx: no effects to export")
	ErrBASICSize = errors.New("sfx: the data is too big for a BASIC program")
)

// MaxBASICData is the most stream bytes a BASIC export takes.
const MaxBASICData = 6000

// Export writes the bank as data and a player in the language of the target.
// The player has three entry points: init (stop everything), play (start
// effect number n) and tick (once per frame, from the raster interrupt); the
// C and assembler names are sfx_init, sfx_play and sfx_tick, and a constant
// SFX_<NAME> numbers each effect. The BASIC program is a subroutine at line
// 900 that plays effect X with a wait for the frame between the steps.
func Export(b *Bank, o Options) (string, error) {
	if b == nil || len(b.Effects) == 0 {
		return "", ErrNoEffects
	}
	if len(b.Effects) > MaxEffects {
		return "", fmt.Errorf("sfx: more than %d effects", MaxEffects)
	}
	seen := map[string]bool{}
	streams := make([][]byte, len(b.Effects))
	for i := range b.Effects {
		e := b.Effects[i]
		if p := e.Validate(); len(p) > 0 {
			return "", &ParseError{p}
		}
		if seen[e.Name] {
			return "", &ParseError{[]Problem{{Effect: e.Name, Field: "name", Key: "sfx_err_dup", Arg: e.Name, Message: "duplicate effect name"}}}
		}
		seen[e.Name] = true
		streams[i] = Stream(e, o.Clock)
	}
	switch o.Target {
	case TargetACME, TargetTass64, TargetKickAss, TargetCA65:
		return exportAsm(b, streams, o), nil
	case TargetCC65:
		return exportC(b, streams), nil
	case TargetBASIC:
		return exportBASIC(b, streams, o)
	}
	return "", fmt.Errorf("sfx: unknown export target %q", o.Target)
}

type asmDialect struct {
	byteDir  string
	colon    bool
	constant func(name string, v int) string
	org      func(a int) string
}

func asmOf(t Target) asmDialect {
	switch t {
	case TargetTass64:
		return asmDialect{".byte", false, func(n string, v int) string { return fmt.Sprintf("%s = %d", n, v) },
			func(a int) string { return fmt.Sprintf("* = $%04X", a) }}
	case TargetKickAss:
		return asmDialect{".byte", true, func(n string, v int) string { return fmt.Sprintf(".const %s = %d", n, v) },
			func(a int) string { return fmt.Sprintf("*=$%04X", a) }}
	case TargetCA65:
		return asmDialect{".byte", true, func(n string, v int) string { return fmt.Sprintf("%s = %d", n, v) },
			func(a int) string { return fmt.Sprintf(".org $%04X", a) }}
	}
	return asmDialect{"!byte", false, func(n string, v int) string { return fmt.Sprintf("%s = %d", n, v) },
		func(a int) string { return fmt.Sprintf("* = $%04X", a) }}
}

func upper(s string) string { return strings.ToUpper(s) }

func byteLines(dir string, data []byte, per int) string {
	var b strings.Builder
	for i := 0; i < len(data); i += per {
		b.WriteString("        " + dir + " ")
		for j := i; j < min(i+per, len(data)); j++ {
			if j > i {
				b.WriteByte(',')
			}
			fmt.Fprint(&b, data[j])
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func exportAsm(b *Bank, streams [][]byte, o Options) string {
	d := asmOf(o.Target)
	zp := o.ZP
	if zp <= 0 || zp > 0xFE {
		zp = 0xFB
	}
	label := func(n string) string {
		if d.colon {
			return n + ":"
		}
		return n
	}
	var s strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&s, format+"\n", a...) }
	w("; Sound effects, made by PageZero.")
	w("; sfx_init stops every effect, sfx_play starts effect X, sfx_tick runs once a frame.")
	w("; The player uses the zero page bytes SFX_ZP and SFX_ZP+1 and writes the SID at $D400.")
	if o.Org > 0 && o.Target != TargetCA65 {
		w("%s", d.org(o.Org))
	}
	w("%s", d.constant("SFX_ZP", zp))
	for i, e := range b.Effects {
		w("%s", d.constant("SFX_ID_"+upper(e.Name), i))
	}
	w("")
	w("%s", label("sfx_init"))
	w("        lda #0")
	w("        sta sfx_left")
	w("        sta sfx_left+1")
	w("        sta sfx_left+2")
	w("        rts")
	w("")
	w("%s", label("sfx_play"))
	w("        lda sfx_tab_lo,x")
	w("        sta SFX_ZP")
	w("        lda sfx_tab_hi,x")
	w("        sta SFX_ZP+1")
	w("        ldy #1")
	w("        lda (SFX_ZP),y     ; the voice slot")
	w("        tax")
	w("        lda SFX_ZP")
	w("        clc")
	w("        adc #2")
	w("        sta sfx_plo,x")
	w("        lda SFX_ZP+1")
	w("        adc #0")
	w("        sta sfx_phi,x")
	w("        ldy #0")
	w("        lda (SFX_ZP),y     ; the number of frames")
	w("        sta sfx_left,x")
	w("        rts")
	w("")
	w("%s", label("sfx_tick"))
	w("        ldx #2")
	w("%s", label("sfx_t1"))
	w("        lda sfx_left,x")
	w("        beq sfx_t9")
	w("        dec sfx_left,x")
	w("        stx sfx_slot")
	w("        lda sfx_base,x")
	w("        sta sfx_b")
	w("        lda sfx_plo,x")
	w("        sta SFX_ZP")
	w("        lda sfx_phi,x")
	w("        sta SFX_ZP+1")
	w("        ldy #0")
	w("        lda (SFX_ZP),y     ; the number of writes")
	w("        sta sfx_n")
	w("        iny")
	w("        lda sfx_n")
	w("        beq sfx_t5")
	w("%s", label("sfx_t2"))
	w("        lda (SFX_ZP),y     ; the register code")
	w("        iny")
	w("        cmp #$80")
	w("        bcs sfx_t3")
	w("        clc")
	w("        adc sfx_b          ; a register of the voice")
	w("        jmp sfx_t4")
	w("%s", label("sfx_t3"))
	w("        and #$7f           ; a filter register: $D415 and up")
	w("        clc")
	w("        adc #$15")
	w("%s", label("sfx_t4"))
	w("        tax")
	w("        lda (SFX_ZP),y")
	w("        iny")
	w("        sta $d400,x")
	w("        dec sfx_n")
	w("        bne sfx_t2")
	w("%s", label("sfx_t5"))
	w("        ldx sfx_slot")
	w("        tya")
	w("        clc")
	w("        adc sfx_plo,x")
	w("        sta sfx_plo,x")
	w("        bcc sfx_t9")
	w("        inc sfx_phi,x")
	w("%s", label("sfx_t9"))
	w("        dex")
	w("        bpl sfx_t1")
	w("        rts")
	w("")
	w("%s", label("sfx_left"))
	s.WriteString(byteLines(d.byteDir, []byte{0, 0, 0}, 3))
	w("%s", label("sfx_plo"))
	s.WriteString(byteLines(d.byteDir, []byte{0, 0, 0}, 3))
	w("%s", label("sfx_phi"))
	s.WriteString(byteLines(d.byteDir, []byte{0, 0, 0}, 3))
	w("%s", label("sfx_base"))
	s.WriteString(byteLines(d.byteDir, []byte{0, 7, 14}, 3))
	w("%s", label("sfx_slot"))
	s.WriteString(byteLines(d.byteDir, []byte{0}, 1))
	w("%s", label("sfx_b"))
	s.WriteString(byteLines(d.byteDir, []byte{0}, 1))
	w("%s", label("sfx_n"))
	s.WriteString(byteLines(d.byteDir, []byte{0}, 1))
	w("")
	for _, half := range []struct{ name, op string }{{"sfx_tab_lo", "<"}, {"sfx_tab_hi", ">"}} {
		w("%s", label(half.name))
		for _, e := range b.Effects {
			w("        %s %ssfx_%s", d.byteDir, half.op, e.Name)
		}
	}
	for i, e := range b.Effects {
		w("")
		w("; %s: voice %d, %d frames, note %s", e.Name, e.Voice, e.Length, NoteName(e.Note))
		w("%s", label("sfx_"+e.Name))
		s.WriteString(byteLines(d.byteDir, streams[i], 16))
	}
	out := s.String()
	if o.Target == TargetKickAss {
		out = slashComments(out)
	}
	return out
}

func slashComments(s string) string {
	lines := strings.Split(s, "\n")
	for n, l := range lines {
		if k := strings.IndexByte(l, ';'); k >= 0 {
			lines[n] = l[:k] + "//" + l[k+1:]
		}
	}
	return strings.Join(lines, "\n")
}

func exportC(b *Bank, streams [][]byte) string {
	var s strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&s, format+"\n", a...) }
	w("/* Sound effects, made by PageZero. sfx_init stops every effect, sfx_play(n) starts")
	w("   effect n and sfx_tick() runs once a frame (call it from a raster interrupt). */")
	w("#ifndef SFX_POKE")
	w("#define SFX_POKE(reg, val) (*(volatile unsigned char *)(0xD400u + (reg)) = (val))")
	w("#endif")
	w("")
	for i, e := range b.Effects {
		w("#define SFX_ID_%s %d", upper(e.Name), i)
	}
	w("#define SFX_COUNT %d", len(b.Effects))
	w("")
	for i, e := range b.Effects {
		w("/* %s: voice %d, %d frames, note %s */", e.Name, e.Voice, e.Length, NoteName(e.Note))
		w("static const unsigned char sfx_%s[] = {", e.Name)
		d := streams[i]
		for j := 0; j < len(d); j += 16 {
			var row []string
			for k := j; k < min(j+16, len(d)); k++ {
				row = append(row, fmt.Sprint(d[k]))
			}
			sep := ","
			if j+16 >= len(d) {
				sep = ""
			}
			w("    %s%s", strings.Join(row, ", "), sep)
		}
		w("};")
	}
	w("")
	w("static const unsigned char *const sfx_effects[SFX_COUNT] = {")
	for i, e := range b.Effects {
		sep := ","
		if i == len(b.Effects)-1 {
			sep = ""
		}
		w("    sfx_%s%s", e.Name, sep)
	}
	w("};")
	w("")
	w("static const unsigned char *sfx_ptr[3];")
	w("static unsigned char sfx_left[3];")
	w("")
	w("void sfx_init(void)")
	w("{")
	w("    sfx_left[0] = 0;")
	w("    sfx_left[1] = 0;")
	w("    sfx_left[2] = 0;")
	w("}")
	w("")
	w("void sfx_play(unsigned char n)")
	w("{")
	w("    const unsigned char *p = sfx_effects[n];")
	w("    unsigned char slot = p[1];")
	w("    sfx_left[slot] = p[0];")
	w("    sfx_ptr[slot] = p + 2;")
	w("}")
	w("")
	w("void sfx_tick(void)")
	w("{")
	w("    unsigned char slot, n, code, val;")
	w("    const unsigned char *p;")
	w("    for (slot = 0; slot < 3; ++slot) {")
	w("        if (sfx_left[slot] == 0) {")
	w("            continue;")
	w("        }")
	w("        --sfx_left[slot];")
	w("        p = sfx_ptr[slot];")
	w("        n = *p++;")
	w("        while (n != 0) {")
	w("            --n;")
	w("            code = *p++;")
	w("            val = *p++;")
	w("            if (code & 0x80) {")
	w("                SFX_POKE(0x15 + (code & 0x7F), val);")
	w("            } else {")
	w("                SFX_POKE(slot * 7 + code, val);")
	w("            }")
	w("        }")
	w("        sfx_ptr[slot] = p;")
	w("    }")
	w("}")
	return s.String()
}

func exportBASIC(b *Bank, streams [][]byte, o Options) (string, error) {
	total := 0
	for _, st := range streams {
		total += len(st)
	}
	if total > MaxBASICData {
		return "", ErrBASICSize
	}
	var s strings.Builder
	w := func(format string, a ...any) { fmt.Fprintf(&s, format+"\n", a...) }
	w("10 REM SOUND EFFECTS MADE BY PAGEZERO")
	w("20 DIM B%%(%d),E%%(%d)", total-1, len(b.Effects)-1)
	w("30 FOR I=0 TO %d:READ B%%(I):NEXT", total-1)
	w("40 FOR I=0 TO %d:READ E%%(I):NEXT", len(b.Effects)-1)
	var names []string
	for i, e := range b.Effects {
		names = append(names, fmt.Sprintf("%d=%s", i, upper(e.Name)))
	}
	w("50 REM X: %s", strings.Join(names, " "))
	if o.AutoPlay >= 0 && o.AutoPlay < len(b.Effects) {
		w("60 X=%d:GOSUB 900", o.AutoPlay)
	}
	w("70 END")
	w("900 P=E%%(X):F=B%%(P):S=B%%(P+1):P=P+2")
	w("910 FOR T=1 TO F")
	w("920 WAIT 53265,128,128:WAIT 53265,128")
	w("930 N=B%%(P):P=P+1:IF N=0 THEN 970")
	w("940 FOR K=1 TO N:C=B%%(P):V=B%%(P+1):P=P+2")
	w("950 A=C+S*7:IF C>127 THEN A=C-107")
	w("960 POKE 54272+A,V:NEXT K")
	w("970 NEXT T:RETURN")
	// The data: the streams in order, then where each starts.
	var all []int
	var starts []int
	for _, st := range streams {
		starts = append(starts, len(all))
		for _, v := range st {
			all = append(all, int(v))
		}
	}
	all = append(all, starts...)
	line := 1000
	for i := 0; i < len(all); i += 12 {
		var row []string
		for j := i; j < min(i+12, len(all)); j++ {
			row = append(row, fmt.Sprint(all[j]))
		}
		w("%d DATA %s", line, strings.Join(row, ","))
		line += 10
	}
	// Lower case, as the built-in tokenizer and petcat read keywords; typed
	// on a C64 it is the same program.
	return strings.ToLower(s.String()), nil
}
