package gitrepo

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// indexBytes returns the content of the index entry of path.
func indexBytes(t *testing.T, c *Client, path string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", c.Root, "show", ":"+path).Output()
	if err != nil {
		t.Fatalf("git show :%s: %v", path, err)
	}
	return string(out)
}

// rawRepo commits base as f.txt and writes work to the work tree.
func rawRepo(t *testing.T, base, work string) *Client {
	t.Helper()
	prog := gitEnv(t)
	ctx := context.Background()
	dir := realDir(t)
	must(t, Init(ctx, prog, dir))
	c, err := Open(ctx, prog, dir)
	must(t, err)
	write(t, dir, "keep.txt", "k\n")
	write(t, dir, "f.txt", base)
	must(t, c.StageAll(ctx))
	must(t, c.Commit(ctx, "base", false))
	write(t, dir, "f.txt", work)
	return c
}

func parseRaw(t *testing.T, c *Client, staged bool) *FileDiff {
	t.Helper()
	raw, trunc, err := c.DiffRaw(context.Background(), []string{"f.txt"}, staged)
	must(t, err)
	if trunc {
		t.Fatal("truncated")
	}
	d, err := ParseDiff(string(raw))
	must(t, err)
	return d
}

// stageWhole stages every hunk of the work tree diff one by one.
func stageWhole(t *testing.T, c *Client) {
	t.Helper()
	d := parseRaw(t, c, false)
	p, err := d.PatchRange(0, len(d.Lines)-1, false)
	must(t, err)
	must(t, c.ApplyPatch(context.Background(), p, PatchStage))
}

func TestStageHunkKeepsCRLFAndBytes(t *testing.T) {
	cases := []struct{ name, base, work string }{
		{"crlf add", "a\r\nb\r\nc\r\n", "a\r\nb\r\nc\r\nd\r\n"},
		{"crlf change", "a\r\nb\r\nc\r\n", "a\r\nB\r\nc\r\n"},
		{"crlf empty base", "", "x\r\ny\r\n"},
		{"mixed endings", "a\r\nb\nc\r\n", "a\r\nb\nC\r\nd\n"},
		{"crlf no final newline", "a\r\nb", "a\r\nB\r\nc"},
		{"utf8", "caf\u00e9\nb\n", "caf\u00e9\nB\n\u00e9\n"},
		{"latin1 context", "caf\xe9\nb\n", "caf\xe9\nB\n"},
		{"latin1 new", "", "caf\xe9\n.byte $a0\n"},
		{"control bytes", "a\x01\nb\n", "a\x01\nB\x7f\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := rawRepo(t, tc.base, tc.work)
			stageWhole(t, c)
			if got := indexBytes(t, c, "f.txt"); got != tc.work {
				t.Fatalf("index %q, want %q", got, tc.work)
			}
		})
	}
}

func TestDiffRawDiffersFromShownText(t *testing.T) {
	c := rawRepo(t, "", "x\r\ncaf\xe9\n")
	raw, _, err := c.DiffRaw(context.Background(), []string{"f.txt"}, false)
	must(t, err)
	shown, _, err := c.Diff(context.Background(), []string{"f.txt"}, false)
	must(t, err)
	if !strings.Contains(string(raw), "+x\r\n+caf\xe9\n") || strings.Contains(shown, "\r") || !strings.Contains(shown, "caf?") {
		t.Fatalf("raw %q shown %q", raw, shown)
	}
	if strings.Count(shown, "\n") != strings.Count(string(raw), "\n") {
		t.Fatal("the shown text must keep the line structure of the raw diff")
	}
}

// selectLines returns the indexes of the lines of d that are exactly one of texts.
func selectLines(d *FileDiff, texts ...string) map[int]bool {
	sel := map[int]bool{}
	for i, l := range d.Lines {
		for _, x := range texts {
			if l == x {
				sel[i] = true
			}
		}
	}
	return sel
}

func TestLineStagingNextToNoNewlineMarker(t *testing.T) {
	ctx := context.Background()
	t.Run("new side marker, add after the last line", func(t *testing.T) {
		c := rawRepo(t, "a\nb", "a\nB\nc")
		d := parseRaw(t, c, false)
		p, err := d.Patch(0, selectLines(d, "+B", "+c"), false)
		must(t, err)
		must(t, c.ApplyPatch(ctx, p, PatchStage))
		if got := indexBytes(t, c, "f.txt"); got != "a\nb\nB\nc" {
			t.Fatalf("index %q", got)
		}
		stageWhole(t, c)
		if got := indexBytes(t, c, "f.txt"); got != "a\nB\nc" {
			t.Fatalf("index %q", got)
		}
	})
	t.Run("only the first added line", func(t *testing.T) {
		c := rawRepo(t, "a\nb", "a\nB\nc")
		d := parseRaw(t, c, false)
		p, err := d.Patch(0, selectLines(d, "+B"), false)
		must(t, err)
		must(t, c.ApplyPatch(ctx, p, PatchStage))
		if got := indexBytes(t, c, "f.txt"); got != "a\nb\nB\n" {
			t.Fatalf("index %q", got)
		}
		stageWhole(t, c)
		if got := indexBytes(t, c, "f.txt"); got != "a\nB\nc" {
			t.Fatalf("index %q", got)
		}
	})
	t.Run("old side marker, newline added", func(t *testing.T) {
		c := rawRepo(t, "a\nb", "a\nb\n")
		d := parseRaw(t, c, false)
		p, err := d.Patch(0, selectLines(d, "-b"), false)
		must(t, err)
		must(t, c.ApplyPatch(ctx, p, PatchStage))
		if got := indexBytes(t, c, "f.txt"); got != "a\n" {
			t.Fatalf("index %q", got)
		}
	})
	t.Run("unstage next to a marker", func(t *testing.T) {
		c := rawRepo(t, "a\nb", "a\nB\nc")
		stageWhole(t, c)
		d := parseRaw(t, c, true)
		p, err := d.Patch(0, selectLines(d, "-b"), true)
		must(t, err)
		must(t, c.ApplyPatch(ctx, p, PatchUnstage))
		if got := indexBytes(t, c, "f.txt"); got != "a\nb\nB\nc" {
			t.Fatalf("index %q", got)
		}
		d = parseRaw(t, c, true)
		p, err = d.PatchRange(0, len(d.Lines)-1, true)
		must(t, err)
		must(t, c.ApplyPatch(ctx, p, PatchUnstage))
		if got := indexBytes(t, c, "f.txt"); got != "a\nb" {
			t.Fatalf("index %q", got)
		}
	})
}

func TestHunkAtAndPatchRangeAreFastOnBigDiff(t *testing.T) {
	var b strings.Builder
	b.WriteString("diff --git a/f b/f\n--- a/f\n+++ b/f\n")
	const n = 75000
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "@@ -%d +%d @@\n-x\n+y\n", 2*i+1, 2*i+1)
	}
	d, err := ParseDiff(b.String())
	must(t, err)
	start := time.Now()
	for i := range d.Lines {
		if h := d.HunkAt(i); i >= d.Hunks[0] && h != (i-d.Hunks[0])/3 {
			t.Fatalf("line %d: hunk %d", i, h)
		}
	}
	p, err := d.PatchRange(0, len(d.Lines)-1, false)
	must(t, err)
	if strings.Count(p, "@@ -") != n {
		t.Fatal("not all hunks are in the patch")
	}
	if el := time.Since(start); el > 5*time.Second {
		t.Fatalf("took %v", el)
	}
}

// TestRandomLineStagingConverges stages random subsets of the changed lines
// of random files (CRLF, LF, non-ASCII, with or without a final newline) in
// several rounds, then the rest: the index must equal the work tree, byte for
// byte. The same for unstaging down to HEAD.
func TestRandomLineStagingConverges(t *testing.T) {
	rounds := 40
	if testing.Short() {
		rounds = 8
	}
	pool := []string{"a", "b", "c", "caf\xe9", "\u00e9\u00e8", "", " x y", "\t.byte $a0", "lda #0"}
	genFile := func(r *rand.Rand, lines []string) string {
		eol := []string{"\n", "\r\n"}[r.Intn(2)]
		var b strings.Builder
		for i, l := range lines {
			b.WriteString(l)
			e := eol
			if r.Intn(8) == 0 {
				e = []string{"\n", "\r\n"}[r.Intn(2)]
			}
			if i == len(lines)-1 && r.Intn(3) == 0 {
				e = ""
			}
			b.WriteString(e)
		}
		return b.String()
	}
	pickSubset := func(r *rand.Rand, d *FileDiff) func(int) bool {
		m := map[int]bool{}
		for i, l := range d.Lines {
			if i > d.HeaderEnd && l != "" && (l[0] == '+' || l[0] == '-') {
				m[i] = r.Intn(2) == 0
			}
		}
		return func(i int) bool { return m[i] }
	}
	for seed := 0; seed < rounds; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		mk := func() []string {
			n := r.Intn(7)
			out := make([]string, n)
			for i := range out {
				out[i] = pool[r.Intn(len(pool))]
			}
			return out
		}
		base := mk()
		work := append([]string(nil), base...)
		for k := 0; k < 1+r.Intn(4); k++ {
			switch op := r.Intn(3); {
			case op == 0 && len(work) > 0:
				work[r.Intn(len(work))] = pool[r.Intn(len(pool))]
			case op == 1 && len(work) > 0:
				i := r.Intn(len(work))
				work = append(work[:i], work[i+1:]...)
			default:
				i := r.Intn(len(work) + 1)
				work = append(work[:i], append([]string{pool[r.Intn(len(pool))]}, work[i:]...)...)
			}
		}
		baseText, workText := genFile(r, base), genFile(r, work)
		if baseText == workText {
			continue
		}
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			ctx := context.Background()
			c := rawRepo(t, baseText, workText)
			desc := fmt.Sprintf("base %q work %q", baseText, workText)
			for round := 0; round < 3; round++ {
				raw, _, err := c.DiffRaw(ctx, []string{"f.txt"}, false)
				must(t, err)
				if len(raw) == 0 {
					break
				}
				d, err := ParseDiff(string(raw))
				must(t, err)
				p, err := d.build(0, len(d.Hunks)-1, pickSubset(r, d), false)
				if err != nil {
					continue
				}
				if err := c.ApplyPatch(ctx, p, PatchStage); err != nil {
					t.Fatalf("%s\nstage round %d: %v\n%q", desc, round, err, p)
				}
			}
			if raw, _, _ := c.DiffRaw(ctx, []string{"f.txt"}, false); len(raw) > 0 {
				stageWhole(t, c)
			}
			if got := indexBytes(t, c, "f.txt"); got != workText {
				t.Fatalf("%s\nindex %q", desc, got)
			}
			// Unstage random parts, then the rest: back to HEAD.
			for round := 0; round < 3; round++ {
				raw, _, err := c.DiffRaw(ctx, []string{"f.txt"}, true)
				must(t, err)
				if len(raw) == 0 {
					break
				}
				d, err := ParseDiff(string(raw))
				must(t, err)
				p, err := d.build(0, len(d.Hunks)-1, pickSubset(r, d), true)
				if err != nil {
					continue
				}
				if err := c.ApplyPatch(ctx, p, PatchUnstage); err != nil {
					t.Fatalf("%s\nunstage round %d: %v\n%q", desc, round, err, p)
				}
			}
			if raw, _, _ := c.DiffRaw(ctx, []string{"f.txt"}, true); len(raw) > 0 {
				d := parseRaw(t, c, true)
				p, err := d.PatchRange(0, len(d.Lines)-1, true)
				must(t, err)
				must(t, c.ApplyPatch(ctx, p, PatchUnstage))
			}
			if got := indexBytes(t, c, "f.txt"); got != baseText {
				t.Fatalf("%s\nafter unstage index %q", desc, got)
			}
			if b, _ := os.ReadFile(filepath.Join(c.Root, "f.txt")); string(b) != workText {
				t.Fatal("the work tree changed")
			}
		})
	}
}
