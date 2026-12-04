package view

import (
	"reflect"
	"strings"
	"testing"
	"unsafe"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/syntax"
)

func run(col, w, kind int) uint32 { return uint32(col)<<16 | uint32(w)<<8 | uint32(kind) }

func TestMinimapRuns(t *testing.T) {
	line := []byte("\tlda #$01 ; go")
	toks := []syntax.Token{
		{Start: 1, End: 4, Kind: syntax.Opcode},
		{Start: 5, End: 6, Kind: syntax.Operator},
		{Start: 6, End: 9, Kind: syntax.Number},
		{Start: 10, End: 14, Kind: syntax.Comment},
	}
	// The tab spans columns 0-7; "lda" is at 8-10, then a blank, "#" at 12,
	// "$01" at 13-15, a blank, and the comment at 17-20.
	got := mmMakeRuns(line, toks, 8, nil)
	want := []uint32{
		run(8, 3, int(syntax.Opcode)),
		run(12, 1, int(syntax.Operator)),
		run(13, 3, int(syntax.Number)),
		run(17, 1, int(syntax.Comment)), // ";"
		run(19, 2, int(syntax.Comment)), // "go"
	}
	// ";" and " go" are one comment token: the blank splits it into runs.
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("runs %v, want %v", got, want)
	}
	if got := mmMakeRuns([]byte(strings.Repeat("x", 300)), nil, 8, nil); len(got) != 1 || got[0]>>8&0xff != mmCols {
		t.Fatalf("a long line is cut at %d columns: %v", mmCols, got)
	}
	if got := mmMakeRuns(nil, nil, 8, nil); len(got) != 0 {
		t.Fatalf("empty line: %v", got)
	}
}

func mmHarness(t testing.TB, src string) *harness {
	h := newHarness(t, src)
	h.size.X = 900
	h.ed.SetMinimap(true)
	h.frame()
	return h
}

func ptr(r []uint32) unsafe.Pointer {
	if len(r) == 0 {
		return nil
	}
	return unsafe.Pointer(&r[0])
}

func TestMinimapCacheInvalidation(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 50; i++ {
		sb.WriteString("        lda #$00\n")
	}
	h := mmHarness(t, sb.String())
	e := h.ed
	if e.mm.w == 0 {
		t.Fatal("the minimap is not shown")
	}
	before := make([]unsafe.Pointer, 50)
	for i := range before {
		before[i] = ptr(e.mmRuns(i))
		if before[i] == nil {
			t.Fatalf("line %d has no runs", i)
		}
	}
	// The same call returns the cached runs.
	if ptr(e.mmRuns(10)) != before[10] {
		t.Fatal("not cached")
	}
	// A change inside line 10 drops that line only.
	e.SetCaret(e.Buf.LineEnd(10))
	h.typeText("; hi")
	if ptr(e.mmRuns(10)) == before[10] {
		t.Fatal("the edited line is still cached")
	}
	if got := e.mmRuns(10); len(got) != 5 {
		t.Fatalf("runs of the edited line: %v", got)
	}
	if ptr(e.mmRuns(11)) != before[11] || ptr(e.mmRuns(9)) != before[9] {
		t.Fatal("a neighbour was dropped")
	}
	// A line break moves the lines below it in the cache.
	e.SetCaret(e.Buf.LineEnd(5))
	h.press(key.NameReturn, 0)
	if ptr(e.mmRuns(21)) != before[20] {
		t.Fatal("the cache did not move with the inserted line")
	}
	if ptr(e.mmRuns(4)) != before[4] {
		t.Fatal("a line above the edit was dropped")
	}
	// Undoing the line break moves them back.
	h.press("Z", key.ModShortcut)
	if ptr(e.mmRuns(20)) != before[20] {
		t.Fatal("the cache did not move back")
	}
	if e.mm.filled < 0 || e.mm.filled > len(e.mm.lines) {
		t.Fatalf("filled count %d is off", e.mm.filled)
	}
}

func TestMinimapDropsLinesWhenLexerStateChanges(t *testing.T) {
	h := mmHarness(t, "nop\nnop\nnop\nnop")
	e := h.ed
	before := append([]uint32(nil), e.mmRuns(3)...)
	if len(before) != 1 || before[0]&0xff != uint32(syntax.Opcode) {
		t.Fatalf("runs %v", before)
	}
	// Open a block comment on line 0: the lines below turn into comments,
	// without any line break being typed.
	e.SetCaret(0)
	h.typeText("/*")
	after := e.mmRuns(3)
	if len(after) != 1 || after[0]&0xff != uint32(syntax.Comment) {
		t.Fatalf("line 3 after the comment opened: %v", after)
	}
}

func TestMinimapPixelBufferIsReused(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 5000; i++ {
		sb.WriteString("        lda #$00\n")
	}
	h := mmHarness(t, sb.String())
	e := h.ed
	first := ptr32(e.mm.img.Pix)
	for i := 0; i < 5; i++ {
		h.typeText("x")
	}
	if ptr32(e.mm.img.Pix) != first {
		t.Fatal("the pixel buffer was reallocated")
	}
	if h := e.mm.img.Bounds().Dy(); h > mmMaxHeight || h != e.mm.rows*e.mm.cellH {
		t.Fatalf("image height %d (rows %d)", h, e.mm.rows)
	}
}

func ptr32(b []byte) unsafe.Pointer { return unsafe.Pointer(&b[0]) }

func TestMinimapIsBoundedForLargeFiles(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 60000; i++ {
		sb.WriteString("        lda #$00 ; text\n")
	}
	h := mmHarness(t, sb.String())
	e := h.ed
	// Scroll through the whole file: the cache stays bounded.
	for i := 0; i < 400; i++ {
		e.top = i * 150
		h.frame()
	}
	if e.mm.filled > mmMaxCached+mmMaxHeight {
		t.Fatalf("%d lines cached", e.mm.filled)
	}
	if got := len(e.mm.img.Pix); got > (mmCols+6)*4*2*mmMaxHeight {
		t.Fatalf("the image holds %d bytes", got)
	}
}

func TestMinimapClickScrolls(t *testing.T) {
	var sb strings.Builder
	for i := 0; i < 3000; i++ {
		sb.WriteString("        nop\n")
	}
	h := mmHarness(t, sb.String())
	e := h.ed
	x := float32(e.size.X - e.mm.w/2)
	click := func(y float32, kind pointer.Kind) {
		h.router.Queue(pointer.Event{Kind: kind, Buttons: pointer.ButtonPrimary, Position: f32.Pt(x, y)})
		h.frame()
	}
	click(float32(e.size.Y)/2, pointer.Press)
	if e.top == 0 {
		t.Fatal("the click did not scroll")
	}
	if line, _ := e.Caret(); line != 0 {
		t.Fatalf("the click moved the caret to line %d", line)
	}
	mid := e.top
	click(float32(e.size.Y)-1, pointer.Move)
	if e.top <= mid {
		t.Fatalf("dragging down did not scroll: %d then %d", mid, e.top)
	}
	h.release()
	last := e.top
	click(10, pointer.Press)
	h.release()
	if e.top >= last {
		t.Fatalf("a click at the top did not scroll up: %d then %d", last, e.top)
	}
	// The viewport rectangle follows the scroll position.
	e.top = 0
	h.frame()
	if e.mm.top != 0 {
		t.Fatalf("minimap top %d at the start of the file", e.mm.top)
	}
}

func TestMinimapOffAndNarrow(t *testing.T) {
	h := newHarness(t, "nop")
	h.frame()
	if h.ed.mm.w != 0 || h.ed.mm.img != nil {
		t.Fatal("the minimap is on by default")
	}
	h.ed.SetMinimap(true)
	h.size.X = 300 // too narrow
	h.frame()
	if h.ed.mm.w != 0 {
		t.Fatal("a narrow editor got a minimap")
	}
	h.size.X = 900
	h.frame()
	if h.ed.mm.w == 0 {
		t.Fatal("no minimap")
	}
	textCols := h.ed.visCols
	h.ed.SetMinimap(false)
	h.frame()
	if h.ed.mm.w != 0 || h.ed.mm.img != nil || h.ed.mm.lines != nil {
		t.Fatal("state kept after turning the minimap off")
	}
	if h.ed.visCols <= textCols {
		t.Fatal("the text did not get the minimap's space back")
	}
}

func BenchmarkMinimapKeystroke(b *testing.B) {
	var sb strings.Builder
	for i := 0; i < 30000; i++ {
		sb.WriteString("        lda #$00 ; line of text for the benchmark\n")
	}
	h := mmHarness(b, sb.String())
	h.ed.SetCaret(h.ed.Buf.LineStart(15000))
	h.frame()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.ed.InsertText("x")
		h.frame()
	}
}
