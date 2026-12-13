package view

import (
	"image"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// Mark is what the breakpoint column shows for a line.
type Mark uint8

// Marks. A dot is a breakpoint, a diamond a conditional breakpoint (a
// condition or an ignore count), a triangle a logpoint, and an outline
// (hollow) one that is disabled or has no code.
const (
	MarkNone     Mark = iota
	MarkBreak         // filled dot
	MarkCond          // filled diamond
	MarkBreakOff      // hollow dot: disabled, or the line has no address
	MarkCondOff       // hollow diamond
	MarkLog           // filled triangle: a logpoint, which prints and goes on
	MarkLogOff        // hollow triangle
	// The marks of a "@test" line: a run triangle, and the same after the
	// test passed (green) or failed (red).
	MarkTest
	MarkTestPass
	MarkTestFail
	// MarkDrive is added to a mark of a breakpoint in a disk drive's CPU: it
	// is drawn as a square (a diamond stays a diamond).
	MarkDrive Mark = 0x80
)

// arrow is the arrow of the breakpoint column on a line where a CPU is.
type arrow uint8

const (
	arrowNone  arrow = iota
	arrowExec        // where the debugger stopped (the computer)
	arrowDrive       // where the debugger stopped, in a disk drive's CPU
	arrowHost        // the computer, while a drive is the debugger's target
)

// execArrow is the arrow of a 1-based line.
func (e *Editor) execArrow(line int) arrow {
	switch {
	case line == e.Exec && e.ExecDrive:
		return arrowDrive
	case line == e.Exec:
		return arrowExec
	case line == e.ExecHost:
		return arrowHost
	}
	return arrowNone
}

// CopyExec takes the debugger's positions from another view of the same
// document.
func (e *Editor) CopyExec(from *Editor) {
	e.Exec, e.ExecDrive, e.ExecHost = from.Exec, from.ExecDrive, from.ExecHost
}

// drawMark paints the mark and, on a line where a CPU is, an arrow, in the
// breakpoint column of the line at pixel row y.
func (e *Editor) drawMark(gtx layout.Context, m Mark, exec arrow, y int) {
	size := e.markW
	pad := size / 5
	r := (size - 2*pad) / 2
	if r < 2 {
		return
	}
	cx, cy := float32(size)/2, float32(y)+float32(e.lineH)/2
	rf := float32(r)
	col := e.Style.Breakpoint
	drive := m&MarkDrive != 0
	m &^= MarkDrive
	if m == MarkTest || m == MarkTestPass || m == MarkTestFail {
		e.drawTestMark(gtx, m, y)
		m = MarkNone
	}
	hollow := m == MarkBreakOff || m == MarkCondOff || m == MarkLogOff
	diamond := m == MarkCond || m == MarkCondOff
	tri := m == MarkLog || m == MarkLogOff
	if m != MarkNone {
		var path clip.Path
		path.Begin(gtx.Ops)
		if tri {
			path.MoveTo(f32.Pt(cx, cy-rf))
			path.LineTo(f32.Pt(cx+rf, cy+rf*0.8))
			path.LineTo(f32.Pt(cx-rf, cy+rf*0.8))
			path.Close()
		} else if diamond {
			path.MoveTo(f32.Pt(cx, cy-rf))
			path.LineTo(f32.Pt(cx+rf, cy))
			path.LineTo(f32.Pt(cx, cy+rf))
			path.LineTo(f32.Pt(cx-rf, cy))
			path.Close()
		} else if drive {
			path.MoveTo(f32.Pt(cx-rf, cy-rf))
			path.LineTo(f32.Pt(cx+rf, cy-rf))
			path.LineTo(f32.Pt(cx+rf, cy+rf))
			path.LineTo(f32.Pt(cx-rf, cy+rf))
			path.Close()
		} else {
			// A circle from four quarter arcs.
			const k = 0.5523
			path.MoveTo(f32.Pt(cx+rf, cy))
			path.CubeTo(f32.Pt(cx+rf, cy+k*rf), f32.Pt(cx+k*rf, cy+rf), f32.Pt(cx, cy+rf))
			path.CubeTo(f32.Pt(cx-k*rf, cy+rf), f32.Pt(cx-rf, cy+k*rf), f32.Pt(cx-rf, cy))
			path.CubeTo(f32.Pt(cx-rf, cy-k*rf), f32.Pt(cx-k*rf, cy-rf), f32.Pt(cx, cy-rf))
			path.CubeTo(f32.Pt(cx+k*rf, cy-rf), f32.Pt(cx+rf, cy-k*rf), f32.Pt(cx+rf, cy))
			path.Close()
		}
		spec := path.End()
		if hollow {
			paint.FillShape(gtx.Ops, col, clip.Stroke{Path: spec, Width: max(float32(gtx.Dp(1.5)), 1)}.Op())
		} else {
			paint.FillShape(gtx.Ops, col, clip.Outline{Path: spec}.Op())
		}
	}
	if exec != arrowNone {
		// A small triangle pointing right, on top of the mark: filled where
		// the debugger stopped (in the drive's colour for a drive), hollow
		// for the computer while a drive is the target.
		var path clip.Path
		path.Begin(gtx.Ops)
		w := rf * 0.7
		path.MoveTo(f32.Pt(cx-w, cy-rf*0.6))
		path.LineTo(f32.Pt(cx+w, cy))
		path.LineTo(f32.Pt(cx-w, cy+rf*0.6))
		path.Close()
		spec := path.End()
		switch exec {
		case arrowDrive:
			paint.FillShape(gtx.Ops, e.Style.DriveArrow, clip.Outline{Path: spec}.Op())
		case arrowHost:
			paint.FillShape(gtx.Ops, e.Style.Caret, clip.Stroke{Path: spec, Width: max(float32(gtx.Dp(1.5)), 1)}.Op())
		default:
			paint.FillShape(gtx.Ops, e.Style.Caret, clip.Outline{Path: spec}.Op())
		}
	}
}

// drawTestMark paints the run triangle of a "@test" line in the breakpoint
// column: in the text colour before a run, green after a pass, red after a
// failure (with a small cross-bar so the state does not rest on colour only:
// a pass is a filled triangle, a fail a triangle with a bar at its tip).
func (e *Editor) drawTestMark(gtx layout.Context, m Mark, y int) {
	size := e.markW
	pad := size / 5
	r := (size - 2*pad) / 2
	if r < 2 {
		return
	}
	cx, cy := float32(size)/2, float32(y)+float32(e.lineH)/2
	rf := float32(r)
	col := e.Style.GutterText
	switch m {
	case MarkTestPass:
		col = e.Style.CoverHit
	case MarkTestFail:
		col = e.Style.CoverMiss
	}
	var path clip.Path
	path.Begin(gtx.Ops)
	path.MoveTo(f32.Pt(cx-rf*0.7, cy-rf))
	path.LineTo(f32.Pt(cx+rf, cy))
	path.LineTo(f32.Pt(cx-rf*0.7, cy+rf))
	path.Close()
	spec := path.End()
	if m == MarkTest {
		paint.FillShape(gtx.Ops, col, clip.Stroke{Path: spec, Width: max(float32(gtx.Dp(1.5)), 1)}.Op())
		return
	}
	paint.FillShape(gtx.Ops, col, clip.Outline{Path: spec}.Op())
	if m == MarkTestFail {
		w := max(float32(gtx.Dp(1.5)), 1)
		bar := clip.Rect{Min: image.Pt(int(cx+rf-w), int(cy-rf)), Max: image.Pt(int(cx+rf), int(cy+rf))}
		paint.FillShape(gtx.Ops, col, bar.Op())
	}
}
