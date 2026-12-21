package ide

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/ide/idetest"
	"pagezero/internal/vice/binmon"
)

// A snapshot whose path in the project is longer than the monitor carries
// (a deep folder on Windows) is written and read through a short temporary
// file (audit 48, A48-P1).
func TestSnapshotLongPathGoesThroughATempFile(t *testing.T) {
	fake := idetest.New()
	d := newDebug(fake, &Breakpoints{}, nil, false, nil)
	d.start()
	defer d.Close()
	c := &Controller{}
	l := &live{dbg: d}
	dir := t.TempDir()
	for len(dir) < 300 {
		dir = filepath.Join(dir, strings.Repeat("deep", 10))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "snap.vsf")
	short := t.TempDir()
	old := shortSnapshotDir
	shortSnapshotDir = func() string { return short }
	defer func() { shortSnapshotDir = old }()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	fake.Mem[0x0900] = 0x11
	if err := c.dump(ctx, l, path); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Size() == 0 {
		t.Fatalf("the snapshot is not in place: %v", err)
	}
	fake.Mem[0x0900] = 0x22
	if err := c.undump(ctx, l, path); err != nil {
		t.Fatal(err)
	}
	if fake.Mem[0x0900] != 0x11 {
		t.Fatal("the snapshot was not restored")
	}
	// No temporary file is left behind.
	if left, _ := os.ReadDir(short); len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
	// A temporary folder that is too long as well gives the sentinel, which
	// the UI turns into a sentence.
	shortSnapshotDir = func() string { return dir }
	err := c.dump(ctx, l, path)
	if !errors.Is(err, binmon.ErrFileName) || ErrKey(err) != "toolerr_path_long" {
		t.Fatalf("err %v, key %q", err, ErrKey(err))
	}
}
