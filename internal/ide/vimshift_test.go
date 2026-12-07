package ide

import (
	"runtime"
	"testing"

	"gioui.org/io/key"
)

const shiftMod = key.ModShortcut | key.ModShift

func TestVimShiftGivesTheCommandBack(t *testing.T) {
	vs, _ := Preset(PresetVSCode)
	jb, _ := Preset(PresetJetBrains)
	jbR := CmdEditReplaceInFiles
	if runtime.GOOS == "darwin" {
		jbR = CmdDebug // Cmd+R runs and Cmd+Shift+R debugs on a Mac
	}
	for _, tc := range []struct {
		km   *Keymap
		name key.Name
		want Command
	}{
		// Ctrl+Shift+letter runs what Ctrl+letter runs ...
		{vs, "C", CmdEditCopy},
		{vs, "V", CmdEditPaste},
		{vs, "X", CmdEditCut},
		{vs, "A", CmdEditSelectAll},
		{vs, "W", CmdFileClose},
		{vs, "N", CmdFileNew},
		{vs, "O", CmdFileOpen},
		{vs, "D", CmdEditAddNextOccurrence},
		// ... unless the key has its own binding, which keeps priority.
		{vs, "P", CmdViewPalette},
		{vs, "F", CmdEditFindInFiles},
		{vs, "Z", CmdEditRedo},
		{vs, "B", CmdBuild},
		{vs, "S", CmdFileSaveAs},
		{jb, "C", CmdEditCopy},
		{jb, "B", CmdGoDefinition},
		{jb, "A", CmdViewPalette},
		{jb, "N", CmdGoQuickOpen},
		{jb, "R", jbR},
	} {
		got, ok := tc.km.VimShift(tc.name, shiftMod)
		if !ok || got != tc.want {
			t.Errorf("%s: %q %v, want %q", tc.name, got, ok, tc.want)
		}
	}
	// Nothing for keys bound neither way, digits, or without Shift.
	for _, n := range []key.Name{"Q", "1", "\\", "F5"} {
		if c, ok := vs.VimShift(n, shiftMod); ok {
			t.Errorf("%s: %q", n, c)
		}
	}
	if c, ok := vs.VimShift("C", key.ModShortcut); ok {
		t.Errorf("without Shift: %q", c)
	}
	if runtime.GOOS != "darwin" {
		// Ctrl+H (Replace) is a Windows and Linux key. Ctrl+Shift+G and
		// Ctrl+Shift+Y have their own bindings there (Git panel and Go to
		// Address in VS Code, Go to Address in JetBrains), which keep
		// priority, so Go to Line gets no key in the Vim mode.
		for _, tc := range []struct {
			km   *Keymap
			name key.Name
			want Command
		}{
			{vs, "H", CmdEditReplace},
			{vs, "G", CmdGitToggle},
			{vs, "Y", CmdGoAddress},
			{jb, "G", CmdGoAddress},
		} {
			if got, ok := tc.km.VimShift(tc.name, shiftMod); !ok || got != tc.want {
				t.Errorf("%s: %q %v, want %q", tc.name, got, ok, tc.want)
			}
		}
	} else if got, ok := jb.VimShift("G", shiftMod); !ok || got != CmdGoLine {
		t.Errorf("G: %q %v, want %q", got, ok, CmdGoLine)
	} else if c, ok := vs.VimShift("Y", shiftMod); ok {
		t.Errorf("Y: %q", c)
	}
}

func TestVimShiftFollowsTheUsersKeymap(t *testing.T) {
	k, warn, err := ParseKeymap([]byte(`
[keys]
"Mod+Shift+C" = "build"
"Mod+Shift+V" = ""
"Mod+Q" = "file.saveAll"
"Mod+O" = ""
`))
	if err != nil || len(warn) != 0 {
		t.Fatal(err, warn)
	}
	for _, tc := range []struct {
		name key.Name
		want Command
		ok   bool
	}{
		{"C", CmdBuild, true},       // the user's own Ctrl+Shift binding wins
		{"V", "", false},            // a freed Ctrl+Shift key stays free
		{"Q", CmdFileSaveAll, true}, // a user's Ctrl+letter is given back too
		{"O", "", false},            // a freed Ctrl+letter gives nothing
		{"X", CmdEditCut, true},
	} {
		got, ok := k.VimShift(tc.name, shiftMod)
		if ok != tc.ok || got != tc.want {
			t.Errorf("%s: %q %v, want %q %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
}

// The manual's table of commands that lose their key in the Vim mode.
func TestVimShadowed(t *testing.T) {
	for _, tc := range []struct {
		preset string
		want   map[key.Name]Command
	}{
		{PresetVSCode, map[key.Name]Command{"B": CmdViewExplorer, "F": CmdEditFind, "P": CmdGoQuickOpen, "Z": CmdEditUndo}},
		{PresetJetBrains, map[key.Name]Command{"A": CmdEditSelectAll, "F": CmdEditFind, "N": CmdFileNew, "R": CmdEditReplace, "Z": CmdEditUndo}},
	} {
		if runtime.GOOS == "darwin" && tc.preset == PresetVSCode {
			// macOS only, where Vim takes no Cmd key: Cmd+G and Cmd+Shift+G
			// (Find Next, Previous), Cmd+L and Cmd+Shift+L (Go to Line, Select
			// All Occurrences), Cmd+R and Cmd+Shift+R (Build and Run, Debug).
			tc.want["G"] = CmdEditFindNext
			tc.want["L"] = CmdGoLine
			tc.want["R"] = CmdRun
		} else if tc.preset == PresetVSCode {
			tc.want["G"] = CmdGoLine // Ctrl+Shift+G is the Git panel
		}
		if runtime.GOOS == "darwin" && tc.preset == PresetJetBrains {
			tc.want["R"] = CmdRun // Cmd+Shift+R is Start Debugging
		}
		if runtime.GOOS != "darwin" && tc.preset == PresetJetBrains {
			tc.want["G"] = CmdGoLine // Ctrl+Shift+G is Go to Address
		}
		k, _ := Preset(tc.preset)
		got := k.VimShadowed()
		if len(got) != len(tc.want) {
			t.Errorf("%s: %+v", tc.preset, got)
			continue
		}
		for _, b := range got {
			if tc.want[b.Name] != b.Command {
				t.Errorf("%s: %s shadows %q", tc.preset, b.Name, b.Command)
			}
		}
	}
}
