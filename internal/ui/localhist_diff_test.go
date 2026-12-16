package ui

import (
	"strings"
	"testing"
)

func TestUnifiedDiff(t *testing.T) {
	old := "a\nb\nc\nd\ne\nf\ng\nh\ni\nj\nk\nl\n"
	cur := "a\nb\nC\nd\ne\nf\ng\nh\ni\nj\nk\nl\nm\n"
	got, same, ok := unifiedDiff(old, cur)
	if same || !ok {
		t.Fatal(same, ok)
	}
	want := "@@ -1,6 +1,6 @@| a| b|-c|+C| d| e| f|@@ -10,3 +10,4 @@| j| k| l|+m"
	if g := strings.Join(got, "|"); g != want {
		t.Fatalf("got  %s\nwant %s", g, want)
	}
}

func TestUnifiedDiffJoinsNearHunks(t *testing.T) {
	got, _, _ := unifiedDiff("1\n2\n3\n4\n5\n6\n7\n8\n", "1\nX\n3\n4\n5\n6\nY\n8\n")
	n := 0
	for _, l := range got {
		if strings.HasPrefix(l, "@@") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d hunks: %q", n, got)
	}
}

func TestUnifiedDiffSameAndCRLF(t *testing.T) {
	// A CRLF version against an LF buffer is the same text.
	if _, same, ok := unifiedDiff("lda #1\r\nsta $d020\r\n", "lda #1\nsta $d020\n"); !same || !ok {
		t.Fatal("CRLF counts as a difference")
	}
	got, same, _ := unifiedDiff("lda #1\r\nsta $d020\r\n", "lda #2\nsta $d020\n")
	if same || strings.Join(got, "|") != "@@ -1,2 +1,2 @@|-lda #1|+lda #2| sta $d020" {
		t.Fatalf("%q", got)
	}
}

func TestUnifiedDiffEmptyAndTooBig(t *testing.T) {
	got, same, ok := unifiedDiff("", "x\n")
	if same || !ok || strings.Join(got, "|") != "@@ -1,0 +1,1 @@|+x" {
		t.Fatalf("%q", got)
	}
	if _, _, ok := unifiedDiff(strings.Repeat("a", 9<<20), "b"); ok {
		t.Fatal("a huge text was compared")
	}
}
