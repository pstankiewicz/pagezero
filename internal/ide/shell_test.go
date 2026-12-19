package ide

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"gioui.org/io/key"

	"pagezero/internal/project"
)

func TestParseKey(t *testing.T) {
	cases := []struct {
		in   string
		name key.Name
		mods key.Modifiers
	}{
		{"F5", key.NameF5, 0},
		{"ctrl+shift+p", "P", key.ModCtrl | key.ModShift},
		{"Mod+\\", "\\", key.ModShortcut},
		{"Ctrl+Tab", key.NameTab, key.ModCtrl},
		{"Shift+Enter", key.NameReturn, key.ModShift},
		{"Alt+Plus", "+", key.ModAlt},
	}
	for _, c := range cases {
		n, m, err := ParseKey(c.in)
		if err != nil || n != c.name || m != c.mods {
			t.Errorf("ParseKey(%q) = %q %v %v", c.in, n, m, err)
		}
	}
	for _, bad := range []string{"", "Ctrl+", "Hyper+X", "Ctrl+Foo", "F13"} {
		if _, _, err := ParseKey(bad); err == nil {
			t.Errorf("ParseKey(%q) accepted", bad)
		}
	}
}

// B37-R2: the Super key is "Win" on Windows and "Super" elsewhere.
func TestSuperLabelByOS(t *testing.T) {
	for goos, want := range map[string]string{"windows": "Win+", "linux": "Super+", "freebsd": "Super+"} {
		if got := superLabel(goos); got != want {
			t.Errorf("superLabel(%q) = %q, want %q", goos, got, want)
		}
	}
}

func TestFormatKey(t *testing.T) {
	cases := []struct {
		name key.Name
		mods key.Modifiers
		mac  bool
		want string
	}{
		{"P", key.ModCtrl | key.ModShift, false, "Ctrl+Shift+P"},
		{"P", key.ModCommand | key.ModShift, false, "Shift+" + superLabel(runtime.GOOS) + "P"},
		{key.NameReturn, key.ModCtrl, false, "Ctrl+Enter"},
		{key.NameDeleteBackward, key.ModAlt, false, "Alt+Backspace"},
		// macOS: glyphs in Apple's order (Control, Option, Shift, Command), no plus signs.
		{"P", key.ModCommand | key.ModShift, true, "⇧⌘P"},
		{"P", key.ModCtrl | key.ModAlt | key.ModShift | key.ModCommand, true, "⌃⌥⇧⌘P"},
		{"B", key.ModCommand | key.ModAlt, true, "⌥⌘B"},
		{key.NameReturn, key.ModCommand, true, "⌘⏎"},
		{key.NameDeleteBackward, key.ModCommand, true, "⌘⌫"},
		{key.NameEscape, 0, true, "⎋"},
		{key.NameUpArrow, key.ModAlt | key.ModCommand, true, "⌥⌘↑"},
		{key.NameF5, key.ModCommand, true, "⌘F5"},
		{key.NameSpace, key.ModCommand, true, "⌘Space"},
	}
	for _, c := range cases {
		if got := FormatKey(c.name, c.mods, c.mac); got != c.want {
			t.Errorf("FormatKey(%q, %v, mac=%v) = %q, want %q", c.name, c.mods, c.mac, got, c.want)
		}
	}
}

// Every non-ASCII rune of the macOS labels is in KeyGlyphs, which the symbol
// font is checked against.
func TestMacLabelsUseOnlyKnownGlyphs(t *testing.T) {
	for _, preset := range []string{"vscode", "jetbrains"} {
		km, _ := PresetFor(preset, true)
		for _, b := range km.Bindings() {
			for _, r := range FormatKey(b.Name, b.Modifiers, true) {
				if r > 0x7f && !strings.ContainsRune(KeyGlyphs, r) {
					t.Errorf("%s: U+%04X of %s is not in KeyGlyphs", preset, r, b.Command)
				}
			}
		}
	}
}

func TestPresetsHaveNoDuplicateKeys(t *testing.T) {
	for _, pc := range presetCases() {
		name, binds := pc.preset, pc.binds
		seen := map[chord]Command{}
		for _, b := range binds {
			c := chord{b.Name, b.Modifiers}
			if prev, dup := seen[c]; dup {
				t.Errorf("%s: %s and %s share %s", name, prev, b.Command, FormatKey(b.Name, b.Modifiers, false))
			}
			seen[c] = b.Command
		}
		if _, ok := Preset(name); !ok {
			t.Errorf("preset %q missing", name)
		}
	}
}

// The graphics shortcuts must not collide with VS Code's.
func TestVSCodePresetAvoidsOldCollisions(t *testing.T) {
	// Every OS flavour of the preset is checked, not only the host's.
	for _, pc := range presetCases() {
		if pc.preset != PresetVSCode {
			continue
		}
		k, _ := PresetFor(pc.preset, pc.mac)
		mod := ctrl
		if pc.mac {
			mod = cmd
		}
		for _, l := range []key.Name{"E", "W", "I"} { // O is Open Folder
			if c, ok := k.Match(key.Event{Name: l, Modifiers: mod | shift, State: key.Press}); ok {
				t.Errorf("%s: Mod+Shift+%s is bound to %s", pc.name, l, c)
			}
		}
		if c, _ := k.Match(key.Event{Name: key.NameF4, State: key.Press}); c != CmdGfxEditAtCaret {
			t.Errorf("%s: F4 = %q", pc.name, c)
		}
		if c, _ := k.Match(key.Event{Name: "P", Modifiers: mod | shift, State: key.Press}); c != CmdViewPalette {
			t.Errorf("%s: palette = %q", pc.name, c)
		}
	}
}

func TestUserKeymap(t *testing.T) {
	k, warn, err := ParseKeymap([]byte(`
preset = "jetbrains"
[keys]
"Ctrl+Shift+K" = "build"
"F8" = ""
"Ctrl+Q" = "nonsense"
"Bogus+X" = "build"
"Mod+Z" = "edit.undo"
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(warn) != 2 {
		t.Errorf("warnings: %v", warn)
	}
	if c, ok := k.Match(key.Event{Name: "K", Modifiers: key.ModCtrl | key.ModShift, State: key.Press}); !ok || c != CmdBuild {
		t.Error("user key not bound")
	}
	if _, ok := k.Match(key.Event{Name: key.NameF8, State: key.Press}); ok {
		t.Error("F8 not freed")
	}
	if c, _ := k.Match(key.Event{Name: key.NameF7, State: key.Press}); c != CmdStepInto {
		t.Error("jetbrains preset not used")
	}
	if _, _, err := ParseKeymap([]byte("preset = [")); err == nil {
		t.Error("bad TOML accepted")
	}
	if _, _, err := ParseKeymap([]byte(KeymapTemplate)); err != nil {
		t.Errorf("template does not parse: %v", err)
	}
}

func TestLoadKeymapMissing(t *testing.T) {
	k, warn, err := LoadKeymap(filepath.Join(t.TempDir(), "none.toml"))
	if err != nil || warn != nil || k == nil {
		t.Fatal(err, warn)
	}
}

func TestShortcutText(t *testing.T) {
	k := DefaultKeymap()
	if s := k.Shortcut(CmdViewPalette); !strings.Contains(s, "P") {
		t.Errorf("palette shortcut %q", s)
	}
	if k.Shortcut(CmdFileOpenFolder) == "" || k.Shortcut(CmdFileNewProject) == "" {
		t.Error("open folder and new project should have keys")
	}
}

func TestEveryCommandHasATitleKey(t *testing.T) {
	seen := map[Command]bool{}
	for _, c := range AllCommands {
		if seen[c] {
			t.Errorf("%s listed twice", c)
		}
		seen[c] = true
		if !strings.HasPrefix(c.TitleKey(), "cmd_") || strings.Contains(c.TitleKey(), ".") {
			t.Errorf("bad key %q", c.TitleKey())
		}
	}
}

func TestFuzzy(t *testing.T) {
	if _, _, ok := Fuzzy("zz", "main.asm"); ok {
		t.Error("matched")
	}
	if _, _, ok := Fuzzy("", "x"); !ok {
		t.Error("empty pattern")
	}
	a, _, _ := Fuzzy("main", "src/main.asm")
	b, _, _ := Fuzzy("main", "src/domain_a_i_n.asm")
	if a <= b {
		t.Errorf("basename match %d should beat scattered %d", a, b)
	}
	_, pos, ok := Fuzzy("ba", "build/all")
	if !ok || len(pos) != 2 || pos[0] != 0 {
		t.Errorf("pos %v", pos)
	}
	r := RankFuzzy("b", []string{"x", "b1", "ab", "b2"}, 2)
	if len(r) != 2 || r[0].Index != 1 {
		t.Errorf("rank %+v", r)
	}
	// Linear on hostile input: a long text and a long pattern.
	long := strings.Repeat("ab", 200000)
	Fuzzy(strings.Repeat("ba", 1000), long)
}

func TestFuzzyRejectsLooseMatches(t *testing.T) {
	titles := []string{"Previous Problem", "Next Problem", "Split Right", "Split Down", "Stop", "Toggle Problems",
		"Go to Line…", "Build and Run", "Start Debugging / Continue", "Select All"}
	for _, c := range []struct {
		pat  string
		want []string
	}{
		{"spl", []string{"Split Right", "Split Down"}},
		{"sr", []string{"Split Right", "Start Debugging / Continue"}},
		{"splt rt", []string{"Split Right"}},
		{"prob", []string{"Previous Problem", "Next Problem", "Toggle Problems"}},
		{"pp", []string{"Previous Problem"}},
		{"gtl", []string{"Go to Line…"}},
		{"sd", []string{"Split Down", "Start Debugging / Continue"}},
		{"roblem", []string{"Previous Problem", "Next Problem", "Toggle Problems"}}, // a plain substring
	} {
		got := map[string]bool{}
		for _, r := range RankFuzzy(c.pat, titles, 20) {
			got[titles[r.Index]] = true
		}
		if len(got) != len(c.want) {
			t.Errorf("%q matched %v, want %v", c.pat, got, c.want)
			continue
		}
		for _, w := range c.want {
			if !got[w] {
				t.Errorf("%q matched %v, want %v", c.pat, got, c.want)
			}
		}
	}
	if r := RankFuzzy("sr", titles, 20); titles[r[0].Index] != "Split Right" {
		t.Errorf("sr ranks %q first", titles[r[0].Index])
	}
	// Ranking: a word start and contiguous letters beat a later start.
	r := RankFuzzy("pro", []string{"Toggle Problems", "Previous Problem", "Prompt"}, 3)
	if len(r) == 0 || r[0].Index != 2 {
		t.Errorf("rank %+v", r)
	}
}

func TestFuzzyPositionsMatchLetters(t *testing.T) {
	for _, c := range [][2]string{{"ba", "build/all"}, {"sr", "Split Right"}, {"main", "src/main.asm"}, {"ÓŁ", "wół"}, {"gtl", "Go to Line"}} {
		_, pos, ok := Fuzzy(c[0], c[1])
		if !ok || len(pos) != len([]rune(c[0])) {
			t.Fatalf("%v: %v %v", c, pos, ok)
		}
		prev := -1
		pat := []rune(strings.ToLower(c[0]))
		for i, p := range pos {
			if p <= prev {
				t.Errorf("%v: positions not ascending: %v", c, pos)
			}
			r, _ := utf8.DecodeRuneInString(c[1][p:])
			if unicode.ToLower(r) != pat[i] {
				t.Errorf("%v: position %d is %q, want %q", c, p, r, pat[i])
			}
			prev = p
		}
	}
}

func TestListDirOrderAndFilter(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"zeta", "Alpha", ".git", "build"} {
		os.Mkdir(filepath.Join(root, d), 0o755)
	}
	for _, f := range []string{"b.asm", "A.bas", ".hidden", ".DS_Store", ".b.asm.pagezero-123", ".b.asm.pagezero-bak-9"} {
		os.WriteFile(filepath.Join(root, f), nil, 0o644)
	}
	es, trunc, err := ListDir(root, map[string]bool{filepath.Join(root, "build"): true})
	if err != nil || trunc {
		t.Fatal(err, trunc)
	}
	var names []string
	for _, e := range es {
		names = append(names, e.Name)
	}
	want := "Alpha build zeta .hidden A.bas b.asm"
	if strings.Join(names, " ") != want {
		t.Errorf("order %v", names)
	}
	dim := map[string]bool{}
	for _, e := range es {
		dim[e.Name] = e.Dim
	}
	if !dim["build"] || !dim[".hidden"] || dim["Alpha"] {
		t.Errorf("dim %v", dim)
	}
}

func TestFileOpsStayInside(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if _, err := CreateFile(root, root, "../x.txt"); err == nil {
		t.Error("created outside")
	}
	if _, err := CreateFile(root, root, "a/b"); err == nil {
		t.Error("slash in name")
	}
	if _, err := CreateFile(root, root, ""); err == nil {
		t.Error("empty name")
	}
	if _, err := CreateFile(root, outside, "x.txt"); err == nil {
		t.Error("dir outside root")
	}
	p, err := CreateFile(root, root, "new.asm")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CreateFile(root, root, "new.asm"); err == nil {
		t.Error("overwrote")
	}
	q, err := Rename(root, p, "renamed.asm")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(q); err != nil {
		t.Error(err)
	}
	d, err := CreateFolder(root, root, "sub")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Rename(root, q, "sub"); err == nil {
		t.Error("renamed over a folder")
	}
	if err := Remove(root, root); err == nil {
		t.Error("removed the root")
	}
	if err := Remove(root, outside); err == nil {
		t.Error("removed outside")
	}
	if err := Remove(root, d); err != nil {
		t.Error(err)
	}
	// A symbolic link that leads out is not inside.
	link := filepath.Join(root, "link")
	if os.Symlink(outside, link) == nil {
		if _, err := CreateFile(root, link, "x.txt"); err == nil {
			t.Error("created through a link leading out")
		}
	}
}

func TestMoveToTrashOutsideRefused(t *testing.T) {
	if err := MoveToTrash(t.TempDir(), t.TempDir()); err == nil {
		t.Error("trashed outside the root")
	}
}

func TestBuildDirs(t *testing.T) {
	p := &project.Project{Root: "/p", Targets: []project.Target{{Output: "build/x/a.prg"}, {Output: "main.prg"}}}
	m := BuildDirs(p)
	if len(m) != 1 || !m[filepath.Join("/p", "build")] {
		t.Errorf("%v", m)
	}
}

func TestScanFilesCapsAndSkips(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".git"), 0o755)
	os.MkdirAll(filepath.Join(root, "src", "deep"), 0o755)
	os.MkdirAll(filepath.Join(root, "build"), 0o755)
	for _, f := range []string{".git/config", "src/a.asm", "src/deep/b.bas", "build/out.prg", "top.txt"} {
		os.WriteFile(filepath.Join(root, f), nil, 0o644)
	}
	files, trunc := scanFiles(root, map[string]bool{filepath.Join(root, "build"): true})
	if trunc || strings.Join(files, ",") != "src/a.asm,src/deep/b.bas,top.txt" {
		t.Errorf("%v %v", files, trunc)
	}
}

func TestSessionRoundTripAndValidation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "session.json")
	root := filepath.Join(dir, "proj")
	s := NewSession()
	s.SidebarWidth = 5000
	s.RecentFiles = PushRecent(PushRecent(nil, filepath.Join(root, "a.asm")), filepath.Join(root, "b.asm"))
	s.SetWorkspace(root, &WorkspaceState{
		Rows:     []RowState{{Groups: []GroupState{{Tabs: []TabState{{Path: filepath.Join(root, "a.asm"), Folds: []int{3, -1, 7}, Top: 12, Left: -5}, {Path: "relative.asm"}}, Active: 9}}, ColRatio: 7}},
		Expanded: []string{"src", "src/deep", "", "/abs"},
	})
	if err := SaveSession(path, s); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSession(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.SidebarWidth != MaxSidebarWidth {
		t.Errorf("width %d", got.SidebarWidth)
	}
	w := got.Workspace(root)
	if w == nil || len(w.Rows) != 1 || len(w.Rows[0].Groups[0].Tabs) != 1 || w.Rows[0].Groups[0].Active != 0 || w.Rows[0].ColRatio != 0.5 {
		t.Fatalf("workspace %+v", w)
	}
	if f := w.Rows[0].Groups[0].Tabs[0].Folds; len(f) != 2 || f[0] != 3 || f[1] != 7 {
		t.Errorf("folds %v", f)
	}
	if tb := w.Rows[0].Groups[0].Tabs[0]; tb.Top != 12 || tb.Left != 0 {
		t.Errorf("scroll position %d,%d", tb.Top, tb.Left)
	}
	if strings.Join(w.Expanded, ",") != "src,src/deep" {
		t.Errorf("expanded %v", w.Expanded)
	}
	if len(got.RecentFiles) != 2 || filepath.Base(got.RecentFiles[0]) != "b.asm" {
		t.Errorf("recent %v", got.RecentFiles)
	}
	// Missing and damaged files give an empty session.
	if s, err := LoadSession(filepath.Join(dir, "none.json")); err != nil || s == nil {
		t.Error("missing file")
	}
	os.WriteFile(path, []byte("{not json"), 0o644)
	if s, err := LoadSession(path); err == nil || s == nil {
		t.Error("damaged file accepted")
	}
	if _, err := ParseSession([]byte(`{"version":99,"sidebar_width":300}`)); err != nil {
		t.Error(err)
	}
}

func TestPushRecentDedupAndCap(t *testing.T) {
	var l []string
	for i := range 30 {
		l = PushRecent(l, filepath.Join("/x", string(rune('a'+i%26))))
	}
	if len(l) > MaxRecent {
		t.Errorf("%d entries", len(l))
	}
	l = PushRecent(l, filepath.Join("/x", "c"))
	if l[0] != filepath.Join("/x", "c") {
		t.Error("not first")
	}
	n := 0
	for _, e := range l {
		if e == filepath.Join("/x", "c") {
			n++
		}
	}
	if n != 1 {
		t.Error("duplicate")
	}
}

// Every field of a saved tab survives a save and a load, for every kind of tab.
func TestSessionKeepsEveryTabField(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "proj")
	tabs := []TabState{
		{Path: filepath.Join(root, "a.asm"), Folds: []int{2, 9}, Top: 40, Left: 12},
		{Path: filepath.Join(root, "sprite.64c"), Gfx: true},
		{Path: filepath.Join(root, "game.d64"), Disk: true},
		{Path: filepath.Join(root, "game.prg"), Bin: true},
	}
	s := NewSession()
	s.SetWorkspace(root, &WorkspaceState{Rows: []RowState{{Groups: []GroupState{{Tabs: tabs, Active: 2}}}}})
	path := filepath.Join(dir, "session.json")
	if err := SaveSession(path, s); err != nil {
		t.Fatal(err)
	}
	got, err := LoadSession(path)
	if err != nil {
		t.Fatal(err)
	}
	w := got.Workspace(root)
	if w == nil || len(w.Rows) != 1 || len(w.Rows[0].Groups) != 1 {
		t.Fatalf("workspace %+v", w)
	}
	g := w.Rows[0].Groups[0]
	if g.Active != 2 || len(g.Tabs) != len(tabs) {
		t.Fatalf("group %+v", g)
	}
	for i, want := range tabs {
		if !reflect.DeepEqual(g.Tabs[i], want) {
			t.Errorf("tab %d: %+v, want %+v", i, g.Tabs[i], want)
		}
	}
}

// The Default preset (the empty name, which is the VS Code one) has no
// duplicate key on macOS and on Windows/Linux, built through PresetFor as the
// app does at start.
func TestDefaultPresetHasNoDuplicateKeys(t *testing.T) {
	for _, mac := range []bool{false, true} {
		km, ok := PresetFor("", mac)
		if !ok {
			t.Fatal("no default preset")
		}
		seen := map[chord]Command{}
		for _, b := range km.Bindings() {
			c := chord{b.Name, b.Modifiers}
			if prev, dup := seen[c]; dup {
				t.Errorf("default (mac=%v): %s and %s share %s", mac, prev, b.Command, FormatKey(b.Name, b.Modifiers, mac))
			}
			seen[c] = b.Command
		}
		if len(seen) == 0 {
			t.Errorf("default (mac=%v) has no bindings", mac)
		}
	}
}
