package ui

import (
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
)

// TestTabSwitcherShots renders the Ctrl+Tab list with ten tabs, one of them
// changed and one with a very long name, in a wide and a narrow window, in
// English and Polish. It runs only with PZ_SHOTS=<dir>. Everything shown is
// made up by the test.
func TestTabSwitcherShots(t *testing.T) {
	dir := showcaseDir(t)
	for _, lang := range []string{"en", "pl"} {
		t.Run(lang, func(t *testing.T) {
			extra := map[string]string{}
			var paths []string
			for i := 0; i < 9; i++ {
				p := fmt.Sprintf("src/module%d.asm", i)
				if i == 4 {
					p = "src/a_really_long_file_name_for_the_sprite_multiplexer_and_raster_irq_chain.asm"
				}
				extra[p] = "start: rts\n"
				paths = append(paths, p)
			}
			r := newUXBarRigFiles(t, lang, extra)
			s := r.s
			root := s.ws.Root
			for _, p := range paths {
				s.openPath(filepath.Join(root, filepath.FromSlash(p)))
			}
			r.settle(3)
			r.typeText("nop\n") // the last opened tab is changed
			s.mruKey(key.Event{Name: key.NameCtrl, State: key.Press})
			s.stepMRU(1)
			s.stepMRU(1)
			s.stepMRU(1)
			if !s.mruSw.on {
				t.Fatal("no walk under way")
			}
			s.mruSw.since = time.Now().Add(-time.Second)
			for _, w := range []int{1280, 600} {
				r.size = image.Pt(w, 700)
				r.settle(3)
				r.shot(t, dir, fmt.Sprintf("tabswitch-%s-%d.png", lang, w))
			}
			// Walking past the eighth row scrolls the list.
			for i := 0; i < 6; i++ {
				s.stepMRU(1)
			}
			r.size = image.Pt(1280, 700)
			r.settle(3)
			r.shot(t, dir, fmt.Sprintf("tabswitch-%s-deep.png", lang))
			s.mruKey(key.Event{Name: key.NameCtrl, State: key.Release})
		})
	}
}

// Without a walk the switcher takes neither Escape nor Enter, and asks the
// window for them only while a walk is under way.
func TestTabSwitcherLeavesEscapeAndEnter(t *testing.T) {
	root := demoProject(t)
	h := newHarnessOpts(t, Options{Path: root})
	h.waitTree()
	s := h.s
	for _, n := range []key.Name{key.NameEscape, key.NameReturn, key.NameEnter} {
		if s.mruKey(key.Event{Name: n, State: key.Press}) {
			t.Errorf("%s taken with no walk", n)
		}
	}
	if fs := s.mruKeyFilters(); len(fs) != 1 || fs[0].Name != key.NameCtrl {
		t.Fatalf("idle filters: %+v", fs)
	}
	s.openPath(filepath.Join(root, "src", "main.asm"))
	s.openPath(filepath.Join(root, "src", "irq.asm"))
	s.mruKey(key.Event{Name: key.NameCtrl, State: key.Press})
	s.stepMRU(1)
	var names []string
	for _, f := range s.mruKeyFilters() {
		names = append(names, string(f.Name))
	}
	if got := strings.Join(names, ","); !strings.Contains(got, string(key.NameEscape)) || !strings.Contains(got, string(key.NameReturn)) {
		t.Fatalf("walk filters: %s", got)
	}
}

// The switcher says how many tabs it hides.
func TestTabSwitcherMoreHint(t *testing.T) {
	s, _ := testToolsState(t)
	if got := s.tr.TF("tabswitch_more", map[string]any{"N": 2}); got != "+2 more" {
		t.Fatalf("hint %q", got)
	}
}
