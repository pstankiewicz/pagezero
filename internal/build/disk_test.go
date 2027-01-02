package build

// Disk targets: the .d64 image is written by the built-in writer. The test
// cases for the symbolic link and the build disk command are ported from
// tests/c64_asm/test_plugin.py (test_a_symbolic_link_d64_is_not_written_through)
// and tests/c64_asm/test_debugger.py (test_build_disk); see docs/parity.md.

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"pagezero/internal/disk"
	"pagezero/internal/project"
)

const diskProject = `
[[targets]]
name = "multi"
sources = ["multi.bas"]

[[targets]]
name = "game"
output = "build/game.d64"
disk_name = "my game"
disk_id = "ab"
programs = [{ target = "multi", name = "multi" }]
files = [{ path = "data/level1.bin", name = "level1" }, { path = "data/save.dat", name = "SAVE", type = "usr" }]
`

func diskFiles() map[string]string {
	return map[string]string{
		"multi.bas":       "10 print 1\n",
		"data/level1.bin": strings.Repeat("L", 700),
		"data/save.dat":   "xyz",
	}
}

func diskOpts() Options {
	return Options{Compilers: map[project.Language]Compiler{project.LangBASIC: &fakeCompiler{body: []byte{0x01, 0x08, 0xAA, 0xBB, 0xCC}}}}
}

func TestBuildDisk(t *testing.T) {
	p := newProject(t, diskProject, diskFiles())
	res, err := Build(context.Background(), p, "game", diskOpts())
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Language != project.LangDisk || res.Tool != "disk" || filepath.Base(res.Output) != "game.d64" {
		t.Fatalf("result: %+v", res)
	}
	if res.Size != disk.Size35 || res.Files != 3 || res.BlocksFree != 664-1-3-1 {
		t.Fatalf("size %d, files %d, free %d", res.Size, res.Files, res.BlocksFree)
	}
	img, err := os.ReadFile(res.Output)
	if err != nil {
		t.Fatal(err)
	}
	d, err := disk.Read(img)
	if err != nil {
		t.Fatal(err)
	}
	if disk.ASCII(d.Name) != "my game" || disk.ASCII(d.ID) != "ab" || len(d.Entries) != 3 {
		t.Fatalf("disk: %q %q %d", disk.ASCII(d.Name), disk.ASCII(d.ID), len(d.Entries))
	}
	want := []struct {
		name string
		typ  disk.FileType
		data []byte
	}{
		{"multi", disk.PRG, []byte{0x01, 0x08, 0xAA, 0xBB, 0xCC}},
		{"level1", disk.SEQ, []byte(strings.Repeat("L", 700))},
		{"SAVE", disk.USR, []byte("xyz")},
	}
	for i, w := range want {
		e := d.Entries[i]
		if e.ASCIIName() != w.name || e.Type != w.typ || !bytes.Equal(e.Data, w.data) {
			t.Errorf("entry %d: %q %v % x", i, e.ASCIIName(), e.Type, e.Data)
		}
	}
	// No temporary file is left behind.
	entries, _ := os.ReadDir(filepath.Dir(res.Output))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("leftover %s", e.Name())
		}
	}
	// A second build replaces the image.
	if res, err = Build(context.Background(), p, "game", diskOpts()); err != nil || !res.OK {
		t.Fatalf("rebuild: %v %+v", err, res)
	}
}

func TestBuildDisk40Tracks(t *testing.T) {
	p := newProject(t, strings.Replace(diskProject, `disk_id = "ab"`, `tracks = 40`, 1), diskFiles())
	res, err := Build(context.Background(), p, "game", diskOpts())
	if err != nil || !res.OK || res.Size != disk.Size40 {
		t.Fatalf("%v %+v", err, res)
	}
}

func TestBuildDiskSymlinkIsNotWrittenThrough(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need privileges on Windows")
	}
	files := diskFiles()
	files["precious.txt"] = "keep"
	p := newProject(t, diskProject, files)
	if err := os.MkdirAll(filepath.Join(p.Root, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(p.Root, "precious.txt")
	if err := os.Symlink(target, filepath.Join(p.Root, "build", "game.d64")); err != nil {
		t.Fatal(err)
	}
	_, err := Build(context.Background(), p, "game", diskOpts())
	if err == nil || !strings.Contains(err.Error(), "game.d64 is a symbolic link") {
		t.Fatalf("err = %v", err)
	}
	if b, _ := os.ReadFile(target); string(b) != "keep" {
		t.Fatalf("target was written through: %q", b)
	}
	if st, err := os.Lstat(filepath.Join(p.Root, "build", "game.d64")); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the link was replaced: %v", err)
	}
}

func TestBuildDiskOutputFolderSymlinkEscapeIsRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need privileges on Windows")
	}
	p := newProject(t, diskProject, diskFiles())
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(p.Root, "build")); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(context.Background(), p, "game", diskOpts()); err == nil || !strings.Contains(err.Error(), "outside the project folder") {
		t.Fatalf("err = %v", err)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("wrote outside the project: %v", entries)
	}
}

func TestBuildDiskDataFileSymlinkEscapeIsRefused(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need privileges on Windows")
	}
	p := newProject(t, diskProject, diskFiles())
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(p.Root, "data", "save.dat")
	_ = os.Remove(link)
	if err := os.Symlink(secret, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(context.Background(), p, "game", diskOpts()); err == nil || !strings.Contains(err.Error(), "outside the project folder") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(p.Root, "build", "game.d64")); err == nil {
		t.Fatal("an image was written")
	}
}

func TestBuildDiskFull(t *testing.T) {
	files := diskFiles()
	files["data/level1.bin"] = strings.Repeat("L", 700*254)
	p := newProject(t, diskProject, files)
	// The last good image must survive a failed build.
	if err := os.MkdirAll(filepath.Join(p.Root, "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Root, "build", "game.d64"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Build(context.Background(), p, "game", diskOpts())
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || !res.HasErrors() || !strings.Contains(res.Diagnostics[0].Message, "disk is full") {
		t.Fatalf("result: %+v", res)
	}
	if got, err := os.ReadFile(filepath.Join(p.Root, "build", "game.d64")); err != nil || string(got) != "old" {
		t.Fatalf("the old image did not survive: %q %v", got, err)
	}
	if res.Output != "" {
		t.Fatalf("output set on a failed build: %q", res.Output)
	}
}

func TestBuildDiskProgramFailure(t *testing.T) {
	p := newProject(t, diskProject, diskFiles())
	fc := &fakeCompiler{body: []byte{1, 8, 0}, diag: nil}
	opts := Options{Compilers: map[project.Language]Compiler{project.LangBASIC: fc}}
	// A compiler that writes nothing: the program has no output.
	fc.body = nil
	res, err := Build(context.Background(), p, "game", opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.OK || !res.HasErrors() {
		t.Fatalf("result: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(p.Root, "build", "game.d64")); err == nil {
		t.Fatal("an image was written")
	}
}

func TestBuildDiskDuplicateAndEdgeNames(t *testing.T) {
	toml := `
[[targets]]
name = "multi"
sources = ["multi.bas"]

[[targets]]
name = "game"
language = "disk"
programs = [{ target = "multi", name = "Game" }]
files = [{ path = "data/level1.bin", name = "game", type = "seq" }, { path = "data/save.dat", name = "0123456789abcdef", type = "del" }]
`
	p := newProject(t, toml, diskFiles())
	res, err := Build(context.Background(), p, "game", diskOpts())
	if err != nil || !res.OK || filepath.Ext(res.Output) != ".d64" {
		t.Fatalf("%v %+v", err, res)
	}
	d, err := disk.Read(mustRead(t, res.Output))
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Entries[0].ASCIIName() + "|" + d.Entries[1].ASCIIName() + "|" + d.Entries[2].ASCIIName(); got != "Game|game|0123456789abcdef" {
		t.Fatalf("names %q", got)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBuildDiskD71AndD81(t *testing.T) {
	for _, c := range []struct {
		ext    string
		fmt    disk.Format
		size   int
		free   int
		extra  string
		sizeEI int
	}{
		{".d71", disk.D71, disk.SizeD71, 1328 - 1 - 3 - 1, "", disk.SizeD71},
		{".d81", disk.D81, disk.SizeD81, 3160 - 1 - 3 - 1, "", disk.SizeD81},
		{".d81", disk.D81, disk.SizeD81 + 3200, 3160 - 1 - 3 - 1, "error_info = true\n", 0},
		{".d71", disk.D71, disk.SizeD71 + 1366, 1328 - 1 - 3 - 1, "error_info = true\n", 0},
	} {
		toml := strings.Replace(diskProject, `output = "build/game.d64"`, `output = "build/game`+c.ext+"\"\n"+c.extra, 1)
		p := newProject(t, toml, diskFiles())
		res, err := Build(context.Background(), p, "game", diskOpts())
		if err != nil || !res.OK {
			t.Fatalf("%s: %v %+v", c.ext, err, res)
		}
		if filepath.Ext(res.Output) != c.ext || res.Size != c.size || res.Files != 3 || res.BlocksFree != c.free {
			t.Errorf("%s: %+v", c.ext, res)
		}
		d, err := disk.Read(mustRead(t, res.Output))
		if err != nil || d.Format != c.fmt || len(d.Entries) != 3 || string(d.Entries[1].Data) != strings.Repeat("L", 700) {
			t.Errorf("%s: %v %+v", c.ext, err, d)
		}
	}
}

// chainSectors follows the chain of a file of a .d64 and returns its sectors.
func chainSectors(img []byte, t, s int) []int {
	var out []int
	for t != 0 && len(out) < 100 {
		out = append(out, s)
		off := 0
		for i := 1; i < t; i++ {
			off += disk.SectorsPerTrack(i)
		}
		off = (off + s) * 256
		t, s = int(img[off]), int(img[off+1])
	}
	return out
}

func TestBuildDiskInterleave(t *testing.T) {
	src := strings.Replace(diskProject, `disk_id = "ab"`, "disk_id = \"ab\"\ninterleave = 15", 1)
	src = strings.Replace(src, `name = "SAVE", type = "usr"`, `name = "SAVE", type = "usr", interleave = 3`, 1)
	src = strings.Replace(src, `name = "level1"`, `name = "level1", interleave = 0`, 1)
	p := newProject(t, src, diskFiles())
	res, err := Build(context.Background(), p, "game", diskOpts())
	if err != nil || !res.OK {
		t.Fatalf("%v %+v", err, res)
	}
	img, _ := os.ReadFile(res.Output)
	im, err := disk.Open(img)
	if err != nil {
		t.Fatal(err)
	}
	ents, _ := im.Entries()
	// level1 has 3 blocks; its interleave is the target's 15.
	got := chainSectors(img, ents[1].Track, ents[1].Sector)
	if len(got) != 3 || (got[1]-got[0]+21)%21 != 15 && (got[1]-got[0]+21)%21 != 14 {
		t.Errorf("level1 chain %v", got)
	}
	if got[1] == got[0]+1 || got[1] == got[0]+10 {
		t.Errorf("level1 uses a default interleave: %v", got)
	}
}
