package ui

import (
	"testing"
	"time"

	"gioui.org/io/key"

	"pagezero/internal/ide"
)

func refsItems() []palItem {
	return []palItem{
		{title: "jsr shared", enabled: true, line: 3, file: "main.asm"},
		{title: "shared: rts", enabled: true, line: 0, file: "lib/util.asm"},
		{title: "jmp shared", enabled: true, line: 9, file: "main.asm"},
	}
}

func TestRefsPanelGroupsByFileAndSkipsHeadings(t *testing.T) {
	var r refsPanel
	r.items = refsItems()
	r.build()
	// main.asm (2 uses), lib/util.asm (1 use): two headings and three uses.
	if len(r.rows) != 5 || r.rows[0].item >= 0 || r.rows[0].n != 2 || r.rows[3].item >= 0 {
		t.Fatalf("rows %+v", r.rows)
	}
	if r.sel != 1 {
		t.Fatalf("selected row %d, want the first use", r.sel)
	}
	r.move(1)
	r.move(1)
	if r.sel != 4 {
		t.Fatalf("selected %d, want to skip the heading to row 4", r.sel)
	}
	r.move(1)
	if r.sel != 4 {
		t.Fatal("moved past the last use")
	}
	r.selectEdge(true)
	if r.sel != 1 {
		t.Fatal("Home did not select the first use")
	}
}

func TestRefsPanelStaysOpenWhileJumping(t *testing.T) {
	h := navProject(t)
	h.waitSymbols()
	h.at("shared")
	h.s.langReferences()
	h.waitFor("the references", func() bool { h.frame(); return h.s.refs.visible })
	h.frame()
	r := &h.s.refs
	n := len(r.items)
	if n < 2 {
		t.Fatalf("%d uses", n)
	}
	for i := 0; i < n; i++ {
		h.press(key.NameDownArrow, 0)
		h.press(key.NameReturn, 0)
		h.frame()
		if !r.visible || len(r.items) != n {
			t.Fatalf("step %d: the list closed or changed", i)
		}
	}
	h.press(key.NameEscape, 0)
	h.frame()
	if r.visible || r.items != nil {
		t.Fatal("Escape did not close and free the panel")
	}
}

func TestNextAndPreviousReferenceWrapAndKeepTheEditor(t *testing.T) {
	h := navProject(t)
	h.waitSymbols()
	h.at("shared")
	h.s.langReferences()
	h.waitFor("the references", func() bool { h.frame(); return h.s.refs.visible })
	h.frame()
	r := &h.s.refs
	first := r.sel
	h.s.runCommand(ide.CmdGoRefNext)
	if r.sel == first {
		t.Fatal("Next Reference did not move")
	}
	if !h.s.focus {
		t.Error("the editor lost the keyboard")
	}
	h.s.runCommand(ide.CmdGoRefPrev)
	if r.sel != first {
		t.Fatalf("Previous Reference: %d, want %d", r.sel, first)
	}
	h.s.runCommand(ide.CmdGoRefPrev) // wraps to the last use
	if r.sel <= first {
		t.Fatalf("no wrap: %d", r.sel)
	}
	if on, _ := h.s.cmdState(ide.CmdGoRefNext); !on {
		t.Error("the command is disabled with the panel open")
	}
	r.hide()
	if on, _ := h.s.cmdState(ide.CmdGoRefNext); on {
		t.Error("the command is enabled without a panel")
	}
}

// A click on a use selects it; a double click (or Enter) jumps to it (B34-R1).
func TestRefsPanelClickSelectsDoubleClickJumps(t *testing.T) {
	var r refsPanel
	r.items = refsItems()
	r.build()
	r.rowH, r.headerH, r.activated = 20, 20, -1
	now := time.Now()
	rowY := func(row int) int { return r.headerH + row*r.rowH + 2 }
	r.click(rowY(2), now)
	if r.sel != 2 || r.activated != -1 {
		t.Fatalf("a single click: sel %d, activated %d", r.sel, r.activated)
	}
	r.click(rowY(2), now.Add(100*time.Millisecond))
	if r.activated != 2 {
		t.Fatalf("a double click did not jump: %d", r.activated)
	}
	// A heading is not a use; a slow second click is a single click.
	r.activated = -1
	r.click(rowY(0), now.Add(time.Second))
	r.click(rowY(4), now.Add(2*time.Second))
	r.click(rowY(4), now.Add(3*time.Second))
	if r.sel != 4 || r.activated != -1 {
		t.Fatalf("slow clicks: sel %d, activated %d", r.sel, r.activated)
	}
}
