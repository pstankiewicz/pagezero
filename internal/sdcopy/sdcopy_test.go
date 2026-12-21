package sdcopy

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/leakcheck"
)

func TestMain(m *testing.M) { leakcheck.VerifyTestMain(m) }

func TestSafeName(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"/p/build/game.prg", "game.prg"},
		{`C:\Users\me\build\Game.PRG`, "Game.prg"},
		{"/p/my game (v2).d64", "my_game_v2.d64"},
		{"/p/CON.prg", "_CON.prg"},
		{"/p/com1.prg", "_com1.prg"},
		{"/p/lpt9.d64", "_lpt9.d64"},
		{"/p/ünï.prg", "uni.prg"},
		{"/p/żółw.prg", "zolw.prg"},
		{"/p/Gęś Ąćńź.prg", "Ges_Acnz.prg"},
		{"/p/straße.prg", "strasse.prg"},
		{"/p/.prg", "program.prg"},
		{"/p/a.b.prg", "a_b.prg"},
	} {
		got, err := SafeName(c.in)
		if err != nil || got != c.want {
			t.Errorf("SafeName(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
	for _, in := range []string{"/p/readme.txt", "/p/game", "/p/x.asm", ""} {
		if _, err := SafeName(in); !errors.Is(err, ErrKind) {
			t.Errorf("SafeName(%q) err = %v", in, err)
		}
	}
}

func TestValidFolder(t *testing.T) {
	ok := []struct{ goos, p string }{
		{"windows", `E:\`}, {"windows", `e:\games`}, {"windows", `E:/games/c64`}, {"windows", `\\nas\share`}, {"windows", `\\nas\share\c64`},
		{"darwin", "/Volumes/SDCARD"}, {"linux", "/media/me/KFF/games"},
	}
	for _, c := range ok {
		if err := ValidFolder(c.goos, c.p); err != nil {
			t.Errorf("%s %q: %v", c.goos, c.p, err)
		}
	}
	bad := []struct{ goos, p string }{
		{"windows", ``}, {"windows", `E:`}, {"windows", `games`}, {"windows", `\games`}, {"windows", `E:\..\x`}, {"windows", `E:\a\..`},
		{"windows", `\\.\PhysicalDrive0`}, {"windows", `\\?\C:\x`}, {"windows", `\\nas`}, {"windows", `E:\a:stream`}, {"windows", `E:\a.`},
		{"windows", `E:\con*`}, {"windows", "E:\\a\nb"},
		{"darwin", "/"}, {"darwin", "//"}, {"darwin", "Volumes/SD"}, {"darwin", "/Volumes/../etc"}, {"linux", "~/x"}, {"linux", "/a/./b"},
		{"linux", "/a\x00b"}, {"linux", "/" + strings.Repeat("a", 2000)},
	}
	for _, c := range bad {
		if err := ValidFolder(c.goos, c.p); err == nil {
			t.Errorf("%s %q accepted", c.goos, c.p)
		}
	}
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCopyAndOverwriteQuestion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a Unix temp path shape")
	}
	dir := t.TempDir()
	card := filepath.Join(dir, "card")
	if err := os.Mkdir(card, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "My Game.prg")
	write(t, src, "one")
	r, err := Copy(src, card, false)
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "My_Game.prg" || r.Replaced || r.Bytes != 3 || r.Path != filepath.Join(card, "My_Game.prg") {
		t.Errorf("result %+v", r)
	}
	// The same name again: the question, nothing changed.
	write(t, src, "two!")
	_, err = Copy(src, card, false)
	var ee *ExistsError
	if !errors.As(err, &ee) || ee.Path != r.Path {
		t.Fatalf("err = %v", err)
	}
	if b, _ := os.ReadFile(r.Path); string(b) != "one" {
		t.Errorf("file changed to %q", b)
	}
	// Yes, replace.
	r2, err := Copy(src, card, true)
	if err != nil || !r2.Replaced {
		t.Fatalf("%+v %v", r2, err)
	}
	if b, _ := os.ReadFile(r.Path); string(b) != "two!" {
		t.Errorf("file = %q", b)
	}
	// No temporary files are left on the card.
	ents, _ := os.ReadDir(card)
	if len(ents) != 1 {
		t.Errorf("card holds %d entries", len(ents))
	}
}

func TestCopyRefusals(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a Unix temp path shape")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "a.prg")
	write(t, src, "x")
	if _, err := Copy(src, filepath.Join(dir, "missing"), false); !errors.Is(err, ErrNotDir) {
		t.Errorf("missing folder: %v", err)
	}
	file := filepath.Join(dir, "afile")
	write(t, file, "x")
	if _, err := Copy(src, file, false); !errors.Is(err, ErrNotDir) {
		t.Errorf("file as folder: %v", err)
	}
	if _, err := Copy(src, "relative/dir", false); !errors.Is(err, ErrBadFolder) {
		t.Errorf("relative: %v", err)
	}
	if _, err := Copy(filepath.Join(dir, "a.txt"), dir, false); !errors.Is(err, ErrKind) {
		t.Errorf("kind: %v", err)
	}
	if _, err := Copy(filepath.Join(dir, "nope.prg"), dir, false); err == nil {
		t.Error("missing source accepted")
	}
	// A folder or a link in the way is never replaced.
	card := filepath.Join(dir, "card")
	if err := os.Mkdir(card, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(card, "a.prg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Copy(src, card, true); !errors.Is(err, ErrNotFile) {
		t.Errorf("folder in the way: %v", err)
	}
	card2 := filepath.Join(dir, "card2")
	_ = os.Mkdir(card2, 0o755)
	if err := os.Symlink(file, filepath.Join(card2, "a.prg")); err == nil {
		if _, err := Copy(src, card2, true); !errors.Is(err, ErrNotFile) {
			t.Errorf("link in the way: %v", err)
		}
		if b, _ := os.ReadFile(file); string(b) != "x" {
			t.Error("the link target was written")
		}
	}
}

func TestSafeNameKeepsProgramsApart(t *testing.T) {
	seen := map[string]string{}
	for _, in := range []string{
		"/p/verylonggamename_part1.prg", "/p/verylonggamename_part2.prg",
		"/p/a-very-long-program-name-indeed.prg", "/p/日本.prg", "/p/中文.prg", "/p/ab日.prg", "/p/ab中.prg",
	} {
		got, err := SafeName(in)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) > maxBase+len(".prg")+4 {
			t.Errorf("%q too long: %q", in, got)
		}
		if prev, ok := seen[got]; ok {
			t.Errorf("%q and %q both give %q", prev, in, got)
		}
		seen[got] = in
	}
	a, _ := SafeName("/p/verylonggamename_part1.prg")
	b, _ := SafeName("/p/verylonggamename_part1.prg")
	if a != b {
		t.Errorf("not stable: %q %q", a, b)
	}
}
