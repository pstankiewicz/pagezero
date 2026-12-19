package macro

import (
	"strings"
	"testing"

	"gioui.org/io/key"
)

func sample() []Macro {
	return []Macro{
		{Name: "Comment", Steps: []Step{
			{Kind: KindKey, Key: "Home"},
			{Kind: KindText, Text: "; \"quoted\"\n\ttab"},
			{Kind: KindKey, Key: "Shift+Mod+Down"},
			{Kind: KindCmd, Cmd: "edit.findNext", Text: "lda #$00", Opts: "case,regex"},
			{Kind: KindSnippet, Text: "ldx #${1:0}\n$0", Back: 3},
			{Kind: KindInsert, Text: "sta", Back: 2},
			{Kind: KindPaste, Text: "x"},
		}},
		{Name: "Zażółć", Steps: []Step{{Kind: KindCmd, Cmd: "edit.addCaretBelow"}}},
	}
}

func TestRoundTrip(t *testing.T) {
	data, err := Encode(sample())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "[[macro]]") || !strings.Contains(string(data), "[[macro.step]]") {
		t.Fatalf("not human readable:\n%s", data)
	}
	got, issues := Parse(data)
	if len(issues) != 0 {
		t.Fatalf("issues %v", issues)
	}
	want := sample()
	if len(got) != len(want) {
		t.Fatalf("got %d macros", len(got))
	}
	for i := range want {
		if got[i].Name != want[i].Name || len(got[i].Steps) != len(want[i].Steps) {
			t.Fatalf("macro %d: %+v", i, got[i])
		}
		for j := range want[i].Steps {
			if got[i].Steps[j] != want[i].Steps[j] {
				t.Fatalf("step %d.%d: %+v want %+v", i, j, got[i].Steps[j], want[i].Steps[j])
			}
		}
	}
}

func TestEmptyFile(t *testing.T) {
	data, err := Encode(nil)
	if err != nil {
		t.Fatal(err)
	}
	if ms, is := Parse(data); len(ms) != 0 || len(is) != 0 {
		t.Fatalf("%v %v", ms, is)
	}
}

func TestBadFiles(t *testing.T) {
	cases := []struct {
		name, src, key string
	}{
		{"toml", "[[macro]\nname=", "macro_toml"},
		{"too big", strings.Repeat("#\n", MaxFile), "macro_too_big"},
		{"no name", "[[macro]]\n[[macro.step]]\nkind=\"key\"\nkey=\"Home\"\n", "macro_bad_name"},
		{"no steps", "[[macro]]\nname=\"a\"\n", "macro_no_steps"},
		{"bad kind", "[[macro]]\nname=\"a\"\n[[macro.step]]\nkind=\"run\"\n", "macro_step_kind"},
		{"program", "[[macro]]\nname=\"a\"\n[[macro.step]]\nkind=\"cmd\"\ncmd=\"build.run\"\n", "macro_step_cmd"},
		{"lua", "[[macro]]\nname=\"a\"\n[[macro.step]]\nkind=\"cmd\"\ncmd=\"script.foo\"\n", "macro_step_cmd"},
		{"bad key", "[[macro]]\nname=\"a\"\n[[macro.step]]\nkind=\"key\"\nkey=\"Hyper+Q\"\n", "macro_step_key"},
		{"empty text", "[[macro]]\nname=\"a\"\n[[macro.step]]\nkind=\"text\"\n", "macro_step_empty"},
		{"long", "[[macro]]\nname=\"a\"\n[[macro.step]]\nkind=\"text\"\ntext=\"" + strings.Repeat("x", MaxText+1) + "\"\n", "macro_step_long"},
		{"dup", "[[macro]]\nname=\"a\"\n[[macro.step]]\nkind=\"key\"\nkey=\"Home\"\n[[macro]]\nname=\"A\"\n[[macro.step]]\nkind=\"key\"\nkey=\"End\"\n", "macro_dup_name"},
	}
	for _, c := range cases {
		ms, is := Parse([]byte(c.src))
		if len(ms) != 0 {
			if c.key != "macro_dup_name" || len(ms) != 1 {
				t.Errorf("%s: loaded %v", c.name, ms)
			}
		}
		if len(is) == 0 || is[0].Key != c.key {
			t.Errorf("%s: issues %v, want %s", c.name, is, c.key)
		}
		if len(is) > 0 && is[0].Line < 1 {
			t.Errorf("%s: line %d", c.name, is[0].Line)
		}
	}
}

func TestOneBadMacroKeepsTheOthers(t *testing.T) {
	src := "[[macro]]\nname=\"bad\"\n[[macro.step]]\nkind=\"cmd\"\ncmd=\"debug.run\"\n\n[[macro]]\nname=\"good\"\n[[macro.step]]\nkind=\"key\"\nkey=\"End\"\n"
	ms, is := Parse([]byte(src))
	if len(ms) != 1 || ms[0].Name != "good" || len(is) != 1 || is[0].Line != 1 {
		t.Fatalf("%v %v", ms, is)
	}
}

func TestTooManyMacros(t *testing.T) {
	var b strings.Builder
	for i := 0; i <= MaxMacro; i++ {
		b.WriteString("[[macro]]\nname=\"m" + strings.Repeat("x", i%7) + "\"\n")
	}
	if _, is := Parse([]byte(b.String())); len(is) != 1 || is[0].Key != "macro_too_many" {
		t.Fatalf("%v", is)
	}
}

func TestKeyRoundTrip(t *testing.T) {
	names := []key.Name{key.NameLeftArrow, key.NameReturn, key.NameTab, key.NameDeleteBackward, key.NameDeleteForward,
		key.NameHome, key.NameEnd, key.NamePageUp, key.NameEscape, "D", "F3", "+", "[", key.NameSpace}
	modsList := []key.Modifiers{0, key.ModShift, key.ModShortcut, key.ModShortcut | key.ModShift, key.ModAlt | key.ModShift, key.ModCtrl | key.ModAlt}
	for _, mac := range []bool{false, true} {
		for _, n := range names {
			for _, m := range modsList {
				s := FormatKey(n, m, mac)
				gn, gm, err := ParseKey(s)
				if err != nil {
					t.Fatalf("%q: %v", s, err)
				}
				wantMods := m
				// Ctrl on a Mac is not the shortcut key; Mod reads back as
				// this system's shortcut key.
				if gm != wantMods && !(gm == key.ModShortcut|m&^key.ModShortcut) {
					// A different system's shortcut key reads back as Mod.
					if strings.Contains(s, "Mod+") {
						continue
					}
					t.Errorf("%q: mods %v want %v", s, gm, wantMods)
				}
				if gn != n {
					t.Errorf("%q: name %q want %q", s, gn, n)
				}
			}
		}
	}
	if s := FormatKey("D", key.ModCommand, true); s != "Mod+D" {
		t.Errorf("mac cmd: %q", s)
	}
	if s := FormatKey("D", key.ModCtrl, false); s != "Mod+D" {
		t.Errorf("win ctrl: %q", s)
	}
	if s := FormatKey(key.NameLeftArrow, key.ModCtrl, true); s != "Ctrl+Left" {
		t.Errorf("mac ctrl: %q", s)
	}
}

func TestParseKeyErrors(t *testing.T) {
	for _, s := range []string{"", "Hyper+A", "Foo", "Mod+", strings.Repeat("a", MaxKey+1)} {
		if _, _, err := ParseKey(s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestOpts(t *testing.T) {
	c, w, r := ParseOpts(Opts(true, false, true))
	if !c || w || !r {
		t.Fatal(c, w, r)
	}
}

func TestCommandsHaveNoProgram(t *testing.T) {
	for c := range Commands {
		if strings.HasPrefix(c, "build") || strings.HasPrefix(c, "run") || strings.HasPrefix(c, "script") || strings.HasPrefix(c, "debug") {
			t.Errorf("%s", c)
		}
	}
}
