package view

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/macro"
	"pagezero/internal/snippet"
	"pagezero/internal/ui/icons"
)

// Squiggle severities, as the owner reports them.
const (
	SquiggleError = iota
	SquiggleWarning
	SquiggleInfo
)

// Squiggle is a wavy underline under a part of one line: bytes [Start, End) of
// the line. End < 0 or past the end of the line means "to the end of the
// line"; an empty range underlines the character at Start.
type Squiggle struct {
	Start, End int
	Severity   int
}

var squiggleColors = [...]color.NRGBA{
	SquiggleError:   rgb(0xe06c75),
	SquiggleWarning: rgb(0xe5c07b),
	SquiggleInfo:    rgb(0x61afef),
}

// drawSquiggles underlines the diagnostics in e.sq on the row [lo, hi] of the
// laid-out line (drawn at pixel row y; last: the last row of the line).
func (e *Editor) drawSquiggles(gtx layout.Context, lo, hi int, last bool, y, textW int) {
	for _, s := range e.sq {
		a := min(max(s.Start, 0), len(e.line))
		b := s.End
		if b < 0 || b > len(e.line) {
			b = len(e.line)
		}
		b = max(b, a)
		if a == b {
			// An empty range shows one column wide, on the row of its offset.
			if a < lo || a > hi || a == hi && !last {
				continue
			}
		} else if a, b = max(a, lo), min(b, hi); b <= a {
			continue
		}
		c0, c1 := e.colOf[a], e.colOf[b]
		if c1 <= c0 {
			c1 = c0 + 1
		}
		x0 := e.gutterW + int(e.colX(c0))
		x1 := e.gutterW + int(e.colX(c1))
		x0, x1 = min(max(x0, e.gutterW), textW), min(max(x1, e.gutterW), textW)
		if x1 <= x0 {
			continue
		}
		step := max(gtx.Dp(2), 2)
		amp := float32(max(gtx.Dp(1), 1))
		base := float32(y + e.lineH - gtx.Dp(2) - 1)
		var path clip.Path
		path.Begin(gtx.Ops)
		path.MoveTo(f32.Pt(float32(x0), base))
		up := true
		for x := x0 + step; ; x += step {
			if x > x1 {
				x = x1
			}
			dy := amp
			if up {
				dy = -amp
			}
			path.LineTo(f32.Pt(float32(x), base+dy))
			up = !up
			if x == x1 {
				break
			}
		}
		col := squiggleColors[min(max(s.Severity, 0), len(squiggleColors)-1)]
		paint.FillShape(gtx.Ops, col, clip.Stroke{Path: path.End(), Width: max(float32(gtx.Dp(1)), 1)}.Op())
	}
}

// CompleteEvent asks the owner for completions at the caret (Ctrl+Space, or
// typing a word or '.' or '->'). Auto is true when typing caused it.
type CompleteEvent struct{ Auto bool }

// CompletionItem is a candidate in the completion popup.
type CompletionItem struct {
	Label  string // shown in the list
	Detail string // shown after the label, dimmed
	Insert string // inserted in place of the word before the caret
	// Snippet, when set, is inserted as a snippet (with tab stops) in place
	// of the word, and Insert is the prefix that selects it.
	Snippet *snippet.Template
	// Kind picks the small icon before the label; zero draws none.
	Kind CompletionKind
}

// CompletionKind tells a symbol from a snippet in the popup.
type CompletionKind uint8

const (
	KindOther CompletionKind = iota
	KindSymbol
	KindSnippet
)

// popupRows is how many candidates the popup shows at once.
const popupRows = 8

type completion struct {
	all    []CompletionItem
	items  []CompletionItem // all, filtered by what was typed after the anchor
	sel    int
	top    int
	anchor int // byte offset where the word being completed starts
	typed  string
	built  bool
	keep   string          // characters besides identifier ones that may be in the word
	box    image.Rectangle // where the popup was drawn last (empty when not drawn)
}

// ShowCompletion opens the popup with items for the word that starts at byte
// offset anchor and ends at the caret. Items that do not start with that word
// (ignoring case) are left out; with none left the popup stays closed.
func (e *Editor) ShowCompletion(items []CompletionItem, anchor int) {
	e.ShowCompletionKeep(items, anchor, "")
}

// ShowCompletionKeep is ShowCompletion for words that hold characters other
// than letters and digits: keep lists them ("!.@" in assembly). Items match
// by their Insert text or their Label.
func (e *Editor) ShowCompletionKeep(items []CompletionItem, anchor int, keep string) {
	if len(e.carets) != 1 || anchor < 0 || anchor > e.CaretOffset() {
		return
	}
	if e.Snippets != nil && (anchor == 0 || e.Buf.ByteAt(anchor-1) != '.') {
		items = append(slices.Clip(items), e.Snippets()...)
	}
	e.cmp = &completion{all: items, anchor: anchor, keep: keep}
	e.refilterCompletion()
}

// CloseCompletion closes the popup.
func (e *Editor) CloseCompletion() { e.cmp = nil }

// CompletionOpen reports whether the popup is showing.
func (e *Editor) CompletionOpen() bool { return e.cmp != nil }

// WordStart returns the byte offset where the identifier that ends at offset
// starts (offset itself when it is not preceded by identifier characters).
func (e *Editor) WordStart(offset int) int {
	line, col := e.Buf.LineOf(offset)
	e.line = e.Buf.Line(line, e.line[:0])
	i := min(col, len(e.line))
	for i > 0 && isIdent(e.line[i-1]) {
		i--
	}
	return offset - (min(col, len(e.line)) - i)
}

func isIdent(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c >= 0x80
}

func (e *Editor) refilterCompletion() {
	c := e.cmp
	if c == nil {
		return
	}
	caret := e.CaretOffset()
	if len(e.carets) != 1 || caret < c.anchor {
		e.cmp = nil
		return
	}
	typed := string(e.Buf.Slice(c.anchor, caret, nil))
	if strings.ContainsFunc(typed, func(r rune) bool {
		return strings.ContainsRune(" \t\n(),;=+-*/<>[]{}.&|!:?\"'#", r) && !strings.ContainsRune(c.keep, r)
	}) {
		e.cmp = nil
		return
	}
	if c.built && typed == c.typed {
		return
	}
	c.typed, c.built = typed, true
	c.items = c.items[:0]
	for _, it := range c.all {
		if (hasPrefixFold(it.Insert, typed) || hasPrefixFold(it.Label, typed)) && (it.Snippet != nil || it.Insert != typed) {
			c.items = append(c.items, it)
		}
	}
	if len(c.items) == 0 {
		e.cmp = nil
		return
	}
	c.sel, c.top = 0, 0
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

// afterTyped is called after text was typed: it keeps the popup in step and
// asks the owner for completions where they are useful.
func (e *Editor) afterTyped(text string) {
	if len(e.carets) != 1 {
		e.cmp = nil
		return
	}
	r, n := utf8.DecodeRuneInString(text)
	if n != len(text) || text == "" {
		e.cmp = nil
		return
	}
	ident := r < 0x80 && isIdent(byte(r))
	if e.cmp != nil {
		if ident {
			e.refilterCompletion()
			return
		}
		e.cmp = nil
	}
	caret := e.CaretOffset()
	switch {
	case ident && caret-e.WordStart(caret) >= 2:
		e.events = append(e.events, CompleteEvent{Auto: true})
	case r == '.' || r < 0x80 && e.CompleteTriggers != "" && strings.ContainsRune(e.CompleteTriggers, r):
		e.events = append(e.events, CompleteEvent{Auto: true})
	case r == '>' && caret >= 2 && e.Buf.ByteAt(caret-2) == '-':
		e.events = append(e.events, CompleteEvent{Auto: true})
	}
}

// completionKey handles a key press while the popup is open; it reports
// whether the key was used.
func (e *Editor) completionKey(ev key.Event) bool {
	c := e.cmp
	if c == nil {
		return false
	}
	if ev.Modifiers != 0 && ev.Modifiers != key.ModShift {
		return false
	}
	switch ev.Name {
	case key.NameUpArrow:
		c.sel = (c.sel + len(c.items) - 1) % len(c.items)
	case key.NameDownArrow:
		c.sel = (c.sel + 1) % len(c.items)
	case key.NamePageUp:
		c.sel = max(c.sel-e.completionRows(), 0)
	case key.NamePageDown:
		c.sel = min(c.sel+e.completionRows(), len(c.items)-1)
	case key.NameEscape:
		e.cmp = nil
	case key.NameTab, key.NameEnter, key.NameReturn:
		e.acceptCompletion()
	default:
		return false
	}
	if e.cmp != nil {
		n := e.completionRows()
		if c.sel < c.top {
			c.top = c.sel
		} else if c.sel >= c.top+n {
			c.top = c.sel - n + 1
		}
		c.top = max(min(c.top, c.sel), 0)
	}
	return true
}

// acceptCompletion inserts the selected item and closes the popup.
func (e *Editor) acceptCompletion() {
	c := e.cmp
	it := c.items[c.sel]
	caret := e.CaretOffset()
	e.cmp = nil
	if it.Snippet != nil && e.insertSnippetAt(it.Snippet, c.anchor, caret) {
		e.macroCompletion(macro.KindSnippet, it.Snippet.Body, caret-c.anchor)
	} else {
		e.edit(c.anchor, caret, eolText([]byte(it.Insert)), buffer.Other)
		e.macroCompletion(macro.KindInsert, it.Insert, caret-c.anchor)
	}
}

// completionPress handles a click at pt while the popup is open. It reports
// whether the click was on the popup (and so used): a primary click picks
// the row, any other button only keeps the popup.
func (e *Editor) completionPress(pt image.Point, ev pointer.Event) bool {
	c := e.cmp
	if c == nil || !pt.In(c.box) || e.lineH <= 0 {
		return false
	}
	if ev.Buttons == pointer.ButtonPrimary {
		if i := c.top + (pt.Y-c.box.Min.Y)/e.lineH; i >= 0 && i < len(c.items) {
			c.sel = i
			e.acceptCompletion()
		}
	}
	return true
}

// completionScroll scrolls the popup list by whole rows when the wheel is
// over it; it reports whether the wheel was used.
func (e *Editor) completionScroll(pt image.Point, dy float32) bool {
	c := e.cmp
	if c == nil || !pt.In(c.box) || e.lineH <= 0 {
		return false
	}
	e.scrollAcc += int(dy)
	d := e.scrollAcc / e.lineH
	e.scrollAcc -= d * e.lineH
	n := e.completionRows()
	c.top = max(min(c.top+d, len(c.items)-n), 0)
	c.sel = max(min(c.sel, c.top+n-1), c.top)
	return true
}

// completionRows is how many rows the popup shows now: at most popupRows,
// and no more than fit on the larger side of the caret line (at least one).
func (e *Editor) completionRows() int {
	n, _, _ := e.completionBox()
	return n
}

// completionBox returns the row count of the popup and whether it goes
// below the caret line (otherwise above it). It prefers below when all the
// rows fit there, else the larger side.
func (e *Editor) completionBox() (n int, below bool, ok bool) {
	c := e.cmp
	if c == nil || e.lineH <= 0 {
		return popupRows, true, false
	}
	want := max(min(len(c.items), popupRows), 1)
	_, row, found := e.screenPos(e.CaretOffset(), e.prim().end)
	if !found {
		return want, true, false
	}
	roomBelow := e.size.Y - (row+1)*e.lineH
	roomAbove := row * e.lineH
	below = roomBelow >= want*e.lineH || roomBelow >= roomAbove
	room := roomAbove
	if below {
		room = roomBelow
	}
	return max(min(want, room/e.lineH), 1), below, true
}

// drawCompletion paints the popup below the caret line (above it when there
// is no room).
func (e *Editor) drawCompletion(gtx, tgtx layout.Context, label widget.Label, text, dim op.CallOp, textW int) {
	c := e.cmp
	if c == nil || e.visLines <= 0 {
		return
	}
	c.box = image.Rectangle{}
	_, row, ok := e.screenPos(e.CaretOffset(), e.prim().end)
	if !ok {
		// The caret scrolled out of view: a popup nobody can see must not
		// take keys.
		e.cmp = nil
		return
	}
	ax, _, aok := e.screenPos(c.anchor, false)
	n, below, _ := e.completionBox()
	// Keep the selected item in the rows that are drawn.
	if c.sel < c.top {
		c.top = c.sel
	} else if c.sel >= c.top+n {
		c.top = c.sel - n + 1
	}
	cols := 12
	kinds := 0 // columns for the kind icon, when any item has one
	for _, it := range c.items {
		if it.Kind != KindOther {
			kinds = 2
		}
	}
	for _, it := range c.items {
		w := kinds + utf8.RuneCountInString(it.Label)
		if it.Detail != "" {
			w += 2 + utf8.RuneCountInString(it.Detail)
		}
		cols = max(cols, min(w, 70))
	}
	adv := int(e.advance) / 64
	pad := gtx.Dp(6)
	w := min(cols*adv+2*pad, textW-e.gutterW)
	// The text gets the columns the box really has; a longer row ends with
	// an ellipsis instead of running under the edge.
	if adv > 0 {
		cols = max(min(cols, (w-2*pad)/adv), 1)
	}
	h := n * e.lineH
	x := e.gutterW + int(e.colX(e.displayCol(c.anchor)))
	if e.wrap.on && aok {
		x = ax
	}
	x = min(max(x, e.gutterW), max(textW-w, e.gutterW))
	y := (row + 1) * e.lineH
	if !below {
		y = row*e.lineH - h
	}
	box := clip.Rect{Min: image.Pt(x, y), Max: image.Pt(x+w, y+h)}
	c.box = image.Rectangle(box)
	paint.FillShape(gtx.Ops, e.Style.Gutter, box.Op())
	paint.FillShape(gtx.Ops, e.Style.Selection, clip.Stroke{Path: box.Path(), Width: 1}.Op())
	defer box.Push(gtx.Ops).Pop()
	for i := 0; i < n && c.top+i < len(c.items); i++ {
		it := c.items[c.top+i]
		ry := y + i*e.lineH
		if c.top+i == c.sel {
			paint.FillShape(gtx.Ops, e.Style.Selection, clip.Rect{Min: image.Pt(x, ry), Max: image.Pt(x+w, ry+e.lineH)}.Op())
		}
		lbl, det := fitCompletionRow(it.Label, it.Detail, cols-kinds)
		if kinds > 0 {
			ic := icons.Tag
			if it.Kind == KindSnippet {
				ic = icons.FileText
			}
			if it.Kind != KindOther {
				sz := min(e.lineH*3/5, kinds*adv)
				icons.Draw(gtx.Ops, ic, image.Rect(x+pad, ry+(e.lineH-sz)/2, x+pad+sz, ry+(e.lineH-sz)/2+sz), e.Style.GutterText)
			}
		}
		e.drawText(tgtx, label, lbl, float32(x+pad+kinds*adv), ry, text)
		if det != "" {
			used := kinds + utf8.RuneCountInString(lbl) + 2
			e.drawText(tgtx, label, det, float32(x+pad+used*adv), ry, dim)
		}
	}
}

// clipRunes cuts s to at most n runes, marking a cut with an ellipsis.
func clipRunes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	// A tab (and any other control character) has no glyph in a popup: show
	// it as spaces rather than a missing-glyph box.
	if strings.ContainsAny(s, "\t\r\n\v\f") {
		s = strings.Map(func(r rune) rune {
			if r < ' ' {
				return ' '
			}
			return r
		}, strings.ReplaceAll(s, "\t", "    "))
	}
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:max(n-1, 0)]) + "…"
}

// fitCompletionRow fits a label and its detail into cols columns (two
// columns apart). What does not fit ends with an ellipsis. The detail keeps
// a share: when both are too long it gets at most a third of the columns but
// never less than what the label leaves, so a long label does not push the
// detail out; a detail that would get fewer than four columns is dropped.
func fitCompletionRow(label, detail string, cols int) (string, string) {
	lw := utf8.RuneCountInString(label)
	if detail == "" {
		return clipRunes(label, cols), ""
	}
	dw := utf8.RuneCountInString(detail)
	if lw+2+dw <= cols {
		return label, detail
	}
	// The label first, up to what leaves the detail its share.
	share := min(dw, max(cols/3, 4))
	lroom := cols - 2 - share
	if lw <= lroom || lroom < 4 {
		// The label fits whole (the detail takes the rest), or the room is
		// too small to share: the label alone.
		if lw <= lroom {
			return label, clipRunes(detail, cols-lw-2)
		}
		return clipRunes(label, cols), ""
	}
	return clipRunes(label, lroom), clipRunes(detail, share)
}
