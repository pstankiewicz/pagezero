package source

// Test cases ported from the C64 Studio plugin for Untitled 3000
// (tests/c64_asm/test_gfx.py), which is licensed under the MIT License,
// Copyright (c) 2026 Marcin Staniszczak and contributors. See
// THIRD_PARTY_NOTICES.md. The expectations are the plugin's, except where a
// test says that PageZero writes values in place (separators and comments
// that are not part of a changed value stay as they were) and keeps a C
// array's missing trailing comma.

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

var asmDialects = []Dialect{ACME, Tass64, KickAss, CA65}

func testSet() []byte {
	b := make([]byte, CharsetBytes)
	for i := range b {
		b[i] = byte(i*7 + 3)
	}
	return b
}

func testScreen() Screen {
	s := Screen{Chars: make([]byte, Cells), Colors: make([]byte, Cells), Border: 2, Background: 0}
	for i := 0; i < Cells; i++ {
		s.Chars[i], s.Colors[i] = byte(i), byte(i%16)
	}
	return s
}

func screensEqual(a, b Screen) bool {
	return bytes.Equal(a.Chars, b.Chars) && bytes.Equal(a.Colors, b.Colors) &&
		a.Border == b.Border && a.Background == b.Background
}

func find(t *testing.T, text string, pos int, d Dialect) (*Block, error) {
	t.Helper()
	return Find(text, pos, d)
}

func charsetAt(t *testing.T, text string, pos int, d Dialect) *Found {
	t.Helper()
	b, err := Find(text, pos, d)
	if err != nil {
		return nil
	}
	f, ok := PickCharset(b)
	if !ok {
		return nil
	}
	return f
}

func screenAt(t *testing.T, text string, pos int, d Dialect) *Found {
	t.Helper()
	b, err := Find(text, pos, d)
	if err != nil {
		return nil
	}
	f, ok := PickScreen(b)
	if !ok {
		return nil
	}
	return f
}

func mustApply(t *testing.T, text string, edits []Edit) string {
	t.Helper()
	out, err := Apply(text, edits)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func wrap(d Dialect, block string) string {
	if d == C {
		return "#include <c64.h>\n\nint x;\n" + block + "\nint main(void)\n{\n    return 0;\n}\n"
	}
	return "        lda #1\n        rts\n\n" + block + "\n        nop\n"
}

func hexOf(v int, d Dialect) string {
	if d == C {
		return fmt.Sprintf("0x%02x", v)
	}
	return fmt.Sprintf("$%02x", v)
}

func mustStrFn(t *testing.T) func(string, error) string {
	return func(v string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func filled(n int, v byte) []byte { return bytes.Repeat([]byte{v}, n) }

func TestCharsetRoundTrip(t *testing.T) {
	for _, d := range append(append([]Dialect{}, asmDialects...), C) {
		for _, eol := range []string{"\n", "\r\n"} {
			t.Run(fmt.Sprintf("%s/%q", d, eol), func(t *testing.T) {
				set := testSet()
				text := strings.ReplaceAll(wrap(d, mustStrFn(t)(NewCharset(d, set, "charset", ""))), "\n", eol)
				var found *Found
				for _, probe := range []int{strings.Index(text, "charset") + 1, strings.Index(text, hexOf(0x80, d)), len(text) / 2} {
					found = charsetAt(t, text, probe, d)
					if found == nil || !bytes.Equal(found.Values(), set) {
						t.Fatalf("probe %d: no charset", probe)
					}
				}
				nw := filled(CharsetBytes, 0x55)
				edits, count, err := CharsetEdits(found, nw, eol)
				if err != nil || count != 256 {
					t.Fatalf("count %d err %v", count, err)
				}
				out := mustApply(t, text, edits)
				again := charsetAt(t, out, edits[0].Off+2, d)
				if again == nil || !bytes.Equal(again.Values(), nw) {
					t.Fatal("rewritten block does not read back")
				}
				if !strings.HasPrefix(out, text[:found.Start()]) || !strings.HasSuffix(out, text[found.End():]) {
					t.Fatal("the text around the block changed")
				}
				if eol == "\r\n" && strings.Contains(strings.ReplaceAll(out, "\r\n", ""), "\n") {
					t.Fatal("a bare LF in a CRLF file")
				}
				after := strings.Index(text, "nop")
				if d == C {
					after = strings.Index(text, "main")
				}
				if charsetAt(t, text, after, d) != nil {
					t.Fatal("the code after the block was read as data")
				}
			})
		}
	}
}

func TestScreenRoundTrip(t *testing.T) {
	for _, d := range append(append([]Dialect{}, asmDialects...), C) {
		t.Run(string(d), func(t *testing.T) {
			sc := testScreen()
			text := wrap(d, mustStrFn(t)(NewScreen(d, sc, "screen", "")))
			colorsAt := strings.Index(text, "screen_colors") + 3
			key := "screen"
			if d == C {
				key = "screen["
			}
			first := strings.Index(text, key)
			var found *Found
			for _, probe := range []int{first + 2, colorsAt, strings.Index(text, "border, background") - 3} {
				found = screenAt(t, text, probe, d)
				if found == nil || len(found.Segments) != 2 {
					t.Fatalf("probe %d: no two-segment screen", probe)
				}
				if !screensEqual(ScreenOf(found.Values()), sc) {
					t.Fatal("wrong screen read")
				}
			}
			blank := BlankScreen()
			edits, note, err := ScreenEdits(found, blank, "")
			if err != nil {
				t.Fatal(err)
			}
			out := mustApply(t, text, edits)
			if note != "" || !strings.Contains(out, "screen_colors") {
				t.Fatalf("note %q", note)
			}
			again := screenAt(t, out, first+2, d)
			if again == nil || !screensEqual(ScreenOf(again.Values()), blank) {
				t.Fatal("rewritten screen does not read back")
			}
		})
	}
}

func TestHandWrittenACMEBlockWithLabelsAndComments(t *testing.T) {
	var rows []string
	for i := 0; i < 4; i++ {
		rows = append(rows, fmt.Sprintf("        !byte %%00111100,$66,102,0x6e, $60 ,$62,$3c,0  ; char %d", i))
	}
	head := "*= $2000\nfont    !byte 1,2,3,4,5,6,7,8 ; first\n; a comment\n\n"
	text := head + strings.Join(rows, "\n") + "\nafter\n        rts\n"
	found := charsetAt(t, text, strings.Index(text, "char 2"), ACME)
	if found == nil || len(found.Values()) != 40 {
		t.Fatal("block not found")
	}
	v := found.Values()
	if !bytes.Equal(v[:8], []byte{1, 2, 3, 4, 5, 6, 7, 8}) || !bytes.Equal(v[8:16], []byte{0x3c, 0x66, 102, 0x6e, 0x60, 0x62, 0x3c, 0}) {
		t.Fatalf("values %v", v[:16])
	}
	edits, count, err := CharsetEdits(found, filled(2048, 0xFF), "")
	if err != nil {
		t.Fatal(err)
	}
	out := mustApply(t, text, edits)
	if count != 5 {
		t.Fatal(count)
	}
	// The label, the comments and the comment lines stay; the numbers take
	// the format of the first value. The plugin rebuilt each line with
	// uniform separators; PageZero changes only the numbers, so the odd
	// spacing of the hand-written lines stays.
	want := "*= $2000\nfont    !byte 255,255,255,255,255,255,255,255 ; first\n; a comment\n\n"
	for i := 0; i < 4; i++ {
		want += fmt.Sprintf("        !byte 255,255,255,255, 255 ,255,255,255  ; char %d\n", i)
	}
	want = strings.TrimSuffix(want, "\n") + "\nafter\n        rts\n"
	if out != want {
		t.Fatalf("got\n%s\nwant\n%s", out, want)
	}
	// the caret on the label line: the data below
	if charsetAt(t, text, strings.Index(text, "font")+1, ACME) == nil {
		t.Fatal("caret on the label line")
	}
}

func TestRunsEndAtCodeAndAtOtherValues(t *testing.T) {
	text := "loop    lda #1\n        !byte 1,2,3,4,5,6,7,8\n        !byte <loop, >loop\n"
	found := charsetAt(t, text, strings.Index(text, "!byte 1"), ACME)
	if found == nil || !bytes.Equal(found.Values(), []byte{1, 2, 3, 4, 5, 6, 7, 8}) {
		t.Fatal("run")
	}
	if charsetAt(t, text, 2, ACME) != nil {
		t.Fatal("on an instruction")
	}
	if charsetAt(t, "        !byte 1,2,3\n", 3, ACME) != nil {
		t.Fatal("not a multiple of 8")
	}
	if charsetAt(t, "        !byte 300,2,3,4,5,6,7,8\n", 3, ACME) != nil {
		t.Fatal("not a byte")
	}
	// an indented word is an instruction, not a label
	two := "        !byte 1,2,3,4,5,6,7,8\n        rts\n        !byte 1,2,3,4,5,6,7,8\n"
	found = charsetAt(t, two, 3, ACME)
	if found == nil || len(found.Values()) != 8 {
		t.Fatal("two runs")
	}
}

func TestCA65BytAndKickAssemblerComments(t *testing.T) {
	text := "font:\n    .byt $01,$02,$03,$04,$05,$06,$07,$08 ; one\n"
	found := charsetAt(t, text, len(text)-3, CA65)
	if found == nil || !bytes.Equal(found.Values(), []byte{1, 2, 3, 4, 5, 6, 7, 8}) {
		t.Fatal("ca65")
	}
	edits, _, err := CharsetEdits(found, make([]byte, 2048), "")
	if err != nil {
		t.Fatal(err)
	}
	if got := mustApply(t, text, edits); got != "font:\n    .byt $00,$00,$00,$00,$00,$00,$00,$00 ; one\n" {
		t.Fatalf("got %q", got)
	}
	kick := "font:\n    .byte $01,$02,$03,$04,$05,$06,$07,$08 // one\n"
	found = charsetAt(t, kick, len(kick)-3, KickAss)
	if found == nil {
		t.Fatal("kickass")
	}
	edits, _, _ = CharsetEdits(found, make([]byte, 2048), "")
	if got := mustApply(t, kick, edits); got != "font:\n    .byte $00,$00,$00,$00,$00,$00,$00,$00 // one\n" {
		t.Fatalf("got %q", got)
	}
}

func TestAnUnmarkedDottedFileKeepsItsDirective(t *testing.T) {
	text := "font\n        .byte $3c,$66,$6e,$6e,$60,$62,$3c,$00\n        .byte 1,2,3,4,5,6,7,8\n"
	if GuessDialect(text) != CA65 {
		t.Fatal("dotted file")
	}
	for in, want := range map[string]Dialect{
		"x\n  .byte 1 // a\n": KickAss,
		"x\n  !by 1 ; a\n":    ACME,
		"  lda #1\n":          ACME,
		"x\n  dc.b 1\n":       DASM,
	} {
		if got := GuessDialect(in); got != want {
			t.Errorf("GuessDialect(%q) = %s, want %s", in, got, want)
		}
	}
	for _, d := range []Dialect{ACME, GuessDialect(text)} {
		found := charsetAt(t, text, strings.Index(text, "$66"), d)
		if found == nil {
			t.Fatal("no block")
		}
		edits, _, err := CharsetEdits(found, filled(2048, 0xAA), "")
		if err != nil {
			t.Fatal(err)
		}
		out := mustApply(t, text, edits)
		if strings.Contains(out, "!byte") || strings.Count(out, ".byte $aa,$aa") != 2 {
			t.Fatalf("%s: %q", d, out)
		}
	}
	nw := mustStrFn(t)(NewCharset(GuessDialect(text), make([]byte, 2048), "set", ""))
	lines := strings.Split(nw, "\n")
	if lines[1] != "set:" || lines[2] != "        .byte $00,$00,$00,$00,$00,$00,$00,$00  ; $00" {
		t.Fatalf("new block %q", lines[1:3])
	}
}

func TestTheNumberFormatIsKept(t *testing.T) {
	for _, c := range [][2]string{
		{"!byte %00111100,%01100110", "!byte %10101010,%10101010"},
		{"!BYTE $3C,$66", "!BYTE $AA,$AA"},
		{"!8 60, 102", "!8 170, 170"},
		{"!by\t$03,$0f", "!by\t$aa,$aa"},
	} {
		var in, want []string
		for i := 0; i < 4; i++ {
			in = append(in, "        "+c[0])
			want = append(want, "        "+c[1])
		}
		rows := strings.Join(in, "\n")
		found := charsetAt(t, rows, 10, ACME)
		if found == nil {
			t.Fatal(c[0])
		}
		edits, _, err := CharsetEdits(found, filled(2048, 0xAA), "")
		if err != nil {
			t.Fatal(err)
		}
		if got := mustApply(t, rows, edits); got != strings.Join(want, "\n") {
			t.Errorf("%s: got %q", c[0], got)
		}
	}
}

func TestTheValuesALineAreKept(t *testing.T) {
	var lines []string
	for i := 0; i < 4; i++ {
		lines = append(lines, "    .byte "+strings.TrimSuffix(strings.Repeat("$00,", 16), ","))
	}
	text := strings.Join(lines, "\n") + "\n"
	found := charsetAt(t, text, 5, Tass64)
	if found == nil || len(found.Values()) != 64 {
		t.Fatal("block")
	}
	edits, _, _ := CharsetEdits(found, filled(2048, 1), "")
	want := strings.ReplaceAll(text, "$00", "$01")
	if got := mustApply(t, text, edits); got != want {
		t.Fatalf("got %q", got)
	}
	// C: decimal, 4 a line, the trailing comments stay
	c := "unsigned char f[] = {\n  1, 2, 3, 4, // a\n  // between\n  5, 6, 7, 8 /* b */\n};\n"
	found = charsetAt(t, c, strings.Index(c, "2,"), C)
	if found == nil {
		t.Fatal("c block")
	}
	edits, _, _ = CharsetEdits(found, filled(2048, 9), "")
	// PageZero keeps the missing comma after the last value; the plugin added one
	want = "unsigned char f[] = {\n  9, 9, 9, 9, // a\n  // between\n  9, 9, 9, 9 /* b */\n};\n"
	if got := mustApply(t, c, edits); got != want {
		t.Fatalf("got %q", got)
	}
}

func TestOneSegmentScreens(t *testing.T) {
	row := "    .byte " + strings.TrimSuffix(strings.Repeat("$20,", 40), ",")
	text := "scr:\n" + strings.TrimSuffix(strings.Repeat(row+"\n", 50), "\n") + "\n"
	found := screenAt(t, text, 10, Tass64)
	if found == nil || len(found.Values()) != 2000 {
		t.Fatal("2000 values")
	}
	s := ScreenOf(found.Values())
	if !bytes.Equal(s.Chars, filled(1000, 32)) || !bytes.Equal(s.Colors, filled(1000, 0)) || s.Border != DefaultBorder {
		t.Fatal("screen of 2000")
	}
	sc := testScreen()
	edits, _, err := ScreenEdits(found, sc, "")
	if err != nil {
		t.Fatal(err)
	}
	out := mustApply(t, text, edits)
	again := screenAt(t, out, 10, Tass64)
	if again == nil || len(again.Values()) != 2000 { // as it was: no border bytes
		t.Fatal("2000 again")
	}
	if !bytes.Equal(ScreenOf(again.Values()).Colors, sc.Colors) {
		t.Fatal("colours")
	}
	// 1000 screen codes only: the colours are added
	only := strings.TrimSuffix(strings.Repeat(row+"\n", 25), "\n")
	found = screenAt(t, only, 5, Tass64)
	if found == nil || !bytes.Equal(ScreenOf(found.Values()).Colors, filled(1000, 14)) {
		t.Fatal("1000 only")
	}
	edits, _, err = ScreenEdits(found, sc, "")
	if err != nil {
		t.Fatal(err)
	}
	grown := mustApply(t, only, edits)
	g := screenAt(t, grown, 5, Tass64)
	if g == nil || len(g.Values()) != 2002 {
		t.Fatal("grown to 2002")
	}
	if strings.Count(grown, "; colours") != 1 || !strings.HasSuffix(grown, "$02,$00  ; border, background") {
		t.Fatalf("grown tail %q", grown[len(grown)-80:])
	}
	// written again: the block keeps its lines, comment lines are not repeated
	edits, _, err = ScreenEdits(g, sc, "")
	if err != nil || len(edits) != 0 {
		t.Fatalf("second write: %v %v", edits, err)
	}
}

func TestScreenCommentsStay(t *testing.T) {
	var rows []string
	for r := 0; r < 25; r++ {
		rows = append(rows, fmt.Sprintf("    .byte %s  ; row %d", strings.TrimSuffix(strings.Repeat("$20,", 40), ","), r))
	}
	rows = append(rows[:10], append([]string{"; the middle"}, rows[10:]...)...)
	var cols []string
	for r := 0; r < 25; r++ {
		cols = append(cols, "    .byte "+strings.TrimSuffix(strings.Repeat("$0e,", 40), ","))
	}
	text := "scr:\n" + strings.Join(rows, "\n") + "\ncol:\n" + strings.Join(cols, "\n") + "\n"
	found := screenAt(t, text, 10, Tass64)
	if found == nil || len(found.Segments) != 2 {
		t.Fatal("two segments")
	}
	sc := testScreen()
	edits, _, err := ScreenEdits(found, sc, "")
	if err != nil {
		t.Fatal(err)
	}
	out := mustApply(t, text, edits)
	if !strings.Contains(out, "; row 0\n") || !strings.Contains(out, "; row 24\n") || !strings.Contains(out, "\n; the middle\n") {
		t.Fatal("comments lost")
	}
	if strings.Count(out, "; row") != 25 || !strings.Contains(out, "\ncol:\n") {
		t.Fatal("rows or label lost")
	}
	if !strings.HasSuffix(strings.TrimRight(out, "\n"), "$02,$00  ; border, background") {
		t.Fatal("tail note")
	}
	again := screenAt(t, out, 10, Tass64)
	if again == nil || !screensEqual(ScreenOf(again.Values()), sc) {
		t.Fatal("read back")
	}
}

func TestCArrays(t *testing.T) {
	text := "/* font */\nconst unsigned char font[16] = {\n" +
		"  0x3c, 0x66, 0156, 0b1, 60u, 0, 0, 0, // a\n" +
		"  /* b */ 1, 2, 3, 4, 5, 6, 7, 8,\n};\nint x = 3;\n"
	found := charsetAt(t, text, strings.Index(text, "0x66"), C)
	if found == nil || !bytes.Equal(found.Values()[:5], []byte{0x3c, 0x66, 0o156, 1, 60}) {
		t.Fatal("values")
	}
	if found.Segments[0].Declared != 16 {
		t.Fatal("declared")
	}
	edits, count, err := CharsetEdits(found, filled(2048, 9), "")
	if err != nil {
		t.Fatal(err)
	}
	out := mustApply(t, text, edits)
	if count != 2 || !strings.HasSuffix(out, "};\nint x = 3;\n") || !strings.Contains(out, "0x09, 0x09") {
		t.Fatalf("out %q", out)
	}
	if !strings.Contains(out, "/* b */ 0x09") || !strings.Contains(out, "0x09, // a") {
		t.Fatalf("comments lost: %q", out)
	}
	if charsetAt(t, text, strings.Index(text, "font[")+1, C) == nil {
		t.Fatal("on the declaration")
	}
	if charsetAt(t, text, strings.Index(text, "x = 3"), C) != nil {
		t.Fatal("after the array")
	}
	if charsetAt(t, `char s[] = {"ab"};`, 13, C) != nil {
		t.Fatal("a string is not data")
	}
	if charsetAt(t, "int f(void) { return 1, 2; }", 15, C) != nil {
		t.Fatal("not an array")
	}
	// a screen of 1000 only (declared): the colours are not written, and said so
	one := "unsigned char s[1000] = {" + strings.TrimSuffix(strings.Repeat("32, ", 1000), ", ") + "};\n"
	sf := screenAt(t, one, 30, C)
	if sf == nil {
		t.Fatal("screen of 1000")
	}
	edits, note, err := ScreenEdits(sf, testScreen(), "")
	if err != nil || !strings.Contains(note, "colours not written") {
		t.Fatalf("note %q err %v", note, err)
	}
	if again := screenAt(t, mustApply(t, one, edits), 30, C); again == nil || len(again.Values()) != 1000 {
		t.Fatal("read back")
	}
}

func TestCNeighbouringArrays(t *testing.T) {
	a := strings.TrimSuffix(strings.Repeat("32, ", 1000), ", ")
	b := strings.TrimSuffix(strings.Repeat("1, ", 1002), ", ")
	text := fmt.Sprintf("unsigned char s[] = {%s};\n/* colours */\nunsigned char c[] = {%s};\n", a, b)
	second := strings.Index(text, "colours */\nunsigned char c[] = {") + len("colours */\nunsigned char c[] = {") + 2
	for _, probe := range []int{30, second} {
		f := screenAt(t, text, probe, C)
		if f == nil || len(f.Segments) != 2 {
			t.Fatalf("probe %d", probe)
		}
	}
	v := screenAt(t, text, 30, C).Values()
	if !bytes.Equal(v[len(v)-2:], []byte{1, 1}) {
		t.Fatal("tail values")
	}
}

func TestUniqueNamesAndDialectWords(t *testing.T) {
	if UniqueName("charset\n", "charset") != "charset2" || UniqueName("charsets\n", "charset") != "charset" {
		t.Fatal("unique names")
	}
	if UniqueName("x.charset @charset\n", "charset") != "charset" {
		t.Fatal("dotted and @ names are other words")
	}
	if Directive(ACME) != "!byte" || Directive(CA65) != ".byte" || Directive(DASM) != "dc.b" {
		t.Fatal("directives")
	}
	lines := strings.Split(mustStrFn(t)(NewScreen(CA65, testScreen(), "title", "")), "\n")
	if lines[1] != "title:" {
		t.Fatal(lines[1])
	}
	lines = strings.Split(mustStrFn(t)(NewScreen(ACME, testScreen(), "title", "")), "\n")
	if lines[1] != "title" {
		t.Fatal(lines[1])
	}
}

func TestNumbers(t *testing.T) {
	type res struct {
		v  int
		ok bool
	}
	for tok, want := range map[string]res{
		"$ff": {255, true}, "%101": {5, true}, "0x10": {16, true}, "12": {12, true},
		"$100": {0, false}, "x": {0, false}, "": {0, false}, "$": {0, false},
	} {
		if v, ok := ParseNumber(tok, false); ok != want.ok || v != want.v {
			t.Errorf("ParseNumber(%q) = %d, %v", tok, v, ok)
		}
	}
	for tok, want := range map[string]res{
		"017": {15, true}, "255u": {255, true}, "%1": {0, false}, "08": {0, false},
		"'A'": {65, true}, `'\n'`: {10, true}, `'\x41'`: {65, true}, `'\0'`: {0, true}, "'ab'": {0, false}, "$ff": {0, false},
	} {
		if v, ok := ParseNumber(tok, true); ok != want.ok || v != want.v {
			t.Errorf("ParseNumber(%q, c) = %d, %v", tok, v, ok)
		}
	}
	if (Style{Radix: "%", Width: 8}).Format(5) != "%00000101" || (Style{Radix: "0X", Upper: true, Width: 3}).Format(171) != "0X0AB" {
		t.Fatal("Format")
	}
}
