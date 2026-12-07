package ide

import (
	"context"
	"errors"

	"pagezero/internal/debugger"
	"pagezero/internal/m6502"
	"pagezero/internal/settings"
)

// HistoryRow is one instruction of the execution history, named.
type HistoryRow struct {
	debugger.HistoryEntry
	// Text is the disassembly with labels, from the bytes of the entry.
	Text string
	// Label is the label at the instruction's address, when it is exactly there.
	Label   string
	File    string
	Line    int
	HasLine bool
}

// historyCache holds the history read for one stop, so that it is read once
// per stop however often the panels are fetched.
type historyCache struct {
	valid bool
	seq   uint64
	n     int
	rows  []HistoryRow
	cycle uint64
	err   error
}

// HistoryLength is how many instructions of history the panel reads.
func (d *Debug) HistoryLength() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return clampHistory(d.histN)
}

// SetHistoryLength sets how many instructions of history to read (the
// setting debug.history_length); 0 means the default.
func (d *Debug) SetHistoryLength(n int) {
	d.mu.Lock()
	d.histN = n
	d.mu.Unlock()
}

func clampHistory(n int) int {
	if n <= 0 {
		return settings.DefaultHistoryLength
	}
	return min(n, debugger.MaxHistory)
}

// fetchHistory reads the history of the current stop, or serves the one read
// before. A failure is remembered for the stop too: the history is read once
// per stop, success or not.
func (d *Debug) fetchHistory(ctx context.Context, snap *Snapshot, n int) {
	if snap.Stop == nil {
		return
	}
	n = clampHistory(n)
	seq := snap.Stop.Seq
	d.mu.Lock()
	c := d.hist
	d.mu.Unlock()
	if !c.valid || c.seq != seq || c.n != n {
		c = historyCache{valid: true, seq: seq, n: n}
		h, err := d.sess.History(ctx, n)
		if err != nil {
			c.err = err
		} else {
			c.rows, c.cycle = d.historyRows(h.Entries), h.Cycle
		}
		d.mu.Lock()
		d.hist = c
		d.mu.Unlock()
	}
	switch {
	case errors.Is(c.err, debugger.ErrUnsupported):
		snap.HistoryNone = true
	case c.err != nil:
		snap.fail(WantHistory, c.err)
	default:
		snap.History = c.rows
	}
}

// historyRows names the entries, newest first.
func (d *Debug) historyRows(es []debugger.HistoryEntry) []HistoryRow {
	var labels func(uint16) (string, bool)
	if d.dinfo() != nil {
		labels = d.dinfo().LabelAt
	}
	rows := make([]HistoryRow, len(es))
	for i, e := range es {
		r := HistoryRow{HistoryEntry: e, Text: e.Text}
		if in := m6502.Disassemble(e.Bytes, e.PC, 1, labels); len(in) == 1 && !in[0].Data && in[0].Size == len(e.Bytes) {
			r.Text = in[0].Text
		}
		if d.dinfo() != nil {
			if s, off, ok := d.dinfo().Symbol(e.PC); ok && off == 0 {
				r.Label = s.Name
			}
			if loc, ok := d.dinfo().LineAt(e.PC); ok {
				r.File, r.Line, r.HasLine = loc.File, loc.Line, true
			}
		}
		rows[len(es)-1-i] = r // newest first
	}
	return rows
}
