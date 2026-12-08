package ide

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pagezero/internal/walkguard"
)

func fakeHome(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	return h
}

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func waitFlag(t *testing.T, f *atomic.Bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if f.Load() {
			return
		}
	}
	t.Fatal("index did not finish")
}

func TestFileIndexRefusesHome(t *testing.T) {
	h := fakeHome(t)
	touch(t, filepath.Join(h, "a.asm"))
	touch(t, filepath.Join(h, "Music", "b.asm"))
	for _, root := range []string{h, filepath.Dir(h), string(filepath.Separator)} {
		var fin atomic.Bool
		var x FileIndex
		x.Start(root, nil, func() { fin.Store(true) })
		waitFlag(t, &fin)
		files, done, _ := x.Files()
		if !x.Refused() || !done || len(files) != 0 {
			t.Errorf("%s: refused %v done %v files %v", root, x.Refused(), done, files)
		}
	}
	var fin atomic.Bool
	var y FileIndex
	touch(t, filepath.Join(h, "proj", "c.asm"))
	y.Start(filepath.Join(h, "proj"), nil, func() { fin.Store(true) })
	waitFlag(t, &fin)
	if files, _, _ := y.Files(); y.Refused() || strings.Join(files, ",") != "c.asm" {
		t.Errorf("project folder: %v refused %v", files, y.Refused())
	}
}

func TestSymbolIndexRefusesHome(t *testing.T) {
	h := fakeHome(t)
	touch(t, filepath.Join(h, "a.asm"))
	var fin atomic.Bool
	var x SymbolIndex
	x.Start(h, nil, func() { fin.Store(true) })
	waitFlag(t, &fin)
	if done, _ := x.Done(); !x.Refused() || !done {
		t.Errorf("refused %v done %v", x.Refused(), done)
	}
}

func TestScanFilesDirCap(t *testing.T) {
	root := filepath.Join(fakeHome(t), "proj")
	for i := range walkguard.MaxDirs + 5 {
		if err := os.MkdirAll(filepath.Join(root, "d"+strconv.Itoa(i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files, trunc := scanFiles(root, nil)
	if !trunc || len(files) != 0 {
		t.Errorf("%v %v", files, trunc)
	}
}

func TestScanFilesDepthCap(t *testing.T) {
	root := filepath.Join(fakeHome(t), "proj")
	deep := root
	for range walkguard.MaxDepth + 3 {
		deep = filepath.Join(deep, "d")
	}
	touch(t, filepath.Join(deep, "deep.asm"))
	touch(t, filepath.Join(root, "top.asm"))
	files, _ := scanFiles(root, nil)
	if strings.Join(files, ",") != "top.asm" {
		t.Errorf("%v", files)
	}
}
