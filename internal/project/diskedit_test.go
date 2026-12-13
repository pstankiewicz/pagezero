package project

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func diskRoot(t *testing.T, toml string) string {
	t.Helper()
	root := t.TempDir()
	for _, f := range []string{"src/main.asm", "data/a.bin", "data/b.bin", "data/c.bin"} {
		p := filepath.Join(root, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, FileName), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

const diskHead = `name = "d"

[[targets]]
name = "main"
sources = ["src/main.asm"]

`

func TestAddDiskFileForms(t *testing.T) {
	for _, c := range []struct {
		name, disk, want string
	}{
		{"no key", "[[targets]]\nname = \"disk\"\noutput = \"build/disk.d64\"\nprograms = [{ target = \"main\" }]\n",
			"programs = [{ target = \"main\" }]\nfiles = [{ path = \"data/a.bin\" }]\n"},
		{"empty", "[[targets]]\nname = \"disk\"\noutput = \"build/disk.d64\"\nprograms = [{ target = \"main\" }]\nfiles = []\n",
			"files = [{ path = \"data/a.bin\" }]\n"},
		{"one line", "[[targets]]\nname = \"disk\"\noutput = \"build/disk.d64\"\nfiles = [{ path = \"data/b.bin\" }] # keep\n",
			"files = [{ path = \"data/b.bin\" }, { path = \"data/a.bin\" }] # keep\n"},
		{"trailing comma", "[[targets]]\nname = \"disk\"\noutput = \"build/disk.d64\"\nfiles = [{ path = \"data/b.bin\" },]\n",
			"files = [{ path = \"data/b.bin\" }, { path = \"data/a.bin\" }]\n"},
		{"multi line", "[[targets]]\nname = \"disk\"\noutput = \"build/disk.d64\"\nfiles = [\n  { path = \"data/b.bin\" }, # b\n  { path = \"data/c.bin\" }\n]\n",
			"  { path = \"data/b.bin\" }, # b\n  { path = \"data/c.bin\" },\n  { path = \"data/a.bin\" },\n]\n"},
		{"multi line open empty", "[[targets]]\nname = \"disk\"\noutput = \"build/disk.d64\"\nfiles = [\n]\nprograms = [{ target = \"main\" }]\n",
			"files = [\n  { path = \"data/a.bin\" },\n]\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := diskRoot(t, diskHead+c.disk)
			if err := AddDiskFile(root, "disk", "data/a.bin"); err != nil {
				t.Fatal(err)
			}
			got, _ := os.ReadFile(filepath.Join(root, FileName))
			if !strings.Contains(string(got), c.want) || !strings.HasPrefix(string(got), diskHead) {
				t.Fatalf("got:\n%s\nwant part:\n%s", got, c.want)
			}
			p, err := Load(root)
			if err != nil {
				t.Fatal(err)
			}
			tg, _ := p.Target("disk")
			found := false
			for _, f := range tg.Files {
				found = found || f.Path == "data/a.bin"
			}
			if !found {
				t.Errorf("not in files: %+v", tg.Files)
			}
		})
	}
}

func TestAddDiskFileKeepsCRLFAndOtherTargets(t *testing.T) {
	src := strings.ReplaceAll(diskHead+"[[targets]]\r\nname = \"disk\"\r\noutput = \"build/disk.d64\"\r\nprograms = [{ target = \"main\" }]\r\n\r\n[[targets]]\r\nname = \"other\"\r\nsources = [\"src/main.asm\"]\r\n", "\n", "\r\n")
	src = strings.ReplaceAll(src, "\r\r\n", "\r\n")
	root := diskRoot(t, src)
	if err := AddDiskFile(root, "disk", "data/a.bin"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(root, FileName))
	want := "programs = [{ target = \"main\" }]\r\nfiles = [{ path = \"data/a.bin\" }]\r\n\r\n[[targets]]\r\nname = \"other\""
	if !strings.Contains(string(got), want) || strings.Contains(strings.ReplaceAll(string(got), "\r\n", ""), "\n") {
		t.Errorf("got %q", got)
	}
}

func TestAddDiskFileRefusals(t *testing.T) {
	root := diskRoot(t, diskHead+"[[targets]]\nname = \"disk\"\noutput = \"build/disk.d64\"\nfiles = [{ path = \"data/b.bin\" }]\n")
	before, _ := os.ReadFile(filepath.Join(root, FileName))
	for name, tc := range map[string]struct {
		target, rel string
		err         error
	}{
		"duplicate":   {"disk", "data/b.bin", ErrDiskFileDup},
		"not a disk":  {"main", "data/a.bin", ErrNotDiskTarget},
		"no target":   {"nope", "data/a.bin", ErrNotDiskTarget},
		"missing":     {"disk", "data/none.bin", nil},
		"outside":     {"disk", "../x.bin", nil},
		"quote in it": {"disk", "data/\"a.bin", nil},
	} {
		err := AddDiskFile(root, tc.target, tc.rel)
		if err == nil || (tc.err != nil && !errors.Is(err, tc.err)) {
			t.Errorf("%s: %v", name, err)
		}
	}
	after, _ := os.ReadFile(filepath.Join(root, FileName))
	if string(after) != string(before) {
		t.Error("a refused edit changed the file")
	}
}

func TestTargetWritingTo(t *testing.T) {
	root := diskRoot(t, diskHead+"[[targets]]\nname = \"disk\"\noutput = \"build/disk.d64\"\nprograms = [{ target = \"main\" }]\n")
	p, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if tg, ok := p.TargetWritingTo("build/disk.d64"); !ok || tg.Name != "disk" {
		t.Errorf("%v %v", tg, ok)
	}
	if _, ok := p.TargetWritingTo("build/main.prg"); ok {
		t.Error("a program output is not a disk")
	}
	if len(p.DiskTargets()) != 1 {
		t.Error("disk targets")
	}
}
