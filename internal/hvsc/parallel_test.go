package hvsc

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

// A folder with many files is read by several workers; the order of the index
// is still the order of the names, a file that is not a tune is skipped, and
// the cap holds.
func TestBuildManyFilesInOneFolder(t *testing.T) {
	root := t.TempDir()
	const n = 300
	for i := 0; i < n; i++ {
		rel := fmt.Sprintf("GAMES/A/T%04d.sid", i)
		if i%50 == 7 {
			writeFile(t, root, rel, []byte("not a tune"))
			continue
		}
		writeFile(t, root, rel, fakeSID(fmt.Sprintf("Title %04d", i), "Author", "1990", 1+i%3))
	}
	ix, err := Build(context.Background(), root, Options{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := n - 6; ix.Len() != want || ix.Skipped != 6 {
		t.Fatalf("%d tunes, %d skipped; want %d and 6", ix.Len(), ix.Skipped, want)
	}
	prev := ""
	for i := 0; i < ix.Len(); i++ {
		e := ix.At(i)
		if e.Path <= prev {
			t.Fatalf("order broken at %d: %q after %q", i, e.Path, prev)
		}
		prev = e.Path
		var k int
		fmt.Sscanf(e.Title, "Title %d", &k)
		if e.Path != fmt.Sprintf("GAMES/A/T%04d.sid", k) {
			t.Fatalf("record %d: path %q title %q", i, e.Path, e.Title)
		}
	}
	capped, err := Build(context.Background(), root, Options{MaxFiles: 100}, nil)
	if err != nil || capped.Len() > 100 || !capped.Truncated {
		t.Fatalf("cap: %v len=%d truncated=%v", err, capped.Len(), capped.Truncated)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Build(ctx, root, Options{}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled build: %v", err)
	}
}
