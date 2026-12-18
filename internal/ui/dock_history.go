package ui

import (
	"fmt"
	"image"
	"pagezero/internal/ui/icons"
	"strconv"
	"strings"

	"pagezero/internal/ide"
)

// ---- execution history ----

// layoutHistory draws the instructions the CPU ran before the stop, newest
// first. A click goes to the source line of the instruction (or to its bytes
// in the memory tab when there is no line). The history was read once for
// this stop (see ide.Debug.Fetch); drawing it reads nothing.
func (s *state) layoutHistory(pp *dockPainter, r image.Rectangle, snap *ide.Snapshot) {
	d := s.dbg
	if snap.HistoryNone {
		pp.text(0, 0, r.Dx(), s.tr.T("dbg_history_none"), tok().TextSecondary)
		return
	}
	if msg, bad := snap.Errs[ide.WantHistory]; bad {
		pp.text(0, 0, r.Dx(), s.tr.TF("dbg_history_error", map[string]any{"Err": msg}), tok().Error)
		return
	}
	rows := snap.History
	if len(rows) == 0 {
		s.layoutEmpty(pp, r, icons.History, s.tr.T("dbg_history_empty"), emptyBtn{})
		return
	}
	if snap.Stop != nil && snap.Stop.Seq != d.histSeq {
		d.histSeq = snap.Stop.Seq
		d.top[tabHistory], d.sel[tabHistory] = 0, 0
	}
	pp.cols(0, 0, 0, s.tr.TF("dbg_history_head", map[string]any{"N": len(rows)}), tok().Accent)
	visible := d.rows() - 1
	top := min(d.top[tabHistory], max(len(rows)-visible, 0))
	d.top[tabHistory] = top
	for i := 0; i < visible && top+i < len(rows); i++ {
		h := rows[top+i]
		row := i + 1
		rr := image.Rect(0, row*d.rowH, r.Dx(), (row+1)*d.rowH)
		if h.HasLine {
			file, line := h.File, h.Line
			pp.listRow(top+i, len(rows), rr, func() { s.showSource(file, line) })
		} else {
			pc := h.PC
			pp.listRow(top+i, len(rows), rr, func() { s.gotoDisasm(pc) })
		}
		pp.cols(0, row, 0, "-"+strconv.Itoa(top+i+1), tok().TextSecondary)
		pp.cols(0, row, 5, fmt.Sprintf("$%04X", h.PC), tok().TextSecondary)
		var b strings.Builder
		for k, v := range h.Bytes {
			if k > 0 {
				b.WriteByte(' ')
			}
			fmt.Fprintf(&b, "%02X", v)
		}
		pp.cols(0, row, 12, b.String(), tok().TextSecondary)
		pp.cols(0, row, 22, h.Text, tok().Text)
		col := 22 + max(len(h.Text), 12) + 2
		if h.Label != "" {
			pp.cols(0, row, col, h.Label, tok().Symbol)
			col += len(h.Label) + 2
		}
		if h.HasLine {
			pp.cols(0, row, col, h.File+":"+strconv.Itoa(h.Line), tok().TextSecondary)
		}
	}
}
