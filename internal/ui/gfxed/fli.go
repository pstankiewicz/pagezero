package gfxed

import (
	"image"
	"image/color"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"pagezero/internal/gfx"
)

// FLI, AFLI, IFLI and NUFLI pictures are edited on the bitmap canvas of the
// editor: the shared tools draw colours, the model finds the bytes. This file
// holds what is special: the IFLI preview (frame A, frame B, the blend of
// both, the flicker), the FLI bug columns, and the checks of what a picture
// can be saved as.

// FLIPreview is what the canvas of an FLI picture shows.
type FLIPreview int

// The views of an FLI picture. Only IFLI has more than the first.
const (
	FLIFrameA  FLIPreview = iota // the first frame, which is edited
	FLIFrameB                    // the second frame (IFLI), which is edited
	FLIBlend                     // both frames mixed as the eye sees them (IFLI)
	FLIFlicker                   // both frames shown alternately, as the C64 does but slowly (IFLI)
)

// flickerStep is how long each frame of the flicker preview stays. The
// machine changes frame every 20 ms; that is too fast to see on a screen
// that is not synchronised to it, and a slower change costs fewer frames.
const flickerStep = 120 * time.Millisecond

type fliState struct {
	view    FLIPreview
	hideBug bool // the bug columns are not marked
	// editorView shows lines 197-199 as the FLI editors' own previews do (the
	// colours stored in the file) and not as the machine shows them.
	editorView bool
	flick      int // which frame the flicker shows now
}

func (s *fliState) editFrame() int {
	if s.view == FLIFrameB {
		return 1
	}
	return 0
}

// FLIPreview returns what the canvas shows.
func (e *Editor) FLIPreview() FLIPreview { return e.fli.view }

// SetFLIPreview chooses what the canvas shows. A mode without a second frame
// has only the first view.
func (e *Editor) SetFLIPreview(v FLIPreview) {
	if e.fl == nil || (e.fl.Mode() != gfx.IFLI && v != FLIFrameA) {
		return
	}
	e.fli.view = v
	e.sel = nil
	e.rev++
}

// previewOnly is true when the canvas shows a mix and not a frame that can
// be drawn on.
func (e *Editor) previewOnly() bool {
	return e.Kind == KindFLI && (e.fli.view == FLIBlend || e.fli.view == FLIFlicker)
}

// SetBugShown chooses whether the FLI bug columns are marked on the canvas.
func (e *Editor) SetBugShown(on bool) { e.fli.hideBug = !on }

// BugShown reports whether the bug columns are marked.
func (e *Editor) BugShown() bool { return !e.fli.hideBug }

// updateFlicker moves the flicker preview on and asks for the next frame, only
// while it is shown.
func (e *Editor) updateFlicker(gtx layout.Context) {
	if e.Kind != KindFLI || e.fli.view != FLIFlicker {
		return
	}
	step := int(gtx.Now.UnixNano() / int64(flickerStep))
	e.fli.flick = step & 1
	e.Wakeups++
	gtx.Execute(op.InvalidateCmd{At: time.Unix(0, int64(step+1)*int64(flickerStep))})
}

// renderFLI draws the canvas of an FLI picture (one pixel per hires pixel).
func (e *Editor) renderFLI(img *image.NRGBA) {
	switch e.fli.view {
	case FLIBlend:
		a, b := e.fl.Render(0), e.fl.Render(1)
		for i := range a {
			ca, cb := e.rgb(int(a[i])), e.rgb(int(b[i]))
			img.SetNRGBA(i%320, i/320, color.NRGBA{
				R: uint8((int(ca.R) + int(cb.R)) / 2), G: uint8((int(ca.G) + int(cb.G)) / 2),
				B: uint8((int(ca.B) + int(cb.B)) / 2), A: 0xff})
		}
	case FLIFlicker:
		a := e.fl.Render(e.fli.flick)
		for i, c := range a {
			img.SetNRGBA(i%320, i/320, e.rgb(int(c)))
		}
	default:
		if e.fli.editorView {
			e.renderFLIEditor(img)
			return
		}
		e.renderColourGrid(img)
	}
}

// renderFLIEditor draws the edited frame in the view of the FLI editors.
func (e *Editor) renderFLIEditor(img *image.NRGBA) {
	f := e.fli.editFrame()
	r := e.fl.RenderView(f, gfx.ViewEditor)
	shift := 0
	if e.fl.Mode() == gfx.IFLI && f == 1 {
		shift = 1 // the canvas shows the frame before its shift
	}
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			c := y*320 + min(x+shift, 319)
			img.SetNRGBA(x, y, e.rgb(int(r[c])))
		}
	}
}

// SetEditorView chooses how lines 197-199 are drawn: as the machine shows
// them (false) or as the FLI editors' previews do (true).
func (e *Editor) SetEditorView(on bool) {
	e.fli.editorView = on
	e.rev++
}

// EditorView reports whether lines 197-199 are drawn as the FLI editors do.
func (e *Editor) EditorView() bool { return e.fli.editorView }

// renderColourGrid draws a canvas whose values are colours.
func (e *Editor) renderColourGrid(img *image.NRGBA) {
	c := e.canvas()
	cw, ch := c.Size()
	pw := c.PixelW()
	for y := 0; y < ch; y++ {
		for x := 0; x < cw; x++ {
			col := e.rgb(c.At(x, y))
			for k := 0; k < pw; k++ {
				img.SetNRGBA(x*pw+k, y, col)
			}
		}
	}
}

// bugWidth is the width of the FLI bug columns in logical pixels of the
// canvas, 0 when the picture has none.
func (e *Editor) bugWidth() int {
	if e.Kind != KindFLI || e.fli.hideBug {
		return 0
	}
	cw := 8
	if e.fl.Mode().Multi() {
		cw = 4
	}
	return gfx.FLIBugCols * cw
}

var colBug = color.NRGBA{R: 0x20, G: 0x20, B: 0x30, A: 0x70}

// drawBug marks the bug columns: the editor does not let you draw there, and
// they show the line's background (or light grey in AFLI) on the machine.
func (e *Editor) drawBug(gtx layout.Context, px, py func(int) int, ch int) {
	w := e.bugWidth()
	if w == 0 {
		return
	}
	r := image.Rect(px(0), py(0), px(w), py(ch))
	fill(gtx, r, colBug)
	for y := r.Min.Y; y < r.Max.Y; y += 6 {
		fill(gtx, image.Rect(r.Min.X, y, r.Max.X, y+1), colGrid)
	}
	fill(gtx, image.Rect(r.Max.X-1, r.Min.Y, r.Max.X, r.Max.Y), colConflLn)
}

// conflictRect is the part of the canvas a refused colour concerns: the
// colour cell of the pixel last clicked.
func (e *Editor) conflictRect(c *gfx.Conflict) image.Rectangle {
	cv := e.canvas()
	cw := 8 / cv.PixelW()
	r := image.Rect(c.CellX*cw, c.CellY*8, c.CellX*cw+cw, c.CellY*8+8)
	switch e.Kind {
	case KindFLI:
		y0 := e.pressPt.Y / 8 * 8
		r = image.Rect(c.CellX*cw, y0, c.CellX*cw+cw, y0+8)
	case KindNUFLI:
		r = image.Rect(c.CellX*8, c.CellY, c.CellX*8+8, c.CellY+1)
	}
	return r
}

func (e *Editor) fliItems() []item {
	tr := e.tr
	if e.Kind == KindNUFLI {
		return []item{{id: "nufli", label: tr.T("gfx_nufli_info"), w: 330}}
	}
	items := []item{{id: "fmode", label: fliModeText(tr, e.fl.Mode()), w: 200}}
	if e.fl.Mode() == gfx.IFLI {
		items = append(items,
			item{id: "fva", label: tr.T("gfx_fli_frame_a"), on: e.fli.view == FLIFrameA, act: func() { e.SetFLIPreview(FLIFrameA) }},
			item{id: "fvb", label: tr.T("gfx_fli_frame_b"), on: e.fli.view == FLIFrameB, act: func() { e.SetFLIPreview(FLIFrameB) }},
			item{id: "fvm", label: tr.T("gfx_fli_blend"), on: e.fli.view == FLIBlend, act: func() { e.SetFLIPreview(FLIBlend) }},
			item{id: "fvf", label: tr.T("gfx_fli_flicker"), on: e.fli.view == FLIFlicker, act: func() { e.SetFLIPreview(FLIFlicker) }})
	}
	items = append(items, item{id: "fedv", label: tr.T("gfx_fli_editor_view"), on: e.fli.editorView, act: func() { e.SetEditorView(!e.fli.editorView) }})
	items = append(items, item{id: "fbug", label: tr.T("gfx_fli_bug"), on: !e.fli.hideBug, act: func() { e.fli.hideBug = !e.fli.hideBug; e.rev++ }})
	return items
}

func fliModeText(tr Translator, m gfx.FLIMode) string {
	switch m {
	case gfx.AFLI:
		return tr.T("gfx_fli_mode_afli")
	case gfx.FLIMulti:
		return tr.T("gfx_fli_mode_fli")
	}
	return tr.T("gfx_fli_mode_ifli")
}
