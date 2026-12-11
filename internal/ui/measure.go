package ui

import (
	"strconv"

	"pagezero/internal/ide"
)

// The cycle stopwatch and the one-click function measurement in the window:
// the commands, the delta shown for a stop, and the result of a measurement.

func (s *state) registerMeasureCommands() {
	s.disp.On(ide.CmdStopwatchReset, s.withDebug((*ide.Debug).ResetStopwatch))
	s.disp.On(ide.CmdMeasureFunction, s.measureAtCaret)
	s.disp.On(ide.CmdMeasureCancel, func() {
		if d := s.ctl.Debug(); d != nil {
			d.CancelMeasure()
		}
	})
}

// measureAtCaret measures the function or label the caret is on: the word
// under it when it names a symbol, else what the code of its line belongs to.
func (s *state) measureAtCaret() {
	d := s.ctl.Debug()
	if d == nil {
		s.status = s.tutKeys(s.tr.T("status_measure_no_session"))
		return
	}
	line, _ := s.ed.Caret()
	info := d.Info()
	t, ok := ide.TargetNamed(info, wordAt(s.doc.Buf.Line(line, nil), s.ed.CaretOffset()-s.doc.Buf.LineStart(line)))
	if !ok {
		if rel := s.relPath(s.cur); rel != "" {
			t, ok = ide.TargetAtLine(info, rel, line+1)
		}
	}
	if !ok {
		s.status = s.tr.T("status_measure_no_target")
		return
	}
	s.startMeasure(t)
}

// startMeasure measures a target, or says why it cannot.
func (s *state) startMeasure(t ide.MeasureTarget) {
	d := s.ctl.Debug()
	switch {
	case d == nil:
		s.status = s.tutKeys(s.tr.T("status_measure_no_session"))
	case d.Status().Measure.Running:
		s.status = s.tr.T("status_measure_busy")
	default:
		d.Measure(t)
	}
}

// wordAt returns the identifier of line that contains byte index i, or the
// one that ends there ("" if neither). Identifier characters are what labels
// are made of: letters, digits, "_", "." and "@".
func wordAt(line []byte, i int) string {
	if i < 0 || i > len(line) {
		return ""
	}
	isWord := func(c byte) bool {
		return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '@'
	}
	a, b := i, i
	for a > 0 && isWord(line[a-1]) {
		a--
	}
	for b < len(line) && isWord(line[b]) {
		b++
	}
	return string(line[a:b])
}

func fmtLines(v float64) string  { return strconv.FormatFloat(v, 'f', 1, 64) }
func fmtFrames(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) }

// costData is the template data of a cost.
func costData(c ide.Cost) map[string]any {
	return map[string]any{"Cycles": c.Cycles, "Lines": fmtLines(c.Lines), "Frames": fmtFrames(c.Frames)}
}

// deltaText is the cycles since the previous stop for the status bar, or "".
func (s *state) deltaText(ds ide.DebugStatus) string {
	c, ok := ds.StopCost()
	if !ok {
		return ""
	}
	return s.tr.TF("status_debug_delta", costData(c))
}

// measureText describes a running or finished measurement; "" when there is
// nothing to say. A finished one is only reported while its stop is the
// current one (stale is false), the status bar then stays quiet afterwards.
func (s *state) measureText(ds ide.DebugStatus, includeStale bool) string {
	m := ds.Measure
	name := m.Target.Name
	if name == "" {
		name = "$" + hex4(m.Target.Entry)
	}
	switch {
	case m.Running:
		return s.tr.TF("status_measuring", map[string]any{"Name": name, "Calls": m.Calls})
	case !m.Done || (!m.Fresh && !includeStale):
		return ""
	case m.Err != "":
		return s.tr.TF("status_measure_failed", map[string]any{"Name": name, "Err": m.Err})
	}
	n := len(m.Result.Samples)
	switch {
	case m.Cancelled:
		return s.tr.TF("status_measure_cancelled", map[string]any{"Name": name, "N": n})
	case n == 0:
		return ""
	case n == 1:
		c := costData(m.Min(ds.Timing))
		c["Name"] = name
		return s.tr.TF("status_measure_one", c)
	}
	lo, av, hi := m.Min(ds.Timing), m.Avg(ds.Timing), m.Max(ds.Timing)
	return s.tr.TF("status_measure_stats", map[string]any{
		"Name": name, "N": n,
		"Min": lo.Cycles, "Avg": av.Cycles, "Max": hi.Cycles,
		"MinL": fmtLines(lo.Lines), "AvgL": fmtLines(av.Lines), "MaxL": fmtLines(hi.Lines),
	})
}
