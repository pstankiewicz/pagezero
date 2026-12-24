package ui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"pagezero/internal/i18n"
	"pagezero/internal/theme"
	"pagezero/internal/ui/icons"
	"pagezero/internal/ui/kit"
	"pagezero/internal/ui/motion"
)

// Toasts are the notifications of the window: a small stack of cards at the
// bottom right, above the status bar, newest on top. A toast says how a
// long action ended (a build with errors, an export, a recording, a Git
// push), why an outside tool failed, the progress of work that takes long,
// or a hint of the next step. It has an icon by kind, one line (wrapped
// when long), an optional detail, up to two actions and a close button.
//
// Info and success toasts close by themselves after a few seconds, a
// warning after a little longer; errors, hints and progress stay until
// closed. While the pointer is over the stack or the stack has the
// keyboard, no toast closes. Nothing here runs a timer or a loop: a frame
// asks for one more frame at the earliest deadline, so an idle window with
// toasts draws exactly once per toast that closes.
//
// The status bar keeps short messages; the middle of the bar leaves out a
// message a visible toast already says.

type toastKind uint8

const (
	toastInfo toastKind = iota
	toastSuccess
	toastWarning
	toastError
)

// Lifetimes of the toasts that close by themselves.
var (
	toastLifeInfo    = 5 * time.Second
	toastLifeWarning = 8 * time.Second
	// toastResume is the least time a toast stays after the pointer
	// leaves the stack.
	toastResume = 1500 * time.Millisecond
)

const (
	// toastMaxShown is how many toasts are visible; older ones wait.
	toastMaxShown = 3
	// toastMaxKept bounds the toasts kept; the oldest go first.
	toastMaxKept = 12
	// toastMaxActs is the most actions a toast has.
	toastMaxActs = 2
	// toastMaxText bounds the text and detail of a toast, in bytes.
	toastMaxText = 400
)

// toastAct is a button of a toast. The toast closes before the action runs.
type toastAct struct {
	label   string
	act     func()
	primary bool // the main action: the accent fill
	// danger marks an action that loses the user's work. The keyboard never
	// starts on it (Focus Notifications picks the safe primary instead).
	danger bool
}

// notice is what a caller says about a toast.
type notice struct {
	kind   toastKind
	key    string // a toast with the same key is replaced ("" for none)
	text   string
	detail string
	acts   []toastAct
	sticky bool // stays until closed, whatever its kind
	icon   icons.Icon
	// task ties the toast to a running operation (progress): it shows the
	// task's progress and closes when the task ends.
	task string
	// onClose runs when the user closes the toast (the x, Escape), not
	// when it closes by itself or by an action.
	onClose func()
	// hint is the ID of the hint a hint toast shows, hintTr the language
	// of its text.
	hint   string
	hintTr *i18n.Localizer
}

// toast is a notification in the stack.
type toast struct {
	notice
	id   uint64
	life time.Duration // 0: stays until closed
	due  time.Time     // when it closes; zero until shown and while paused
	left time.Duration // the time it had left when paused
	btns [toastMaxActs]btnState
	cls  btnState
	rect image.Rectangle // drawn here in the last frame (window coordinates)
	// The wrapped lines of the text and the detail, made again only when
	// the text or the width changes, so a frame does not shape them.
	lines, dlines []string
	lkey          wrapKey
	ltext         string
	// in slides and fades the toast in when it shows and out when it
	// closes; gone marks a closed toast that is fading out.
	in   motion.Value
	gone bool
}

// toastUI is the stack.
type toastUI struct {
	list   []*toast // oldest first
	nextID uint64
	// inFrame is set while a frame builds toasts (toastFrame): the frame
	// that is running shows them, so no new frame is asked for. A wake from
	// the first frame made the window draw an extra frame at start-up and
	// raised its peak memory by about 10 MB.
	inFrame bool
	area    hit
	hover   bool // the pointer is over the stack
	// The keyboard: focused says the stack has it, fsel the button in the
	// order of the visible toasts (newest first, each its actions then its
	// close button).
	tag      hit
	focused  bool
	focusReq bool
	prev     event.Tag // who held the keyboard before the stack took it
	fsel     int
	rect     image.Rectangle // the stack in the last frame
	// dlg is the box of the open dialog, set by its layout in this frame
	// (empty when none): the stack keeps clear of it.
	dlg image.Rectangle
	// dlgUsed is the dialog box the last frame kept the stack clear of.
	dlgUsed image.Rectangle
	// rightW is the width of the panel at the right edge of the window
	// (the tutorial), which the stack keeps clear of.
	rightW int
	// gridBottom is the bottom of the editors in the last frame (window
	// coordinates; 0: not known): the stack stays above the panels under
	// them (Problems, help).
	gridBottom int
	// leaving are closed toasts that fade out where they were (drawn, not
	// clickable); frames counts the first frames of the window, whose
	// toasts show at once (a transition there would draw extra frames at
	// start-up and raise the peak memory).
	leaving []*toast
	frames  int
	// hidden says the last frame kept the stack back because it could not
	// be placed clear of the open dialog (a short window): the clocks stop
	// and the stack shows again when the dialog closes.
	hidden bool
	// compact says the last frame drew only the newest toast as one line,
	// because the full stack would have covered the open dialog (B28-P1): the
	// clocks stop, and the keyboard reaches that toast's main action and its
	// close button.
	compact bool
}

// notify shows a toast and returns it.
func (s *state) notify(n notice) *toast {
	u := &s.toasts
	n.text, n.detail = capText(n.text, toastMaxText), capText(n.detail, toastMaxText)
	if len(n.acts) > toastMaxActs {
		n.acts = n.acts[:toastMaxActs]
	}
	if n.key != "" {
		// The new toast takes the old one's place at once.
		for i, t := range u.list {
			if t.key == n.key {
				u.list = append(u.list[:i], u.list[i+1:]...)
				break
			}
		}
	}
	u.nextID++
	t := &toast{notice: n, id: u.nextID}
	if !n.sticky && n.task == "" {
		switch n.kind {
		case toastInfo, toastSuccess:
			t.life = toastLifeInfo
		case toastWarning:
			t.life = toastLifeWarning
		}
	}
	u.list = append(u.list, t)
	if over := len(u.list) - toastMaxKept; over > 0 {
		u.list = append(u.list[:0], u.list[over:]...)
	}
	if s.wake != nil && !u.inFrame {
		s.wake()
	}
	return t
}

// capText cuts a text to at most n bytes at a rune boundary.
func capText(t string, n int) string {
	if len(t) <= n {
		return t
	}
	i := n
	for i > 0 && t[i]&0xC0 == 0x80 {
		i--
	}
	return t[:i] + "…"
}

// dropToastKey closes the toast with the key, if any.
func (s *state) dropToastKey(key string) {
	u := &s.toasts
	for i, t := range u.list {
		if t.key == key {
			u.list = append(u.list[:i], u.list[i+1:]...)
			u.leave(t)
			return
		}
	}
}

// toastByKey returns the toast with the key, or nil.
func (s *state) toastByKey(key string) *toast {
	for _, t := range s.toasts.list {
		if t.key == key {
			return t
		}
	}
	return nil
}

// closeToast closes a toast; byUser runs its onClose.
func (s *state) closeToast(t *toast, byUser bool) {
	u := &s.toasts
	for i, x := range u.list {
		if x == t {
			u.list = append(u.list[:i], u.list[i+1:]...)
			u.leave(t)
			if byUser && t.onClose != nil {
				t.onClose()
			}
			break
		}
	}
	if len(u.list) == 0 && u.focused {
		u.focused = false
		prev := u.prev
		u.prev = nil
		s.returnFocus(prev)
	}
}

// dismissToasts closes every toast (the Dismiss Notifications command).
func (s *state) dismissToasts() {
	for len(s.toasts.list) > 0 {
		s.closeToast(s.toasts.list[len(s.toasts.list)-1], true)
	}
}

// focusToasts gives the stack the keyboard (the Focus Notifications
// command): Tab and the arrows move between its buttons, Enter presses
// one, Escape closes the toast of the focused button.
func (s *state) focusToasts() {
	u := &s.toasts
	if len(u.list) == 0 {
		s.status = s.tr.T("toast_none")
		return
	}
	if s.dialogOpen() && !u.compact {
		// A dialog holds the keyboard; its toast buttons work with the mouse.
		// The compact toast of a small window is the exception (B28-P1): it
		// is placed clear of the dialog, so the keyboard may go to it.
		s.status = s.tr.T("status_close_dialog_first")
		return
	}
	if !u.focused && s.focusNow != &u.tag {
		u.prev = s.focusNow
	}
	u.focusReq, u.fsel = true, u.defaultFocus()
}

// defaultFocus is the button Focus Notifications starts on: the first
// primary action that is not destructive, else the first action that is not
// destructive, else the first button (a toast with only a danger action
// starts on its close button, so Enter never destroys work).
func (u *toastUI) defaultFocus() int {
	bs := u.buttons()
	first := -1
	for i, b := range bs {
		if b.act < 0 {
			continue
		}
		a := b.t.acts[b.act]
		if a.danger {
			continue
		}
		if a.primary {
			return i
		}
		if first < 0 {
			first = i
		}
	}
	if first >= 0 {
		return first
	}
	for i, b := range bs {
		if b.act < 0 {
			return i
		}
	}
	return 0
}

// shownToasts returns the visible toasts, newest first.
func (u *toastUI) shown() []*toast {
	n := min(len(u.list), toastMaxShown)
	out := make([]*toast, 0, n)
	for i := len(u.list) - 1; i >= len(u.list)-n; i-- {
		out = append(out, u.list[i])
	}
	return out
}

// toastTick runs the clock of the stack at now: it closes the toasts whose
// time is up, starts the clocks of toasts shown for the first time, holds
// them while paused, and returns the next deadline (zero: none).
func (u *toastUI) tick(now time.Time, paused bool) (next time.Time) {
	for {
		closed := false
		for _, t := range u.shown() {
			if !t.due.IsZero() && !now.Before(t.due) {
				u.remove(t)
				closed = true
				break
			}
		}
		if !closed {
			break
		}
	}
	for _, t := range u.shown() {
		if t.life <= 0 {
			continue
		}
		switch {
		case paused:
			if !t.due.IsZero() {
				t.left, t.due = max(t.due.Sub(now), 0), time.Time{}
			} else if t.left == 0 {
				t.left = t.life
			}
		case t.due.IsZero():
			d := t.life
			if t.left > 0 {
				d = max(t.left, toastResume)
			}
			t.due, t.left = now.Add(d), 0
		}
		if !t.due.IsZero() && (next.IsZero() || t.due.Before(next)) {
			next = t.due
		}
	}
	return next
}

func (u *toastUI) remove(t *toast) {
	for i, x := range u.list {
		if x == t {
			u.list = append(u.list[:i], u.list[i+1:]...)
			u.leave(t)
			return
		}
	}
}

// leave lets a closed toast that was on screen fade out (not under Reduce
// motion).
func (u *toastUI) leave(t *toast) {
	if t.rect.Empty() || t.gone || motion.Reduced() || len(u.leaving) >= 2*toastMaxShown {
		return
	}
	t.gone = true
	u.leaving = append(u.leaving, t)
}

// layoutLeaving draws the toasts that fade out and forgets the ones that
// are done.
func (s *state) layoutLeaving(gtx layout.Context) {
	u := &s.toasts
	if len(u.leaving) == 0 {
		return
	}
	pad := gtx.Dp(toastPad)
	keep := u.leaving[:0]
	for _, t := range u.leaving {
		v := t.in.Animate(gtx, false)
		if v <= 0 {
			continue
		}
		keep = append(keep, t)
		s.toastInOut(gtx, v, func() {
			bi := 0
			s.drawToast(gtx, t, t.rect, pad, &bi, -1)
		})
	}
	clear(u.leaving[len(keep):])
	u.leaving = keep
}

// toastInOut draws a toast that is v of the way in: faded and moved to
// the right by what is left.
func (s *state) toastInOut(gtx layout.Context, v float32, draw func()) {
	if v >= 1 {
		draw()
		return
	}
	fade := paint.PushOpacity(gtx.Ops, v)
	off := op.Offset(image.Pt(int((1-v)*float32(gtx.Dp(24))), 0)).Push(gtx.Ops)
	draw()
	off.Pop()
	fade.Pop()
}

// toastStyle is the icon and its colour for a kind.
func toastStyle(k toastKind) (icons.Icon, color.NRGBA) {
	t := tok()
	switch k {
	case toastSuccess:
		return icons.CircleCheck, t.OK
	case toastWarning:
		return icons.TriangleAlert, t.Warning
	case toastError:
		return icons.CircleX, t.Error
	}
	return icons.Info, t.Info
}

// Sizes of a toast, in dp.
const (
	toastW     unit.Dp = 380
	toastPad   unit.Dp = 12
	toastGap   unit.Dp = 8
	toastLine  unit.Dp = 18
	toastMaxLn         = 12
)

var toastTextSp = unit.Sp(13)

// toastButtons are the buttons of the visible toasts in keyboard order.
type toastBtnRef struct {
	t   *toast
	act int // -1: the close button
}

func (u *toastUI) buttons() []toastBtnRef {
	var out []toastBtnRef
	for _, t := range u.shown() {
		if u.compact {
			// One line: the main action and the close button of the newest.
			if i := t.compactAct(); i >= 0 {
				out = append(out, toastBtnRef{t, i})
			}
			return append(out, toastBtnRef{t, -1})
		}
		for i := range t.acts {
			out = append(out, toastBtnRef{t, i})
		}
		out = append(out, toastBtnRef{t, -1})
	}
	return out
}

// compactAct is the action a compact toast keeps: the main one, else the
// first that does not lose work; -1 for none.
func (t *toast) compactAct() int {
	best := -1
	for i, a := range t.acts {
		if a.danger {
			continue
		}
		if a.primary {
			return i
		}
		if best < 0 {
			best = i
		}
	}
	return best
}

// pressToast runs a button of a toast.
func (s *state) pressToast(b toastBtnRef) {
	if b.act < 0 {
		s.closeToast(b.t, true)
		return
	}
	act := b.t.acts[b.act].act
	s.closeToast(b.t, false)
	if act != nil {
		act()
	}
}

// toastKeys handles the keyboard of the stack.
func (s *state) toastKeys(gtx layout.Context) {
	u := &s.toasts
	if u.focusReq {
		u.focusReq = false
		gtx.Execute(key.FocusCmd{Tag: &u.tag})
		u.focused = true
	}
	fs := []event.Filter{key.FocusFilter{Target: &u.tag}}
	for _, n := range []key.Name{key.NameEscape, key.NameReturn, key.NameEnter, key.NameSpace, key.NameTab, key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow} {
		fs = append(fs, key.Filter{Focus: &u.tag, Name: n, Optional: key.ModShift})
	}
	for {
		ev, ok := gtx.Event(fs...)
		if !ok {
			break
		}
		switch ev := ev.(type) {
		case key.FocusEvent:
			u.focused = ev.Focus
		case key.Event:
			if ev.State != key.Press {
				continue
			}
			bs := u.buttons()
			if len(bs) == 0 {
				continue
			}
			u.fsel = min(max(u.fsel, 0), len(bs)-1)
			switch ev.Name {
			case key.NameEscape:
				s.closeToast(bs[u.fsel].t, true)
				if len(u.list) == 0 {
					return
				}
			case key.NameReturn, key.NameEnter, key.NameSpace:
				s.pressToast(bs[u.fsel])
				if len(u.list) == 0 {
					return
				}
			case key.NameTab:
				if ev.Modifiers&key.ModShift != 0 {
					u.fsel = (u.fsel + len(bs) - 1) % len(bs)
				} else {
					u.fsel = (u.fsel + 1) % len(bs)
				}
			case key.NameLeftArrow, key.NameUpArrow:
				u.fsel = (u.fsel + len(bs) - 1) % len(bs)
			case key.NameRightArrow, key.NameDownArrow:
				u.fsel = (u.fsel + 1) % len(bs)
			}
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

// layoutToasts draws the stack over the window, above the status bar.
func (s *state) layoutToasts(gtx layout.Context) {
	s.toastFrame(gtx)
	u := &s.toasts
	dlg := u.dlg
	u.dlg, u.dlgUsed = image.Rectangle{}, dlg
	if u.frames < 3 {
		u.frames++
	}
	s.layoutLeaving(gtx)
	s.toastKeys(gtx)
	for _, pe := range areaEvents(gtx, &u.area, pointer.Enter|pointer.Leave|pointer.Cancel, false) {
		switch pe.Kind {
		case pointer.Enter:
			u.hover = true
		case pointer.Leave, pointer.Cancel:
			u.hover = false
		}
	}
	if len(u.list) == 0 {
		u.hover, u.hidden, u.compact, u.rect = false, false, false, image.Rectangle{}
		return
	}
	// A popup the user is reading (the hover card, the completion list) is
	// drawn by the editor, under the toasts: the stack waits, clocks stopped,
	// and shows again when the popup closes.
	popup := s.ed.HoverShown() || s.ed.CompletionOpen()
	if next := u.tick(gtx.Now, u.hover || u.focused || u.hidden || u.compact || popup); !next.IsZero() {
		gtx.Execute(op.InvalidateCmd{At: next})
	}
	if popup {
		u.hover, u.compact, u.hidden, u.rect = false, false, true, image.Rectangle{}
		return
	}
	shown := u.shown()
	if len(shown) == 0 {
		return
	}
	win := gtx.Constraints.Max
	margin := gtx.Dp(theme.Space3)
	right := win.X - margin - u.rightW
	w := min(gtx.Dp(toastW), right-margin)
	if w < gtx.Dp(160) {
		return
	}
	pad, gap := gtx.Dp(toastPad), gtx.Dp(toastGap)
	// Heights first: the stack grows upwards from the corner, the newest
	// at the top.
	hs := make([]int, len(shown))
	total := 0
	for i, t := range shown {
		hs[i] = s.toastHeight(gtx, t, w)
		total += hs[i]
	}
	total += gap * (len(shown) - 1)
	bottom := win.Y - gtx.Dp(statusBarDp) - margin
	if gb := u.gridBottom; gb > 0 && gb-margin < bottom {
		bottom = min(bottom, max(gb-margin, total+margin))
	}
	top := max(bottom-total, margin)
	u.rect = toastClearOf(image.Rect(right-w, top, right, bottom), dlg, margin)
	u.hidden, u.compact = false, false
	if !dlg.Empty() && u.rect.Overlaps(dlg) {
		if quietStack(shown) {
			// No room beside or above the dialog: a plain note over its
			// buttons is worse than a note that waits, so the stack waits
			// (B27-N3).
			u.rect, u.hidden = image.Rectangle{}, true
			return
		}
		// A toast with a button, a warning or an error must not wait, and
		// must not cover the dialog either: the newest shrinks to one line
		// in the free strip above the status bar (B28-P1).
		u.compact = true
		shown = shown[:1]
		ch := kit.Height(gtx, kit.Small) + 2*gtx.Dp(3)
		cb := win.Y - gtx.Dp(statusBarDp) - gtx.Dp(2)
		hs = []int{ch}
		u.rect = toastClearOf(image.Rect(right-w, cb-ch, right, cb), dlg, margin)
	}
	top, bottom = u.rect.Min.Y, u.rect.Max.Y
	right = u.rect.Max.X

	// The stack is one pointer area holding the cards' buttons, so the
	// pointer over any part of it pauses the clocks.
	st := clip.Rect(u.rect).Push(gtx.Ops)
	pointer.CursorDefault.Add(gtx.Ops)
	event.Op(gtx.Ops, &u.area)
	event.Op(gtx.Ops, &u.tag)
	bs := u.buttons()
	fsel := -1
	if u.focused && len(bs) > 0 {
		fsel = min(max(u.fsel, 0), len(bs)-1)
	}
	bi := 0
	y := top
	for i, t := range shown {
		r := image.Rect(u.rect.Min.X, y, u.rect.Max.X, y+hs[i])
		t.rect = r
		if u.frames < 3 {
			t.in.Snap(true)
		}
		changed := false
		s.toastInOut(gtx, t.in.Animate(gtx, true), func() { changed = s.drawToast(gtx, t, r, pad, &bi, fsel) })
		if changed {
			break // a button changed the list
		}
		y += hs[i] + gap
	}
	st.Pop()
}

// toastReserve is the height at the bottom of the window that a dialog leaves
// to the toast stack of the last frame (0 when there is none), so a toast
// never covers the dialog's buttons (ux-principles 3.3, 5.3).
func (s *state) toastReserve(gtx layout.Context) int {
	h := s.toasts.rect.Dy()
	if h <= 0 {
		return 0
	}
	margin := gtx.Dp(theme.Space3)
	return h + 2*margin + gtx.Dp(statusBarDp)
}

// quietStack says every toast can wait until a dialog closes: a hint, or a
// plain note (information or success with no action).
func quietStack(shown []*toast) bool {
	for _, t := range shown {
		if t.hint != "" {
			continue // a hint of the next step can wait
		}
		if len(t.acts) > 0 || (t.kind != toastInfo && t.kind != toastSuccess) {
			return false
		}
	}
	return true
}

// toastClearOf moves the stack r so that it does not cover the dialog box
// dlg: left of it when there is room, else above it, else (a dialog that
// fills the window) where it was.
func toastClearOf(r, dlg image.Rectangle, margin int) image.Rectangle {
	if dlg.Empty() || !r.Overlaps(dlg) {
		return r
	}
	w, h := r.Dx(), r.Dy()
	if x := dlg.Min.X - margin; x-w >= margin {
		return image.Rect(x-w, r.Min.Y, x, r.Max.Y)
	}
	if y := dlg.Min.Y - margin; y-h >= margin {
		return image.Rect(r.Min.X, y-h, r.Max.X, y)
	}
	return r
}

// toastLines wraps the text and the detail of a toast for the width w.
func (s *state) toastLines(gtx layout.Context, t *toast, w int) (text, detail []string) {
	tw := w - 2*gtx.Dp(toastPad) - gtx.Dp(16) - gtx.Dp(toastGap) - gtx.Dp(24)
	k := wrapKey{w: tw, max: toastMaxLn, sp: toastTextSp, ppsp: gtx.Metric.PxPerSp}
	if t.lines != nil && k == t.lkey && t.ltext == t.text {
		return t.lines, t.dlines
	}
	t.lkey, t.ltext = k, t.text
	t.lines = s.wrapW(gtx, t.text, toastTextSp, tw, toastMaxLn)
	t.dlines = nil
	if t.detail != "" {
		t.dlines = s.wrapW(gtx, t.detail, shellTextSp, tw, toastMaxLn)
	}
	return t.lines, t.dlines
}

// toastHeight is the height of a toast drawn w wide.
func (s *state) toastHeight(gtx layout.Context, t *toast, w int) int {
	text, detail := s.toastLines(gtx, t, w)
	h := 2*gtx.Dp(toastPad) + len(text)*gtx.Dp(toastLine)
	if len(detail) > 0 {
		h += gtx.Dp(2) + len(detail)*gtx.Dp(16)
	}
	if t.task != "" {
		h += gtx.Dp(toastGap) + gtx.Dp(4)
	}
	if len(t.acts) > 0 {
		h += gtx.Dp(toastGap) + kit.Height(gtx, kit.Small)
	}
	return h
}

// drawToast draws a toast at r and handles its buttons; it reports
// whether a button changed the stack.
func (s *state) drawToast(gtx layout.Context, t *toast, r image.Rectangle, pad int, bi *int, fsel int) bool {
	kit.Card(gtx.Ops, gtx, r)
	if s.toasts.compact && !t.gone {
		return s.drawToastCompact(gtx, t, r, bi, fsel)
	}
	ic, col := toastStyle(t.kind)
	if t.icon != icons.None {
		ic = t.icon
	}
	isz := gtx.Dp(16)
	x := r.Min.X + pad
	y := r.Min.Y + pad
	lineH := gtx.Dp(toastLine)
	ibox := image.Rect(x, y+(lineH-isz)/2, x+isz, y+(lineH-isz)/2+isz)
	if t.task != "" {
		s.spinIcon(gtx, icons.LoaderCircle, ibox, tok().Accent)
	} else {
		icons.Draw(gtx.Ops, ic, ibox, col)
	}
	tx := x + isz + gtx.Dp(toastGap)
	tw := r.Max.X - pad - gtx.Dp(24) - tx
	text, detail := s.toastLines(gtx, t, r.Dx())
	ty := y + max((lineH-s.textH(gtx, toastTextSp))/2, 0)
	for i, l := range text {
		s.drawText(gtx, image.Pt(tx, ty+i*lineH), l, toastTextSp, tok().Text, tw)
	}
	y += len(text) * lineH
	if len(detail) > 0 {
		y += gtx.Dp(2)
		for i, l := range detail {
			s.drawText(gtx, image.Pt(tx, y+i*gtx.Dp(16)), l, shellTextSp, tok().TextSecondary, tw)
		}
		y += len(detail) * gtx.Dp(16)
	}
	if t.task != "" {
		y += gtx.Dp(toastGap)
		s.progressBar(gtx, image.Rect(tx, y, r.Max.X-pad, y+gtx.Dp(4)), s.taskFrac(t.task))
		y += gtx.Dp(4)
	}
	changed := false
	if len(t.acts) > 0 {
		y += gtx.Dp(toastGap)
		bx := tx
		bh := kit.Height(gtx, kit.Small)
		for i, a := range t.acts {
			spec := btnSpec{label: a.label, size: kit.Small, noTip: true, focused: *bi == fsel}
			if a.primary {
				spec.variant = kit.Primary
			}
			bw := s.btnW(gtx, spec)
			if t.gone {
				s.paintBtn(gtx, image.Rect(bx, y, bx+bw, y+bh), spec, false, false)
			} else if s.btn(gtx, &t.btns[i], image.Rect(bx, y, bx+bw, y+bh), spec) && !changed {
				s.pressToast(toastBtnRef{t, i})
				changed = true
			}
			bx += bw + gtx.Dp(6)
			*bi++
		}
	}
	side := gtx.Dp(22)
	cr := image.Rect(r.Max.X-pad/2-side, r.Min.Y+pad/2, r.Max.X-pad/2, r.Min.Y+pad/2+side)
	spec := btnSpec{icon: icons.X, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("btn_close"), focused: *bi == fsel, tipAbove: true}
	if t.gone {
		s.paintBtn(gtx, cr, spec, false, false)
	} else if s.btn(gtx, &t.cls, cr, spec) && !changed {
		s.closeToast(t, true)
		changed = true
	}
	*bi++
	return changed
}

// drawToastCompact draws a toast as one line: the icon, the text cut with an
// ellipsis (and how many more toasts wait), its main action and the close
// button. The card is drawn already.
func (s *state) drawToastCompact(gtx layout.Context, t *toast, r image.Rectangle, bi *int, fsel int) bool {
	ic, col := toastStyle(t.kind)
	if t.icon != icons.None {
		ic = t.icon
	}
	gap := gtx.Dp(toastGap)
	isz := gtx.Dp(16)
	x := r.Min.X + gap
	ibox := image.Rect(x, r.Min.Y+(r.Dy()-isz)/2, x+isz, r.Min.Y+(r.Dy()-isz)/2+isz)
	if t.task != "" {
		s.spinIcon(gtx, icons.LoaderCircle, ibox, tok().Accent)
	} else {
		icons.Draw(gtx.Ops, ic, ibox, col)
	}
	side := gtx.Dp(22)
	right := r.Max.X - gtx.Dp(3)
	changed := false
	cr := image.Rect(right-side, r.Min.Y+(r.Dy()-side)/2, right, r.Min.Y+(r.Dy()-side)/2+side)
	right = cr.Min.X - gtx.Dp(4)
	type btnAt struct {
		i  int
		r  image.Rectangle
		sp btnSpec
	}
	var act *btnAt
	if i := t.compactAct(); i >= 0 {
		a := t.acts[i]
		spec := btnSpec{label: a.label, size: kit.Small, noTip: true, focused: *bi == fsel}
		if a.primary {
			spec.variant = kit.Primary
		}
		bw := min(s.btnW(gtx, spec), max(right-ibox.Max.X-gap-gtx.Dp(60), 0))
		bh := kit.Height(gtx, kit.Small)
		act = &btnAt{i, image.Rect(right-bw, r.Min.Y+(r.Dy()-bh)/2, right, r.Min.Y+(r.Dy()-bh)/2+bh), spec}
		right = act.r.Min.X - gtx.Dp(6)
	}
	text := t.text
	if more := len(s.toasts.list) - 1; more > 0 {
		text += "  +" + itoa(more)
	}
	tx := ibox.Max.X + gap
	ty := r.Min.Y + max((r.Dy()-s.textH(gtx, toastTextSp))/2, 0)
	s.drawText(gtx, image.Pt(tx, ty), text, toastTextSp, tok().Text, max(right-tx, 0))
	if act != nil {
		if s.btn(gtx, &t.btns[act.i], act.r, act.sp) {
			s.pressToast(toastBtnRef{t, act.i})
			changed = true
		}
		*bi++
	}
	spec := btnSpec{icon: icons.X, variant: kit.Ghost, size: kit.Small, tip: s.tr.T("btn_close"), focused: *bi == fsel, tipAbove: true}
	if s.btn(gtx, &t.cls, cr, spec) && !changed {
		s.closeToast(t, true)
		changed = true
	}
	*bi++
	return changed
}

// progressBar draws a thin bar at r: filled to frac (0 to 1), or, for a
// negative frac (the amount of work is not known), a short piece that
// moves while frames come (the spinner of the same toast asks for them).
func (s *state) progressBar(gtx layout.Context, r image.Rectangle, frac float64) {
	rad := r.Dy() / 2
	kit.FillRRect(gtx.Ops, r, rad, tok().Border)
	if frac >= 0 {
		w := int(float64(r.Dx()) * min(frac, 1))
		if w > 0 {
			kit.FillRRect(gtx.Ops, image.Rect(r.Min.X, r.Min.Y, r.Min.X+max(w, r.Dy()), r.Max.Y), rad, tok().AccentFill)
		}
		return
	}
	piece := r.Dx() / 4
	span := r.Dx() + piece
	off := int(gtx.Now.UnixMilli()%1500) * span / 1500
	pr := image.Rect(r.Min.X+off-piece, r.Min.Y, r.Min.X+off, r.Max.Y).Intersect(r)
	kit.FillRRect(gtx.Ops, pr, rad, tok().AccentFill)
}
