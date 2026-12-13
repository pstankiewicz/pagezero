package gitrepo

import (
	"strings"
	"testing"
)

const showSample = `commit abc
Author: x

    msg

 a.txt | 1 +
 2 files changed

diff --git a/a b.txt b/a b.txt
new file mode 100644
--- /dev/null
+++ b/a b.txt
@@ -0,0 +1 @@
+hello	tab
diff --git a/old.go b/new.go
similarity index 90%
rename from old.go
rename to new.go
@@ -1 +1 @@
-x
+y
diff --git a/gone.txt b/gone.txt
deleted file mode 100644
@@ -1 +0,0 @@
-bye
`

func TestParseCommitDetail(t *testing.T) {
	d := ParseCommitDetail("abc", showSample, false)
	if len(d.Files) != 3 {
		t.Fatalf("files %d", len(d.Files))
	}
	want := []struct {
		path string
		st   byte
	}{{"a b.txt", 'A'}, {"new.go", 'R'}, {"gone.txt", 'D'}}
	for i, w := range want {
		if d.Files[i].Path != w.path || d.Files[i].Status != w.st {
			t.Errorf("file %d: %+v", i, d.Files[i])
		}
	}
	if len(d.Head) < 5 || !strings.Contains(d.Head[0], "commit abc") {
		t.Errorf("head %q", d.Head)
	}
	if got := d.Files[0].Lines[len(d.Files[0].Lines)-1]; got != "+hello    tab" {
		t.Errorf("tab not expanded: %q", got)
	}
}

func TestParseCommitDetailCaps(t *testing.T) {
	var b strings.Builder
	for i := 0; i < MaxDetailFiles+5; i++ {
		b.WriteString("diff --git a/f b/f\n")
	}
	d := ParseCommitDetail("h", b.String(), false)
	if len(d.Files) != MaxDetailFiles || !d.Truncated {
		t.Errorf("files %d truncated %v", len(d.Files), d.Truncated)
	}
	long := "diff --git a/f b/f\n+" + strings.Repeat("é", 1000) + "\n"
	d = ParseCommitDetail("h", long, false)
	l := d.Files[0].Lines[1]
	if len(l) > maxDetailLine || !strings.HasSuffix(l, "é") {
		t.Errorf("long line %d bytes", len(l))
	}
	var many strings.Builder
	many.WriteString("diff --git a/f b/f\n")
	for i := 0; i < MaxDetailLines+10; i++ {
		many.WriteString("+x\n")
	}
	d = ParseCommitDetail("h", many.String(), false)
	if len(d.Files[0].Lines) != MaxDetailLines || !d.Truncated {
		t.Errorf("lines %d", len(d.Files[0].Lines))
	}
}
