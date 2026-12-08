package zdata

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	in := []byte(strings.Repeat("LDA #$00\nSTA $D020\n", 100))
	z, err := Deflate(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(z) >= len(in) {
		t.Errorf("not smaller: %d >= %d", len(z), len(in))
	}
	out, err := Inflate(z)
	if err != nil || !bytes.Equal(in, out) {
		t.Fatalf("round trip failed: %v", err)
	}
	if _, err := Inflate([]byte("not flate data")); err == nil {
		t.Error("garbage inflated")
	}
}

// TestFilesCurrent checks that every X.z under internal/ inflates to its
// source X.
func TestFilesCurrent(t *testing.T) {
	n := 0
	err := filepath.WalkDir("..", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".z") {
			return err
		}
		n++
		z, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		src, err := os.ReadFile(strings.TrimSuffix(p, ".z"))
		if err != nil {
			t.Errorf("%s has no source: %v", p, err)
			return nil
		}
		got, err := Inflate(z)
		if err != nil || !bytes.Equal(got, src) {
			t.Errorf("%s is stale: run go run ./tools/zdata", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Error("no .z files found")
	}
}
