package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func writeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func runSearch(t *testing.T, m *Matcher, o FilesOptions) ([]FileResult, Stats) {
	t.Helper()
	r := Start(m, o, nil)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		files, st, _ := r.Snapshot()
		if st.Done {
			return files, st
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("the search did not finish")
	return nil, Stats{}
}

func rels(fs []FileResult) string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Rel)
	}
	return strings.Join(out, " ")
}

func TestFindInFiles(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"main.asm":          "start\tlda #0\n\tjmp start\n",
		"src/irq.asm":       "irq\tinc $d020\n",
		"src/lib/u.asm":     "util\trts ; start here\n",
		"b.bin":             "start\x00\x01",
		".git/config":       "start\n",
		"build/out.txt":     "start\n",
		"node_modules/x.js": "start\n",
		"crlf.txt":          "a\r\nstart\r\nb\r\n",
		"big.txt":           strings.Repeat("start ", MaxFileSize/6+10),
		"żółć/ł.txt":        "start ż\n",
	})
	m := compile(t, "start", Options{Case: true})
	tpl, _ := m.Template("go", false)
	files, st := runSearch(t, m, FilesOptions{
		Root: root, Template: tpl, Skip: map[string]bool{filepath.Join(root, "build"): true},
	})
	if got, want := rels(files), "crlf.txt main.asm src/lib/u.asm żółć/ł.txt"; got != want {
		t.Fatalf("files %q, want %q", got, want)
	}
	if st.SkippedBinary != 1 || st.SkippedLarge != 1 {
		t.Errorf("skipped binary %d, large %d", st.SkippedBinary, st.SkippedLarge)
	}
	main := files[1]
	if main.Total != 2 || len(main.Hits) != 2 {
		t.Fatalf("main.asm: %+v", main)
	}
	h := main.Hits[0]
	if h.Line != 1 || h.Col != 1 || h.Text != "start\tlda #0" || h.Preview != "go\tlda #0" {
		t.Errorf("hit %+v", h)
	}
	if h := main.Hits[1]; h.Line != 2 || h.Col != 6 || h.Text[h.Lo:h.Hi] != "start" {
		t.Errorf("hit %+v", h)
	}
	// CRLF: the line has no carriage return and the match is found with $.
	crlf := files[0]
	if crlf.EOL != CRLF || crlf.Hits[0].Line != 2 || crlf.Hits[0].Text != "start" {
		t.Errorf("crlf: %+v", crlf)
	}
	end := compile(t, "start$", Options{Regex: true})
	files, _ = runSearch(t, end, FilesOptions{Root: root})
	if !strings.Contains(rels(files), "crlf.txt") {
		t.Errorf("start$ did not match a CRLF line: %q", rels(files))
	}
}

func TestFindInFilesDoesNotFollowLinks(t *testing.T) {
	outside := t.TempDir()
	writeTree(t, outside, map[string]string{"secret.txt": "needle\n"})
	root := t.TempDir()
	writeTree(t, root, map[string]string{"ok.txt": "needle\n"})
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skip("symbolic links are not available:", err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "s.txt")); err != nil {
		t.Fatal(err)
	}
	files, _ := runSearch(t, compile(t, "needle", Options{}), FilesOptions{Root: root})
	if got := rels(files); got != "ok.txt" {
		t.Fatalf("found %q: a link led out of the project", got)
	}
}

func TestFindInFilesLimits(t *testing.T) {
	root := t.TempDir()
	body := strings.Repeat("x\n", MaxFileMatches+500)
	writeTree(t, root, map[string]string{"a.txt": body, "b.txt": body, "c.txt": body})
	for _, n := range []string{"d", "e", "f", "g", "h", "i"} {
		writeTree(t, root, map[string]string{n + ".txt": body})
	}
	files, st := runSearch(t, compile(t, "x", Options{}), FilesOptions{Root: root})
	if !st.Truncated || st.Matches > MaxTotalHits {
		t.Fatalf("truncated=%v matches=%d", st.Truncated, st.Matches)
	}
	for _, f := range files {
		if len(f.Hits) > MaxFileMatches || f.Total < len(f.Hits) {
			t.Errorf("%s: %d hits of %d", f.Rel, len(f.Hits), f.Total)
		}
	}
}

func TestCancel(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 50; i++ {
		writeTree(t, root, map[string]string{filepath.Join("d", string(rune('a'+i%26)), "f"+string(rune('a'+i/26))+".txt"): "x\n"})
	}
	r := Start(compile(t, "x", Options{}), FilesOptions{Root: root}, nil)
	r.Cancel()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, st, _ := r.Snapshot(); st.Done {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("a cancelled search did not stop")
}

func TestReplaceInFiles(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"a.txt":     "foo 1\nfoo 2\n",
		"crlf.txt":  "foo\r\nbar foo\r\n",
		"mixed.txt": "foo\r\nfoo\n",
		"none.txt":  "bar\n",
		"b.bin":     "foo\x00",
	})
	if runtime.GOOS != "windows" {
		if err := os.Chmod(filepath.Join(root, "a.txt"), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	m := compile(t, `foo (\d)`, Options{Regex: true})
	tpl, _ := m.Template("<$1>", false)
	out := ReplaceInFiles(context.Background(), root, tpl, []string{"a.txt", "none.txt"})
	if out[0].Replaced != 2 || out[0].Skipped != nil || out[1].Replaced != 0 {
		t.Fatalf("outcomes %+v", out)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "a.txt")); string(b) != "<1>\n<2>\n" {
		t.Errorf("a.txt: %q", b)
	}
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(filepath.Join(root, "a.txt")); st.Mode().Perm() != 0o640 {
			t.Errorf("the file mode changed to %v", st.Mode().Perm())
		}
	}
	// The line endings survive; a file that mixes them is left alone.
	f := compile(t, "foo", Options{})
	ftpl, _ := f.Template("X", false)
	out = ReplaceInFiles(context.Background(), root, ftpl, []string{"crlf.txt", "mixed.txt", "b.bin"})
	if out[0].Replaced != 2 || !errors.Is(out[1].Skipped, ErrMixedEOL) || !errors.Is(out[2].Skipped, ErrNotText) {
		t.Fatalf("outcomes %+v", out)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "crlf.txt")); string(b) != "X\r\nbar X\r\n" {
		t.Errorf("crlf.txt: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "mixed.txt")); string(b) != "foo\r\nfoo\n" {
		t.Errorf("mixed.txt changed: %q", b)
	}
	// No temporary file is left behind.
	des, _ := os.ReadDir(root)
	for _, de := range des {
		if strings.HasPrefix(de.Name(), ".pagezero-replace-") {
			t.Errorf("left %s", de.Name())
		}
	}
}

func TestReplaceInFilesRefusesPathsOutsideTheRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "proj")
	writeTree(t, parent, map[string]string{"outside.txt": "foo\n"})
	writeTree(t, root, map[string]string{"in.txt": "foo\n"})
	m := compile(t, "foo", Options{})
	tpl, _ := m.Template("bar", false)
	attempts := []string{"../outside.txt", "..", "/etc/passwd", `..\outside.txt`, "sub/../../outside.txt", "C:/Windows/x", `\\server\share\x`}
	if err := os.Symlink(filepath.Join(parent, "outside.txt"), filepath.Join(root, "link.txt")); err == nil {
		attempts = append(attempts, "link.txt")
	}
	out := ReplaceInFiles(context.Background(), root, tpl, attempts)
	for _, o := range out {
		if o.Skipped == nil || o.Replaced != 0 {
			t.Errorf("%q was not refused: %+v", o.Rel, o)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(parent, "outside.txt")); string(b) != "foo\n" {
		t.Fatalf("a file outside the project was changed: %q", b)
	}
}

func TestNormalize(t *testing.T) {
	tests := []struct {
		in   string
		out  string
		eol  EOL
		back string
	}{
		{"a\nb", "a\nb", LF, "a\nb"},
		{"a\r\nb\r\n", "a\nb\n", CRLF, "a\r\nb\r\n"},
		{"a\rb\r", "a\nb\n", CR, "a\rb\r"},
		{"a\r\nb\n", "a\nb\n", Mixed, ""},
	}
	for _, tc := range tests {
		out, eol := Normalize([]byte(tc.in))
		if string(out) != tc.out || eol != tc.eol {
			t.Errorf("%q: got %q %v", tc.in, out, eol)
		}
		if eol != Mixed && string(Denormalize(out, eol)) != tc.back {
			t.Errorf("%q: back %q", tc.in, Denormalize(out, eol))
		}
	}
}

func TestReplaceHitAndRestoreFile(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{"a.txt": "foo\r\nfoo\r\n"})
	m := compile(t, "foo", Options{})
	tpl, _ := m.Template("quux", false)
	before, err := ReadRaw(root, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	// The second match only, with the file's own line endings.
	n, err := ReplaceHit(root, tpl, "a.txt", 4, 7)
	if err != nil || n != 4 {
		t.Fatalf("ReplaceHit: %d, %v", n, err)
	}
	after, _ := ReadRaw(root, "a.txt")
	if string(after) != "foo\r\nquux\r\n" {
		t.Fatalf("file %q", after)
	}
	// A match that is not there is refused and the file stays.
	if _, err := ReplaceHit(root, tpl, "a.txt", 4, 7); !errors.Is(err, ErrStaleMatch) {
		t.Fatalf("stale match: %v", err)
	}
	// Restore checks the checksum, then puts the text back.
	if err := RestoreFile(root, "a.txt", before, Sum([]byte("other"))); !errors.Is(err, ErrChangedSince) {
		t.Fatalf("changed file: %v", err)
	}
	if err := RestoreFile(root, "a.txt", before, Sum(after)); err != nil {
		t.Fatal(err)
	}
	if got, _ := ReadRaw(root, "a.txt"); string(got) != string(before) {
		t.Fatalf("restored %q", got)
	}
	// A path outside the root is never touched.
	if err := RestoreFile(root, "../x.txt", before, Sum(after)); err == nil {
		t.Fatal("a path outside the root was accepted")
	}
}

func TestReplaceInFilesKeepsHardLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hard links need privileges on Windows")
	}
	root := t.TempDir()
	writeTree(t, root, map[string]string{"a.txt": "foo\n"})
	if err := os.Link(filepath.Join(root, "a.txt"), filepath.Join(root, "b.txt")); err != nil {
		t.Skip(err)
	}
	m := compile(t, "foo", Options{})
	tpl, _ := m.Template("bar", false)
	out := ReplaceInFiles(context.Background(), root, tpl, []string{"a.txt"})
	if out[0].Replaced != 1 {
		t.Fatalf("outcomes %+v", out)
	}
	for _, n := range []string{"a.txt", "b.txt"} {
		if b, _ := os.ReadFile(filepath.Join(root, n)); string(b) != "bar\n" {
			t.Errorf("%s: %q", n, b)
		}
	}
	a, _ := os.Stat(filepath.Join(root, "a.txt"))
	b, _ := os.Stat(filepath.Join(root, "b.txt"))
	if !os.SameFile(a, b) {
		t.Error("the hard link was broken")
	}
}

func TestWriteAtomicKeepsSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	root := t.TempDir()
	writeTree(t, root, map[string]string{"real.txt": "old\n"})
	link := filepath.Join(root, "ln.txt")
	if err := os.Symlink("real.txt", link); err != nil {
		t.Skip(err)
	}
	if err := writeAtomic(link, []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Lstat(link); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the link was replaced: %v %v", st, err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "real.txt")); string(b) != "new\n" {
		t.Errorf("target: %q", b)
	}
}

func TestReplaceInFilesReadOnlyKeepsMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("modes differ on Windows")
	}
	root := t.TempDir()
	writeTree(t, root, map[string]string{"a.txt": "foo\n"})
	p := filepath.Join(root, "a.txt")
	if err := os.Chmod(p, 0o444); err != nil {
		t.Fatal(err)
	}
	m := compile(t, "foo", Options{})
	tpl, _ := m.Template("bar", false)
	out := ReplaceInFiles(context.Background(), root, tpl, []string{"a.txt"})
	st, _ := os.Stat(p)
	if st.Mode().Perm() != 0o444 {
		t.Errorf("mode %v", st.Mode().Perm())
	}
	t.Logf("outcome %+v", out[0])
}

func TestFindAndReplaceSkipWriterLeftovers(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, map[string]string{
		"a.asm":                     "foo\n",
		".a.asm.pagezero-123456":    "foo\n",
		".a.asm.pagezero-bak-123":   "foo\n",
		"sub/.b.asm.pagezero-a1b2c": "foo\n",
		".hidden.asm":               "foo\n",
	})
	m := compile(t, "foo", Options{})
	tpl, _ := m.Template("bar", false)
	files, _ := runSearch(t, m, FilesOptions{Root: root, Template: tpl})
	if got, want := rels(files), ".hidden.asm a.asm"; got != want {
		t.Fatalf("files %q, want %q", got, want)
	}
	for _, name := range []string{".a.asm.pagezero-123456", ".a.asm.pagezero-bak-123"} {
		if b, _ := os.ReadFile(filepath.Join(root, name)); string(b) != "foo\n" {
			t.Errorf("%s was rewritten: %q", name, b)
		}
	}
}

func TestReplaceInFilesSkipsReadOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission bits")
	}
	root := t.TempDir()
	writeTree(t, root, map[string]string{"ro.txt": "foo\n", "rw.txt": "foo\n", "none.txt": "bar\n"})
	if err := os.Chmod(filepath.Join(root, "ro.txt"), 0o444); err != nil {
		t.Fatal(err)
	}
	m := compile(t, "foo", Options{})
	tpl, _ := m.Template("X", false)
	out := ReplaceInFiles(context.Background(), root, tpl, []string{"ro.txt", "rw.txt", "none.txt"})
	if !errors.Is(out[0].Skipped, ErrReadOnly) || out[0].Replaced != 0 || out[1].Replaced != 1 || out[2].Skipped != nil {
		t.Fatalf("outcomes %+v", out)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "ro.txt")); string(b) != "foo\n" {
		t.Errorf("read-only file changed: %q", b)
	}
	// One match the user picked is left alone too.
	if _, err := ReplaceHit(root, tpl, "ro.txt", 0, 3); !errors.Is(err, ErrReadOnly) {
		t.Errorf("ReplaceHit on a read-only file: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "ro.txt")); string(b) != "foo\n" {
		t.Errorf("read-only file changed by ReplaceHit: %q", b)
	}
}
