package ui

import (
	"encoding/json"
	"image"
	"os"
	"runtime"
	"time"

	"gioui.org/font/gofont"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"

	"pagezero/internal/editor/document"
	"pagezero/internal/editor/view"
	"pagezero/internal/procstat"
)

// BenchLayout types keys characters in the middle of the file at path and
// times each from the key event to the end of the editor's layout,
// without a window: no GPU and no window system, only PageZero's own
// work. It writes a Report to reportPath.
//
// The in-window measurement (-bench-keys) also includes drawing, and on
// some systems waiting for the previous frame to finish drawing, so on
// machines without a GPU it measures the software renderer.
func BenchLayout(path string, keys int, reportPath string) error {
	t0 := time.Now()
	doc, err := document.Open(path)
	if err != nil {
		return err
	}
	if doc.HL != nil {
		doc.HL.LexAll(doc.Buf)
	}
	openMS := msSince(t0)

	shaper := text.NewShaper(text.NoSystemFonts(), text.WithCollection(append(gofont.Regular(), view.MonoFaces()...)))
	ed := view.New(doc.Buf, doc.HL, shaper)
	var router input.Router
	var ops op.Ops
	frame := func(focus bool) {
		ops.Reset()
		gtx := layout.Context{
			Ops:         &ops,
			Constraints: layout.Exact(image.Pt(2048, 1440)), // 1024×720 window at scale 2
			Metric:      unit.Metric{PxPerDp: 2, PxPerSp: 2},
			Now:         time.Now(),
			Source:      router.Source(),
		}
		if focus {
			ed.Focus(gtx)
		}
		ed.Layout(gtx)
		router.Frame(&ops)
	}
	frame(true)
	frame(false)
	ed.SetCaret(doc.Buf.LineStart(doc.Buf.Lines() / 2))
	frame(false)

	times := make([]float64, 0, keys)
	for range keys {
		start := time.Now()
		router.Queue(key.EditEvent{Text: "x"})
		frame(false)
		times = append(times, msSince(start))
	}
	t := sorted(times)
	st, err := procstat.Sample()
	if err != nil {
		return err
	}
	r := Report{
		MemoryBytes:   st.Memory,
		ProcessCPUMS:  float64(st.CPU) / float64(time.Millisecond),
		OpenMS:        openMS,
		Keys:          len(t),
		KeyLayoutP50:  pct(t, 0.50),
		KeyLayoutP99:  pct(t, 0.99),
		KeyMaxMS:      t[len(t)-1],
		GoVersionInfo: runtime.Version(),
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return os.WriteFile(reportPath, data, 0o644)
}
