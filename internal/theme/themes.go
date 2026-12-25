package theme

import (
	"image/color"

	"pagezero/internal/editor/view"
	"pagezero/internal/syntax"
)

// spec is the compact description of a theme; build turns it into every
// token. Colours are 0xRRGGBB.
type spec struct {
	id, nameKey string
	dark        bool

	base, chrome, raised, overlay, hover, pressed, border uint32
	scrimA                                                uint8

	text, text2, text3 uint32

	accent, accentFill, onAccent, focus, selection uint32

	red, orange, yellow, green, cyan, blue, purple, grey uint32

	edBg, gutter, gutterText, currentLine, caret uint32
	comment, operator, lineNumber, data          uint32
}

// The themes. PageZero Dark is the look PageZero always had, with the
// secondary text made readable; the others follow their published
// palettes, with text colours moved just far enough to reach WCAG AA
// (see build).
var specs = []spec{
	{
		id: "pagezero-dark", nameKey: "theme_pagezero_dark", dark: true,
		base: 0x1d1f26, chrome: 0x1a1c22, raised: 0x23272e, overlay: 0x21252b, hover: 0x2c313b, pressed: 0x353b47, border: 0x3a3f4b, scrimA: 0x70,
		text: 0xc8ccd4, text2: 0x8b929e, text3: 0x5c6370,
		accent: 0x61afef, accentFill: 0x3d6ab8, onAccent: 0xffffff, focus: 0x61afef, selection: 0x3a4a6b,
		red: 0xe06c75, orange: 0xd19a66, yellow: 0xe5c07b, green: 0x98c379, cyan: 0x56b6c2, blue: 0x61afef, purple: 0xc678dd, grey: 0x7f848e,
		edBg: 0x1d1f26, gutter: 0x1a1c22, gutterText: 0x5c6370, currentLine: 0x252830, caret: 0xe5c07b,
		comment: 0x6a737d, operator: 0xabb2bf, lineNumber: 0x7f848e, data: 0xb5cea8,
	},
	{
		id: "pagezero-light", nameKey: "theme_pagezero_light",
		base: 0xffffff, chrome: 0xf3f4f6, raised: 0xeceef2, overlay: 0xffffff, hover: 0xe3e6eb, pressed: 0xd5dae2, border: 0xcdd2da, scrimA: 0x48,
		text: 0x1f2328, text2: 0x59616e, text3: 0xa0a7b2,
		accent: 0x0a63c9, accentFill: 0x1f6feb, onAccent: 0xffffff, focus: 0x1f6feb, selection: 0xcde0fb,
		red: 0xcf222e, orange: 0xbc4c00, yellow: 0x9a6700, green: 0x1a7f37, cyan: 0x0a7f8f, blue: 0x0a63c9, purple: 0x8250df, grey: 0x6e7781,
		edBg: 0xffffff, gutter: 0xf6f8fa, gutterText: 0x8c959f, currentLine: 0xf3f6fa, caret: 0x1f6feb,
		comment: 0x6e7781, operator: 0x424a53, lineNumber: 0x6e7781, data: 0x116329,
	},
	{
		id: "solarized-dark", nameKey: "theme_solarized_dark", dark: true,
		base: 0x002b36, chrome: 0x00232c, raised: 0x073642, overlay: 0x073642, hover: 0x0d4352, pressed: 0x125060, border: 0x1c4f5c, scrimA: 0x80,
		text: 0x93a1a1, text2: 0x839496, text3: 0x586e75,
		accent: 0x268bd2, accentFill: 0x1e6fa8, onAccent: 0xfdf6e3, focus: 0x268bd2, selection: 0x0f4d5e,
		red: 0xdc322f, orange: 0xcb4b16, yellow: 0xb58900, green: 0x859900, cyan: 0x2aa198, blue: 0x268bd2, purple: 0x6c71c4, grey: 0x657b83,
		edBg: 0x002b36, gutter: 0x00232c, gutterText: 0x586e75, currentLine: 0x073642, caret: 0xeee8d5,
		comment: 0x586e75, operator: 0x93a1a1, lineNumber: 0x657b83, data: 0x2aa198,
	},
	{
		id: "solarized-light", nameKey: "theme_solarized_light",
		base: 0xfdf6e3, chrome: 0xeee8d5, raised: 0xf5efdc, overlay: 0xfdf6e3, hover: 0xe8e1cc, pressed: 0xddd6c1, border: 0xd6cfba, scrimA: 0x48,
		text: 0x586e75, text2: 0x657b83, text3: 0x93a1a1,
		accent: 0x268bd2, accentFill: 0x268bd2, onAccent: 0xfdf6e3, focus: 0x268bd2, selection: 0xe4ddc5,
		red: 0xdc322f, orange: 0xcb4b16, yellow: 0xb58900, green: 0x859900, cyan: 0x2aa198, blue: 0x268bd2, purple: 0x6c71c4, grey: 0x839496,
		edBg: 0xfdf6e3, gutter: 0xeee8d5, gutterText: 0x93a1a1, currentLine: 0xf5efdc, caret: 0x586e75,
		comment: 0x93a1a1, operator: 0x586e75, lineNumber: 0x93a1a1, data: 0x2aa198,
	},
	{
		id: "gruvbox-dark", nameKey: "theme_gruvbox_dark", dark: true,
		base: 0x282828, chrome: 0x1d2021, raised: 0x32302f, overlay: 0x32302f, hover: 0x3c3836, pressed: 0x504945, border: 0x504945, scrimA: 0x80,
		text: 0xebdbb2, text2: 0xbdae93, text3: 0x7c6f64,
		accent: 0x83a598, accentFill: 0x458588, onAccent: 0xfbf1c7, focus: 0x83a598, selection: 0x504945,
		red: 0xfb4934, orange: 0xfe8019, yellow: 0xfabd2f, green: 0xb8bb26, cyan: 0x8ec07c, blue: 0x83a598, purple: 0xd3869b, grey: 0x928374,
		edBg: 0x282828, gutter: 0x1d2021, gutterText: 0x7c6f64, currentLine: 0x32302f, caret: 0xfabd2f,
		comment: 0x928374, operator: 0xd5c4a1, lineNumber: 0xa89984, data: 0x8ec07c,
	},
	{
		id: "nord", nameKey: "theme_nord", dark: true,
		base: 0x2e3440, chrome: 0x292e39, raised: 0x3b4252, overlay: 0x3b4252, hover: 0x434c5e, pressed: 0x4c566a, border: 0x4c566a, scrimA: 0x80,
		text: 0xd8dee9, text2: 0xaeb6c4, text3: 0x616e88,
		accent: 0x88c0d0, accentFill: 0x5e81ac, onAccent: 0xeceff4, focus: 0x88c0d0, selection: 0x434c5e,
		red: 0xbf616a, orange: 0xd08770, yellow: 0xebcb8b, green: 0xa3be8c, cyan: 0x8fbcbb, blue: 0x81a1c1, purple: 0xb48ead, grey: 0x7b88a1,
		edBg: 0x2e3440, gutter: 0x292e39, gutterText: 0x616e88, currentLine: 0x3b4252, caret: 0xd8dee9,
		comment: 0x616e88, operator: 0x81a1c1, lineNumber: 0x7b88a1, data: 0x8fbcbb,
	},
	{
		// The C64's blue screen and light blue border, with the other
		// colours of its palette lightened until they read on the blue.
		id: "c64", nameKey: "theme_c64", dark: true,
		base: 0x352879, chrome: 0x2a1f66, raised: 0x3d3188, overlay: 0x3a2e85, hover: 0x4a3e9e, pressed: 0x554aab, border: 0x5b50b8, scrimA: 0x80,
		text: 0xd6d2ff, text2: 0xaaa3f0, text3: 0x7a70cc,
		accent: 0x9ad284, accentFill: 0x6c5eb5, onAccent: 0xffffff, focus: 0xb8c76f, selection: 0x5244a6,
		red: 0xff8f80, orange: 0xe8a060, yellow: 0xd8e48f, green: 0x9ad284, cyan: 0x8fd0e0, blue: 0xa49bea, purple: 0xd08ae8, grey: 0xa0a0b8,
		edBg: 0x352879, gutter: 0x2f246f, gutterText: 0x8a80d8, currentLine: 0x3d3188, caret: 0xd8e48f,
		comment: 0x9a93e3, operator: 0xc4bfff, lineNumber: 0xa49bea, data: 0x8fd0e0,
	},
}

var all = func() []*Theme {
	out := make([]*Theme, len(specs))
	for i, s := range specs {
		out[i] = build(s)
	}
	return out
}()

func rgb(c uint32) color.NRGBA {
	return color.NRGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 0xff}
}

// build makes every token of a theme from its spec. Text colours that do
// not reach WCAG AA against the surfaces they are drawn on are moved
// towards white (dark themes) or black (light ones) until they do.
func build(s spec) *Theme {
	t := &Theme{ID: s.id, NameKey: s.nameKey, Dark: s.dark}
	t.Base, t.Chrome, t.Raised, t.Overlay = rgb(s.base), rgb(s.chrome), rgb(s.raised), rgb(s.overlay)
	t.Hover, t.Pressed, t.Border = rgb(s.hover), rgb(s.pressed), rgb(s.border)
	// A border stays visible on a row under the pointer.
	t.Border = ensure(t.Border, 1.3, s.dark, t.Hover)
	t.Scrim = color.NRGBA{A: s.scrimA}
	// A selected row keeps its text readable: the fill moves away from the
	// text colour when it must.
	t.Selection = ensure(rgb(s.selection), AABody, !s.dark, rgb(s.text))
	// ...and stays visible against the editor (1.3:1), which the text colour
	// then follows (it is made AA on the selection below).
	t.Selection = ensure(t.Selection, 1.3, s.dark, rgb(s.edBg))
	surfaces := []color.NRGBA{t.Base, t.Chrome, t.Raised, t.Overlay}
	rows := append([]color.NRGBA{t.Hover, t.Selection}, surfaces...)
	text := func(c uint32, bgs []color.NRGBA) color.NRGBA { return ensure(rgb(c), AABody, s.dark, bgs...) }

	t.Text = text(s.text, rows)
	// Secondary text is AA on every surface and under the pointer; on a
	// selected row, where the row itself stands out, 3:1 is enough.
	t.TextSecondary = ensure(text(s.text2, append([]color.NRGBA{t.Hover}, surfaces...)), AAUI, s.dark, t.Selection)
	// Disabled text is still read (it names what exists), so it keeps 3:1 on
	// every surface and under the pointer.
	t.TextDisabled = ensure(rgb(s.text3), AAUI, s.dark, append([]color.NRGBA{t.Hover}, surfaces...)...)
	// A control held down keeps its label and secondary text at AA: the
	// fill moves away from the text when it must.
	t.Pressed = ensure(t.Pressed, AABody, !s.dark, t.Text, t.TextSecondary)
	// Semantic colours (accent, error, warning, the hues) are drawn as text on
	// rows under the pointer and on pressed controls too, so they are AA on
	// those fills as well (audit 49, C49-R2).
	semantic := append(append([]color.NRGBA{}, surfaces...), t.Hover, t.Pressed)
	t.Accent = text(s.accent, semantic)
	t.OnAccent = rgb(s.onAccent)
	t.AccentFill = ensure(rgb(s.accentFill), AABody, Luminance(t.OnAccent) < 0.5, t.OnAccent)
	t.Focus = ensure(rgb(s.focus), AAUI, s.dark, append([]color.NRGBA{t.Hover, t.Pressed, t.Selection}, surfaces...)...)

	t.Hue = Hues{
		Red: text(s.red, semantic), Orange: text(s.orange, semantic), Yellow: text(s.yellow, semantic),
		Green: text(s.green, semantic), Cyan: text(s.cyan, semantic), Blue: text(s.blue, semantic),
		Purple: text(s.purple, semantic), Grey: text(s.grey, semantic),
	}
	t.Error, t.Warning, t.OK, t.Info = t.Hue.Red, t.Hue.Yellow, t.Hue.Green, t.Hue.Blue
	t.Changed, t.Symbol = t.Hue.Orange, t.Hue.Yellow
	// Changed values sit on a tint of their own colour (ChangedTint).
	t.Changed = ensure(t.Changed, AABody, s.dark, Mix(t.Overlay, t.Hue.Orange, 0.12), t.Hover, t.Pressed)
	// The row of the program counter (the disassembly) sits on a tint of the
	// orange, so it never looks like a selected row. Text stays AA on it: the
	// tint is weakened until it does.
	for a := 0.2; ; a -= 0.02 {
		t.PCRow = Mix(t.Base, t.Hue.Orange, a)
		if a <= 0.04 || Contrast(t.Text, t.PCRow) >= AABody {
			break
		}
	}
	t.StatusDebug = statusDebug(t, rgb(s.orange))

	// The editor.
	bg, cur := rgb(s.edBg), rgb(s.currentLine)
	// The lines pinned by sticky scroll sit on a faint tint of the accent;
	// code keeps AA on it too.
	sticky := Mix(bg, rgb(s.accent), 0.07)
	tint := 0.22
	if !s.dark {
		tint = 0.18
	}
	const minStopTint = 0.08
	// Code keeps its own colours (AA on the plain background, the current
	// line and the sticky tint); the fills it can land on are changed instead.
	code := []color.NRGBA{bg, cur, sticky}
	kind := func(c uint32) color.NRGBA { return ensure(rgb(c), AABody, s.dark, code...) }
	kinds := []color.NRGBA{kind(s.text), kind(s.purple), kind(s.blue), kind(s.orange), kind(s.yellow),
		kind(s.green), kind(s.cyan), kind(s.comment), kind(s.operator), kind(s.lineNumber), kind(s.data), kind(s.red)}
	// The stop line fills are weakened until the code reads on them: 4.5:1
	// where that is reachable, else 3:1 (WCAG large text and non-text), never
	// below a tint that still shows the line.
	stopFill := func(hue uint32) color.NRGBA {
		for _, want := range []float64{AABody, AAUI} {
			for a := tint; a >= minStopTint; a -= 0.01 {
				f := Mix(bg, rgb(hue), a)
				if minContrast2(kinds, f) >= want {
					return f
				}
			}
		}
		return Mix(bg, rgb(hue), minStopTint)
	}
	exec, execDrive := stopFill(s.green), stopFill(s.cyan)
	// The editor's selection is the shared one, eased towards the background
	// when code would not reach 3:1 on it, while it stays visible (1.3:1).
	edSel := t.Selection
	for a := 0.05; minContrast2(kinds, edSel) < AAUI && a <= 1; a += 0.05 {
		c := Mix(t.Selection, bg, a)
		if Contrast(c, bg) < 1.3 {
			break
		}
		edSel = c
	}
	// Inline debug values sit on the editor background, the current line and
	// the stop line tints, so they are AA body text on all of them.
	inlineBgs := []color.NRGBA{bg, cur, exec, execDrive}
	// Plain text must be AA on the selection, whatever the selection has to
	// do to stay visible (Solarized: the only themes that move it).
	plain := ensure(kind(s.text), AABody, s.dark, edSel)
	e := view.Style{
		Background:     bg,
		Gutter:         rgb(s.gutter),
		GutterText:     ensure(rgb(s.gutterText), AAUI, s.dark, rgb(s.gutter), cur),
		InfoWarn:       ensure(kind(s.orange), AAUI, s.dark, rgb(s.gutter), cur),
		CurrentLine:    cur,
		Selection:      edSel,
		Caret:          ensure(rgb(s.caret), AAUI, s.dark, bg, cur),
		Bulb:           kind(s.yellow),
		Bookmark:       kind(s.purple),
		InlineText:     ensure(rgb(s.gutterText), AABody, s.dark, inlineBgs...),
		ValueChanged:   ensure(kind(s.orange), AABody, s.dark, inlineBgs...),
		Breakpoint:     kind(s.red),
		Exec:           exec,
		ExecDrive:      execDrive,
		DriveArrow:     kind(s.cyan),
		ChangeAdded:    kind(s.green),
		ChangeModified: kind(s.blue),
		ChangeDeleted:  kind(s.red),
		HeatCold:       kind(s.yellow),
		HeatHot:        kind(s.red),
		CoverHit:       kind(s.green),
		CoverMiss:      kind(s.red),
	}
	fm := rgb(s.yellow)
	fm.A = 0x55
	if !s.dark {
		// A warm amber at 63 percent: the theme yellow at 38 percent read as
		// grey on the cream of Solarized Light (V61-R2).
		fm = color.NRGBA{R: 0xff, G: 0xc2, B: 0x2e, A: 0xa0}
	}
	e.FindMatch = fm
	e.Sticky, e.StickyEdge = sticky, t.Border
	e.Kinds = [syntax.NumKinds]color.NRGBA{
		syntax.Plain:       plain,
		syntax.Keyword:     kind(s.purple),
		syntax.Opcode:      kind(s.blue),
		syntax.Directive:   kind(s.orange),
		syntax.Label:       kind(s.yellow),
		syntax.Number:      kind(s.orange),
		syntax.String:      kind(s.green),
		syntax.ControlCode: kind(s.cyan),
		syntax.Comment:     kind(s.comment),
		syntax.Operator:    kind(s.operator),
		syntax.LineNumber:  kind(s.lineNumber),
		syntax.Data:        kind(s.data),
		syntax.Error:       kind(s.red),
	}
	t.Editor = e
	return t
}

// statusDebug is the status bar's fill in a debug session: Chrome mixed
// towards the hue, as far as 18 % (14 % in a light theme), but only as far
// as body and secondary text keep AA and the semantic colours and the
// accent keep 3:1 on it. At no tint it is Chrome, where all of them pass.
func statusDebug(t *Theme, hue color.NRGBA) color.NRGBA {
	tint := 0.18
	if !t.Dark {
		tint = 0.14
	}
	for ; tint > 0.001; tint -= 0.01 {
		c := Mix(t.Chrome, hue, tint)
		if StatusDebugReadable(t, c) {
			return c
		}
	}
	return t.Chrome
}

// StatusDebugReadable reports whether the text and icon colours the status
// bar uses are readable on bg: Text and TextSecondary at AA for body text,
// Accent, Error, Warning, OK and Info at 3:1.
func StatusDebugReadable(t *Theme, bg color.NRGBA) bool {
	for _, c := range []color.NRGBA{t.Text, t.TextSecondary} {
		if Contrast(c, bg) < AABody {
			return false
		}
	}
	for _, c := range []color.NRGBA{t.Accent, t.Error, t.Warning, t.OK, t.Info} {
		if Contrast(c, bg) < AAUI {
			return false
		}
	}
	return true
}

// minContrast2 is the lowest contrast of any of fgs on bg.
func minContrast2(fgs []color.NRGBA, bg color.NRGBA) float64 {
	m := 1e9
	for _, f := range fgs {
		if c := Contrast(f, bg); c < m {
			m = c
		}
	}
	return m
}
