package gitrepo

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// newDelRepo makes a repository with one commit (keep.txt) and returns it.
func newDelRepo(t *testing.T) *Client {
	t.Helper()
	prog := gitEnv(t)
	ctx := context.Background()
	dir := realDir(t)
	must(t, Init(ctx, prog, dir))
	c, err := Open(ctx, prog, dir)
	must(t, err)
	write(t, dir, "keep.txt", "k\n")
	must(t, c.StageAll(ctx))
	must(t, c.Commit(ctx, "base", false))
	return c
}

func gitRun(t *testing.T, c *Client, args ...string) {
	t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", c.Root}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func inIndex(c *Client, path string) bool {
	return exec.Command("git", "-C", c.Root, "cat-file", "-e", ":"+path).Run() == nil
}

func rawDiff(t *testing.T, c *Client, staged bool) *FileDiff {
	t.Helper()
	raw, _, err := c.DiffRaw(context.Background(), []string{"n.txt"}, staged)
	must(t, err)
	d, err := ParseDiff(string(raw))
	must(t, err)
	return d
}

// pickLines picks the changed lines whose position among the changed lines
// is in want.
func pickLines(d *FileDiff, want ...int) func(int) bool {
	m := map[int]bool{}
	k := 0
	for i, l := range d.Lines {
		if i > d.HeaderEnd && l != "" && (l[0] == '+' || l[0] == '-') {
			for _, w := range want {
				if w == k {
					m[i] = true
				}
			}
			k++
		}
	}
	return func(i int) bool { return m[i] }
}

var newDelContents = map[string]string{
	"lf":      "a\nb\nc\nd\n",
	"crlf":    "a\r\nb\r\nc\r\nd\r\n",
	"noeol":   "a\nb\nc\nd",
	"crlfnol": "a\r\nb\r\nc\r\nd",
}

func TestPartialUnstageOfStagedNewFile(t *testing.T) {
	ctx := context.Background()
	for name, text := range newDelContents {
		t.Run(name, func(t *testing.T) {
			c := newDelRepo(t)
			write(t, c.Root, "n.txt", text)
			gitRun(t, c, "add", "n.txt")
			d := rawDiff(t, c, true)
			p, err := d.build(0, 0, pickLines(d, 1, 2), true)
			must(t, err)
			must(t, c.ApplyPatch(ctx, p, PatchUnstage))
			lines := strings.SplitAfter(text, "\n")
			want := lines[0] + lines[3] // "d" keeps a missing final newline
			if got := indexBytes(t, c, "n.txt"); got != want {
				t.Fatalf("index %q, want %q", got, want)
			}
			if b, _ := os.ReadFile(filepath.Join(c.Root, "n.txt")); string(b) != text {
				t.Fatal("work tree changed")
			}
			// The rest: the whole remaining file leaves the index.
			d = rawDiff(t, c, true)
			p, err = d.PatchRange(0, len(d.Lines)-1, true)
			must(t, err)
			must(t, c.ApplyPatch(ctx, p, PatchUnstage))
			if inIndex(c, "n.txt") {
				t.Fatal("file still in the index")
			}
		})
	}
}

func TestPartialStageAndDiscardOfIntentToAddFile(t *testing.T) {
	ctx := context.Background()
	for name, text := range newDelContents {
		t.Run(name, func(t *testing.T) {
			c := newDelRepo(t)
			write(t, c.Root, "n.txt", text)
			gitRun(t, c, "add", "-N", "n.txt")
			d := rawDiff(t, c, false)
			p, err := d.build(0, 0, pickLines(d, 0, 3), false)
			must(t, err)
			must(t, c.ApplyPatch(ctx, p, PatchStage))
			lines := strings.SplitAfter(text, "\n")
			// "d" is the last line: it carries the missing newline.
			if got, want := indexBytes(t, c, "n.txt"), lines[0]+lines[3]; got != want {
				t.Fatalf("index %q, want %q", got, want)
			}
			// Discard what is still unstaged but one line.
			d = rawDiff(t, c, false)
			p, err = d.build(0, 0, pickLines(d, 0), true)
			must(t, err)
			must(t, c.ApplyPatch(ctx, p, PatchDiscard))
			b, _ := os.ReadFile(filepath.Join(c.Root, "n.txt"))
			if string(b) != lines[0]+lines[2]+lines[3] {
				t.Fatalf("work tree %q", b)
			}
			// Stage the rest as a whole.
			d = rawDiff(t, c, false)
			p, err = d.PatchRange(0, len(d.Lines)-1, false)
			must(t, err)
			must(t, c.ApplyPatch(ctx, p, PatchStage))
			if got := indexBytes(t, c, "n.txt"); got != string(b) {
				t.Fatalf("index %q, want %q", got, b)
			}
		})
	}
}

func TestPartialStageOfDeletedFile(t *testing.T) {
	ctx := context.Background()
	for name, text := range newDelContents {
		t.Run(name, func(t *testing.T) {
			c := newDelRepo(t)
			write(t, c.Root, "n.txt", text)
			gitRun(t, c, "add", "n.txt")
			must(t, c.Commit(ctx, "add n", false))
			must(t, os.Remove(filepath.Join(c.Root, "n.txt")))
			// Restoring only a part of a deleted file is refused, clearly.
			d := rawDiff(t, c, false)
			if _, err := d.build(0, 0, pickLines(d, 0), true); !errors.Is(err, ErrWholeFileOnly) {
				t.Fatalf("discard: %v", err)
			}
			gitRun(t, c, "rm", "-q", "--cached", "n.txt")
			d = rawDiff(t, c, true)
			if _, err := d.build(0, 0, pickLines(d, 0), true); !errors.Is(err, ErrWholeFileOnly) {
				t.Fatalf("unstage: %v", err)
			}
			// Whole file unstaged: back as it was.
			p, err := d.PatchRange(0, len(d.Lines)-1, true)
			must(t, err)
			must(t, c.ApplyPatch(ctx, p, PatchUnstage))
			if got := indexBytes(t, c, "n.txt"); got != text {
				t.Fatalf("index %q", got)
			}
			// A part of the deletion staged: the file keeps the other lines.
			d = rawDiff(t, c, false)
			p, err = d.build(0, 0, pickLines(d, 1, 2), false)
			must(t, err)
			must(t, c.ApplyPatch(ctx, p, PatchStage))
			lines := strings.SplitAfter(text, "\n")
			if got, want := indexBytes(t, c, "n.txt"), lines[0]+lines[3]; got != want {
				t.Fatalf("index %q, want %q", got, want)
			}
		})
	}
}

func TestWholeDeletedFileDiscardAndNewFileStageStillWork(t *testing.T) {
	ctx := context.Background()
	c := newDelRepo(t)
	write(t, c.Root, "n.txt", "a\nb\n")
	gitRun(t, c, "add", "n.txt")
	must(t, c.Commit(ctx, "add n", false))
	must(t, os.Remove(filepath.Join(c.Root, "n.txt")))
	d := rawDiff(t, c, false)
	p, err := d.Patch(0, nil, true)
	must(t, err)
	must(t, c.ApplyPatch(ctx, p, PatchDiscard))
	if b, _ := os.ReadFile(filepath.Join(c.Root, "n.txt")); string(b) != "a\nb\n" {
		t.Fatalf("restored %q", b)
	}
	write(t, c.Root, "m.txt", "x\ny\n")
	gitRun(t, c, "add", "-N", "m.txt")
	raw, _, err := c.DiffRaw(ctx, []string{"m.txt"}, false)
	must(t, err)
	d, err = ParseDiff(string(raw))
	must(t, err)
	p, err = d.Patch(0, nil, false)
	must(t, err)
	must(t, c.ApplyPatch(ctx, p, PatchStage))
	if got := indexBytes(t, c, "m.txt"); got != "x\ny\n" {
		t.Fatalf("index %q", got)
	}
}

// TestRandomNewAndDeletedFileStaging stages and unstages random subsets of
// the lines of new (intent-to-add and staged) and deleted files.
func TestRandomNewAndDeletedFileStaging(t *testing.T) {
	rounds := 30
	if testing.Short() {
		rounds = 6
	}
	pool := []string{"a", "b", "caf\xe9", "", " x y", "lda #0"}
	for seed := 0; seed < rounds; seed++ {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			r := rand.New(rand.NewSource(int64(seed)))
			ctx := context.Background()
			eol := []string{"\n", "\r\n"}[r.Intn(2)]
			var lines []string
			for i := 0; i < 2+r.Intn(6); i++ {
				lines = append(lines, pool[r.Intn(len(pool))])
			}
			text := strings.Join(lines, eol)
			if r.Intn(2) == 0 {
				text += eol
			}
			sel := func(d *FileDiff) func(int) bool {
				m := map[int]bool{}
				for i, l := range d.Lines {
					if i > d.HeaderEnd && l != "" && (l[0] == '+' || l[0] == '-') {
						m[i] = r.Intn(2) == 0
					}
				}
				return func(i int) bool { return m[i] }
			}
			// Partial stage of an intent-to-add file, then the rest.
			c := newDelRepo(t)
			write(t, c.Root, "n.txt", text)
			gitRun(t, c, "add", "-N", "n.txt")
			for round := 0; round < 3; round++ {
				raw, _, err := c.DiffRaw(ctx, []string{"n.txt"}, false)
				must(t, err)
				if len(raw) == 0 {
					break
				}
				d, err := ParseDiff(string(raw))
				must(t, err)
				pick := sel(d)
				p, err := d.build(0, len(d.Hunks)-1, pick, false)
				if err != nil {
					continue
				}
				if err := c.ApplyPatch(ctx, p, PatchStage); err != nil {
					t.Fatalf("stage %q: %v\n%q", text, err, p)
				}
			}
			if raw, _, _ := c.DiffRaw(ctx, []string{"n.txt"}, false); len(raw) > 0 {
				d, err := ParseDiff(string(raw))
				must(t, err)
				p, err := d.PatchRange(0, len(d.Lines)-1, false)
				must(t, err)
				must(t, c.ApplyPatch(ctx, p, PatchStage))
			}
			if got := indexBytes(t, c, "n.txt"); got != text {
				t.Fatalf("index %q, want %q", got, text)
			}
			// Partial unstage of the staged new file, then the rest.
			for round := 0; round < 3; round++ {
				raw, _, err := c.DiffRaw(ctx, []string{"n.txt"}, true)
				must(t, err)
				if len(raw) == 0 {
					break
				}
				d, err := ParseDiff(string(raw))
				must(t, err)
				pick := sel(d)
				p, err := d.build(0, len(d.Hunks)-1, pick, true)
				if err != nil {
					continue
				}
				if err := c.ApplyPatch(ctx, p, PatchUnstage); err != nil {
					t.Fatalf("unstage %q: %v\n%q", text, err, p)
				}
			}
			if raw, _, _ := c.DiffRaw(ctx, []string{"n.txt"}, true); len(raw) > 0 {
				d, err := ParseDiff(string(raw))
				must(t, err)
				p, err := d.PatchRange(0, len(d.Lines)-1, true)
				must(t, err)
				must(t, c.ApplyPatch(ctx, p, PatchUnstage))
			}
			if inIndex(c, "n.txt") {
				t.Fatalf("%q: still in the index", text)
			}

			// Deleted file: stage parts of the deletion, then the rest.
			c = newDelRepo(t)
			write(t, c.Root, "n.txt", text)
			gitRun(t, c, "add", "n.txt")
			must(t, c.Commit(ctx, "add n", false))
			must(t, os.Remove(filepath.Join(c.Root, "n.txt")))
			for round := 0; round < 3; round++ {
				raw, _, err := c.DiffRaw(ctx, []string{"n.txt"}, false)
				must(t, err)
				if len(raw) == 0 {
					break
				}
				d, err := ParseDiff(string(raw))
				must(t, err)
				pick := sel(d)
				p, err := d.build(0, len(d.Hunks)-1, pick, false)
				if err != nil {
					continue
				}
				if err := c.ApplyPatch(ctx, p, PatchStage); err != nil {
					t.Fatalf("stage deletion %q: %v\n%q", text, err, p)
				}
			}
			if raw, _, _ := c.DiffRaw(ctx, []string{"n.txt"}, false); len(raw) > 0 {
				d, err := ParseDiff(string(raw))
				must(t, err)
				p, err := d.PatchRange(0, len(d.Lines)-1, false)
				must(t, err)
				must(t, c.ApplyPatch(ctx, p, PatchStage))
			}
			if inIndex(c, "n.txt") {
				t.Fatalf("%q: deleted file still in the index", text)
			}
		})
	}
}
