// Package ui holds the Gio user interface of PageZero.
//
// The window redraws only in response to events: there is no render loop,
// so an idle IDE uses no CPU.
package ui

import (
	"image/color"

	"gioui.org/app"
	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/widget/material"

	"pagezero/internal/i18n"
)

// Options configures Run.
type Options struct {
	Tr    *i18n.Localizer
	Bench *Bench // nil outside budget measurements
}

// Run processes window events until the window is closed.
func Run(w *app.Window, opts Options) error {
	th := material.NewTheme()
	// Embedded fonts only: scanning system fonts costs startup time.
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(gofont.Regular()))
	th.Palette.Bg = color.NRGBA{R: 0x1d, G: 0x1f, B: 0x26, A: 0xff}
	th.Palette.Fg = color.NRGBA{R: 0xc8, G: 0xcc, B: 0xd4, A: 0xff}

	emptyMsg := opts.Tr.T("status_no_project")

	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			paint.Fill(gtx.Ops, th.Palette.Bg)
			layout.Center.Layout(gtx, material.Body1(th, emptyMsg).Layout)
			e.Frame(gtx.Ops)
			if opts.Bench != nil {
				opts.Bench.frameDone()
			}
		}
	}
}
