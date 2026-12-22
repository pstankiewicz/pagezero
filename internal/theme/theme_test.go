package theme

import (
	"fmt"
	"image/color"
	"reflect"
	"strings"
	"testing"

	"pagezero/internal/syntax"
)

// colours walks every colour field of v (structs and arrays included) and
// calls f with its path.
func colours(path string, v reflect.Value, f func(string, color.NRGBA)) {
	if v.Type() == reflect.TypeOf(color.NRGBA{}) {
		f(path, v.Interface().(color.NRGBA))
		return
	}
	switch v.Kind() {
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			colours(path+"."+v.Type().Field(i).Name, v.Field(i), f)
		}
	case reflect.Array:
		for i := 0; i < v.Len(); i++ {
			colours(fmt.Sprintf("%s[%d]", path, i), v.Index(i), f)
		}
	}
}

func TestEveryTokenIsSet(t *testing.T) {
	ids := map[string]bool{}
	for _, th := range All() {
		if th.ID == "" || th.NameKey == "" || ids[th.ID] {
			t.Fatalf("theme %+q: bad or duplicate ID or name key", th.ID)
		}
		ids[th.ID] = true
		colours(th.ID, reflect.ValueOf(*th), func(p string, c color.NRGBA) {
			if c.A == 0 {
				t.Errorf("%s is not set", p)
			}
		})
	}
	for _, want := range []string{"pagezero-dark", "pagezero-light", "solarized-dark", "solarized-light", "gruvbox-dark", "nord", "c64"} {
		if !ids[want] {
			t.Errorf("no theme %q", want)
		}
	}
	if Default().ID != "pagezero-dark" {
		t.Fatalf("default is %q", Default().ID)
	}
}

// TestContrast checks WCAG AA for the text of every theme: body and
// secondary text on every surface it is drawn on, accent and semantic
// colours on the surfaces, every syntax colour on the editor's background
// and current line, text on primary buttons and on selected rows, and 3:1
// for the focus ring and the gutter's line numbers.
func TestContrast(t *testing.T) {
	type pair struct {
		name   string
		fg, bg color.NRGBA
		min    float64
	}
	for _, th := range All() {
		var ps []pair
		surf := map[string]color.NRGBA{"Base": th.Base, "Chrome": th.Chrome, "Raised": th.Raised, "Overlay": th.Overlay}
		rows := map[string]color.NRGBA{"Hover": th.Hover, "Selection": th.Selection}
		// Semantic text on a hovered row or a pressed control (audit 49, C49-R2).
		for rn, bg := range map[string]color.NRGBA{"Hover": th.Hover, "Pressed": th.Pressed} {
			for fn, fg := range map[string]color.NRGBA{
				"Accent": th.Accent, "Error": th.Error, "Warning": th.Warning, "OK": th.OK, "Info": th.Info,
				"Changed": th.Changed, "Symbol": th.Symbol,
			} {
				ps = append(ps, pair{fn + "/" + rn, fg, bg, AABody})
			}
		}
		for sn, bg := range surf {
			rows[sn] = bg
			for fn, fg := range map[string]color.NRGBA{
				"Accent": th.Accent, "Error": th.Error, "Warning": th.Warning, "OK": th.OK, "Info": th.Info,
				"Changed": th.Changed, "Symbol": th.Symbol,
			} {
				ps = append(ps, pair{fn + "/" + sn, fg, bg, AABody})
			}
			ps = append(ps, pair{"Focus/" + sn, th.Focus, bg, AAUI})
			v := reflect.ValueOf(th.Hue)
			for i := 0; i < v.NumField(); i++ {
				ps = append(ps, pair{"Hue." + v.Type().Field(i).Name + "/" + sn, v.Field(i).Interface().(color.NRGBA), bg, AABody})
			}
		}
		for rn, bg := range rows {
			ps = append(ps, pair{"Text/" + rn, th.Text, bg, AABody})
			if rn != "Selection" {
				ps = append(ps, pair{"TextSecondary/" + rn, th.TextSecondary, bg, AABody})
			}
		}
		ps = append(ps, pair{"TextSecondary/Selection", th.TextSecondary, th.Selection, AAUI})
		// The status bar in a debug session: its text at AA, its icons
		// (state, problems, the run state's colours) at 3:1, and a fill
		// that differs from the usual bar.
		ps = append(ps, pair{"Text/StatusDebug", th.Text, th.StatusDebug, AABody},
			pair{"TextSecondary/StatusDebug", th.TextSecondary, th.StatusDebug, AABody})
		for fn, fg := range map[string]color.NRGBA{"Accent": th.Accent, "Error": th.Error, "Warning": th.Warning, "OK": th.OK, "Info": th.Info} {
			ps = append(ps, pair{fn + "/StatusDebug", fg, th.StatusDebug, AAUI})
		}
		if th.StatusDebug == th.Chrome {
			t.Errorf("%s: the debug status bar looks like the usual one", th.ID)
		}
		ps = append(ps, pair{"OnAccent/AccentFill", th.OnAccent, th.AccentFill, AABody})
		e := th.Editor
		for k := syntax.Kind(0); k < syntax.NumKinds; k++ {
			ps = append(ps,
				pair{fmt.Sprintf("Kind%d/Background", k), e.Kinds[k], e.Background, AABody},
				pair{fmt.Sprintf("Kind%d/CurrentLine", k), e.Kinds[k], e.CurrentLine, AABody},
				pair{fmt.Sprintf("Kind%d/Sticky", k), e.Kinds[k], e.Sticky, AABody},
				pair{fmt.Sprintf("Kind%d/Selection", k), e.Kinds[k], e.Selection, AAUI},
				pair{fmt.Sprintf("Kind%d/Exec", k), e.Kinds[k], e.Exec, AAUI},
				pair{fmt.Sprintf("Kind%d/ExecDrive", k), e.Kinds[k], e.ExecDrive, AAUI})
		}
		ps = append(ps,
			pair{"Plain/Selection", e.Kinds[syntax.Plain], e.Selection, AABody},
			pair{"GutterText/Gutter", e.GutterText, e.Gutter, AAUI},
			pair{"GutterText/CurrentLine", e.GutterText, e.CurrentLine, AAUI},
			pair{"TextDisabled/Raised", th.TextDisabled, th.Raised, AAUI},
			pair{"TextDisabled/Overlay", th.TextDisabled, th.Overlay, AAUI},
			pair{"TextDisabled/Hover", th.TextDisabled, th.Hover, AAUI},
			pair{"Selection/Background", e.Selection, e.Background, 1.3},
			pair{"Border/Hover", th.Border, th.Hover, 1.3},
			pair{"InlineText/Background", e.InlineText, e.Background, AABody},
			pair{"InlineText/CurrentLine", e.InlineText, e.CurrentLine, AABody},
			pair{"InlineText/Exec", e.InlineText, e.Exec, AABody},
			pair{"InlineText/ExecDrive", e.InlineText, e.ExecDrive, AABody},
			pair{"ValueChanged/Background", e.ValueChanged, e.Background, AABody},
			pair{"ValueChanged/CurrentLine", e.ValueChanged, e.CurrentLine, AABody},
			pair{"ValueChanged/Exec", e.ValueChanged, e.Exec, AABody},
			pair{"ValueChanged/ExecDrive", e.ValueChanged, e.ExecDrive, AABody},
			pair{"Caret/Background", e.Caret, e.Background, AAUI})
		for _, p := range ps {
			if r := Contrast(p.fg, p.bg); r < p.min {
				t.Errorf("%s: %s contrast %.2f < %.1f", th.ID, p.name, r, p.min)
			}
		}
	}
}

func TestContrastMath(t *testing.T) {
	black, white := color.NRGBA{A: 0xff}, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	if r := Contrast(black, white); r < 20.99 || r > 21.01 {
		t.Fatalf("black/white %.3f", r)
	}
	if r := Contrast(white, white); r != 1 {
		t.Fatalf("white/white %.3f", r)
	}
	// #777 on white is the textbook 4.48.
	grey := color.NRGBA{R: 0x77, G: 0x77, B: 0x77, A: 0xff}
	if r := Contrast(grey, white); r < 4.47 || r > 4.49 {
		t.Fatalf("#777/white %.3f", r)
	}
	if c := ensure(grey, AABody, false, white); Contrast(c, white) < AABody {
		t.Fatalf("ensure gave %v", c)
	}
	if c := ensure(black, AABody, true, white); c != black {
		t.Fatalf("ensure changed a colour that was good enough: %v", c)
	}
}

func TestUseAndResolve(t *testing.T) {
	defer Use(nil)
	if Active() != Default() {
		t.Fatal("the default is not active")
	}
	n := ByID("nord")
	if !Use(n) || Active() != n || Use(n) {
		t.Fatal("Use did not switch exactly once")
	}
	if Resolve("") != Default() || Resolve("no-such") != Default() || Resolve("c64").ID != "c64" {
		t.Fatal("Resolve")
	}
	if !Use(nil) || Active() != Default() {
		t.Fatal("Use(nil) is not the default")
	}
}

// TestAdjustments lists the colours build moved to reach AA (go test -v).
func TestAdjustments(t *testing.T) {
	for _, s := range specs {
		th := build(s)
		for name, pair := range map[string][2]uint32{
			"text": {s.text, pack(th.Text)}, "text2": {s.text2, pack(th.TextSecondary)},
			"accent": {s.accent, pack(th.Accent)}, "accentFill": {s.accentFill, pack(th.AccentFill)},
			"comment": {s.comment, pack(th.Editor.Kinds[syntax.Comment])}, "purple": {s.purple, pack(th.Editor.Kinds[syntax.Keyword])},
		} {
			if pair[0] != pair[1] {
				t.Logf("%s: %s %06x -> %06x", s.id, name, pair[0], pair[1])
			}
		}
	}
}

func pack(c color.NRGBA) uint32 { return uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B) }

// TestUsedPairs checks every pair the window draws text and icons with
// (UsedPairs): AA for text, 3:1 for icons, rings and marks.
func TestUsedPairs(t *testing.T) {
	for _, th := range All() {
		for _, p := range UsedPairs(th) {
			if r := Contrast(p.FG, p.BG); r < p.Min {
				t.Errorf("%s: %s contrast %.2f < %.1f", th.ID, p.Name, r, p.Min)
			}
		}
	}
}

// TestXrayColours: every owner's cell is 3:1 on the grid's Base, the neutral
// one included, and the ink of the marks reads on every owner's cell.
func TestXrayColours(t *testing.T) {
	for _, th := range All() {
		for i, c := range XrayOwners(th) {
			if r := Contrast(c, th.Base); r < AAUI {
				t.Errorf("%s: owner %d on Base %.2f", th.ID, i, r)
			}
			if r := Contrast(XrayInk(th, c), c); r < AAUI {
				t.Errorf("%s: ink on owner %d %.2f", th.ID, i, r)
			}
		}
	}
}

// v160Kinds are the syntax colours of v1.6.0, in syntax.Kind order. Every
// theme keeps them: the fills they may land on (selection, stop lines) are
// weakened instead of the code being washed out (R59-P1).
var v160Kinds = map[string][syntax.NumKinds]uint32{
	"pagezero-dark":   {0xc8ccd4, 0xc678dd, 0x61afef, 0xd19a66, 0xe5c07b, 0xd19a66, 0x98c379, 0x56b6c2, 0x8b929a, 0xabb2bf, 0x8c9099, 0xb5cea8, 0xe06c75},
	"pagezero-light":  {0x1f2328, 0x8250df, 0x0a63c9, 0xbc4c00, 0x976500, 0xbc4c00, 0x1a7f37, 0x0a7a89, 0x677079, 0x424a53, 0x677079, 0x116329, 0xcf222e},
	"solarized-dark":  {0x93a1a1, 0x8f93d2, 0x4da0da, 0xdb815c, 0xbc951a, 0xdb815c, 0x8fa114, 0x3ba9a0, 0x8d9ca1, 0x93a1a1, 0x8a9ba1, 0x3ba9a0, 0xe87876},
	"solarized-light": {0x586e75, 0x5f63ac, 0x1e6fa8, 0xbb4514, 0x866500, 0xbb4514, 0x627100, 0x1f7770, 0x646d6d, 0x586e75, 0x646d6d, 0x1f7770, 0xca2e2b},
	"gruvbox-dark":    {0xebdbb2, 0xd3869b, 0x83a598, 0xfe8019, 0xfabd2f, 0xfe8019, 0xb8bb26, 0x8ec07c, 0xa3978a, 0xd5c4a1, 0xa89984, 0x8ec07c, 0xfc6a59},
	"nord":            {0xd8dee9, 0xc3a5bd, 0x98b2cc, 0xdaa18f, 0xebcb8b, 0xdaa18f, 0xa3be8c, 0x8fbcbb, 0xa7aebc, 0x98b2cc, 0xa5aebf, 0x8fbcbb, 0xd9a0a6},
	"c64":             {0xd6d2ff, 0xd391e9, 0xa9a1eb, 0xe8a060, 0xd8e48f, 0xe8a060, 0x9ad284, 0x8fd0e0, 0xa8a2e7, 0xc4bfff, 0xa9a1eb, 0x8fd0e0, 0xff8f80},
}

// TestSyntaxColoursKeepTheirLook: no theme washes out its code colours to
// serve a fill that shows rarely. The one exception is plain text in the
// Solarized themes; every other colour is the v1.6.0 one.
func TestSyntaxColoursKeepTheirLook(t *testing.T) {
	for _, th := range All() {
		want, ok := v160Kinds[th.ID]
		if !ok {
			continue
		}
		for k := syntax.Kind(0); k < syntax.NumKinds; k++ {
			// Exception: plain text must be AA on a selection that has to
			// stay visible on the Solarized editors (audit 58).
			if k == syntax.Plain && strings.HasPrefix(th.ID, "solarized") {
				continue
			}
			if got := pack(th.Editor.Kinds[k]); got != want[k] {
				t.Errorf("%s: kind %d is %06x, v1.6.0 had %06x", th.ID, k, got, want[k])
			}
		}
	}
}
