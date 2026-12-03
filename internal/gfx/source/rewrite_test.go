package source

import (
	"bytes"
	"strings"
	"testing"
)

func rewrite(t *testing.T, text string, pos int, d Dialect, data []byte, o RewriteOptions) (string, Result) {
	t.Helper()
	b, err := Find(text, pos, d)
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	res, err := b.Segments[b.Caret].Rewrite(data, o)
	if err != nil {
		t.Fatalf("Rewrite: %v", err)
	}
	return mustApply(t, text, res.Edits), res
}

func seq(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i)
	}
	return b
}

func TestRewriteSameBytesIsNoEdit(t *testing.T) {
	texts := map[Dialect]string{
		ACME:    "font\n        !byte $01,$02, 3 ,%100,0x05,$06,$07,$08 ; c\n; between\n        !BYTE $09,$0a\n",
		Tass64:  "f .byte 1,2,3\n.byte 4,5,6\n",
		KickAss: "f:\n  .byte $01,$02 // x\n  .byte $03\n",
		DASM:    "f dc.b $01,$02\n dc.b 3,4\n",
		C:       "unsigned char f[] = {1, 2 ,3,\n 4, /* a */ 5}; /* t */\n",
		BASIC:   "10 data 1,2,3\n20 data 4, 5\n",
	}
	for d, text := range texts {
		pos := strings.Index(text, "1")
		b, err := Find(text, pos, d)
		if err != nil {
			t.Fatalf("%s: %v", d, err)
		}
		for _, s := range b.Segments {
			res, err := s.Rewrite(s.Values, RewriteOptions{})
			if err != nil || len(res.Edits) != 0 {
				t.Errorf("%s: edits %v err %v", d, res.Edits, err)
			}
		}
	}
}

func TestRewriteGrowAndShrinkAsm(t *testing.T) {
	text := "font:\n    .byte $00,$01,$02,$03 ; a\n    .byte $04,$05,$06,$07 ; b\n  ; keep\n    .byte $08\nend: rts\n"
	// grow: the short last line is filled, then lines of 4 are added with the same indent
	out, _ := rewrite(t, text, 8, CA65, seq(14), RewriteOptions{})
	grown := "font:\n    .byte $00,$01,$02,$03 ; a\n    .byte $04,$05,$06,$07 ; b\n  ; keep\n    .byte $08,$09,$0a,$0b\n    .byte $0c,$0d\nend: rts\n"
	if out != grown {
		t.Fatalf("grow:\n%s", out)
	}
	// shrink to 6: the third line and the comment line before it go
	out, _ = rewrite(t, text, 8, CA65, seq(6), RewriteOptions{})
	want := "font:\n    .byte $00,$01,$02,$03 ; a\n    .byte $04,$05 ; b\nend: rts\n"
	if out != want {
		t.Fatalf("shrink:\n%s", out)
	}
	// CRLF: new lines use CRLF
	crlf := strings.ReplaceAll(text, "\n", "\r\n")
	out, _ = rewrite(t, crlf, 8, CA65, seq(14), RewriteOptions{})
	if strings.ReplaceAll(strings.ReplaceAll(out, "\r\n", "\n"), "\r", "<CR>") != grown || strings.Contains(strings.ReplaceAll(out, "\r\n", ""), "\n") {
		t.Fatalf("crlf:\n%q", out)
	}
	// edits are sorted, do not overlap
	_, res := rewrite(t, text, 8, CA65, bytes.Repeat([]byte{0xff}, 9), RewriteOptions{})
	for i := 1; i < len(res.Edits); i++ {
		if res.Edits[i].Off < res.Edits[i-1].Off+res.Edits[i-1].Len {
			t.Fatal("overlapping edits")
		}
	}
}

func TestRewriteOnlyChangedLinesAreEdited(t *testing.T) {
	text := "    !byte 1,2,3,4\n    !byte 5,6,7,8\n    !byte 9,10,11,12\n"
	data := seq(12)
	for i := range data {
		data[i]++
	}
	data[5] = 99
	b, _ := Find(text, 6, ACME)
	res, err := b.Segments[0].Rewrite(data, RewriteOptions{})
	if err != nil || len(res.Edits) != 1 {
		t.Fatalf("edits %v err %v", res.Edits, err)
	}
	if e := res.Edits[0]; e.Text != "99" || text[e.Off:e.Off+e.Len] != "6" {
		t.Fatalf("edit %+v", e)
	}
}

func TestRewriteGrowC(t *testing.T) {
	text := "static unsigned char sprite[4] = {\n    0x01, 0x02,\n    0x03, 0x04 // end\n};\n"
	out, _ := rewrite(t, text, 40, C, seq(7), RewriteOptions{})
	want := "static unsigned char sprite[7] = {\n    0x00, 0x01,\n    0x02, 0x03, // end\n    0x04, 0x05,\n    0x06\n};\n"
	// the declared size follows, the commented last line gets its comma and
	// the new last line has none, as the old one had none
	if out != want {
		t.Fatalf("out:\n%s", out)
	}
	b, err := Find(out, 40, C)
	if err != nil || !bytes.Equal(b.Segments[0].Values, seq(7)) {
		t.Fatalf("read back: %v", err)
	}
	if b.Segments[0].Declared != 7 {
		t.Fatal("declared size not updated")
	}
	// shrink back
	out2, _ := rewrite(t, out, 40, C, seq(3), RewriteOptions{})
	b, err = Find(out2, 40, C)
	if err != nil || !bytes.Equal(b.Segments[0].Values, seq(3)) || b.Segments[0].Declared != 3 {
		t.Fatalf("shrink: %v\n%s", err, out2)
	}
	if !strings.HasSuffix(out2, "};\n") {
		t.Fatal("braces")
	}
}

func TestRewriteCInlineGrows(t *testing.T) {
	text := "unsigned char a[] = {1, 2, 3};\n"
	out, _ := rewrite(t, text, 25, C, seq(20), RewriteOptions{})
	b, err := Find(out, 25, C)
	if err != nil || !bytes.Equal(b.Segments[0].Values, seq(20)) {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.HasSuffix(out, "\n};\n") {
		t.Fatalf("closing brace:\n%s", out)
	}
}

func TestRewriteCMultilineCommentIsFragile(t *testing.T) {
	text := "unsigned char a[] = {\n 1, 2, /* a\n b */ 3,\n};\n"
	b, err := Find(text, 25, C)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Segments[0].Rewrite(seq(5), RewriteOptions{}); err == nil {
		t.Fatal("size change must be refused")
	}
	res, err := b.Segments[0].Rewrite([]byte{9, 8, 7}, RewriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if got := mustApply(t, text, res.Edits); got != "unsigned char a[] = {\n 9, 8, /* a\n b */ 7,\n};\n" {
		t.Fatalf("%q", got)
	}
}

func TestRewriteValidation(t *testing.T) {
	b, _ := Find("    !byte 1,2\n", 6, ACME)
	s := &b.Segments[0]
	if _, err := s.Rewrite(nil, RewriteOptions{}); err == nil {
		t.Error("empty data")
	}
	if _, err := s.Rewrite(make([]byte, MaxValues+1), RewriteOptions{}); err == nil {
		t.Error("too much data")
	}
	if _, err := s.Rewrite([]byte{1}, RewriteOptions{EOL: "\r"}); err == nil {
		t.Error("bad EOL")
	}
	if _, err := Find("x", 5, ACME); err == nil {
		t.Error("caret out of range")
	}
	if _, err := FindRange("x", 1, 0, ACME); err == nil {
		t.Error("reversed range")
	}
	if _, err := Apply("abc", []Edit{{Off: 2, Len: 5}}); err == nil {
		t.Error("edit out of range")
	}
	if _, err := Apply("abc", []Edit{{Off: 2, Len: 1}, {Off: 1, Len: 1}}); err == nil {
		t.Error("edits out of order")
	}
}

func TestFindRangeOverlapping(t *testing.T) {
	text := "a:\n .byte 1\nb:\n .byte 2\nc:\n .byte 3\n"
	b, err := FindRange(text, strings.Index(text, "1"), strings.Index(text, "3"), ACME)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Segments) != 3 {
		t.Fatalf("segments %d", len(b.Segments))
	}
	if got := b.Overlapping(strings.Index(text, "1"), strings.Index(text, "2")); len(got) != 2 {
		t.Fatalf("overlapping %v", got)
	}
	if b.Segments[1].Label != "b" {
		t.Fatalf("label %q", b.Segments[1].Label)
	}
}

func TestLayoutDescription(t *testing.T) {
	text := "font\t.BYTE $0A, $0b ; one\n\t.byte $0c\r\n"
	b, err := Find(text, 12, Tass64)
	if err != nil {
		t.Fatal(err)
	}
	l := b.Segments[0].Layout
	if l.Directive != ".BYTE" || l.Sep != ", " || l.Style != (Style{Radix: "$", Width: 2}) {
		t.Fatalf("layout %+v", l)
	}
	if len(l.Lines) != 2 || l.Lines[0].Label != "font" || l.Lines[0].Count != 2 || l.Lines[0].Comment != " ; one" || l.Lines[1].Directive != ".byte" {
		t.Fatalf("lines %+v", l.Lines)
	}
	if l.CommentMark != ";" || l.EOL != "\n" {
		t.Fatalf("mark %q eol %q", l.CommentMark, l.EOL)
	}
}

func TestDASM(t *testing.T) {
	text := "Sprite\n\tdc.b $ff,$00,$ff\n\tDC.B 1,2,3\n\tsubroutine\n"
	out, _ := rewrite(t, text, 12, DASM, seq(8), RewriteOptions{})
	// the changed numbers take the block's format; each line keeps its own
	// directive spelling, also the last line, which is filled up
	want := "Sprite\n\tdc.b $00,$01,$02\n\tDC.B $03,$04,$05\n\tDC.B $06,$07\n\tsubroutine\n"
	if out != want {
		t.Fatalf("got:\n%s", out)
	}
	b, err := Find(out, 12, DASM)
	if err != nil || !bytes.Equal(b.Segments[0].Values, seq(8)) {
		t.Fatalf("read back %v\n%s", err, out)
	}
	if !strings.Contains(out, "\tdc.b ") || !strings.Contains(out, "\tDC.B ") {
		t.Fatalf("directive spelling lost:\n%s", out)
	}
}

func TestBasicData(t *testing.T) {
	text := "10 print \"x\"\n100 data 1,2,3,4\n110 data 5,6,7,8\n200 end\n"
	// same size: untouched lines stay, changed ones edit in place
	out, res := rewrite(t, text, 20, BASIC, []byte{1, 2, 3, 4, 5, 6, 7, 9}, RewriteOptions{})
	if out != strings.Replace(text, "7,8", "7,9", 1) || len(res.Edits) != 1 {
		t.Fatalf("in place:\n%s", out)
	}
	// grow: lines 120, 130 continue the step
	out, res = rewrite(t, text, 20, BASIC, seq(10), RewriteOptions{})
	want := "10 print \"x\"\n100 data 0,1,2,3\n110 data 4,5,6,7\n120 data 8,9\n200 end\n"
	if out != want || len(res.Warnings) != 0 {
		t.Fatalf("grow:\n%s %v", out, res.Warnings)
	}
	// a number that would collide with the next line warns
	out, res = rewrite(t, text, 20, BASIC, seq(100), RewriteOptions{Step: 50})
	if len(res.Warnings) == 0 || !strings.Contains(res.Warnings[0], "collides") {
		t.Fatalf("warnings %v", res.Warnings)
	}
	_ = out
	// shrink
	out, _ = rewrite(t, text, 20, BASIC, seq(3), RewriteOptions{})
	if out != "10 print \"x\"\n100 data 0,1,2\n200 end\n" {
		t.Fatalf("shrink:\n%s", out)
	}
}

func TestBasicLineLimit(t *testing.T) {
	text := "10 data 1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25\n20 data 1\n"
	// every value becomes 255: the line would be 8 + 25*4 - 1 = 107 characters, so it is split
	data := bytes.Repeat([]byte{255}, 26)
	out, res := rewrite(t, text, 5, BASIC, data, RewriteOptions{})
	for _, ln := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if len(ln) > 80 {
			t.Fatalf("line of %d characters: %q", len(ln), ln)
		}
	}
	b, err := Find(out, 5, BASIC)
	if err != nil || !bytes.Equal(b.Segments[0].Values, data) {
		t.Fatalf("read back %v\n%s", err, out)
	}
	_ = res
	// a no-limit rewrite keeps the layout
	out2, _ := rewrite(t, text, 5, BASIC, data, RewriteOptions{LineLimit: -1})
	if strings.Count(out2, "\n") != 2 {
		t.Fatalf("no limit:\n%s", out2)
	}
}

func TestBasicUnnumbered(t *testing.T) {
	text := "data 1,2,3\ndata 4,5,6\n"
	out, _ := rewrite(t, text, 2, BASIC, seq(9), RewriteOptions{})
	if out != "data 0,1,2\ndata 3,4,5\ndata 6,7,8\n" {
		t.Fatalf("%q", out)
	}
}

func TestBasicRejects(t *testing.T) {
	for _, text := range []string{"10 data 1,2,x\n", "10 data 256\n", "10 data \"a\"\n", "10 data 1:rem\n", "10 print 1\n", "10 datax 1\n"} {
		if _, err := Find(text, 4, BASIC); err == nil {
			t.Errorf("%q must not be data", text)
		}
	}
	for _, text := range []string{"10 DATA 1,2\n", "10 Data 1 , 2\n", "10data1,2\n"} {
		if _, err := Find(text, 4, BASIC); err != nil {
			t.Errorf("%q: %v", text, err)
		}
	}
}

func TestDialectFor(t *testing.T) {
	for _, c := range []struct {
		path, text string
		want       Dialect
	}{
		{"a.bas", "", BASIC}, {`dir\a.SBAS`, "", BASIC}, {"a.c", "", C}, {"a.h", "", C},
		{"a.asm", "!to \"a.prg\"\n", ACME}, {"a.s", "", CA65}, {"a.asm", ".cpu \"6502\"\n", Tass64},
		{"a.asm", "  lda #1\n", ACME},
	} {
		if got := DialectFor(c.path, c.text); got != c.want {
			t.Errorf("DialectFor(%q) = %s, want %s", c.path, got, c.want)
		}
	}
}

func TestNewBlocks(t *testing.T) {
	for _, d := range []Dialect{ACME, Tass64, KickAss, CA65, DASM, C} {
		sprite, err := NewSprite(d, seq(128), "spr", "")
		if err != nil {
			t.Fatal(err)
		}
		b, err := Find(sprite, strings.Index(sprite, "sprite 1"), d)
		if err != nil || !bytes.Equal(b.Segments[b.Caret].Values, seq(128)) {
			t.Errorf("%s sprite: %v\n%s", d, err, sprite)
		}
		bmp, err := NewBitmap(d, seq(64), "bmp", "\r\n")
		if err != nil || strings.Contains(strings.ReplaceAll(bmp, "\r\n", ""), "\n") {
			t.Errorf("%s bitmap: %v", d, err)
		}
		if _, err := Find(bmp, len(bmp)-5, d); err != nil {
			t.Errorf("%s bitmap read back: %v", d, err)
		}
	}
	bas, err := NewData(NewOptions{Dialect: BASIC, Data: bytes.Repeat([]byte{255}, 100)})
	if err != nil {
		t.Fatal(err)
	}
	for _, ln := range strings.Split(strings.TrimRight(bas, "\n"), "\n") {
		if len(ln) > 80 {
			t.Fatalf("BASIC line too long: %q", ln)
		}
	}
	if b, err := Find(bas, 3, BASIC); err != nil || len(b.Segments[0].Values) != 100 {
		t.Fatalf("BASIC block: %v", err)
	}
	if _, err := NewSprite(ACME, seq(10), "s", ""); err == nil {
		t.Error("sprite of 10 bytes")
	}
	if _, err := NewData(NewOptions{Dialect: ACME, Name: "1bad", Data: seq(1)}); err == nil {
		t.Error("bad name")
	}
}
