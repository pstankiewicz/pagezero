package portable

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func put(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func find(is []Issue, k Kind, file string) *Issue {
	for i := range is {
		if is[i].Kind == k && (file == "" || is[i].File == file) {
			return &is[i]
		}
	}
	return nil
}

func TestClassify(t *testing.T) {
	cases := map[string]Kind{
		"/Users/bob/x/a.asm": KindHome, `C:\Users\bob\a.asm`: KindHome, "/home/bob/a.asm": KindHome,
		"~/proj/a.asm": KindHome, "$HOME/a": KindHome, "%USERPROFILE%\\a": KindHome,
		`D:\work\demo\a.asm`: KindDrive, `\\server\share\a`: KindDrive, "E:/x/y": KindDrive,
		"/opt/data/a.bin": KindAbsolute, "/data/a.bin": KindAbsolute,
		"/Applications/VICE/x64sc.app/Contents/MacOS/x64sc": KindTool, `C:\Program Files\VICE\x64sc.exe`: KindTool,
		"/usr/local/bin/acme": KindTool,
		"src/a.asm":           "", "/": "", "/n": "", "%d/%d": "", "a:b": "", "../x": "", "": "", "http://x/y": "",
	}
	for in, want := range cases {
		if got := classify(in); got != want {
			t.Errorf("classify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEscapes(t *testing.T) {
	if !escapes(".", "../x") || escapes("src", "../x") || !escapes("src", "../../x") || escapes(".", "a/../b") {
		t.Error("escapes")
	}
	if !escapes("src", `..\..\x`) {
		t.Error("backslashes")
	}
}

func TestCheckFindsEverything(t *testing.T) {
	root := t.TempDir()
	put(t, root, "pagezero.toml", strings.Join([]string{
		`name = "demo"`,
		`[[targets]]`,
		`name = "main"`,
		`sources = ["/Users/bob/dev/demo/src/main.asm", "..\\lib\\x.asm", "src\\other.asm", "C:\\work\\a.asm"]`,
		`include_dirs = ["../shared/inc"]`,
		`exe = "x64sc"`,
		`[tools]`,
		`vice = "/Applications/VICE/x64sc"`,
		``,
	}, "\r\n"))
	put(t, root, "src/main.asm", "!source \"/Users/bob/dev/demo/src/other.asm\"\n!binary \"/Users/bob/dev/demo/music/a.bin\"\n; fine \"data/x.bin\"\nprintf(\"/n\")\n")
	put(t, root, "src/other.asm", "nop\n")
	put(t, root, "music/a.bin", "x")
	put(t, root, "src/mixed.asm", "a\r\nb\nc\r\n")
	put(t, root, "run.sh", "echo\r\n")
	put(t, root, "crlf.asm", "a\r\nb\r\n")
	put(t, root, "compile_flags.txt", "-I/Users/bob/dev/demo/src\n-Iinc\n")
	put(t, root, "con.txt", "x")
	put(t, root, "bad.", "x")
	put(t, root, "gfx/data.bin", string([]byte{0, 1, 2, '/', 'U', 's', 'e', 'r', 's', '/', 'x'}))

	is, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		k    Kind
		file string
	}{
		{KindHome, "pagezero.toml"}, {KindEscape, "pagezero.toml"}, {KindBackslash, "pagezero.toml"}, {KindDrive, "pagezero.toml"},
		{KindProgram, "pagezero.toml"}, {KindTool, "pagezero.toml"},
		{KindHome, "src/main.asm"}, {KindEOL, "src/mixed.asm"}, {KindEOL, "run.sh"}, {KindHome, "compile_flags.txt"},
		{KindName, "con.txt"}, {KindEOLAttrs, ""},
	}
	for _, w := range want {
		if find(is, w.k, w.file) == nil {
			t.Errorf("missing %s in %q", w.k, w.file)
		}
	}
	if i := find(is, KindName, "gfx/data.bin"); i != nil {
		t.Errorf("a binary file was scanned: %+v", i)
	}
	if find(is, KindEOL, "crlf.asm") != nil {
		t.Error("pure CRLF assembler file flagged")
	}
	if find(is, KindEscape, "src/main.asm") != nil {
		t.Error("data/x.bin flagged")
	}
	if runtime.GOOS != "windows" { // "bad." cannot exist on Windows
		if find(is, KindName, "bad.") == nil {
			t.Error("trailing dot not found")
		}
	}
	for _, i := range is {
		if i.Kind == KindHome && i.File == "pagezero.toml" && (i.Severity != Error || i.Fix == nil) {
			t.Errorf("home path in the project file: %+v", i)
		}
	}
	// The severities: sources warn, the project file errors.
	if i := find(is, KindHome, "src/main.asm"); i.Severity != Warning {
		t.Errorf("source severity %v", i.Severity)
	}
}

func TestFixesMakePathsRelative(t *testing.T) {
	root := t.TempDir()
	toml := "name = \"demo\"\r\n[[targets]]\r\nname = \"m\"\r\nsources = [\"/Users/bob/dev/" + filepath.Base(root) + "/src/main.asm\", \"src\\\\inc\\\\a.inc\"]\r\n"
	put(t, root, "pagezero.toml", toml)
	put(t, root, "src/main.asm", "!source \"C:\\Users\\bob\\dev\\"+filepath.Base(root)+"\\src\\inc\\a.inc\"\n!binary \""+root+"/music/a.bin\"\n")
	put(t, root, "src/inc/a.inc", "nop\n")
	put(t, root, "music/a.bin", "x")
	put(t, root, "src/m.asm", "a\r\nb\n")
	put(t, root, "compile_flags.txt", "-I/Users/bob/dev/"+filepath.Base(root)+"/src\r\n")

	is, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	n, err := FixAll(root, is)
	if err != nil {
		t.Fatal(err)
	}
	if n < 6 {
		t.Fatalf("applied %d: %+v", n, is)
	}
	got := func(rel string) string {
		b, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		return string(b)
	}
	if g := got("pagezero.toml"); !strings.Contains(g, `"src/main.asm"`) || !strings.Contains(g, `"src/inc/a.inc"`) || !strings.Contains(g, "\r\n") {
		t.Errorf("pagezero.toml:\n%s", g)
	}
	if g := got("src/main.asm"); g != "!source \"inc/a.inc\"\n!binary \"../music/a.bin\"\n" {
		t.Errorf("main.asm: %q", g)
	}
	if g := got("src/m.asm"); g != "a\nb\n" {
		t.Errorf("m.asm: %q", g)
	}
	if g := got("compile_flags.txt"); g != "-Isrc\r\n" {
		t.Errorf("flags: %q", g)
	}
	again, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range again {
		if i.Severity >= Warning {
			t.Errorf("still reported: %+v", i)
		}
	}
}

func TestApplyFixRefusesChangedText(t *testing.T) {
	root := t.TempDir()
	put(t, root, "a.asm", "!source \"/Users/bob/x/b.asm\"\n")
	put(t, root, "b.asm", "x")
	is := Issue{Kind: KindHome, File: "a.asm", Line: 1, Col: 10, Fix: &Fix{Old: "/Users/bob/x/b.asm", New: "b.asm"}}
	put(t, root, "a.asm", "; changed\n!source \"/Users/bob/x/b.asm\"\n")
	if err := ApplyFix(root, is); err == nil {
		t.Error("fixed a moved line")
	}
	is.Line = 2
	if err := ApplyFix(root, is); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"../x", "/etc/passwd", `C:\x`, "a/../../x"} {
		if err := ApplyFix(root, Issue{File: bad, Line: 1, Col: 1, Fix: &Fix{Old: "a", New: "b"}}); err == nil {
			t.Errorf("fixed %q", bad)
		}
	}
	if err := ApplyFix(root, Issue{File: "a.asm"}); err == nil {
		t.Error("no fix")
	}
}

func TestSymlinkOutsideIsAnEscape(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need privileges on Windows")
	}
	root := t.TempDir()
	put(t, root, "a.txt", "a")
	if err := os.Symlink("/etc/hosts", filepath.Join(root, "abs")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.txt", filepath.Join(root, "inside")); err != nil {
		t.Fatal(err)
	}
	is, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if i := find(is, KindEscape, "abs"); i == nil || i.Severity != Error {
		t.Errorf("abs link: %+v", is)
	}
	if i := find(is, KindSymlink, "inside"); i == nil {
		t.Errorf("inside link: %+v", is)
	}
}

func TestCaseCollision(t *testing.T) {
	root := t.TempDir()
	put(t, root, "Readme.txt", "a")
	put(t, root, "README.txt", "b")
	if _, err := os.Stat(filepath.Join(root, "readme.txt")); err == nil {
		t.Skip("case-insensitive file system")
	}
	is, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if find(is, KindCase, "Readme.txt") == nil || find(is, KindCase, "README.txt") == nil {
		t.Errorf("%+v", is)
	}
}

func TestCleanProjectHasNoIssues(t *testing.T) {
	root := t.TempDir()
	put(t, root, "pagezero.toml", "name = \"demo\"\nmachine = \"c64\"\n[[targets]]\nname = \"main\"\nsources = [\"src/main.asm\"]\ninclude_dirs = [\"inc\"]\n")
	put(t, root, "src/main.asm", "!source \"../inc/x.inc\"\n; \"quoted\" text, 100%\nprintf(\"%d/%d\")\n")
	put(t, root, ".gitignore", "build/\n")
	if is, err := Check(root); err != nil || len(is) != 0 {
		t.Errorf("%v %+v", err, is)
	}
}

func TestScanStringsBounded(t *testing.T) {
	line := strings.Repeat(`"a`, 2000)
	_ = scanStrings(line, true) // must return, not loop
	if sp := scanStrings(`x = "C:\\a\\b.asm" # "y"`, true); len(sp) != 2 || sp[0].val != `C:\a\b.asm` {
		t.Errorf("%+v", sp)
	}
}

func TestApplyFixKeepsHardLink(t *testing.T) {
	root := t.TempDir()
	put(t, root, "a.asm", "a\r\nb\r\n")
	if err := os.Link(filepath.Join(root, "a.asm"), filepath.Join(root, "b.asm")); err != nil {
		t.Skip("hard links not supported")
	}
	err := ApplyFix(root, Issue{File: "a.asm", Fix: &Fix{EOL: true}})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(root, "b.asm"))
	if string(b) != "a\nb\n" {
		t.Errorf("hard link broken, other name has %q", b)
	}
	ents, _ := os.ReadDir(root)
	for _, e := range ents {
		if strings.Contains(e.Name(), "pz-fix") {
			t.Errorf("odd temp name left: %s", e.Name())
		}
	}
}
