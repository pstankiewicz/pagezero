package ide

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"pagezero/internal/debugger"
	"pagezero/internal/debuginfo"
	"pagezero/internal/watch"
)

// MaxWatches is the most watch expressions a project keeps.
const MaxWatches = 64

// Watches is the editable list of watch expressions of the project. It is
// saved in the project's session and outlives debug sessions; the debugger
// evaluates it at every stop. Safe for concurrent use.
type Watches struct {
	mu    sync.Mutex
	items []string
	seq   uint64
}

// Seq changes whenever the list changes.
func (w *Watches) Seq() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.seq
}

// List returns the expressions in order.
func (w *Watches) List() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string(nil), w.items...)
}

// Len is the number of expressions.
func (w *Watches) Len() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.items)
}

// checkWatch validates the text of a watch and returns it trimmed. The error
// is a *MsgError so that the UI can show it in its language.
func checkWatch(text string) (string, error) {
	text = strings.TrimSpace(text)
	if _, err := watch.Parse(text); err != nil {
		return "", watchMsg(err)
	}
	return text, nil
}

// watchMsg turns a watch error into a localisable one.
func watchMsg(err error) error {
	var we *watch.Error
	if errors.As(err, &we) {
		return msgErr("watchx_"+we.Code, we.Error(), we.Arg)
	}
	return err
}

// Add appends an expression. A duplicate is not added twice.
func (w *Watches) Add(text string) error {
	text, err := checkWatch(text)
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, x := range w.items {
		if x == text {
			return nil
		}
	}
	if len(w.items) >= MaxWatches {
		return msgErr("watchx_full", fmt.Sprintf("at most %d watches", MaxWatches), fmt.Sprint(MaxWatches))
	}
	w.items = append(w.items, text)
	w.seq++
	return nil
}

// Replace changes the expression at index i; an empty text removes it.
func (w *Watches) Replace(i int, text string) error {
	if strings.TrimSpace(text) == "" {
		w.Remove(i)
		return nil
	}
	text, err := checkWatch(text)
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if i >= 0 && i < len(w.items) {
		w.items[i] = text
		w.seq++
	}
	return nil
}

// Remove deletes the expression at index i.
func (w *Watches) Remove(i int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if i >= 0 && i < len(w.items) {
		w.items = append(w.items[:i], w.items[i+1:]...)
		w.seq++
	}
}

// Export returns the list to be saved in the session.
func (w *Watches) Export() []string { return w.List() }

// Restore replaces the list with saved texts (nil clears it). Texts that do
// not parse are dropped.
func (w *Watches) Restore(saved []string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.items = nil
	w.seq++
	for _, t := range saved {
		t = strings.TrimSpace(t)
		if _, err := watch.Parse(t); err == nil && len(w.items) < MaxWatches {
			w.items = append(w.items, t)
		}
	}
}

// cleanWatches keeps the saved texts that are sane: a cap on their number
// and length (the expressions are parsed when they are restored).
func cleanWatches(in []string) []string {
	var out []string
	for _, t := range in {
		t = strings.TrimSpace(t)
		if t != "" && len(t) <= watch.MaxExprLen && len(out) < MaxWatches {
			out = append(out, t)
		}
	}
	return out
}

// WatchRow is one evaluated watch of a stop.
type WatchRow struct {
	Expr  string
	Value string // the value as shown; empty with Err set
	// Err is the English text of what went wrong; ErrKey and ErrArg let the
	// UI say it in its own language.
	Err, ErrKey, ErrArg string
	// Changed is set when the value differs from the one at the previous stop.
	Changed bool
}

// watchEnv evaluates names against the debug information and the stopped
// machine.
type watchEnv struct {
	ctx  context.Context
	sess DebugSession
	info *debuginfo.Info
	regs debugger.Registers
	// live: the program runs, so the registers have no value (a read of the
	// memory stops it for a moment; the registers are those of the last stop).
	live bool
}

func (e *watchEnv) Symbol(name string) (watch.Sym, bool) {
	if e.info == nil {
		return watch.Sym{}, false
	}
	for _, v := range e.info.Variables {
		if v.Name == name {
			return watch.Sym{Addr: v.Addr, Size: v.Size}, true
		}
	}
	if s, ok := e.info.Lookup(name); ok {
		return watch.Sym{Addr: s.Addr}, true
	}
	return watch.Sym{}, false
}

func (e *watchEnv) Reg(name string) (uint16, bool) {
	if e.live {
		return 0, false
	}
	r := e.regs
	switch name {
	case "A":
		return uint16(r.A), true
	case "X":
		return uint16(r.X), true
	case "Y":
		return uint16(r.Y), true
	case "SP":
		return uint16(r.SP), true
	case "PC":
		return r.PC, true
	case "P":
		return uint16(r.P), true
	}
	return 0, false
}

func (e *watchEnv) Read(addr uint16, n int) ([]byte, error) {
	mv, err := e.sess.ReadMemory(e.ctx, debugger.BankCPU, addr, n)
	if err != nil {
		return nil, err
	}
	return mv.Data, nil
}

func (e *watchEnv) NameOf(addr uint16) string {
	if e.info == nil {
		return ""
	}
	if f, ok := e.info.FunctionAt(addr); ok {
		if off := int(addr) - int(f.Start); off > 0 {
			return fmt.Sprintf("%s+%d", f.Name, off)
		}
		return f.Name
	}
	if s, off, ok := e.info.Symbol(addr); ok && off < 0x100 {
		if off > 0 {
			return fmt.Sprintf("%s+%d", s.Name, off)
		}
		return s.Name
	}
	return ""
}

// watchMemo keeps the values of the previous stop, to mark what changed.
type watchMemo struct {
	mu   sync.Mutex
	seq  uint64 // the stop the cur values are from
	cur  map[string]string
	prev map[string]string
}

// rows returns the previous values for the stop seq, rotating the memo when
// the stop is a new one.
func (m *watchMemo) rotate(seq uint64) map[string]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cur == nil || seq != m.seq {
		m.prev, m.cur, m.seq = m.cur, map[string]string{}, seq
	}
	return m.prev
}

// step starts a new round of a running program: the values of the round
// before are the ones to compare with. The stop number of rotate is not
// involved, the program has not stopped.
func (m *watchMemo) step() map[string]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.prev, m.cur = m.cur, map[string]string{}
	return m.prev
}

func (m *watchMemo) set(expr, val string) {
	m.mu.Lock()
	m.cur[expr] = val
	m.mu.Unlock()
}

// fetchWatches evaluates the project's watch expressions at the stop.
func (d *Debug) fetchWatches(ctx context.Context, snap *Snapshot, live bool) {
	if d.watches == nil {
		return
	}
	list := d.watches.List()
	if len(list) == 0 {
		return
	}
	var prev map[string]string
	if live {
		prev = d.memo.step()
	} else {
		prev = d.memo.rotate(snap.Gen)
	}
	env := &watchEnv{ctx: ctx, sess: d.sess, info: d.dinfo(), regs: snap.Regs, live: live}
	for _, text := range list {
		row := WatchRow{Expr: text}
		x, err := watch.Parse(text)
		if err == nil {
			var r watch.Result
			if r, err = x.Eval(env); err == nil {
				row.Value = r.Text
			}
		}
		if err != nil {
			row.Err = err.Error()
			var we *watch.Error
			if errors.As(err, &we) {
				row.ErrKey, row.ErrArg = "watchx_"+we.Code, we.Arg
			}
			row.Value = ""
		}
		key := row.Value
		if row.Err != "" {
			key = "!" + row.Err
		}
		d.memo.set(text, key)
		if old, ok := prev[text]; ok && old != key {
			row.Changed = true
		}
		snap.Watches = append(snap.Watches, row)
	}
}
