package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const musicBase = `name = "m"

[[targets]]
name = "main"
sources = ["src/main.asm"]
`

func TestMusicParse(t *testing.T) {
	root := t.TempDir()
	p, err := Parse([]byte(musicBase+`
[[music]]
file = "music/title.sid"
song = "music/title.sng"
tracker = "goattracker"

[[music]]
name = "bonus"
file = "music/Bonus.SID"
`), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Music) != 2 || p.Music[0].Name != "title" || p.Music[1].Name != "bonus" {
		t.Fatalf("%+v", p.Music)
	}
	if m, ok := p.MusicByFile("music/title.sid"); !ok || m.Tracker != "goattracker" {
		t.Errorf("%+v %v", m, ok)
	}
}

func TestMusicRejects(t *testing.T) {
	cases := map[string]string{
		"no file":        "[[music]]\nname = \"x\"\n",
		"not sid":        "[[music]]\nfile = \"music/a.bin\"\n",
		"outside":        "[[music]]\nfile = \"../a.sid\"\n",
		"absolute":       "[[music]]\nfile = \"/tmp/a.sid\"\n",
		"backslash":      "[[music]]\nfile = \"music\\\\a.sid\"\n",
		"duplicate":      "[[music]]\nfile = \"a.sid\"\n[[music]]\nfile = \"a.sid\"\n",
		"tracker only":   "[[music]]\nfile = \"a.sid\"\ntracker = \"goattracker\"\n",
		"song only":      "[[music]]\nfile = \"a.sid\"\nsong = \"a.sng\"\n",
		"bad tracker":    "[[music]]\nfile = \"a.sid\"\nsong = \"a.sng\"\ntracker = \"evil\"\n",
		"wrong ext":      "[[music]]\nfile = \"a.sid\"\nsong = \"a.swm\"\ntracker = \"goattracker\"\n",
		"song is tune":   "[[music]]\nfile = \"a.sid\"\nsong = \"a.sid\"\ntracker = \"goattracker\"\n",
		"program":        "[[music]]\nfile = \"a.sid\"\nprogram = \"/bin/sh\"\n",
		"exe":            "[[music]]\nfile = \"a.sid\"\nexe = \"gt2reloc\"\n",
		"bad name":       "[[music]]\nname = \"a/b\"\nfile = \"a.sid\"\n",
		"reserved name":  "[[music]]\nfile = \"con.sid\"\nsong = \"nul.sng\"\ntracker = \"goattracker\"\n",
		"song outside":   "[[music]]\nfile = \"a.sid\"\nsong = \"../x.sng\"\ntracker = \"goattracker\"\n",
		"cheese bad ext": "[[music]]\nfile = \"a.sid\"\nsong = \"a.sng\"\ntracker = \"cheesecutter\"\n",
	}
	for name, body := range cases {
		_, err := Parse([]byte(musicBase+body), t.TempDir())
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestMusicProgramKeyIsForbidden(t *testing.T) {
	_, err := Parse([]byte(musicBase+"[[music]]\nfile = \"a.sid\"\nexporter = \"/bin/sh\"\ncommand = \"x\"\n"), t.TempDir())
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("%v", err)
	}
	found := false
	for _, i := range ve.Issues {
		if i.Key == "prj_forbidden_key" {
			found = true
		}
	}
	if !found {
		t.Errorf("no forbidden-key issue: %v", ve.Issues)
	}
}

func TestMusicTooMany(t *testing.T) {
	var b strings.Builder
	b.WriteString(musicBase)
	for i := 0; i <= MaxMusic; i++ {
		fmt.Fprintf(&b, "[[music]]\nfile = \"m%d.sid\"\n", i)
	}
	if _, err := Parse([]byte(b.String()), t.TempDir()); err == nil {
		t.Error("too many entries accepted")
	}
}

func writeProjectFile(t *testing.T, text string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestAddMusicKeepsText(t *testing.T) {
	orig := "# my project\r\n" + strings.ReplaceAll(musicBase, "\n", "\r\n")
	root := writeProjectFile(t, orig)
	if err := AddMusic(root, Music{File: "music/a.sid", Song: "music/a.sng", Tracker: "goattracker"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(root, FileName))
	if !strings.HasPrefix(string(b), orig) {
		t.Errorf("the text before the entry changed:\n%q", b)
	}
	p, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Music) != 1 || p.Music[0].Song != "music/a.sng" {
		t.Errorf("%+v", p.Music)
	}
	if err := AddMusic(root, Music{File: "music/a.sid"}); !errors.Is(err, ErrMusicExists) {
		t.Errorf("again: %v", err)
	}
	// An invalid entry changes nothing.
	before, _ := os.ReadFile(filepath.Join(root, FileName))
	if err := AddMusic(root, Music{File: "../escape.sid"}); err == nil {
		t.Error("escape accepted")
	}
	after, _ := os.ReadFile(filepath.Join(root, FileName))
	if string(before) != string(after) {
		t.Error("the file changed after a refused entry")
	}
}

func TestSetMusicFile(t *testing.T) {
	root := writeProjectFile(t, musicBase+"\n[[music]]\nfile = \"music/a.sid\" # the tune\n\n[[music]]\nfile = \"music/b.sid\"\n")
	if err := SetMusicFile(root, "music/b.sid", "music/b-2000.sid"); err != nil {
		t.Fatal(err)
	}
	p, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if p.Music[0].File != "music/a.sid" || p.Music[1].File != "music/b-2000.sid" {
		t.Errorf("%+v", p.Music)
	}
	if err := SetMusicFile(root, "music/a.sid", "music/a-1000.sid"); err != nil {
		t.Fatalf("with a comment: %v", err)
	}
	b, _ := os.ReadFile(filepath.Join(root, FileName))
	if strings.Contains(string(b), "music/a.sid") {
		t.Errorf("not replaced:\n%s", b)
	}
	if err := SetMusicFile(root, "music/none.sid", "x.sid"); err == nil {
		t.Error("unknown tune accepted")
	}
}
