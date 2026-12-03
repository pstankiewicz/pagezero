package source

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/project"
)

func testProject(t *testing.T) (*project.Project, string) {
	t.Helper()
	root := t.TempDir()
	toml := "name = \"demo\"\nmachine = \"c64\"\n\n[[targets]]\nname = \"main\"\nlanguage = \"asm\"\nassembler = \"acme\"\nsources = [\"src/main.asm\"]\n"
	p, err := project.Parse([]byte(toml), root)
	if err != nil {
		t.Fatal(err)
	}
	return p, root
}

func TestBinaryRefSyntax(t *testing.T) {
	for _, c := range []struct {
		line       string
		d          Dialect
		path       string
		skip, size int
		dynamic    bool
	}{
		{`!binary "gfx/font.bin"`, ACME, "gfx/font.bin", 0, -1, false},
		{`font !binary "a.bin",$800,2` + "\t; x", ACME, "a.bin", 2, 0x800, false},
		{`  !bin "a.bin", 256`, ACME, "a.bin", 0, 256, false},
		{`  !bi "a.bin",,3`, ACME, "a.bin", 3, -1, false},
		{`.binary "a.bin"`, Tass64, "a.bin", 0, -1, false},
		{`  .binary "a.bin", 2, 8`, Tass64, "a.bin", 2, 8, false},
		{`  .import binary "a.bin"`, KickAss, "a.bin", 0, -1, false},
		{`  .import binary "a.bin", 2, 8 // c`, KickAss, "a.bin", 2, 8, false},
		{`data: .incbin "a.bin", 2, 8`, CA65, "a.bin", 2, 8, false},
		{`  INCBIN "my;file.bin"`, DASM, "my;file.bin", 0, -1, false},
		{`  .incbin "a.bin", start, 8`, CA65, "a.bin", 0, 8, true},
		{`  !binary "a.bin", 8*2`, ACME, "a.bin", 0, -1, true},
	} {
		ref, ok := parseBinaryLine(c.line)
		if !ok {
			t.Errorf("%q: not recognised", c.line)
			continue
		}
		if ref.Dialect != c.d || ref.Path != c.path || ref.Skip != c.skip || ref.Size != c.size || ref.Dynamic != c.dynamic {
			t.Errorf("%q: %+v", c.line, ref)
		}
	}
	for _, line := range []string{`!byte 1,2`, `; !binary "a"`, `!binary a.bin`, `!binary ""`, `.import source "a.asm"`, `  lda #1`, `!binary "a.bin" 3`, `!binary "a.bin",1,2,3`} {
		if _, ok := parseBinaryLine(line); ok {
			t.Errorf("%q must not be a reference", line)
		}
	}
	text := "a\r\n  !binary \"x.bin\",4\r\nb\n.incbin \"y.bin\"\n"
	refs := FindBinaryRefs(text)
	if len(refs) != 2 || text[refs[0].PathStart:refs[0].PathEnd] != "x.bin" || text[refs[1].PathStart:refs[1].PathEnd] != "y.bin" {
		t.Fatalf("refs %+v", refs)
	}
	if r, ok := BinaryRefAt(text, strings.Index(text, "!binary")+3); !ok || r.Path != "x.bin" || text[r.Start:r.End] != `  !binary "x.bin",4` {
		t.Fatalf("at: %+v %v", r, ok)
	}
	if _, ok := BinaryRefAt(text, 1); ok {
		t.Fatal("a label line is no reference")
	}
}

func TestResolveBinaryConfinement(t *testing.T) {
	p, root := testProject(t)
	if err := os.MkdirAll(filepath.Join(root, "src", "gfx"), 0o755); err != nil {
		t.Fatal(err)
	}
	ok := func(path string) string {
		t.Helper()
		abs, err := ResolveBinary(p, "src/main.asm", BinaryRef{Path: path})
		if err != nil {
			t.Fatalf("%q: %v", path, err)
		}
		return abs
	}
	if got := ok("gfx/font.bin"); got != filepath.Join(root, "src", "gfx", "font.bin") {
		t.Fatal(got)
	}
	if got := ok(`gfx\font.bin`); got != filepath.Join(root, "src", "gfx", "font.bin") {
		t.Fatal("backslashes are separators:", got)
	}
	if got := ok("../shared.bin"); got != filepath.Join(root, "shared.bin") {
		t.Fatal(got)
	}
	for _, bad := range []string{
		"", "../../etc/passwd", "../..", "/etc/passwd", `\\server\share\a.bin`, "C:/a.bin", `C:\a.bin`, "a.bin:stream",
		"gfx/../../../x", "src/nul", "a\x00b", "con.bin",
	} {
		if _, err := ResolveBinary(p, "src/main.asm", BinaryRef{Path: bad}); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	// a source in the project root
	if _, err := ResolveBinary(p, "main.asm", BinaryRef{Path: "../x.bin"}); err == nil {
		t.Error("climbing out of the root")
	}
	// a symbolic link that leaves the project
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "src", "link")); err != nil {
		t.Skip("no symbolic links:", err)
	}
	if _, err := ResolveBinary(p, "src/main.asm", BinaryRef{Path: "link/a.bin"}); err == nil {
		t.Error("symbolic link out of the project")
	}
}

func TestReadWriteBinaryRange(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.bin")
	orig := seq(100)
	if err := os.WriteFile(file, orig, 0o600); err != nil {
		t.Fatal(err)
	}
	// ACME: size 10, skip 20
	ref := BinaryRef{Skip: 20, Size: 10}
	got, err := ReadBinary(file, ref)
	if err != nil || !bytes.Equal(got, orig[20:30]) {
		t.Fatalf("read %v %v", got, err)
	}
	nw := bytes.Repeat([]byte{0xEE}, 10)
	if err := WriteBinary(file, ref, nw); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(file)
	want := append(append(append([]byte{}, orig[:20]...), nw...), orig[30:]...)
	if !bytes.Equal(after, want) {
		t.Fatal("range written wrongly")
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(file); fi.Mode().Perm() != 0o600 {
			t.Errorf("permissions %v", fi.Mode())
		}
	}
	// no size: from the skip to the end, may grow
	ref = BinaryRef{Skip: 90, Size: -1}
	if got, err := ReadBinary(file, ref); err != nil || len(got) != 10 {
		t.Fatalf("rest %v", err)
	}
	if err := WriteBinary(file, ref, seq(25)); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(file); st.Size() != 115 {
		t.Fatalf("size %d", st.Size())
	}
	// errors
	for _, r := range []BinaryRef{{Skip: 200, Size: -1}, {Skip: 100, Size: 20}, {Skip: -1, Size: 1}, {Dynamic: true, Size: -1}, {Size: -2}} {
		if _, err := ReadBinary(file, r); err == nil {
			t.Errorf("read %+v must fail", r)
		}
	}
	if err := WriteBinary(file, BinaryRef{Skip: 0, Size: 4}, seq(5)); err == nil {
		t.Error("a size mismatch must fail")
	}
	if err := WriteBinary(file, BinaryRef{Skip: 200, Size: -1}, seq(5)); err == nil {
		t.Error("skip beyond the end must fail")
	}
	if err := WriteBinary(filepath.Join(dir, "missing.bin"), BinaryRef{Size: -1}, seq(5)); err == nil {
		t.Error("a missing file must fail")
	}
	if err := WriteBinary(dir, BinaryRef{Size: -1}, seq(5)); err == nil {
		t.Error("a directory must fail")
	}
	// no temporary file is left behind
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("leftovers: %v", entries)
	}
	// a failed write leaves the file as it was
	before, _ := os.ReadFile(file)
	_ = WriteBinary(file, BinaryRef{Size: 3}, seq(5))
	if now, _ := os.ReadFile(file); !bytes.Equal(before, now) {
		t.Fatal("file changed by a failed write")
	}
}

func TestBinaryEndToEnd(t *testing.T) {
	p, root := testProject(t)
	if err := os.MkdirAll(filepath.Join(root, "src", "gfx"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "src", "gfx", "spr.bin"), seq(64), 0o644); err != nil {
		t.Fatal(err)
	}
	text := "spr  !binary \"gfx\\spr.bin\",8,16 ; sprite\n"
	ref, ok := BinaryRefAt(text, 8)
	if !ok {
		t.Fatal("ref")
	}
	abs, err := ResolveBinary(p, "src/main.asm", ref)
	if err != nil {
		t.Fatal(err)
	}
	data, err := ReadBinary(abs, ref)
	if err != nil || !bytes.Equal(data, seq(64)[16:24]) {
		t.Fatalf("data %v %v", data, err)
	}
	data[0] = 0xAB
	if err := WriteBinary(abs, ref, data); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(abs)
	if got[16] != 0xAB || got[15] != 15 || got[24] != 24 {
		t.Fatal("write")
	}
}
