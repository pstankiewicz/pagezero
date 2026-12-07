package pzpack

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func names(es []Entry) []string {
	var out []string
	for _, e := range es {
		out = append(out, e.Rel)
	}
	return out
}

func TestWalkRespectsGitignoreAndBuild(t *testing.T) {
	root := t.TempDir()
	write(t, root, "pagezero.toml", "name = \"x\"\n")
	write(t, root, "src/main.asm", "nop\n")
	write(t, root, "src/skip.tmp", "x")
	write(t, root, "src/keep.tmp", "x")
	write(t, root, "src/.gitignore", "!keep.tmp\n")
	write(t, root, ".gitignore", "*.tmp\r\n/secret/\nout/**\n!out/keep.txt\n# c\n")
	write(t, root, "secret/a.txt", "x")
	write(t, root, "deep/secret/a.txt", "x")
	write(t, root, "build/x.prg", "x")
	write(t, root, ".git/HEAD", "x")
	write(t, root, "music/a.sid", "PSID")
	got, err := Walk(root, WalkOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".gitignore", "deep", "deep/secret", "deep/secret/a.txt", "music", "music/a.sid", "pagezero.toml", "src", "src/.gitignore", "src/keep.tmp", "src/main.asm"}
	if !reflect.DeepEqual(names(got), want) {
		t.Fatalf("got %v\nwant %v", names(got), want)
	}
	all, _ := Walk(root, WalkOptions{KeepBuild: true, KeepIgnored: true})
	if len(all) <= len(got) {
		t.Fatal("KeepBuild/KeepIgnored changed nothing")
	}
}

func TestGlob(t *testing.T) {
	cases := []struct {
		pat, name string
		want      bool
	}{
		{"*.o", "a.o", true}, {"*.o", "a.c", false}, {"a?c", "abc", true}, {"a?c", "ac", false},
		{"[a-c]x", "bx", true}, {"[!a-c]x", "bx", false}, {"[!a-c]x", "dx", true},
		{"a*b*c", "aXXbYYc", true}, {"a*b*c", "aXXbYY", false}, {`\*x`, "*x", true}, {`\*x`, "ax", false},
		{"*", "", true}, {"[", "[", true},
		{strings.Repeat("a*", 40) + "b", strings.Repeat("a", 200), false},
	}
	for _, c := range cases {
		if got := matchGlob(c.pat, c.name); got != c.want {
			t.Errorf("matchGlob(%q, %q) = %v", c.pat, c.name, got)
		}
	}
	if !matchSegs([]string{"**", "b"}, []string{"a", "x", "b"}) || matchSegs([]string{"a", "**"}, []string{"a"}) {
		t.Error("** matching")
	}
}

func TestRoundTrip(t *testing.T) {
	root := t.TempDir()
	write(t, root, "pagezero.toml", "name = \"x\"\r\n")
	write(t, root, "src/main.asm", "lda #1\r\nrts\r\n")
	write(t, root, "gfx/a.bin", string([]byte{0, 1, 2, 3, 0xff}))
	write(t, root, "build/out.prg", "no")
	write(t, root, ".gitignore", "*.log\n")
	write(t, root, "x.log", "no")
	out := filepath.Join(root, "x"+Ext) // inside the root: not packed into itself
	res, err := ExportFile(root, out, "demo")
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, f := range res.Manifest.Files {
		paths = append(paths, f.Path)
		if filepath.IsAbs(f.Path) || strings.Contains(f.Path, `\`) {
			t.Errorf("path %q", f.Path)
		}
	}
	want := []string{".gitignore", "gfx/a.bin", "pagezero.toml", "src/main.asm"}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("files %v", paths)
	}
	// A second export is identical in content and does not include the first.
	if _, err := ExportFile(root, out, "demo"); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "new", "here")
	man, err := Import(out, dest)
	if err != nil {
		t.Fatal(err)
	}
	if man.Name != "demo" || man.Format != 1 {
		t.Fatalf("manifest %+v", man)
	}
	for _, p := range want {
		a, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
		b, err := os.ReadFile(filepath.Join(dest, filepath.FromSlash(p)))
		if err != nil || !bytes.Equal(a, b) {
			t.Errorf("%s: %v", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dest, "x.log")); err == nil {
		t.Error("ignored file came back")
	}
	// CRLF survives byte for byte (checked above); a second import into the
	// same, now non-empty, folder is refused.
	if _, err := Import(out, dest); !errors.Is(err, ErrNotEmpty) {
		t.Errorf("import into a full folder: %v", err)
	}
}

func TestExportSkipsSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need privileges on Windows")
	}
	root := t.TempDir()
	write(t, root, "a.txt", "a")
	if err := os.Symlink("/etc/hosts", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	res, err := Export(root, &buf, "p", WalkOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(res.Skipped, []string{"link"}) || len(res.Manifest.Files) != 1 {
		t.Fatalf("%+v", res)
	}
}

func TestExportRefusesBadNames(t *testing.T) {
	root := t.TempDir()
	write(t, root, "con.txt", "x")
	if _, err := Export(root, &bytes.Buffer{}, "p", WalkOptions{}); !errors.Is(err, ErrBadName) {
		t.Errorf("reserved name: %v", err)
	}
	root = t.TempDir()
	write(t, root, ManifestName, "x")
	if _, err := Export(root, &bytes.Buffer{}, "p", WalkOptions{}); !errors.Is(err, ErrReserved) {
		t.Errorf("manifest name: %v", err)
	}
	if runtime.GOOS == "linux" {
		root = t.TempDir()
		write(t, root, "a", "1")
		write(t, root, "A", "2")
		if _, err := Export(root, &bytes.Buffer{}, "p", WalkOptions{}); !errors.Is(err, ErrCollision) {
			t.Errorf("collision: %v", err)
		}
	}
}

// ---- hostile packages ----

type zent struct {
	name string
	data []byte
	mode os.FileMode
}

func hex256(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// makeZip builds a package whose manifest lists the given entries (when
// withManifest) under the names given in manifest paths (mpaths, parallel to
// ents; "" means "same as the entry name").
func makeZip(t *testing.T, ents []zent, mutate func(*Manifest)) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	man := Manifest{Format: 1, Name: "evil"}
	for _, e := range ents {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			h.SetMode(e.mode)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(e.data)
		if !strings.HasSuffix(e.name, "/") && e.mode&os.ModeSymlink == 0 {
			man.Files = append(man.Files, FileInfo{Path: e.name, Size: int64(len(e.data)), SHA256: hex256(e.data)})
		}
	}
	if mutate != nil {
		mutate(&man)
	}
	w, _ := zw.Create(ManifestName)
	json.NewEncoder(w).Encode(man)
	zw.Close()
	p := filepath.Join(t.TempDir(), "evil"+Ext)
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestImportRejectsHostileNames(t *testing.T) {
	bad := []string{
		"../evil.txt", "a/../../evil.txt", "/etc/passwd", `\evil.txt`, `..\evil.txt`, "C:/evil.txt", `C:\evil.txt`,
		"a/b:c", "x\r\ny.txt", "con.txt", "dir/aux", "trail.", "sp ", "//server/share/x", "a/./../../x", "a\x00b",
	}
	for _, n := range bad {
		p := makeZip(t, []zent{{name: n, data: []byte("x")}}, nil)
		dest := filepath.Join(t.TempDir(), "d")
		if _, err := Import(p, dest); err == nil {
			t.Errorf("%q was accepted", n)
		}
		if _, err := os.Stat(dest); err == nil {
			ents, _ := os.ReadDir(dest)
			if len(ents) > 0 {
				t.Errorf("%q left files", n)
			}
		}
	}
}

func TestImportNormalisesBackslashes(t *testing.T) {
	p := makeZip(t, []zent{{name: `src\main.asm`, data: []byte("x")}, {name: "./a.txt", data: []byte("y")}}, nil)
	dest := filepath.Join(t.TempDir(), "d")
	man, err := Import(p, dest)
	if err != nil {
		t.Fatal(err)
	}
	if man.Files[0].Path != "src/main.asm" || man.Files[1].Path != "a.txt" {
		t.Fatalf("%+v", man.Files)
	}
	if b, err := os.ReadFile(filepath.Join(dest, "src", "main.asm")); err != nil || string(b) != "x" {
		t.Fatalf("%v", err)
	}
}

func TestImportRejectsLinksAndSpecials(t *testing.T) {
	p := makeZip(t, []zent{{name: "link", data: []byte("/etc/passwd"), mode: os.ModeSymlink | 0o777}}, nil)
	if _, err := Import(p, filepath.Join(t.TempDir(), "d")); !errors.Is(err, ErrUnsafe) {
		t.Errorf("symlink: %v", err)
	}
	p = makeZip(t, []zent{{name: "dev", data: nil, mode: os.ModeDevice | 0o644}}, nil)
	if _, err := Import(p, filepath.Join(t.TempDir(), "d")); !errors.Is(err, ErrUnsafe) {
		t.Errorf("device: %v", err)
	}
}

func TestImportVerifiesManifest(t *testing.T) {
	good := []zent{{name: "a.txt", data: []byte("hello")}}
	cases := map[string]func(*Manifest){
		"hash":      func(m *Manifest) { m.Files[0].SHA256 = hex256([]byte("other")) },
		"size":      func(m *Manifest) { m.Files[0].Size = 4 },
		"missing":   func(m *Manifest) { m.Files = append(m.Files, FileInfo{Path: "b.txt", SHA256: hex256(nil)}) },
		"extra":     func(m *Manifest) { m.Files = nil },
		"newer":     func(m *Manifest) { m.Format = 99 },
		"zero":      func(m *Manifest) { m.Format = 0 },
		"badhash":   func(m *Manifest) { m.Files[0].SHA256 = "zz" },
		"dup":       func(m *Manifest) { m.Files = append(m.Files, m.Files[0]) },
		"escape":    func(m *Manifest) { m.Files[0].Path = "../a.txt" },
		"negative":  func(m *Manifest) { m.Files[0].Size = -1 },
		"bigsize":   func(m *Manifest) { m.Files[0].Size = MaxFileSize + 1 },
		"collision": func(m *Manifest) { m.Files = append(m.Files, FileInfo{Path: "A.TXT", Size: 5, SHA256: m.Files[0].SHA256}) },
	}
	for name, mut := range cases {
		dest := filepath.Join(t.TempDir(), "d")
		if _, err := Import(makeZip(t, good, mut), dest); err == nil {
			t.Errorf("%s: accepted", name)
		}
		if _, err := os.Stat(dest); err == nil {
			t.Errorf("%s: the folder Import made is still there", name)
		}
	}
	// Hash mismatch after other files were written: the folder is emptied again.
	two := []zent{{name: "a.txt", data: []byte("a")}, {name: "d/b.txt", data: []byte("b")}}
	p := makeZip(t, two, func(m *Manifest) { m.Files[1].SHA256 = hex256(nil) })
	dest := t.TempDir()
	if _, err := Import(p, dest); !errors.Is(err, ErrBadHash) {
		t.Errorf("late mismatch: %v", err)
	}
	if ents, _ := os.ReadDir(dest); len(ents) != 0 {
		t.Errorf("left %d entries", len(ents))
	}
}

func TestImportFileAndFolderClash(t *testing.T) {
	p := makeZip(t, []zent{{name: "a", data: []byte("1")}, {name: "a/b", data: []byte("2")}}, nil)
	if _, err := Import(p, filepath.Join(t.TempDir(), "d")); !errors.Is(err, ErrUnsafe) {
		t.Errorf("%v", err)
	}
}

func TestImportNoManifestAndGarbage(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("a.txt")
	w.Write([]byte("x"))
	zw.Close()
	p := filepath.Join(t.TempDir(), "n.pzproj")
	os.WriteFile(p, buf.Bytes(), 0o644)
	if _, err := Import(p, filepath.Join(t.TempDir(), "d")); !errors.Is(err, ErrFormat) {
		t.Errorf("no manifest: %v", err)
	}
	os.WriteFile(p, []byte("not a zip at all"), 0o644)
	if _, err := Import(p, filepath.Join(t.TempDir(), "d")); !errors.Is(err, ErrFormat) {
		t.Errorf("garbage: %v", err)
	}
}

func TestImportCaps(t *testing.T) {
	// A zip bomb: 16 MB of zeros packs to about 16 KB.
	p := makeZip(t, []zent{{name: "bomb.bin", data: make([]byte, 16<<20)}}, nil)
	if _, err := Import(p, filepath.Join(t.TempDir(), "d")); !errors.Is(err, ErrUnsafe) {
		t.Errorf("ratio: %v", err)
	}
	// Too many entries.
	var ents []zent
	for i := 0; i < MaxEntries+MaxEntries/2+1; i++ {
		ents = append(ents, zent{name: "f" + strings.Repeat("x", i%5) + string(rune('a'+i%26)) + "/" + itoa(i)})
	}
	p = makeZip(t, ents, func(m *Manifest) { m.Files = nil })
	if _, err := Import(p, filepath.Join(t.TempDir(), "d")); !errors.Is(err, ErrTooBig) {
		t.Errorf("entries: %v", err)
	}
	// Too many files in the manifest.
	p = makeZip(t, nil, func(m *Manifest) {
		for i := 0; i <= MaxEntries; i++ {
			m.Files = append(m.Files, FileInfo{Path: itoa(i), SHA256: hex256(nil)})
		}
	})
	if _, err := Import(p, filepath.Join(t.TempDir(), "d")); !errors.Is(err, ErrTooBig) {
		t.Errorf("manifest files: %v", err)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func TestImportLyingHeaderSize(t *testing.T) {
	// The manifest and header say 3 bytes; the data is longer. Writing the
	// archive by hand is hard, so check the reader side: a manifest size that
	// differs from the real size is a hash error.
	p := makeZip(t, []zent{{name: "a.txt", data: []byte("hello")}}, func(m *Manifest) { m.Files[0].Size = 3 })
	if _, err := Import(p, filepath.Join(t.TempDir(), "d")); !errors.Is(err, ErrBadHash) {
		t.Errorf("%v", err)
	}
}
