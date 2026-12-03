// Package ui holds the Gio user interface of PageZero.
//
// The window redraws only in response to events: there is no render loop,
// so an idle IDE uses no CPU.
package ui

import (
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/app"
	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"pagezero/internal/editor/document"
	"pagezero/internal/editor/view"
	"pagezero/internal/i18n"
)

// Options configures Run.
type Options struct {
	Tr    *i18n.Localizer
	Path  string // file to open; empty for none
	Bench *Bench // nil outside budget measurements
}

// state is the window's UI state.
type state struct {
	tr     *i18n.Localizer
	th     *material.Theme
	doc    *document.Document
	ed     *view.Editor
	status string // last message; cleared by the next edit
	title  string
	focus  bool // focus the editor on the next frame
}

// Run processes window events until the window is closed.
func Run(w *app.Window, opts Options) error {
	th := material.NewTheme()
	// Embedded fonts only: scanning system fonts costs startup time.
	th.Shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(append(gofont.Regular(), view.MonoFaces()...)))
	th.Palette.Bg = view.DefaultStyle.Gutter
	th.Palette.Fg = color.NRGBA{R: 0x9d, G: 0xa5, B: 0xb4, A: 0xff}
	th.TextSize = 13

	s := &state{tr: opts.Tr, th: th, focus: true}
	if opts.Bench != nil {
		opts.Bench.window = w
	}
	s.open(opts.Path, opts.Bench)

	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			if opts.Bench != nil {
				opts.Bench.beforeFrame(s.ed)
			}
			s.layout(gtx)
			if opts.Bench != nil {
				opts.Bench.afterLayout()
			}
			if t := s.windowTitle(); t != s.title {
				s.title = t
				w.Option(app.Title(t))
			}
			e.Frame(gtx.Ops)
			if opts.Bench != nil {
				opts.Bench.frameDone()
			}
		}
	}
}

func (s *state) open(path string, b *Bench) {
	s.doc = document.New()
	if path != "" {
		t0 := time.Now()
		d, err := document.Open(path)
		if err != nil {
			s.status = s.tr.TF("error_open", map[string]any{"Name": path, "Err": err})
		} else {
			s.doc = d
			if b != nil && d.HL != nil {
				// The budget is for full colouring, so colour everything.
				d.HL.LexAll(d.Buf)
			}
			if b != nil {
				b.openMS = msSince(t0)
			}
			if d.Buf.Mixed() {
				s.status = s.tr.TF("status_mixed_eol", map[string]any{"EOL": d.Buf.EOL().String()})
			}
		}
	}
	s.ed = view.New(s.doc.Buf, s.doc.HL, s.th.Shaper)
	if path == "" {
		s.status = s.tr.T("status_no_file")
	}
}

func (s *state) windowTitle() string {
	name := s.doc.Name()
	if name == "" {
		name = s.tr.T("untitled")
	}
	mark := ""
	if s.doc.Buf.Modified() {
		mark = "• "
	}
	return mark + name + " — " + s.tr.T("window_title")
}

func (s *state) layout(gtx layout.Context) {
	if s.focus {
		s.ed.Focus(gtx)
		s.focus = false
	}
	version := s.doc.Buf.Version()
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, s.ed.Layout),
		layout.Rigid(s.statusBar),
	)
	for _, ev := range s.ed.Events() {
		if _, ok := ev.(view.SaveEvent); ok {
			s.save()
		}
	}
	if s.doc.Buf.Version() != version && s.status != "" {
		s.status = ""
	}
}

func (s *state) save() {
	if s.doc.Path == "" {
		s.status = s.tr.T("error_no_path")
		return
	}
	if err := s.doc.Save(); err != nil {
		s.status = s.tr.TF("error_save", map[string]any{"Name": s.doc.Name(), "Err": err})
		return
	}
	s.status = s.tr.T("status_saved")
}

func (s *state) statusBar(gtx layout.Context) layout.Dimensions {
	h := gtx.Dp(24)
	size := image.Pt(gtx.Constraints.Max.X, h)
	paint.FillShape(gtx.Ops, s.th.Palette.Bg, clip.Rect{Max: size}.Op())

	line, col := s.ed.Caret()
	right := []string{s.tr.TF("status_position", map[string]any{"Line": line + 1, "Col": col + 1})}
	right = append(right, s.doc.Buf.EOL().String())
	if name := s.doc.Lang.Name; name != "" {
		right = append(right, name)
	} else {
		right = append(right, s.tr.T("lang_plain_text"))
	}
	if s.doc.Buf.Modified() {
		right = append(right, s.tr.T("status_modified"))
	}

	gtx.Constraints = layout.Exact(size)
	layout.UniformInset(unit.Dp(4)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Spacing: layout.SpaceBetween}.Layout(gtx,
			layout.Rigid(material.Body2(s.th, s.status).Layout),
			layout.Rigid(material.Body2(s.th, strings.Join(right, "   ")).Layout),
		)
	})
	return layout.Dimensions{Size: size}
}
