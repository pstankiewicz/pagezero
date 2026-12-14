package music

import (
	"fmt"
	"path"
	"strings"
)

// Dialect is a language the source lines of a tune are written in.
type Dialect string

// The dialects. zpasm reads ACME and 64tass, so a project that builds with
// the built-in assembler uses one of those two.
const (
	ACME    Dialect = "acme"
	Tass64  Dialect = "64tass"
	KickAss Dialect = "kickass"
	CA65    Dialect = "ca65"
	// DASM is only used by BinaryLine (it cannot skip the header of a file,
	// so it is not in Dialects or DialectFor).
	DASM Dialect = "dasm"
	// CC65 is C for cc65: the data is an assembler file for ca65 (the C
	// compiler cannot include a binary file) and the calls are C.
	CC65  Dialect = "cc65"
	Prog8 Dialect = "prog8"
)

// Dialects lists them in the order a menu shows.
func Dialects() []Dialect { return []Dialect{ACME, Tass64, KickAss, CA65, CC65, Prog8} }

// DialectFor maps the name of an assembler of a project target (see
// project.Assemblers) to the dialect to write for it. DASM cannot skip the
// header of a file and is not covered.
func DialectFor(assembler string) (Dialect, bool) {
	switch assembler {
	case "", "auto", "zpasm", "zpasm-acme", "acme":
		return ACME, true
	case "zpasm-64tass", "64tass":
		return Tass64, true
	case "kickass":
		return KickAss, true
	case "ca65":
		return CA65, true
	}
	return "", false
}

// RelPath returns the path of file as seen from the folder of from, both
// project-relative with slashes ("music/a.sid" from "src/main.asm" is
// "../music/a.sid"). It is how the assemblers resolve an include.
func RelPath(from, file string) string {
	from = strings.ReplaceAll(from, `\`, "/")
	file = strings.ReplaceAll(file, `\`, "/")
	dir := path.Dir(from)
	if dir == "." || dir == "/" || dir == "" {
		return file
	}
	fs := strings.Split(dir, "/")
	ts := strings.Split(file, "/")
	n := 0
	for n < len(fs) && n < len(ts)-1 && fs[n] == ts[n] {
		n++
	}
	var out []string
	for range fs[n:] {
		out = append(out, "..")
	}
	return strings.Join(append(out, ts[n:]...), "/")
}

// quote makes a double-quoted string for a path. A path with a quote or a
// control character cannot be written safely and is refused by the caller
// (see SafeRel).
func quote(s string) string { return `"` + s + `"` }

// SafeRel reports whether a path can be put in a string of any dialect.
func SafeRel(p string) bool {
	if p == "" || len(p) > 512 {
		return false
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f || r == '"' || r == '\\' || r == '\'' {
			return false
		}
	}
	return true
}

// Include returns the lines that put the program of the tune in the output
// at its load address, skipping the header of the file. rel is the path of
// the file as seen from the source it goes into (see RelPath).
func (i *Info) Include(d Dialect, rel string) string {
	skip, size := i.Skip, i.Size
	var b strings.Builder
	switch d {
	case ACME:
		fmt.Fprintf(&b, "* = $%04X\n", i.Load)
		fmt.Fprintf(&b, "!binary %s,%d,$%X\n", quote(rel), size, skip)
	case Tass64:
		fmt.Fprintf(&b, "* = $%04X\n", i.Load)
		fmt.Fprintf(&b, ".binary %s,$%X,%d\n", quote(rel), skip, size)
	case KickAss:
		fmt.Fprintf(&b, "*=$%04X\n", i.Load)
		fmt.Fprintf(&b, ".import binary %s,$%X,%d\n", quote(rel), skip, size)
	case CA65, CC65:
		fmt.Fprintf(&b, "; Link the segment MUSIC at $%04X (linker configuration:\n", i.Load)
		fmt.Fprintf(&b, ";   MUSIC: load = MAIN, type = rw, start = $%04X;).\n", i.Load)
		b.WriteString(".segment \"MUSIC\"\n")
		fmt.Fprintf(&b, ".incbin %s,$%X,%d\n", quote(rel), skip, size)
	case Prog8:
		fmt.Fprintf(&b, "music $%04X {\n", i.Load)
		b.WriteString("    %option force_output\n")
		fmt.Fprintf(&b, "    %%asmbinary %s, $%X, %d\n", quote(rel), skip, size)
		b.WriteString("}\n")
	}
	return b.String()
}

// BinaryLine returns the line that puts a whole file in the output at the
// current address (rel as for Include), or "" for a dialect that cannot do it
// in a line of its own (C: the data is linked, not included).
func BinaryLine(d Dialect, rel string) string {
	switch d {
	case ACME:
		return "!binary " + quote(rel) + "\n"
	case Tass64:
		return ".binary " + quote(rel) + "\n"
	case KickAss:
		return ".import binary " + quote(rel) + "\n"
	case CA65:
		return ".incbin " + quote(rel) + "\n"
	case DASM:
		return "\tincbin " + quote(rel) + "\n"
	case Prog8:
		return "%asmbinary " + quote(rel) + "\n"
	}
	return ""
}

// PlayerOptions tune the code of Player.
type PlayerOptions struct {
	// Song is the song to start, 1-based; 0 means the tune's own start song.
	Song int
	// Line is the raster line of the interrupt; 0 means line 250 (below the
	// visible screen on both PAL and NTSC).
	Line int
}

// RasterLine returns the line to use.
func (o PlayerOptions) rasterLine() int {
	if o.Line <= 0 || o.Line > 255 {
		return 250
	}
	return o.Line
}

// Player returns the code that starts the tune and calls its play routine
// from a raster interrupt, once per frame. It does not include the tune:
// see Include. The label names are prefixed with "music_".
func (i *Info) Player(d Dialect, o PlayerOptions) string {
	song := o.Song
	if song < 1 || song > i.Songs {
		song = i.StartSong
	}
	switch d {
	case CC65:
		return i.playerC(song, o)
	case Prog8:
		return i.playerProg8(song, o)
	}
	out := i.playerAsm(d, song, o)
	if d == KickAss {
		out = slashComments(out)
	}
	return out
}

// slashComments turns the ";" comments of assembler text into "//" ones, for
// KickAssembler. The generated text has no ";" inside strings.
func slashComments(s string) string {
	lines := strings.Split(s, "\n")
	for n, l := range lines {
		if k := strings.IndexByte(l, ';'); k >= 0 {
			lines[n] = l[:k] + "//" + l[k+1:]
		}
	}
	return strings.Join(lines, "\n")
}

func (i *Info) header(comment string) string {
	var b strings.Builder
	title := strings.TrimSpace(i.Title)
	if title == "" {
		title = i.Name
	}
	author := strings.TrimSpace(i.Author)
	fmt.Fprintf(&b, "%s %s", comment, clean(title))
	if author != "" {
		fmt.Fprintf(&b, " by %s", clean(author))
	}
	b.WriteByte('\n')
	fmt.Fprintf(&b, "%s load $%04X-$%04X, init $%04X", comment, i.Load, i.End-1, i.Init)
	if i.Play != 0 {
		fmt.Fprintf(&b, ", play $%04X", i.Play)
	} else {
		b.WriteString(", no play routine (the tune sets up its own interrupt)")
	}
	fmt.Fprintf(&b, ", song %d of %d\n", i.StartSong, i.Songs)
	if i.CIA {
		fmt.Fprintf(&b, "%s This tune is timed by CIA 1, not by the frame: a play call per frame may be too fast or too slow.\n", comment)
	}
	if len(i.SIDs) > 1 {
		fmt.Fprintf(&b, "%s This tune uses %d SID chips, at", comment, len(i.SIDs))
		for _, a := range i.SIDs {
			fmt.Fprintf(&b, " $%04X", a)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// clean keeps a title or author usable in a comment: printable ASCII, one
// line, bounded.
func clean(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 0x20 && r < 0x7f:
			b.WriteRune(r)
		case r >= 0xa0 && r < 0x250:
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
		if b.Len() >= 64 {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

type asmStyle struct {
	comment  string
	constant func(name string, v uint16) string
	colon    bool
}

func styleOf(d Dialect) asmStyle {
	switch d {
	case KickAss:
		return asmStyle{";", func(n string, v uint16) string { return fmt.Sprintf(".label %s = $%04X", n, v) }, true}
	case CA65:
		return asmStyle{";", func(n string, v uint16) string { return fmt.Sprintf("%s = $%04X", n, v) }, true}
	case Tass64:
		return asmStyle{";", func(n string, v uint16) string { return fmt.Sprintf("%s = $%04X", n, v) }, false}
	}
	return asmStyle{";", func(n string, v uint16) string { return fmt.Sprintf("%s = $%04X", n, v) }, false}
}

func (i *Info) playerAsm(d Dialect, song int, o PlayerOptions) string {
	st := styleOf(d)
	label := func(n string) string {
		if st.colon {
			return n + ":"
		}
		return n
	}
	var b strings.Builder
	b.WriteString(i.header(st.comment))
	b.WriteString(st.constant("music_init", i.Init) + "\n")
	if i.Play != 0 {
		b.WriteString(st.constant("music_play", i.Play) + "\n")
	}
	b.WriteString("\n")
	b.WriteString("; Call once, with the KERNAL visible ($01 = $37 or $36). It starts the\n")
	b.WriteString("; tune and sets a raster interrupt that plays it once per frame.\n")
	b.WriteString(label("music_start") + "\n")
	b.WriteString("        sei\n")
	b.WriteString("        lda #$7f\n")
	b.WriteString("        sta $dc0d        ; CIA 1 interrupts off\n")
	b.WriteString("        sta $dd0d        ; CIA 2 interrupts off\n")
	b.WriteString("        lda $dc0d        ; acknowledge the pending ones\n")
	b.WriteString("        lda $dd0d\n")
	fmt.Fprintf(&b, "        lda #%d           ; the song number minus one\n", song-1)
	b.WriteString("        jsr music_init\n")
	b.WriteString("        lda #$01\n")
	b.WriteString("        sta $d01a        ; raster interrupt on\n")
	fmt.Fprintf(&b, "        lda #%d\n", o.rasterLine())
	b.WriteString("        sta $d012        ; the raster line (bit 8 is cleared below)\n")
	b.WriteString("        lda $d011\n")
	b.WriteString("        and #$7f\n")
	b.WriteString("        sta $d011\n")
	b.WriteString("        lda #<music_irq\n")
	b.WriteString("        sta $0314\n")
	b.WriteString("        lda #>music_irq\n")
	b.WriteString("        sta $0315\n")
	b.WriteString("        cli\n")
	b.WriteString("        rts\n\n")
	b.WriteString(label("music_irq") + "\n")
	b.WriteString("        lda #$01\n")
	b.WriteString("        sta $d019        ; acknowledge the raster interrupt\n")
	if i.Play != 0 {
		b.WriteString("        jsr music_play\n")
	}
	b.WriteString("        jmp $ea81        ; the KERNAL's way out of an interrupt (no keyboard scan)\n")
	return b.String()
}

func (i *Info) playerC(song int, o PlayerOptions) string {
	var b strings.Builder
	b.WriteString(i.header("//"))
	b.WriteString("#include <6502.h>\n#include <c64.h>\n\n")
	fmt.Fprintf(&b, "#define MUSIC_INIT 0x%04X\n", i.Init)
	if i.Play != 0 {
		fmt.Fprintf(&b, "#define MUSIC_PLAY 0x%04X\n", i.Play)
	}
	b.WriteString("\ntypedef void (__fastcall__ *music_init_fn)(unsigned char song);\n")
	b.WriteString("typedef void (*music_play_fn)(void);\n\n")
	b.WriteString("static unsigned char music_stack[64];\n\n")
	b.WriteString("static unsigned char music_irq(void)\n{\n")
	b.WriteString("    if (!(VIC.irr & 0x01)) {\n        return IRQ_NOT_HANDLED;\n    }\n")
	b.WriteString("    VIC.irr = 0x01;          /* acknowledge the raster interrupt */\n")
	if i.Play != 0 {
		b.WriteString("    ((music_play_fn)MUSIC_PLAY)();\n")
	}
	b.WriteString("    return IRQ_HANDLED;\n}\n\n")
	b.WriteString("/* Call once. */\nvoid music_start(void)\n{\n")
	b.WriteString("    SEI();\n")
	b.WriteString("    CIA1.icr = 0x7f;         /* CIA 1 interrupts off */\n")
	fmt.Fprintf(&b, "    ((music_init_fn)MUSIC_INIT)(%d); /* the song number minus one */\n", song-1)
	b.WriteString("    VIC.imr = 0x01;          /* raster interrupt on */\n")
	fmt.Fprintf(&b, "    VIC.rasterline = %d;\n", o.rasterLine())
	b.WriteString("    VIC.ctrl1 &= 0x7f;\n")
	b.WriteString("    set_irq(music_irq, music_stack, sizeof music_stack);\n")
	b.WriteString("    CLI();\n}\n")
	return b.String()
}

func (i *Info) playerProg8(song int, o PlayerOptions) string {
	var b strings.Builder
	b.WriteString(i.header(";"))
	b.WriteString("\nmain {\n")
	fmt.Fprintf(&b, "    extsub $%04X = music_init(ubyte song @A) clobbers(A, X, Y)\n", i.Init)
	if i.Play != 0 {
		fmt.Fprintf(&b, "    extsub $%04X = music_play() clobbers(A, X, Y)\n", i.Play)
	}
	b.WriteString("\n    sub music_start() {\n")
	fmt.Fprintf(&b, "        music_init(%d)    ; the song number minus one\n", song-1)
	fmt.Fprintf(&b, "        sys.set_rasterirq(&music_irq, %d)\n", o.rasterLine())
	b.WriteString("    }\n\n    sub music_irq() -> bool {\n")
	if i.Play != 0 {
		b.WriteString("        music_play()\n")
	}
	b.WriteString("        return false\n    }\n}\n")
	return b.String()
}
