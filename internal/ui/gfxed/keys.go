package gfxed

import (
	"gioui.org/io/event"
	"gioui.org/io/key"

	"pagezero/internal/gfx"
)

// The keys of the editor without a modifier: tools, colour slots, grid, zoom
// and the previous and next sprite or character. They reach the editor only
// while it has the focus, so a text field in the window keeps its letters,
// and a key with Ctrl, Cmd or Alt never matches them (the filters take no
// such modifier), so the window's shortcuts stay as they are.

// toolKey is the key of a drawing tool; the filled shapes take Shift.
type toolKey struct {
	name  key.Name
	shift bool
}

var toolKeys = [numTools]toolKey{
	ToolPencil: {"B", false}, ToolLine: {"L", false},
	ToolRect: {"R", false}, ToolRectFill: {"R", true},
	ToolEllipse: {"O", false}, ToolEllipseFill: {"O", true},
	ToolFill: {"F", false}, ToolSelect: {"S", false},
}

// mods is the modifier of a tooltip for the key.
func (k toolKey) mods() key.Modifiers {
	if k.shift {
		return key.ModShift
	}
	return 0
}

// plainNames are the keys handled by plainKey.
var plainNames = []key.Name{"B", "L", "R", "O", "F", "S", "M", "V", "H", "X", "G",
	"1", "2", "3", "4", "5", "6", "7", "8", "0", "+", "=", "-", "[", "]", "N", "Y"}

// In the Vim mode H and L move, so Flip Horizontal and the Line tool have
// the keys Y and N there.
const (
	vimFlipH key.Name = "Y"
	vimLine  key.Name = "N"
)

// flipHKey and lineKey are the keys the tooltips show for the two.
func (e *Editor) flipHKey() key.Name {
	if e.HJKL {
		return vimFlipH
	}
	return "H"
}

func (e *Editor) lineKey() key.Name {
	if e.HJKL {
		return vimLine
	}
	return toolKeys[ToolLine].name
}

// plainFilters are the filters of the keys of plainKey. Shift is optional
// for the letters (filled shapes, the pixel grid) and for the key of plus.
func (e *Editor) plainFilters(fs []event.Filter) []event.Filter {
	for _, n := range plainNames {
		switch {
		case e.Kind == KindTiles && (n == "[" || n == "]"):
			continue // the map keys of the tile editor
		case e.HJKL && (n == "H" || n == "L"):
			continue // the Vim keys move
		case !e.HJKL && (n == vimFlipH || n == vimLine):
			continue // only the Vim mode needs them
		}
		var opt key.Modifiers
		if len(n) == 1 && (n[0] >= 'A' && n[0] <= 'Z' || n[0] == '=' || n[0] == '+') {
			opt = key.ModShift
		}
		fs = append(fs, key.Filter{Focus: e, Name: n, Optional: opt})
	}
	return fs
}

// plainKey does the key; it tells whether the key was one of these.
func (e *Editor) plainKey(ke key.Event) bool {
	if ke.Modifiers.Contain(key.ModShortcut) || ke.Modifiers.Contain(key.ModAlt) {
		return false
	}
	if ke.Name == key.NameEscape {
		return false // Escape cancels a stroke (handleKeys)
	}
	shift := ke.Modifiers.Contain(key.ModShift)
	n := ke.Name
	if e.HJKL && (n == "H" || n == "L") {
		return false
	}
	if !e.HJKL && (n == vimFlipH || n == vimLine) {
		return false
	}
	if e.drawing {
		// Not in the middle of a stroke.
		return true
	}
	if len(n) == 1 && n[0] >= '1' && n[0] <= '8' {
		e.selectSlot(int(n[0] - '1'))
		return true
	}
	switch n {
	case "B", "L", "R", "O", "F", "S", "M":
		t, ok := toolOfKey(n, shift)
		if ok {
			e.tool = t
		}
		return ok
	case "H", vimFlipH:
		e.FlipH()
	case vimLine:
		e.tool = ToolLine
	case "V":
		e.FlipV()
	case "X":
		e.Swap()
	case "G":
		if shift {
			actGrid(e, 1)
		} else {
			actGrid(e, 0)
		}
	case "+", "=":
		actZoom(e, 1)
	case "-":
		actZoom(e, -1)
	case "0":
		actFit(e, 0)
	case "[", "]":
		if e.Kind == KindTiles {
			return false
		}
		d := 1
		if n == "[" {
			d = -1
		}
		switch e.Kind {
		case KindSprites:
			e.SetSprite(e.curSprite + d)
		case KindCharset:
			e.SetChar(e.curChar + d)
		case KindScreen:
			last := 255
			if e.ts.Mode() == gfx.TextECM {
				last = 63
			}
			e.chr = min(max(e.chr+d, 0), last)
		}
	default:
		return false
	}
	return true
}

// toolOfKey is the tool of a letter; M is another key of Select.
func toolOfKey(n key.Name, shift bool) (Tool, bool) {
	if n == "M" {
		return ToolSelect, true
	}
	for t := Tool(0); t < numTools; t++ {
		if toolKeys[t].name == n && toolKeys[t].shift == shift {
			return t, true
		}
	}
	// Shift with a key that has no filled shape picks the plain tool.
	if shift {
		return toolOfKey(n, false)
	}
	return 0, false
}
