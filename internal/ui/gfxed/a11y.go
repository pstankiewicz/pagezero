package gfxed

import (
	"gioui.org/io/semantic"
	"gioui.org/op"
)

// Accessibility names of the editor's pointer areas. Gio keeps the semantic
// ops of an area in a tree that a window backend reads only when the OS asks
// for it, so they cost a few bytes in the frame. Every name is made once per
// language and kept in a11yCache: nothing is formatted or allocated per
// frame.

// semInfo is what an area tells assistive technology. The zero value adds
// nothing.
type semInfo struct {
	role     semantic.ClassOp
	label    string
	desc     string
	selected bool
	disabled bool
}

// a11yCache holds the names that need a template; it is cleared when the
// translator changes.
type a11yCache struct {
	colours    [16]string
	coloursOK  bool
	canvas     string
	cw, ch, ck int
}

// colourLabel is "Colour 6, blue" for the C64 colour c.
func (e *Editor) colourLabel(c int) string {
	if !e.a11y.coloursOK {
		for i := range e.a11y.colours {
			e.a11y.colours[i] = e.tr.TF("gfx_a11y_colour", map[string]any{"N": i, "Name": colourName(e.tr, i)})
		}
		e.a11y.coloursOK = true
	}
	return e.a11y.colours[c&15]
}

// canvasLabel is "Sprite canvas, 24 by 21".
func (e *Editor) canvasLabel() string {
	w, h := e.canvasPixels()
	k := int(e.Kind) + 1
	if e.a11y.canvas == "" || e.a11y.cw != w || e.a11y.ch != h || e.a11y.ck != k {
		d := map[string]any{"W": w, "H": h}
		switch e.Kind {
		case KindSprites:
			e.a11y.canvas = e.tr.TF("gfx_a11y_canvas_sprites", d)
		case KindCharset:
			e.a11y.canvas = e.tr.TF("gfx_a11y_canvas_charset", d)
		case KindScreen:
			e.a11y.canvas = e.tr.TF("gfx_a11y_canvas_screen", d)
		case KindTiles:
			e.a11y.canvas = e.tr.TF("gfx_a11y_canvas_tiles", d)
		default:
			e.a11y.canvas = e.tr.TF("gfx_a11y_canvas_bitmap", d)
		}
		e.a11y.cw, e.a11y.ch, e.a11y.ck = w, h, k
	}
	return e.a11y.canvas
}

// areaSem is the description of the area with the id when the caller did not
// set one.
func (e *Editor) areaSem(id string) semInfo {
	d := semInfo{role: semantic.Button}
	switch id {
	case "canvas":
		d.label = e.canvasLabel()
	case "sheet":
		d.label = e.tr.T("gfx_a11y_sheet")
	case "list":
		d.label = e.tr.T("gfx_a11y_sprite_list")
	case "frames":
		d.label = e.tr.T("gfx_a11y_frames")
	case "mlist":
		d.label = e.tr.T("gfx_a11y_mux_list")
	case "mgraph":
		d.label = e.tr.T("gfx_a11y_mux_graph")
	case "tlist":
		d.label = e.tr.T("gfx_a11y_tile_list")
	case "tsheet":
		d.label = e.tr.T("gfx_a11y_tile_sheet")
	case "ttile":
		d.label = e.tr.T("gfx_a11y_tile_canvas")
	case "tmap":
		d.label = e.tr.T("gfx_a11y_map_canvas")
	}
	return d
}

// ctlSem is the description of a control: a toggle is a check box, a part of
// a segmented control a radio button, anything else a button. A tool's name
// is the name its tooltip shows.
func (e *Editor) ctlSem(c *ctl) semInfo {
	d := semInfo{role: semantic.Button, label: c.tip, disabled: c.off}
	if d.label == "" {
		d.label = c.label
	}
	switch {
	case c.kind == cSwatch:
		d.label, d.selected = e.colourLabel(c.colour), c.on
	case c.kind == cSlot:
		d.selected = c.on
		d.desc = e.colourLabel(c.colour)
	case c.kind == cSeg:
		d.role, d.selected = semantic.RadioButton, c.on
	case c.tog:
		d.role, d.selected = semantic.CheckBox, c.on
	}
	return d
}

// addSem writes the pending description (or the default of the area with the
// id) into the current clip and clears it.
func (e *Editor) addSem(o *op.Ops, id string) {
	d := e.sem
	e.sem = semInfo{}
	if d.label == "" {
		d = e.areaSem(id)
	}
	if d.label == "" {
		return
	}
	d.role.Add(o)
	semantic.LabelOp(d.label).Add(o)
	if d.desc != "" {
		semantic.DescriptionOp(d.desc).Add(o)
	}
	if d.selected {
		semantic.SelectedOp(true).Add(o)
	}
	if d.disabled {
		semantic.EnabledOp(false).Add(o)
	}
}
