package ide

import (
	"strings"
	"testing"

	"gioui.org/io/key"

	"pagezero/internal/editor/buffer"
)

func marks(b *Bookmarks) string {
	var out []string
	for _, x := range b.List() {
		out = append(out, x.File+":"+string(rune('0'+x.Line)))
	}
	return strings.Join(out, " ")
}

func TestBookmarkToggleSetAndNames(t *testing.T) {
	var b Bookmarks
	if on, ok := b.Toggle("a.asm", 3); !on || !ok {
		t.Fatal("toggle on")
	}
	if on, ok := b.Toggle("a.asm", 3); on || !ok || b.Len() != 0 {
		t.Fatal("toggle off")
	}
	if added, ok := b.Set(`src\b.asm`, 2, "  irq\tentry\n "); !added || !ok {
		t.Fatal("set")
	}
	got, _ := b.Get("src/b.asm", 2)
	if got.Name != "irq entry" {
		t.Fatalf("name %q", got.Name)
	}
	if added, _ := b.Set("src/b.asm", 2, "x"); added {
		t.Fatal("rename added a second one")
	}
	if g, _ := b.Get("src/b.asm", 2); g.Name != "x" || b.Len() != 1 {
		t.Fatal("rename")
	}
	if n := CleanBookmarkName(strings.Repeat("é", 200)); len([]rune(n)) != MaxBookmarkName {
		t.Fatalf("long name %d", len([]rune(n)))
	}
}

func TestBookmarkNextPrevAcrossFilesWithWrap(t *testing.T) {
	var b Bookmarks
	b.Toggle("b.asm", 1)
	b.Toggle("a.asm", 5)
	b.Toggle("a.asm", 2)
	if marks(&b) != "a.asm:2 a.asm:5 b.asm:1" {
		t.Fatalf("order %s", marks(&b))
	}
	n, _ := b.Next("a.asm", 2, 1)
	if n.Line != 5 {
		t.Fatal("next in file")
	}
	n, _ = b.Next("a.asm", 5, 1)
	if n.File != "b.asm" {
		t.Fatal("next across files")
	}
	n, _ = b.Next("b.asm", 1, 1)
	if n.File != "a.asm" || n.Line != 2 {
		t.Fatal("next wraps")
	}
	n, _ = b.Next("a.asm", 2, -1)
	if n.File != "b.asm" {
		t.Fatal("prev wraps")
	}
	n, _ = b.Next("a.asm", 4, -1) // not on a bookmark
	if n.Line != 2 {
		t.Fatalf("prev from a free line: %+v", n)
	}
	n, _ = b.Next("a.asm", 3, 1)
	if n.Line != 5 {
		t.Fatalf("next from a free line: %+v", n)
	}
	n, _ = b.Next("", 0, 1)
	if n.File != "a.asm" || n.Line != 2 {
		t.Fatal("next from nowhere")
	}
	var e Bookmarks
	if _, ok := e.Next("a", 1, 1); ok {
		t.Fatal("empty")
	}
}

func TestBookmarksMoveWithEditsAndDrop(t *testing.T) {
	var b Bookmarks
	b.Toggle("a.asm", 3)
	b.Toggle("a.asm", 6)
	b.Toggle("o.asm", 3)
	// Two lines inserted above line 3 (the edit began on line 1).
	b.Shift("a.asm", buffer.Edit{Line: 0, Inserted: 2})
	if marks(&b) != "a.asm:5 a.asm:8 o.asm:3" {
		t.Fatalf("after insert %s", marks(&b))
	}
	// Enter at the start of line 5 pushes it down.
	b.Shift("a.asm", buffer.Edit{Line: 4, Inserted: 1, LineStart: true})
	if marks(&b) != "a.asm:6 a.asm:9 o.asm:3" {
		t.Fatalf("after enter %s", marks(&b))
	}
	// One line break removed after line 7: line 9 moves up.
	if n := b.Shift("a.asm", buffer.Edit{Line: 6, Removed: 1}); n != 0 {
		t.Fatalf("dropped %d", n)
	}
	if marks(&b) != "a.asm:6 a.asm:8 o.asm:3" {
		t.Fatalf("after delete %s", marks(&b))
	}
	// Two line breaks removed from line 5: the bookmark on line 6 is joined
	// into line 5 and goes; the one below moves up.
	if n := b.Shift("a.asm", buffer.Edit{Line: 4, Removed: 2}); n != 1 {
		t.Fatalf("dropped %d", n)
	}
	if marks(&b) != "a.asm:6 o.asm:3" {
		t.Fatalf("after delete %s", marks(&b))
	}
}

func TestBookmarksPersistAndBadFile(t *testing.T) {
	var b Bookmarks
	b.Toggle("a.asm", 3)
	b.Set("src/b.asm", 9, "irq")
	b.Toggle("/home/x/outside.asm", 4)
	ex := b.Export()
	if len(ex) != 2 {
		t.Fatalf("absolute files must not be saved: %+v", ex)
	}
	var c Bookmarks
	c.Toggle("/home/x/keep.asm", 1)
	c.Toggle("old.asm", 1)
	c.Restore(ex)
	if marks(&c) != "/home/x/keep.asm:1 a.asm:3 src/b.asm:9" {
		t.Fatalf("restore %s", marks(&c))
	}
	bad := []BookmarkState{
		{File: "../x.asm", Line: 1}, {File: "a/../../x", Line: 1}, {File: "/etc/passwd", Line: 1},
		{File: `C:\x.asm`, Line: 1}, {File: "c:/x", Line: 1}, {File: "", Line: 1}, {File: "ok.asm", Line: 0},
		{File: "ok.asm", Line: -4}, {File: "ok.asm", Line: 1 << 30}, {File: `sub\ok.asm`, Line: 2, Name: "n\x00\n"},
	}
	got := cleanBookmarks(bad)
	if len(got) != 1 || got[0].File != "sub/ok.asm" || got[0].Name != "n" {
		t.Fatalf("clean %+v", got)
	}
	many := make([]BookmarkState, MaxBookmarks+50)
	for i := range many {
		many[i] = BookmarkState{File: "f.asm", Line: i + 1}
	}
	var d Bookmarks
	d.Restore(many)
	if d.Len() != MaxBookmarks {
		t.Fatalf("cap %d", d.Len())
	}
	if _, ok := d.Toggle("g.asm", 1); ok {
		t.Fatal("full set took another")
	}
}

func TestBookmarkClearAndAddBack(t *testing.T) {
	var b Bookmarks
	b.Set("a.asm", 1, "one")
	b.Toggle("a.asm", 4)
	old := b.Clear()
	if b.Len() != 0 || len(old) != 2 {
		t.Fatal("clear")
	}
	if n := b.Add(old); n != 2 || b.Len() != 2 {
		t.Fatal("undo")
	}
	if g, _ := b.Get("a.asm", 1); g.Name != "one" {
		t.Fatal("name lost")
	}
}

// The bookmark keys exist in both presets on every OS, fire their command
// and are shown by the menus.
func TestBookmarkKeysOnEveryOSAndPreset(t *testing.T) {
	defer func() { linuxDesktopKeys = false }()
	for _, name := range []string{"vscode", "jetbrains"} {
		for _, mac := range []bool{true, false} {
			for _, lin := range []bool{false, true} {
				if mac && lin {
					continue
				}
				linuxDesktopKeys = lin
				km, _ := PresetFor(name, mac)
				for c, n := range map[Command]key.Name{CmdEditToggleBookmark: "H", CmdGoNextBookmark: "]", CmdGoPrevBookmark: "["} {
					ks := km.Keys(c)
					if len(ks) != 1 || ks[0].Name != n {
						t.Fatalf("%s mac=%v: %s keys %v", name, mac, c, ks)
					}
					want := key.ModAlt | key.ModShift
					if mac {
						want = key.ModCommand | key.ModAlt | key.ModShift
					}
					if ks[0].Modifiers != want {
						t.Errorf("%s mac=%v: %s modifiers %v", name, mac, c, ks[0].Modifiers)
					}
					if got, ok := km.Match(key.Event{Name: n, Modifiers: want, State: key.Press}); !ok || got != c {
						t.Errorf("%s mac=%v: key does not fire %s", name, mac, c)
					}
					if km.Shortcut(c) == "" {
						t.Errorf("no shortcut text for %s", c)
					}
				}
				for _, c := range []Command{CmdEditNameBookmark, CmdEditClearBookmarks, CmdViewBookmarks} {
					if len(km.Keys(c)) != 0 {
						t.Errorf("%s has a key", c)
					}
				}
			}
		}
	}
}
