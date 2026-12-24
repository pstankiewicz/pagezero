package crashlog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// R65E-P2: a recovered panic of a background job is appended to crash.log,
// which never grows past MaxSize.
func TestAppendKeepsTheLogBounded(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "pz")
	if err := Append(dir, "first panic\n"); err != nil {
		t.Fatal(err)
	}
	if err := Append(dir, "second panic\n"); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, Name)
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "first panic") || !strings.Contains(string(b), "second panic") {
		t.Fatalf("log %q", b)
	}
	big := strings.Repeat("x", MaxSize)
	for i := 0; i < 3; i++ {
		if err := Append(dir, big); err != nil {
			t.Fatal(err)
		}
	}
	if st, err := os.Stat(p); err != nil || st.Size() > MaxSize {
		t.Fatalf("log size %v %v", st.Size(), err)
	}
	if err := Append("", "x"); err == nil {
		t.Fatal("no folder accepted")
	}
}
