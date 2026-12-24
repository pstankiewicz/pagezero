package vim

import (
	"strings"
	"time"

	"pagezero/internal/editor/buffer"
	"pagezero/internal/search"
)

// Mode is a Vim mode.
type Mode uint8

const (
	Normal Mode = iota
	Insert
	Replace
	Visual
	VisualLine
	VisualBlock
	CmdLine
	OpPending
)

// Shape is the shape of the caret a mode asks for.
type Shape uint8

const (
	ShapeBlock Shape = iota
	ShapeBar
	ShapeUnderline
)

// FoldOp is a folding command (zo, zc, za, zR, zM, zv, zd, zE).
type FoldOp uint8

const (
	FoldOpen FoldOp = iota
	FoldClose
	FoldToggle
	FoldOpenAll
	FoldCloseAll
	FoldDelete    // zd: delete the fold made by hand at the line
	FoldDeleteAll // zE: delete every fold made by hand
)

// Command is an ex command or a key that the IDE carries out: ":w", ":e",
// ":build", a palette command, "gd", "K", the window commands of Ctrl-W ...
type Command struct {
	// Name is the canonical name ("write", "quit", "edit", "split", "build",
	// "definition", "help" ...) or, with Palette, the identifier of an IDE
	// command.
	Name    string
	Args    string
	Bang    bool
	Palette bool
	// Line1 and Line2 are the 1-based range the command was given; Range
	// reports whether there was one.
	Line1, Line2 int
	Range        bool
}

// LineMover is a Host that can move lines as one step, so that what is tied
// to them (bookmarks, breakpoints, folds) goes with them: MoveLines moves the
// lines first..last (0-based) so that they begin at line to and reports
// whether the text changed. :m uses it when the host has it.
type LineMover interface {
	MoveLines(first, last, to int) bool
}

// Host is the editor view a Machine works on.
type Host interface {
	// Buffer returns the text.
	Buffer() *buffer.Buffer
	// Sels returns the cursors, ascending, and the index of the primary one.
	Sels() ([]buffer.Sel, int)
	// SetSels replaces the cursors and scrolls the primary one into view.
	SetSels(sels []buffer.Sel, primary int)
	// Edit replaces [start, end) with text as one change of the undo
	// history, without moving the cursors.
	Edit(start, end int, text []byte)
	// Type, Newline, DeleteBack and DeleteForward are the editing keys of
	// insert mode at every cursor: typed text, Enter with the indentation of
	// the line, Backspace and Delete.
	Type(text string)
	Newline()
	DeleteBack()
	DeleteForward()
	// Undo and Redo step through the history; they report false when there
	// was nothing to do.
	Undo() bool
	Redo() bool
	// View returns the first visible line and the number of lines that fit.
	View() (top, rows int)
	// SetTop scrolls so that line is the first visible one.
	SetTop(line int)
	// StepVisible moves n visible lines from line, over folds.
	StepVisible(line, n int) int
	// Fold opens or closes folds at line.
	Fold(op FoldOp, line int)
	// FoldRange makes a fold of the lines l1 to l2 (0-based) and closes it
	// (zf); it reports false when the lines cannot be a fold.
	FoldRange(l1, l2 int) bool
	// TabWidth returns the width of a tab in columns.
	TabWidth() int
	// Lang returns the language of the text ("asm", "basic", "c" ...) and
	// Path the file ("" for an unsaved one).
	Lang() string
	Path() string
	// CompletionOpen reports whether the completion popup is open;
	// CompletionKey gives it a key (Up, Down, Enter, Esc) and reports whether
	// it took it; Complete asks for completions.
	CompletionOpen() bool
	CompletionKey(k Key) bool
	Complete()
	// SetClipboard writes the system clipboard; ReadClipboard reads it and
	// calls f with the text, maybe later (the clipboard can be slow).
	SetClipboard(text string)
	ReadClipboard(f func(text string))
	// Highlight shows the matches of m on the screen (nil: none).
	Highlight(m *search.Matcher)
	// Command asks the IDE to carry out a command.
	Command(c Command)
	// Format re-indents src, the lines of a range; false leaves it to the
	// Vim mode's own indenting.
	Format(src []byte) ([]byte, bool)
}

// ScreenHost is a Host whose view can wrap lines: gj and gk then move by
// screen rows instead of lines.
type ScreenHost interface {
	// StepScreen moves n screen rows (negative: up) from offset pos and
	// returns the new offset; ok is false when lines are not wrapped.
	StepScreen(pos, n int) (int, bool)
}

// AutoNumberHost is a Host that numbers the lines o and O open in BASIC.
type AutoNumberHost interface {
	// AutoNumber returns the line number and the blank for a line opened
	// below (above with above) the line that starts at offset off; "" for
	// none.
	AutoNumber(off int, above bool) string
}

// Shared is the Vim state of a window, shared by every editor view.
type Shared struct {
	Opt  Options
	regs registers
	// ideKeys are the letters whose Ctrl key goes to the IDE (ide_keys).
	ideKeys [26]bool
	maps    []mapping

	lastSearch  string       // the last search pattern
	searchDir   int          // 1 forward (/), -1 backward (?)
	lastOff     searchOffset // the offset of the last search ("e", "s+1" ...)
	noHL        bool         // :nohlsearch until the next search
	lastSub     string       // the replacement of the last :s
	lastSubPat  string
	lastSubFlag string
	// Shell runs the commands of "!" and ":!" (RunShell unless a test
	// replaces it); lastFilter is the last command it ran, which "!!" and "."
	// run again.
	Shell      ShellFunc
	lastFilter string
	// Wake, when set, makes Shell run on a goroutine: Wake is called from
	// it when the command ends (the window redraws and calls PollShell).
	// Nil runs the command inside the key that started it.
	Wake func()

	findChar   rune // the last f, t, F or T
	findKind   rune
	dot        dotCmd
	marks      map[rune]globalMark
	bufs       map[*buffer.Buffer]*bufState
	exHist     []string
	searchHist []string
	// commands are the identifiers of the IDE's commands (lower case), which
	// the command line runs as ":name".
	commands map[string]string
	// Now is the clock of the mapping timeout.
	Now func() time.Time
}

// NewShared returns the state of a window with Vim's defaults.
func NewShared() *Shared {
	return &Shared{
		Opt: DefaultOptions(), searchDir: 1, Now: time.Now, Shell: RunShell,
		marks: map[rune]globalMark{}, bufs: map[*buffer.Buffer]*bufState{},
	}
}

// SetCommands tells the command line the identifiers of the IDE's commands.
func (sh *Shared) SetCommands(ids []string) {
	sh.commands = make(map[string]string, len(ids))
	for _, id := range ids {
		sh.commands[strings.ToLower(id)] = id
	}
}

// inKey is a key waiting to be processed: noremap keys skip the mappings;
// macro keys came from a register, end marks the end of a repeat.
type inKey struct {
	k       Key
	noremap bool
	macro   bool
}

// keyEndRepeat ends the keys a "." put in the input (never typed).
const keyEndRepeat = keyLast + 1

// maxQueue bounds the keys waiting in the input (a macro that calls itself
// with a count, for example).
const maxQueue = 1 << 20

// maxMapDepth bounds the mappings expanded for one typed key (Vim's
// 'maxmapdepth').
const maxMapDepth = 1000

// Machine is the Vim state of one editor view.
type Machine struct {
	sh  *Shared
	h   Host
	buf *buffer.Buffer
	bs  *bufState

	unlisten func()
	mode     Mode

	in      inQueue
	waiting bool // a mapping may continue: wait for a key or the timeout
	due     time.Time
	flush   bool
	running bool

	pend []Key // the normal mode command typed so far

	// The command being run: its keys for ".", where the undo history was
	// when it began, and whether it changed the text.
	rec       []Key
	recCount  int
	recReg    byte
	recVis    *visRegion
	undoStart int
	changed   bool
	repeating int

	vis     visState
	lastVis visState
	hasLast bool

	ins insState
	cl  cmdLine
	cf  *confirmState

	macro     byte // the register being recorded, 0 for none
	macroKeys []Key

	jumps   []int
	jumpIdx int
	want    int // the display column j and k keep; wantEnd after $
	wantEnd bool

	msg    Msg
	hasMsg bool

	// track records the first offset that Undo or Redo changed.
	track    bool
	trackMin int

	txt text

	lastComp  *compiled // the last pattern compiled
	lastMacro byte      // the register @@ runs
	visOp     bool      // an operator works on what visual mode selected

	job *shellJob // the command running in the background

	lms     []*lineMarks // lines :g and :normal still have to visit
	glob    *globalState // what the commands of :g report
	exDepth int
}

// dotCmd is the last change, for ".": its keys without register and count,
// and the size of the visual selection it worked on.
type dotCmd struct {
	keys  []Key
	count int
	reg   byte
	vis   *visRegion
}

// New returns the Vim state of a view, in normal mode.
func New(h Host, sh *Shared) *Machine {
	m := &Machine{sh: sh, h: h, buf: h.Buffer(), want: -1}
	m.bs = sh.attach(m.buf)
	m.unlisten = m.buf.AddOnChange(m.onChange)
	m.normalizeCursor()
	return m
}

// Close detaches the machine from its buffer.
func (m *Machine) Close() {
	m.CancelShell()
	if m.unlisten != nil {
		m.unlisten()
		m.unlisten = nil
		m.sh.detach(m.buf)
	}
}

// Shared returns the window's Vim state.
func (m *Machine) Shared() *Shared { return m.sh }

// Mode returns the current mode; OpPending while an operator waits for its
// motion.
func (m *Machine) Mode() Mode {
	if (m.mode == Normal || m.isVisual()) && m.cf == nil && opPending(m.pend) {
		return OpPending
	}
	return m.mode
}

// InsertNormal reports the "(insert)" state of Ctrl-O in insert mode.
func (m *Machine) InsertNormal() bool { return m.ins.oneShot }

// Shape returns the caret shape of the mode.
func (m *Machine) Shape() Shape {
	switch m.Mode() {
	case Insert, CmdLine:
		return ShapeBar
	case Replace, OpPending:
		return ShapeUnderline
	}
	return ShapeBlock
}

// ShowCmd returns the keys of the command being typed.
func (m *Machine) ShowCmd() string {
	if len(m.pend) == 0 {
		return ""
	}
	return KeysString(m.pend)
}

// Recording returns the register a macro is being recorded into, 0 for none.
func (m *Machine) Recording() byte { return m.macro }

// Options returns the shared options.
func (m *Machine) Options() *Options { return &m.sh.Opt }

// TakeMsg returns and clears the last message.
func (m *Machine) TakeMsg() (Msg, bool) {
	msg, ok := m.msg, m.hasMsg
	m.msg, m.hasMsg = Msg{}, false
	return msg, ok
}

func (m *Machine) message(id MsgID, s string, n ...int) {
	m.msg = Msg{ID: id, S: s}
	if len(n) > 0 {
		m.msg.N = n[0]
	}
	if len(n) > 1 {
		m.msg.N2 = n[1]
	}
	m.hasMsg = true
}

// Deadline returns when Timeout should be called: a mapping may still
// continue with the next key.
func (m *Machine) Deadline() (time.Time, bool) { return m.due, m.waiting && m.sh.Opt.Timeout }

// Timeout ends the wait for a longer mapping: the keys typed so far run.
func (m *Machine) Timeout() {
	if !m.waiting {
		return
	}
	m.flush = true
	m.run()
	m.flush = false
}

// FeedText feeds the characters of typed text.
func (m *Machine) FeedText(s string) {
	for _, r := range s {
		m.Feed(charKey(r))
	}
}

// Feed processes one typed key.
func (m *Machine) Feed(k Key) {
	if m.macro != 0 {
		m.macroKeys = append(m.macroKeys, k)
	}
	if m.in.len() >= maxQueue {
		return
	}
	m.in.pushBack(inKey{k: k})
	m.run()
}

// FeedKeys runs keys as if typed, without mappings (":normal!").
func (m *Machine) FeedKeys(ks []Key, remap bool) {
	m.push(ks, !remap, false)
	m.run()
}

// push puts keys in front of the input, to run next.
func (m *Machine) push(ks []Key, noremap, macro bool) {
	if m.in.len()+len(ks) > maxQueue {
		m.in.clear()
		return
	}
	m.in.pushFront(ks, noremap, macro)
}

// inQueue is the input: keys typed and keys that mappings, macros and "."
// put in front of them. It is kept in reverse, so that putting keys in
// front costs only those keys (a "." in a long macro does not copy the
// macro).
type inQueue struct {
	rev []inKey // the next key is the last
}

func (q *inQueue) len() int         { return len(q.rev) }
func (q *inQueue) at(i int) *inKey  { return &q.rev[len(q.rev)-1-i] }
func (q *inQueue) clear()           { q.rev = q.rev[:0] }
func (q *inQueue) drop(n int)       { q.rev = q.rev[:len(q.rev)-n] }
func (q *inQueue) pushBack(k inKey) { q.rev = append([]inKey{k}, q.rev...) }

func (q *inQueue) pushFront(ks []Key, noremap, macro bool) {
	for i := len(ks) - 1; i >= 0; i-- {
		q.rev = append(q.rev, inKey{k: ks[i], noremap: noremap, macro: macro})
	}
}

func (m *Machine) run() {
	if m.running {
		return // keys pushed by a command run in the loop below
	}
	m.running = true
	defer func() { m.running = false }()
	m.waiting = false
	depth := 0
	for m.in.len() > 0 {
		ik := *m.in.at(0)
		if ik.k.R == keyEndRepeat {
			m.in.drop(1)
			m.repeating--
			continue
		}
		if !ik.noremap && !m.argPending() {
			mp, n, wait := m.matchMap()
			if wait {
				if !m.flush {
					m.waiting = true
					m.due = m.sh.Now().Add(time.Duration(m.sh.Opt.TimeoutLen) * time.Millisecond)
					return
				}
			}
			if mp != nil {
				// Mappings that expand to mappings without a key being
				// used up are recursive.
				depth++
				if depth > maxMapDepth {
					m.in.clear()
					m.message(MsgRecursiveMapping, "")
					m.reset()
					return
				}
				// Like macro keys, the keys of a mapping end when a command fails.
				m.in.drop(n)
				rhs := mp.rhs
				m.push(rhs, mp.noremap, true)
				if !mp.noremap && len(rhs) >= len(mp.lhs) && keysEqual(rhs[:len(mp.lhs)], mp.lhs) {
					for i := range mp.lhs {
						m.in.at(i).noremap = true
					}
				}
				continue
			}
		}
		m.in.drop(1)
		depth = 0
		if !m.dispatch(ik.k) && ik.macro {
			// A failing command ends the macro, as in Vim.
			for m.in.len() > 0 && m.in.at(0).macro {
				m.in.drop(1)
			}
		}
	}
}

// reset cancels whatever was being typed.
func (m *Machine) reset() {
	m.pend = m.pend[:0]
	if m.isVisual() {
		m.exitVisual()
	}
	if m.mode == CmdLine {
		m.cl = cmdLine{}
		m.mode = Normal
	}
}

// dispatch runs one key in the current mode. It reports false when the key
// failed (a beep in Vim).
func (m *Machine) dispatch(k Key) bool {
	if m.job != nil && (k.R == KeyEsc && k.Mod == 0 || k.Ctrl('c')) {
		return m.CancelShell()
	}
	if k.R == KeyNop && k.Mod == 0 {
		return true
	}
	if m.cf != nil {
		return m.confirmKey(k)
	}
	switch m.mode {
	case Insert, Replace:
		m.recKey(k)
		return m.insertKey(k)
	case CmdLine:
		return m.cmdKey(k)
	}
	return m.normalKey(k)
}

// recKey adds a key to the command being recorded for ".".
func (m *Machine) recKey(k Key) {
	if m.repeating == 0 && len(m.rec) < 1<<16 {
		m.rec = append(m.rec, k)
	}
}

func (m *Machine) isVisual() bool {
	return m.mode == Visual || m.mode == VisualLine || m.mode == VisualBlock
}

// ---- text access ----

// data returns the text (see text: it reads the buffer as needed).
func (m *Machine) data() *text {
	m.txt.b = m.buf
	return &m.txt
}

// cur returns the offset of the primary cursor (in visual mode the end of
// the selection the cursor is on).
func (m *Machine) cur() int {
	if m.isVisual() {
		return min(m.vis.cur, m.buf.Len())
	}
	sels, p := m.h.Sels()
	if len(sels) == 0 {
		return 0
	}
	return min(max(sels[p].Head, 0), m.buf.Len())
}

// setCur makes off the only cursor.
func (m *Machine) setCur(off int) {
	off = min(max(off, 0), m.buf.Len())
	m.h.SetSels([]buffer.Sel{{Anchor: off, Head: off}}, 0)
}

// normalizeCursor keeps the cursor on a character, as normal mode does: not
// on the line break of a line that has text.
func (m *Machine) normalizeCursor() {
	sels, p := m.h.Sels()
	if len(sels) == 0 {
		return
	}
	d := m.data()
	changed := false
	for i := range sels {
		s := &sels[i]
		h := clampNormal(d, s.Head)
		if h != s.Head || s.Anchor != h {
			s.Head, s.Anchor = h, h
			changed = true
		}
	}
	if changed {
		m.h.SetSels(sels, p)
	}
}

// clampNormal moves off off a line break onto the last character of its
// line.
func clampNormal(d *text, off int) int {
	off = min(max(off, 0), d.Len())
	ls := lineStart(d, off)
	if (off == d.Len() || d.At(off) == '\n') && off > ls {
		return prevRune(d, off)
	}
	return off
}

// onChange follows an edit of the buffer: jumps and the visual start move
// with the text, and Undo and Redo note where they changed it.
func (m *Machine) onChange(ed buffer.Edit) {
	if m.track {
		m.trackMin = min(m.trackMin, ed.Start)
	}
	for i := range m.jumps {
		m.jumps[i] = shiftOff(m.jumps[i], ed)
	}
	if m.isVisual() {
		m.vis.start = shiftOff(m.vis.start, ed)
		m.vis.cur = shiftOff(m.vis.cur, ed)
	}
	if m.hasLast {
		m.lastVis.start = shiftOff(m.lastVis.start, ed)
		m.lastVis.cur = shiftOff(m.lastVis.cur, ed)
	}
	for _, g := range m.lms {
		g.edit(ed)
	}
	if m.mode == Insert || m.mode == Replace {
		if !(ed.Deleted == 0 && ed.Start == m.ins.start) {
			m.ins.start = shiftOff(m.ins.start, ed) // typing at the start leaves it there
		}
	}
}

// shiftOff moves an offset with an edit: after it by its size, inside the
// replaced text to its start.
func shiftOff(p int, ed buffer.Edit) int {
	end := ed.Start + ed.Deleted
	switch {
	case p < ed.Start:
		return p
	case p >= end:
		return p + ed.Added - ed.Deleted
	}
	return ed.Start
}

// ---- small text helpers on the LF-normalised text ----

func lineStart(d *text, off int) int {
	off = min(max(off, 0), d.Len())
	for off > 0 && d.At(off-1) != '\n' {
		off--
	}
	return off
}

// lineEnd returns the offset of the line break that ends the line of off, or
// the length of the text.
func lineEnd(d *text, off int) int {
	off = min(max(off, 0), d.Len())
	for off < d.Len() && d.At(off) != '\n' {
		off++
	}
	return off
}

func nextRune(d *text, off int) int {
	if off >= d.Len() {
		return d.Len()
	}
	_, n := d.Rune(off)
	return off + max(n, 1)
}

func prevRune(d *text, off int) int {
	if off <= 0 {
		return 0
	}
	_, n := d.RuneBefore(off)
	return off - max(n, 1)
}

func isBlank(c byte) bool { return c == ' ' || c == '\t' }

// firstNonBlank returns the first non-blank of the line starting at ls (its
// end when it is all blanks).
func firstNonBlank(d *text, ls int) int {
	i := ls
	for i < d.Len() && isBlank(d.At(i)) {
		i++
	}
	return i
}

// lastChar returns the offset of the last character of the line of off, or
// its start when it is empty.
func lastChar(d *text, off int) int {
	ls, le := lineStart(d, off), lineEnd(d, off)
	if le == ls {
		return ls
	}
	return prevRune(d, le)
}

// dispCol returns the display column of off in the line starting at ls.
func dispCol(d *text, ls, off, ts int) int {
	col := 0
	for i := ls; i < off && i < d.Len() && d.At(i) != '\n'; {
		if d.At(i) == '\t' {
			col += ts - col%ts
			i++
			continue
		}
		_, n := d.Rune(i)
		i += max(n, 1)
		col++
	}
	return col
}

// offAtCol returns the offset of the character that covers display column col
// in the line starting at ls; past the end of the line, its end (pastEnd) or
// its last character.
func offAtCol(d *text, ls, col, ts int, pastEnd bool) int {
	c := 0
	i := ls
	for i < d.Len() && d.At(i) != '\n' {
		w := 1
		if d.At(i) == '\t' {
			w = ts - c%ts
		}
		if c+w > col {
			return i
		}
		c += w
		_, n := d.Rune(i)
		i += max(n, 1)
	}
	if pastEnd || i == ls {
		return i
	}
	return prevRune(d, i)
}

// strWidth returns the display width of s (no line breaks).
func strWidth(s string, ts int) int {
	col := 0
	for _, r := range s {
		if r == '\t' {
			col += ts - col%ts
		} else {
			col++
		}
	}
	return col
}

func keysEqual(a, b []Key) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (m *Machine) ts() int { return max(m.h.TabWidth(), 1) }
