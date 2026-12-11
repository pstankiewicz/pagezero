package ui

import (
	"fmt"
	"image"

	"pagezero/internal/ide"
)

// ---- watch expressions ----

// watchErrText says what is wrong with a watch in the UI's language. Each ID
// is written out so the locale check can see it is used.
func (s *state) watchErrText(key, arg, english string) string {
	data := map[string]any{"Arg1": arg}
	switch key {
	case "watchx_empty":
		return s.tr.TF("watchx_empty", data)
	case "watchx_too_long":
		return s.tr.TF("watchx_too_long", data)
	case "watchx_syntax":
		return s.tr.TF("watchx_syntax", data)
	case "watchx_unknown":
		return s.tr.TF("watchx_unknown", data)
	case "watchx_div_zero":
		return s.tr.TF("watchx_div_zero", data)
	case "watchx_addr":
		return s.tr.TF("watchx_addr", data)
	case "watchx_read":
		return s.tr.TF("watchx_read", data)
	case "watchx_format":
		return s.tr.TF("watchx_format", data)
	case "watchx_reads":
		return s.tr.TF("watchx_reads", data)
	case "watchx_no_value":
		return s.tr.TF("watchx_no_value", data)
	case "watchx_full":
		return s.tr.TF("watchx_full", data)
	}
	return english
}

func (s *state) layoutWatch(pp *dockPainter, r image.Rectangle, snap *ide.Snapshot) {
	d := s.dbg
	rows := snap.Watches
	list := s.ctl.Watches.List()
	top := min(d.top[tabWatch], max(len(list)+1-dockRows, 0))
	d.top[tabWatch] = top
	n := 0
	draw := func(f func(row int)) {
		if n >= top && n < top+dockRows {
			f(n - top)
		}
		n++
	}
	draw(func(row int) {
		add := "[+ " + s.tr.T("dbg_btn_watchx") + "]"
		pp.cols(0, row, 0, add, tok().Accent)
		pp.zone(image.Rect(0, row*d.rowH, len(add)*d.cw, (row+1)*d.rowH), func() { s.askWatchExpr(-1, "") })
		pp.cols(0, row, len(add)+2, s.tr.T("dbg_watchx_hint"), tok().TextSecondary)
	})
	const colVal = 34
	del := s.tr.T("dbg_btn_delete")
	for i, text := range list {
		var wr ide.WatchRow
		if i < len(rows) && rows[i].Expr == text {
			wr = rows[i]
		}
		idx := i
		draw(func(row int) {
			y := row * d.rowH
			pp.cols(0, row, 0, fmt.Sprintf("%-32.32s", text), tok().Symbol)
			pp.zone(image.Rect(0, y, colVal*d.cw, y+d.rowH), func() { s.askWatchExpr(idx, text) })
			switch {
			case wr.Err != "":
				pp.cols(0, row, colVal, s.watchErrText(wr.ErrKey, wr.ErrArg, wr.Err), tok().Error)
			case wr.Expr == "":
				// not evaluated yet
			default:
				c := tok().Text
				if wr.Changed {
					c = tok().Changed
				}
				pp.cols(0, row, colVal, wr.Value, c)
			}
			x := r.Dx() - (len([]rune(del))+1)*d.cw
			pp.cols(0, row, x/d.cw, del, tok().TextSecondary)
			pp.zone(image.Rect(x, y, r.Dx(), y+d.rowH), func() {
				s.ctl.Watches.Remove(idx)
				s.touch()
				s.refreshDebug()
			})
		})
	}
}

// askWatchExpr opens the prompt to add a watch (index -1) or to edit one.
func (s *state) askWatchExpr(index int, cur string) {
	s.dbg.ask(s.tr.T("dbg_prompt_watchx"), cur, func(t string) {
		var err error
		if index < 0 {
			err = s.ctl.Watches.Add(t)
		} else {
			err = s.ctl.Watches.Replace(index, t)
		}
		if err != nil {
			s.dbg.note = s.errText(err)
			return
		}
		s.dbg.note = ""
		s.touch()
		s.refreshDebug()
	})
}

// ---- disassembly: marks and navigation ----

// askMark opens the prompt to mark data, code or text from a row's address.
func (s *state) askMark(from uint16) {
	label := s.tr.TF("dbg_prompt_mark", map[string]any{"Addr": fmt.Sprintf("$%04X", from)})
	s.dbg.ask(label, "data", func(t string) {
		start, end, kind, clear, err := ide.ParseMark(s.debugInfo(), from, t)
		if err == nil {
			if clear {
				s.ctl.DataMarks.Clear(start, end)
			} else {
				err = s.ctl.DataMarks.Mark(start, end, kind)
			}
		}
		if err != nil {
			s.dbg.note = s.errText(err)
			return
		}
		s.dbg.note = ""
		s.touch()
		s.refreshDebug()
	})
}

// askDisasmAddr asks where the disassembly starts.
func (s *state) askDisasmAddr() {
	s.dbg.ask(s.tr.T("dbg_prompt_addr"), fmt.Sprintf("$%04X", s.dbg.disAddr), func(t string) {
		v, err := ide.ParseAddr(s.debugInfo(), t)
		if err != nil {
			s.dbg.note = s.errText(err)
			return
		}
		s.dbg.note = ""
		s.dbg.disAt, s.dbg.disAddr = true, v
		s.refreshDebug()
	})
}

// scrollDisasm moves the disassembly by n instructions forward (n > 0) or
// bytes back (n < 0).
func (d *debugUI) scrollDisasm(n int) {
	rows := d.snap.Disasm
	if len(rows) == 0 {
		return
	}
	addr := int(rows[0].Addr)
	if n > 0 && len(rows) > n {
		addr = int(rows[n].Addr)
	} else if n < 0 {
		addr += n
	}
	d.disAt, d.disAddr = true, uint16(max(min(addr, 0xFFFF), 0))
	d.memMoved = true
}
