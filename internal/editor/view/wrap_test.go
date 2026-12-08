package view

import (
	"fmt"
	"image"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"pagezero/internal/c64/pettext"
	"pagezero/internal/editor/buffer"
)

// wrapRows lays out a line with the editor's layoutLine and wraps it.
func wrapRows(e *Editor, s string, width int, basic bool) ([]int, int) {
	e.layoutLine([]byte(s))
	return wrapLine([]byte(s), e.colOf, width, basic, nil)
}

func TestWrapLineBreaks(t *testing.T) {
	h := newHarness(t, "x")
	e := h.ed
	e.TabWidth = 4
	for _, tc := range []struct {
		name   string
		line   string
		width  int
		basic  bool
		starts []int
		indent int
	}{
		{"fits", "hello world", 11, false, []int{0}, 0},
		{"at a blank", "hello world foo", 11, false, []int{0, 12}, 0},
		{"blank hangs", "hello world foo", 12, false, []int{0, 12}, 0},
		{"two words per row", "aa bb cc dd ee", 5, false, []int{0, 6, 12}, 0},
		{"long token", "abcdefghij", 4, false, []int{0, 4, 8}, 0},
		{"long token after a word", "ab cdefghijkl", 5, false, []int{0, 3, 8}, 0},
		{"same indent", "    foo bar baz qux", 12, false, []int{0, 12}, 4},
		{"indent capped at half", "        foo bar baz", 10, false, []int{0, 10, 16}, 5},
		{"tab width", "\tab cd ef", 7, false, []int{0, 4, 7}, 3},
		{"basic line number", `10 print "one two three"`, 12, true, []int{0, 9, 18}, 3},
		{"basic off for code", `10 print "one two three"`, 12, false, []int{0, 9, 18}, 0},
		{"multi-byte", "ąąąąąą", 4, false, []int{0, 8}, 0},
		{"run of blanks", "a" + strings.Repeat(" ", 10) + "b", 4, false, []int{0, 5, 10}, 0},
		{"empty", "", 4, false, []int{0}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ind := wrapRows(e, tc.line, tc.width, tc.basic)
			if fmt.Sprint(got) != fmt.Sprint(tc.starts) || ind != tc.indent {
				t.Fatalf("%q at %d: rows %v indent %d, want %v indent %d", tc.line, tc.width, got, ind, tc.starts, tc.indent)
			}
		})
	}
}

// Every row fits its width (but a single character wider than the row, or
// one hanging blank), rows start on character boundaries and cover the line.
func TestWrapLineProperties(t *testing.T) {
	h := newHarness(t, "x")
	e := h.ed
	e.Petscii.Mode = pettext.Asm
	rng := rand.New(rand.NewSource(1))
	parts := []string{"a", "bb", "word", " ", "  ", "\t", "é", "ąę", "{clr}", "\"", "longtokenwithoutblanks", "x"}
	for n := 0; n < 3000; n++ {
		var b strings.Builder
		for i := rng.Intn(40); i >= 0; i-- {
			b.WriteString(parts[rng.Intn(len(parts))])
		}
		line := b.String()
		width := 1 + rng.Intn(30)
		starts, indent := wrapRows(e, line, width, rng.Intn(2) == 0)
		colOf := e.colOf
		if starts[0] != 0 {
			t.Fatalf("%q: first row at %d", line, starts[0])
		}
		for k, s := range starts {
			end := len(line)
			if k+1 < len(starts) {
				end = starts[k+1]
				if end <= s {
					t.Fatalf("%q at %d: rows %v not ascending", line, width, starts)
				}
			}
			if s > 0 && colOf[s-1] == colOf[s] {
				t.Fatalf("%q at %d: row %d starts inside a character", line, width, k)
			}
			avail := width
			if k > 0 {
				avail = max(width-indent, 1)
			}
			w := colOf[end] - colOf[s]
			if w <= avail {
				continue
			}
			// Too wide: one character, maybe with a blank hanging after it,
			// or what fits and a hanging blank.
			charStart := func(i int) int {
				for i > s && colOf[i-1] == colOf[i] {
					i--
				}
				return i
			}
			last := charStart(end - 1)
			if line[last] == ' ' || line[last] == '\t' {
				end = last
			}
			if end == s || colOf[end]-colOf[s] <= avail || charStart(end-1) == s {
				continue
			}
			{
				t.Fatalf("%q at %d: row %d is %d columns wide, %d fit (rows %v)", line, width, k, w, avail, starts)
			}
		}
	}
}

// longText is text whose lines wrap at the harness's width: line 1 is a
// paragraph of words, line 3 a token without blanks.
func longText() string {
	return "short\n" + strings.Repeat("lorem ipsum dolor sit amet ", 20) + "\nend\n" + strings.Repeat("x", 300) + "\nlast"
}

// rowStarts returns a copy of the row starts of line ln.
func rowStarts(e *Editor, ln int) []int {
	s, _ := e.lineRows(ln)
	return append([]int(nil), s...)
}

func wrapHarness(t *testing.T, src string) *harness {
	h := newHarness(t, src)
	h.ed.SetWrap(true)
	h.frame()
	return h
}

// fresh returns the rows of line ln worked out again, without the cache.
func fresh(e *Editor, ln int) int {
	e.line = e.Buf.Line(ln, e.line[:0])
	e.layoutLine(e.line)
	s, _ := wrapLine(e.line, e.colOf, e.wrapWidth(), e.basicLang(), nil)
	return len(s)
}

// checkIndex fails when a cached row count differs from the line's rows.
func checkIndex(t *testing.T, e *Editor, what string) {
	t.Helper()
	known := 0
	for ln := 0; ln < e.Buf.Lines(); ln++ {
		if n, ok := e.wrap.idx.get(ln); ok {
			known++
			if f := fresh(e, ln); n != f {
				t.Fatalf("%s: line %d cached %d rows, has %d", what, ln, n, f)
			}
		}
	}
	if len(e.wrap.idx.rows) > e.Buf.Lines() {
		t.Fatalf("%s: index has %d lines, text %d", what, len(e.wrap.idx.rows), e.Buf.Lines())
	}
	if known == 0 {
		t.Fatalf("%s: nothing cached", what)
	}
}

func TestWrapIndexFollowsEdits(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&b, "%d %s\n", i, strings.Repeat("word ", i%25))
	}
	h := wrapHarness(t, b.String())
	e := h.ed
	checkIndex(t, e, "start")
	rng := rand.New(rand.NewSource(7))
	texts := []string{"x", "a b c d e f g h ", "\n", "one\ntwo three four five six seven eight nine\n", strings.Repeat("long ", 30)}
	for i := 0; i < 300; i++ {
		n := e.Buf.Len()
		at := rng.Intn(n + 1)
		to := min(at+rng.Intn(40), n)
		if rng.Intn(3) == 0 {
			to = at
		}
		e.SetCaret(at)
		e.carets[0].anchor = to
		h.typeText(texts[rng.Intn(len(texts))])
		if rng.Intn(5) == 0 {
			h.press(key.NamePageDown, 0)
		}
		checkIndex(t, e, fmt.Sprintf("edit %d", i))
	}
	// Undo goes through the same listener.
	for i := 0; i < 50; i++ {
		h.press("Z", key.ModShortcut)
	}
	checkIndex(t, e, "undo")
}

func TestWrapIndexResize(t *testing.T) {
	h := wrapHarness(t, longText())
	e := h.ed
	rows := e.rowCount(1)
	if rows < 3 {
		t.Fatalf("the paragraph has %d rows", rows)
	}
	h.size.X /= 2
	h.frame()
	if got := e.rowCount(1); got <= rows {
		t.Fatalf("half the width: %d rows, was %d", got, rows)
	}
	checkIndex(t, e, "narrow")
	h.size.X *= 4
	h.frame()
	if got := e.rowCount(1); got >= rows {
		t.Fatalf("twice the width: %d rows, was %d", got, rows)
	}
	checkIndex(t, e, "wide")
	// The tab width changes the rows too.
	e.SetCaret(e.Buf.LineStart(1))
	h.typeText(strings.Repeat("\t", 20))
	n := e.rowCount(1)
	e.TabWidth = 2
	h.frame()
	if e.rowCount(1) >= n {
		t.Fatal("a smaller tab width did not shorten the line")
	}
	checkIndex(t, e, "tab width")
}

func TestWrapScrollOverFolds(t *testing.T) {
	src := "start:\n" + strings.Repeat("    "+strings.Repeat("nop ", 40)+"\n", 6) + "after:\n    " + strings.Repeat("rts ", 60) + "\n"
	h := wrapHarness(t, src)
	e := h.ed
	e.SetLanguage("asm")
	if !e.Fold(0) {
		t.Fatal("no fold at line 0")
	}
	h.frame()
	// One row for the header, then the line after the fold.
	ln, k, _ := e.stepRows(0, 0, 1)
	if ln != 7 || k != 0 {
		t.Fatalf("a row below the folded header: line %d row %d", ln, k)
	}
	if e.rowCount(8) < 2 {
		t.Fatal("line 8 does not wrap")
	}
	ln, k, rest := e.stepRows(0, 0, 3)
	if ln != 8 || k != 1 || rest != 0 {
		t.Fatalf("three rows down: line %d row %d (rest %d)", ln, k, rest)
	}
	ln, k, _ = e.stepRows(8, 1, -3)
	if ln != 0 || k != 0 {
		t.Fatalf("back up: line %d row %d", ln, k)
	}
	// Down from the header skips the hidden lines.
	e.SetCaret(0)
	h.press(key.NameDownArrow, 0)
	if line, _ := e.Caret(); line != 7 {
		t.Fatalf("down from the folded header: line %d", line)
	}
	// The wheel scrolls rows.
	e.SetCaret(e.Buf.Len())
	h.frame()
	e.setTop(8)
	h.scroll(0, float32(e.lineH), 0)
	if e.top != 8 || e.wrap.topSub != 1 {
		t.Fatalf("a row of wheel: top %d row %d", e.top, e.wrap.topSub)
	}
}

func TestWrapCaretUpDownHomeEnd(t *testing.T) {
	h := wrapHarness(t, longText())
	e := h.ed
	start := e.Buf.LineStart(1)
	starts := rowStarts(e, 1)
	if len(starts) < 3 {
		t.Fatalf("rows %v", starts)
	}
	e.SetCaret(start + 2)
	h.press(key.NameDownArrow, 0)
	if got, want := e.CaretOffset(), start+starts[1]+2; got != want {
		t.Fatalf("down: caret %d, want %d (the next row of the same line)", got, want)
	}
	h.press(key.NameDownArrow, 0)
	if got, want := e.CaretOffset(), start+starts[2]+2; got != want {
		t.Fatalf("down again: caret %d, want %d", got, want)
	}
	h.press(key.NameUpArrow, 0)
	h.press(key.NameUpArrow, 0)
	h.press(key.NameUpArrow, 0)
	if line, col := e.Caret(); line != 0 || col != 2 {
		t.Fatalf("up to the line above: %d:%d", line, col)
	}

	// End goes to the end of the row, then of the line; Home to the start
	// of the row, then of the line.
	e.SetCaret(start + starts[1] + 3)
	h.press(key.NameEnd, 0)
	if got := e.CaretOffset(); got != start+starts[2] || !e.prim().end {
		t.Fatalf("End: caret %d (end %v), want %d at the end of the row", got, e.prim().end, start+starts[2])
	}
	if _, row, ok := e.screenPos(e.CaretOffset(), true); !ok || row != 2 {
		t.Fatalf("End: the caret shows on row %d, want 2", row)
	}
	h.press(key.NameEnd, 0)
	if got := e.CaretOffset(); got != e.Buf.LineEnd(1) {
		t.Fatalf("End twice: caret %d, want the end of the line %d", got, e.Buf.LineEnd(1))
	}
	h.press(key.NameHome, 0)
	last := starts[len(starts)-1]
	if got := e.CaretOffset(); got != start+last {
		t.Fatalf("Home: caret %d, want the start of the last row %d", got, start+last)
	}
	h.press(key.NameHome, 0)
	if got := e.CaretOffset(); got != start {
		t.Fatalf("Home twice: caret %d, want the start of the line %d", got, start)
	}
	// Shift+End selects to the end of the row.
	h.press(key.NameEnd, key.ModShift)
	if lo, hi := e.Selection(); lo != start || hi != start+starts[1] {
		t.Fatalf("Shift+End: %d-%d", lo, hi)
	}
	// Typing at the end of a row inserts there.
	h.press(key.NameRightArrow, 0)
	h.press(key.NameEnd, 0)
	before := e.Buf.Len()
	h.typeText("Z")
	if e.Buf.Len() != before+1 || e.Buf.ByteAt(start+starts[2]) != 'Z' {
		t.Fatalf("typed at %d", e.CaretOffset())
	}
}

func TestWrapHitTestAndSelection(t *testing.T) {
	h := wrapHarness(t, longText())
	e := h.ed
	start := e.Buf.LineStart(1)
	starts := rowStarts(e, 1)
	at := func(row, col int) f32.Point {
		return f32.Pt(float32(e.gutterW)+float32(col)*float32(e.advance)/64+1, float32(row*e.lineH+e.lineH/2))
	}
	// Row 2 of the screen is the second row of line 1.
	h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: at(2, 4)})
	h.frame()
	if got, want := e.CaretOffset(), start+starts[1]+4; got != want {
		t.Fatalf("click on the second row: caret %d, want %d", got, want)
	}
	// Drag to the fourth row selects across the rows.
	h.router.Queue(pointer.Event{Kind: pointer.Move, Buttons: pointer.ButtonPrimary, Position: at(3, 1)})
	h.frame()
	h.release()
	if lo, hi := e.Selection(); lo != start+starts[1]+4 || hi != start+starts[2]+1 {
		t.Fatalf("drag: %d-%d, want %d-%d", lo, hi, start+starts[1]+4, start+starts[2]+1)
	}
	// A click past the end of a row puts the caret at the end of that row.
	h.router.Queue(pointer.Event{Kind: pointer.Press, Buttons: pointer.ButtonPrimary, Position: at(1, e.visCols-1)})
	h.frame()
	h.release()
	if got := e.CaretOffset(); got != start+starts[1] || !e.prim().end {
		t.Fatalf("click past the end of the row: caret %d (end %v), want %d", got, e.prim().end, start+starts[1])
	}
	if _, row, _ := e.screenPos(e.CaretOffset(), e.prim().end); row != 1 {
		t.Fatalf("the caret shows on row %d, want 1", row)
	}
	if pt, ok := e.CaretPoint(); !ok || pt.Y != 2*e.lineH {
		t.Fatalf("CaretPoint %v %v", pt, ok)
	}
	// The gutter rows go with the lines: a click in the fold column of the
	// row after the paragraph is line 2.
	rows := len(starts)
	if line := e.lineAtRow(1 + rows); line != 2 {
		t.Fatalf("row %d shows line %d, want 2", 1+rows, line)
	}
	if line := e.lineAtRow(rows); line != 1 {
		t.Fatalf("row %d shows line %d, want 1", rows, line)
	}
}

// The gutter draws a line number and asks for the marks, info and bulb of a
// line once, on its first row; the rows the numbers go on are the rows the
// lines start on.
func TestWrapGutterOncePerLine(t *testing.T) {
	h := wrapHarness(t, longText())
	e := h.ed
	asked := map[int]int{}
	e.Marks = func(line int) Mark { asked[line]++; return MarkNone }
	info := map[int]int{}
	e.Info = func(line int) InfoCell { info[line]++; return InfoCell{} }
	h.frame()
	for ln := 0; ln < e.Buf.Lines(); ln++ {
		if asked[ln] != 1 || info[ln] != 1 {
			t.Fatalf("line %d: marks asked %d times, info %d", ln, asked[ln], info[ln])
		}
	}
	row := 0
	for ln := 0; ln < e.Buf.Lines(); ln++ {
		_, r, ok := e.screenPos(e.Buf.LineStart(ln), false)
		if !ok || r != row {
			t.Fatalf("line %d starts on row %d (%v), want %d", ln, r, ok, row)
		}
		if got := e.lineAtRow(row); got != ln {
			t.Fatalf("row %d is line %d, want %d", row, got, ln)
		}
		row += e.rowCount(ln)
	}
}

func TestWrapMultiCaretAndScroll(t *testing.T) {
	h := wrapHarness(t, longText())
	e := h.ed
	start := e.Buf.LineStart(1)
	starts := rowStarts(e, 1)
	e.SetCaret(start + 5)
	e.AddCaretBelow()
	if e.CaretCount() != 2 || e.Carets()[1].Head != start+starts[1]+5 {
		t.Fatalf("caret below: %v", e.Carets())
	}
	h.typeText("Q")
	if e.Buf.ByteAt(start+5) != 'Q' {
		t.Fatal("the first caret did not type")
	}
	// The sideways scroll is off.
	e.ScrollCols(50)
	h.scroll(0, 40, key.ModShift)
	if e.Left() != 0 {
		t.Fatalf("left %d while wrapping", e.Left())
	}
	// The end of a long last line is in view.
	h.ed.SetCaret(e.Buf.LineEnd(3))
	h.size.Y = 3 * e.lineH
	h.frame()
	h.press(key.NameEnd, 0)
	if _, _, ok := e.screenPos(e.CaretOffset(), e.prim().end); !ok {
		t.Fatalf("the caret at the end of line 3 is off screen (top %d row %d)", e.top, e.wrap.topSub)
	}
	if e.top != 3 || e.wrap.topSub == 0 {
		t.Fatalf("top %d row %d: the view did not scroll into the line", e.top, e.wrap.topSub)
	}
	// Page up walks rows.
	h.press(key.NamePageUp, 0)
	h.press(key.NamePageUp, 0)
	if _, _, ok := e.screenPos(e.CaretOffset(), e.prim().end); !ok {
		t.Fatal("the caret is off screen after Page Up")
	}
	// Off again: the view scrolls sideways once more.
	e.SetWrap(false)
	h.frame()
	if e.Wrap() || e.wrap.topSub != 0 {
		t.Fatal("wrap still on")
	}
	e.SetCaret(e.Buf.LineEnd(3))
	h.frame()
	if e.Left() == 0 {
		t.Fatal("no sideways scroll after turning wrap off")
	}
}

func TestWrapCRLFAndPetscii(t *testing.T) {
	src := strings.ReplaceAll(longText(), "\n", "\r\n")
	h := newHarness(t, src)
	h.ed.Buf = buffer.New([]byte(src))
	h.ed.Close()
	h.ed.unlisten = h.ed.Buf.AddOnChange(h.ed.onChange)
	h.ed.SetWrap(true)
	h.frame()
	e := h.ed
	if e.rowCount(1) < 3 {
		t.Fatal("a CRLF paragraph does not wrap")
	}
	checkIndex(t, e, "crlf")
	// PETSCII cells stay whole.
	e.Petscii.Mode = pettext.Asm
	e.SetCaret(0)
	h.typeText(`!text "` + strings.Repeat("{clr}{red}", 60) + "\"\n")
	h.frame()
	starts := rowStarts(e, 0)
	if len(starts) < 2 {
		t.Fatal("the PETSCII line does not wrap")
	}
	for _, s := range starts[1:] {
		if e.colOf[s-1] == e.colOf[s] {
			t.Fatalf("a row starts inside a PETSCII cell at %d", s)
		}
	}
	checkIndex(t, e, "petscii")
	// The pixel font has a cell of its own.
	e.SetPixelFont(true)
	h.frame()
	checkIndex(t, e, "pixel font")
}

func TestWrapVimScreenLines(t *testing.T) {
	h := vimHarness(t, longText())
	e := h.ed
	e.SetWrap(true)
	h.frame()
	start := e.Buf.LineStart(1)
	starts := rowStarts(e, 1)
	h.vimType("j2l")
	if got := e.CaretOffset(); got != start+2 {
		t.Fatalf("j2l: caret %d, want %d", got, start+2)
	}
	h.vimType("gj")
	if got, want := e.CaretOffset(), start+starts[1]+2; got != want {
		t.Fatalf("gj: caret %d, want %d (the next screen row)", got, want)
	}
	h.vimType("gk")
	if got := e.CaretOffset(); got != start+2 {
		t.Fatalf("gk: caret %d, want %d", got, start+2)
	}
	// j moves by line, as Vim does by default.
	h.vimType("j")
	if line, _ := e.Caret(); line != 2 {
		t.Fatalf("j: line %d, want 2", line)
	}
	h.vimType("k")
	if line, _ := e.Caret(); line != 1 {
		t.Fatalf("k: line %d, want 1", line)
	}
	// dgj deletes up to the same column of the next row, exclusive.
	before := e.Buf.Len()
	h.vimType("dgj")
	if got := before - e.Buf.Len(); got != starts[1] {
		t.Fatalf("dgj deleted %d bytes, want %d", got, starts[1])
	}
	// Without wrapping gj is j.
	e.SetWrap(false)
	h.frame()
	h.vimType("gg0gj")
	if line, _ := e.Caret(); line != 1 {
		t.Fatalf("gj without wrap: line %d", line)
	}
}

func TestWrapShot(t *testing.T) {
	dir := os.Getenv("PZ_SHOTS")
	if dir == "" {
		t.Skip("PZ_SHOTS not set")
	}
	src := "; soft wrap\n" +
		"msg     !text \"" + strings.Repeat("a long string of words ", 6) + "\"\n" +
		"        lda #$00 ; " + strings.Repeat("comment words ", 8) + "\n" +
		"        rts\n"
	h := newHarness(t, src)
	h.size = image.Pt(480, 200)
	h.ed.SetWrap(true)
	h.ed.Marks = func(line int) Mark {
		if line == 2 {
			return MarkBreak
		}
		return MarkNone
	}
	h.frame()
	h.press(key.NameDownArrow, 0)
	h.press(key.NameDownArrow, 0)
	h.press(key.NameEnd, 0)
	w, err := headless.NewWindow(h.size.X, h.size.Y)
	if err != nil {
		t.Skipf("no headless GPU context: %v", err)
	}
	defer w.Release()
	h.frame()
	if err := w.Frame(&h.ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: w.Size()})
	if err := w.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, "editor-wrap.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// prose1MB is about 1 MB of text in paragraphs that wrap a few times each.
func prose1MB() string {
	var b strings.Builder
	words := []string{"the", "quick", "brown", "fox", "jumps", "over", "lazy", "dog", "C64", "sprite", "raster", "interrupt"}
	for i := 0; b.Len() < 1<<20; i++ {
		for j := 0; j < 70; j++ {
			b.WriteString(words[(i*7+j*3)%len(words)])
			b.WriteByte(' ')
		}
		b.WriteString("\n\n")
	}
	return b.String()
}

// TestKeyLatency1MBWrapped is TestKeyLatency1MB with soft wrap on, in 1 MB
// of paragraphs and in 1 MB of the assembly of the bench.
func TestKeyLatency1MBWrapped(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	for _, tc := range []struct {
		name string
		src  string
	}{{"prose", prose1MB()}, {"assembly", source1MB()}} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.src)
			h.ed.HL.LexAll(h.ed.Buf)
			h.size.X, h.size.Y, h.scale = 2048, 1440, 2
			h.ed.SetMinimap(true)
			h.ed.SetWrap(true)
			h.ed.SetCaret(h.ed.Buf.LineStart(h.ed.Buf.Lines() / 2))
			h.frame()
			h.frame()
			p50, p99, mx := measureKeys(h)
			t.Logf("key to layout, wrapped: p50 %.2f ms, p99 %.2f ms, max %.2f ms", p50, p99, mx)
			if limit := latencyLimit(); p99 > limit {
				t.Errorf("p99 %.2f ms is over the %.0f ms budget", p99, limit)
			}
		})
	}
}

func BenchmarkWrapKey1MB(b *testing.B) {
	h := newHarness(b, prose1MB())
	h.ed.HL.LexAll(h.ed.Buf)
	h.size.X, h.size.Y, h.scale = 2048, 1440, 2
	h.ed.SetWrap(true)
	h.ed.SetCaret(h.ed.Buf.LineStart(h.ed.Buf.Lines() / 2))
	h.frame()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.router.Queue(key.EditEvent{Text: "x"})
		h.frame()
	}
}

func BenchmarkWrapPageDown1MB(b *testing.B) {
	h := newHarness(b, prose1MB())
	h.size.X, h.size.Y, h.scale = 2048, 1440, 2
	h.ed.SetWrap(true)
	h.frame()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.press(key.NamePageDown, 0)
		if h.ed.CaretOffset() == h.ed.Buf.Len() {
			h.ed.SetCaret(0)
		}
	}
}

// A 1 MB line wraps into many rows; a frame at its end stays bounded.
func TestWrapOneLongLineIsBounded(t *testing.T) {
	h := newHarness(t, oneLine())
	h.ed.SetWrap(true)
	h.frame()
	h.ed.SetCaret(h.ed.Buf.Len())
	h.frame()
	const frames = 5
	start := time.Now()
	for i := 0; i < frames; i++ {
		h.typeText("x")
	}
	per := time.Since(start) / frames
	if _, _, ok := h.ed.screenPos(h.ed.CaretOffset(), false); !ok {
		t.Fatal("the caret at the end of the line is off screen")
	}
	if max := 4 * h.ed.visCols * h.ed.visLines; h.ed.drawn > max {
		t.Fatalf("%d bytes drawn in a frame, want at most %d", h.ed.drawn, max)
	}
	limit := 200 * time.Millisecond
	if raceEnabled {
		limit *= 10
	}
	t.Logf("%v per key at the end of a wrapped 1 MB line", per)
	if per > limit {
		t.Fatalf("%v per key at the end of a wrapped 1 MB line", per)
	}
}
