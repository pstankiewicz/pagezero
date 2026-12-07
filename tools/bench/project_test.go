package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pagezero/internal/gfx/gfxfile"
	"pagezero/internal/lang"
)

func TestGenerateProject(t *testing.T) {
	dir := t.TempDir()
	n, err := generateProject(dir)
	if err != nil {
		t.Fatal(err)
	}
	if n != projectFileCount {
		t.Errorf("wrote %d files, want %d", n, projectFileCount)
	}
	exts := map[string]int{}
	var text int64
	count := 0
	err = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		count++
		ext := strings.ToLower(filepath.Ext(p))
		exts[ext]++
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Size() == 0 {
			t.Errorf("%s is empty", p)
		}
		if !strings.Contains(".koa .64c .spd", ext) {
			text += info.Size()
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if count != projectFileCount {
		t.Errorf("found %d files, want %d", count, projectFileCount)
	}
	for _, ext := range []string{".asm", ".bas", ".c", ".h", ".koa", ".64c", ".spd", ".toml"} {
		if exts[ext] == 0 {
			t.Errorf("no %s file", ext)
		}
	}
	if text < 200<<10 || text > 1<<20 {
		t.Errorf("text size %d bytes is not a realistic project", text)
	}
	// The languages the files are coloured as.
	for path, want := range map[string]string{"src/mod00.bas": "basic", "src/mod00.c": "c", "src/main.asm": "asm"} {
		if got := lang.ForPath(filepath.Join(dir, path)).ID; got != want {
			t.Errorf("%s: language %q, want %q", path, got, want)
		}
	}
	// The assets are valid for the graphics editors.
	b, err := os.ReadFile(filepath.Join(dir, "gfx", "title.koa"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := gfxfile.ReadKoala(b); err != nil {
		t.Errorf("koala: %v", err)
	}
	b, err = os.ReadFile(filepath.Join(dir, "gfx", "sprites.spd"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gfxfile.ReadSPD(b); err != nil {
		t.Errorf("spd: %v", err)
	}
}

func TestGenerateProjectDeterministic(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	for _, d := range []string{a, b} {
		if _, err := generateProject(d); err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range []string{"src/mod04.asm", "src/mod02.bas", "gfx/font.64c"} {
		x, _ := os.ReadFile(filepath.Join(a, rel))
		y, _ := os.ReadFile(filepath.Join(b, rel))
		if len(x) == 0 || string(x) != string(y) {
			t.Errorf("%s differs between runs", rel)
		}
	}
}
