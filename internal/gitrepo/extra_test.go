package gitrepo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestParseTagsAndStashes(t *testing.T) {
	tags := ParseTags([]byte("v2\x1ftag\x1fabc1234\x1fRelease two\nv1\x1fcommit\x1fdef5678\x1fFirst\n-bad\x1fcommit\x1fa\x1fb\njunk\n"))
	if len(tags) != 2 || !tags[0].Annotated || tags[0].Name != "v2" || tags[1].Annotated || tags[1].Subject != "First" {
		t.Fatalf("tags %+v", tags)
	}
	h0, h1 := strings.Repeat("a", 40), strings.Repeat("b", 40)
	st := ParseStashes([]byte("stash@{0}\x1f" + h0 + "\x1fOn main: wip\nstash@{1}\x1f" + h1 + "\x1fWIP on main: abc first\nstash@{x}\x1f" + h0 + "\x1fbad\nstash@{-1}\x1f" + h0 + "\x1fbad\nstash@{2}\x1fno hash\nstash@{3}\x1fzz\x1fbad hash\nnope\n"))
	if len(st) != 2 || st[0].Index != 0 || st[1].Index != 1 || st[0].Message != "On main: wip" || st[0].Hash != h0 || st[1].Hash != h1 {
		t.Fatalf("stashes %+v", st)
	}
}

const sampleDiff = `diff --git a/f.asm b/f.asm
index 111..222 100644
--- a/f.asm
+++ b/f.asm
@@ -1,4 +1,5 @@
 a
-b
+B
+B2
 c
 d
@@ -10,3 +11,3 @@
 j
-k
+K
 l
\ No newline at end of file
`

func TestParseDiffAndPatch(t *testing.T) {
	d, err := ParseDiff(sampleDiff)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Hunks) != 2 || d.HeaderEnd != 4 || d.HunkAt(0) != -1 || d.HunkAt(5) != 0 || d.HunkAt(11) != 1 {
		t.Fatalf("diff %+v", d)
	}
	whole, err := d.Patch(1, nil, false)
	if err != nil || !strings.Contains(whole, "@@ -10,3 +10,3 @@") && !strings.Contains(whole, "@@ -10,3 +11,3 @@") || !strings.Contains(whole, "-k\n+K\n l\n\\ No newline") {
		t.Fatalf("hunk 1:\n%s\n%v", whole, err)
	}
	// Only the line "+B" of hunk 0: "-b" becomes context, "+B2" is dropped.
	part, err := d.Patch(0, map[int]bool{7: true}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(part, "@@ -1,4 +1,5 @@\n a\n b\n+B\n c\n d\n") && !strings.Contains(part, " a\n b\n+B\n c\n d\n") {
		t.Fatalf("partial:\n%s", part)
	}
	if !strings.Contains(part, "@@ -1,4 +1,5 @@") {
		t.Fatalf("counts:\n%s", part)
	}
	// Reversed: an unselected "+" stays as context, an unselected "-" goes.
	rev, err := d.Patch(0, map[int]bool{6: true}, true) // only "-b"
	if err != nil || !strings.Contains(rev, "-b\n B\n B2\n") {
		t.Fatalf("reverse:\n%s\n%v", rev, err)
	}
	if _, err := d.Patch(0, map[int]bool{5: true}, false); err == nil { // a context line only
		t.Fatal("a patch without a change")
	}
	for _, bad := range []string{"", "diff --git a/x b/x\nBinary files a/x and b/x differ\n", "diff --git a/x b/x\n--- a/x\n+++ b/x\n",
		sampleDiff + "diff --git a/g b/g\n--- a/g\n+++ b/g\n@@ -1 +1 @@\n-a\n+b\n", "@@ -1 +1 @@\n-a\n+b\n"} {
		if _, err := ParseDiff(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func FuzzParseDiffPatch(f *testing.F) {
	f.Add(sampleDiff)
	f.Fuzz(func(t *testing.T, s string) {
		d, err := ParseDiff(s)
		if err != nil {
			return
		}
		for h := range d.Hunks {
			for _, rev := range []bool{false, true} {
				if p, err := d.Patch(h, nil, rev); err == nil && !strings.Contains(p, "@@ -") {
					t.Fatalf("patch without a hunk header: %q", p)
				}
			}
		}
	})
}

func TestMergeTagsStashAndHunks(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)

	// Merge: a fast-forward and a conflict.
	must(t, c.CreateBranch(ctx, "side"))
	write(t, c.Root, "side.asm", "s\n")
	must(t, c.StageAll(ctx))
	must(t, c.Commit(ctx, "side work", false))
	must(t, c.SwitchBranch(ctx, "main", false))
	must(t, c.Merge(ctx, StartBranch, "side"))
	if _, err := os.Stat(filepath.Join(c.Root, "side.asm")); err != nil {
		t.Fatal("the merge did not bring the file")
	}
	if err := c.Merge(ctx, StartBranch, "-x"); !IsKind(err, KindUsage) {
		t.Fatalf("option-like merge: %v", err)
	}
	must(t, c.CreateBranch(ctx, "c1"))
	write(t, c.Root, "main.asm", "one\n")
	must(t, c.StageAll(ctx))
	must(t, c.Commit(ctx, "c1", false))
	must(t, c.SwitchBranch(ctx, "main", false))
	write(t, c.Root, "main.asm", "two\n")
	must(t, c.StageAll(ctx))
	must(t, c.Commit(ctx, "main two", false))
	if err := c.Merge(ctx, StartBranch, "c1"); err == nil {
		t.Fatal("no conflict")
	}
	if st, _ := c.Status(ctx); st.Operation != "merge" || len(st.Conflicted) != 1 {
		t.Fatalf("status %+v", st)
	}
	must(t, c.Abort(ctx, "merge"))

	// Tags.
	must(t, c.CreateTag(ctx, "v1", ""))
	must(t, c.CreateTag(ctx, "v2", "Release two\n\nnotes"))
	if err := c.CreateTag(ctx, "-d", ""); !IsKind(err, KindUsage) {
		t.Fatalf("option-like tag: %v", err)
	}
	tags, err := c.Tags(ctx)
	must(t, err)
	if len(tags) != 2 {
		t.Fatalf("tags %+v", tags)
	}
	byName := map[string]Tag{}
	for _, tg := range tags {
		byName[tg.Name] = tg
	}
	if byName["v1"].Annotated || !byName["v2"].Annotated || byName["v2"].Subject != "Release two" {
		t.Fatalf("tags %+v", byName)
	}
	bare := bareRemote(t, prog)
	if _, err := c.Run(ctx, RunOpts{}, "remote", "add", "origin", bare); err != nil {
		t.Fatal(err)
	}
	must(t, c.PushTags(ctx))
	out, _ := (Runner{Prog: prog, Dir: strings.TrimPrefix(bare, "file://")}).Run(ctx, RunOpts{}, "tag", "--list")
	if !strings.Contains(string(out.Stdout), "v2") {
		t.Fatalf("remote tags %q", out.Stdout)
	}
	must(t, c.DeleteTag(ctx, "v1"))
	if tags, _ = c.Tags(ctx); len(tags) != 1 {
		t.Fatalf("after delete %+v", tags)
	}

	// Stash.
	write(t, c.Root, "main.asm", "stashed\n")
	write(t, c.Root, "untracked.asm", "u\n")
	must(t, c.StashPush(ctx, "my work", true))
	if st, _ := c.Status(ctx); !st.Clean() {
		t.Fatalf("not clean after stash: %+v", st)
	}
	list, err := c.Stashes(ctx)
	must(t, err)
	if len(list) != 1 || !strings.Contains(list[0].Message, "my work") {
		t.Fatalf("stashes %+v", list)
	}
	must(t, c.StashApply(ctx, 0))
	if b, _ := os.ReadFile(filepath.Join(c.Root, "main.asm")); string(b) != "stashed\n" {
		t.Fatalf("apply left %q", b)
	}
	if list, _ = c.Stashes(ctx); len(list) != 1 {
		t.Fatal("apply dropped the entry")
	}
	must(t, c.Discard(ctx, []string{"main.asm"}))
	must(t, c.DiscardUntracked(ctx, []string{"untracked.asm"}))
	must(t, c.StashPop(ctx, 0))
	if list, _ = c.Stashes(ctx); len(list) != 0 {
		t.Fatal("pop kept the entry")
	}
	must(t, c.StashPush(ctx, "", false))
	must(t, c.StashDrop(ctx, 0))
	if list, _ = c.Stashes(ctx); len(list) != 0 {
		t.Fatal("drop kept the entry")
	}
	if err := c.StashPop(ctx, -1); !IsKind(err, KindUsage) {
		t.Fatalf("bad index: %v", err)
	}
	must(t, c.DiscardUntracked(ctx, []string{"untracked.asm"}))
	must(t, c.Discard(ctx, []string{"main.asm"}))

	// Hunks and lines.
	var lines []string
	for i := 1; i <= 30; i++ {
		lines = append(lines, "line"+string(rune('a'+i%26)))
	}
	write(t, c.Root, "big.asm", strings.Join(lines, "\n")+"\n")
	must(t, c.StageAll(ctx))
	must(t, c.Commit(ctx, "big", false))
	lines[1], lines[2] = "CHANGED1", "CHANGED2"
	lines[25] = "CHANGED26"
	write(t, c.Root, "big.asm", strings.Join(lines, "\n")+"\n")
	text, _, err := c.Diff(ctx, []string{"big.asm"}, false)
	must(t, err)
	d, err := ParseDiff(text)
	must(t, err)
	if len(d.Hunks) != 2 {
		t.Fatalf("%d hunks:\n%s", len(d.Hunks), text)
	}
	// Stage the second hunk only.
	p, err := d.Patch(1, nil, false)
	must(t, err)
	must(t, c.ApplyPatch(ctx, p, PatchStage))
	st, _ := c.Status(ctx)
	if len(st.Staged) != 1 || len(st.Unstaged) != 1 {
		t.Fatalf("after staging a hunk: %+v", st)
	}
	staged, _, _ := c.Diff(ctx, []string{"big.asm"}, true)
	if !strings.Contains(staged, "+CHANGED26") || strings.Contains(staged, "CHANGED1") {
		t.Fatalf("staged diff:\n%s", staged)
	}
	// Unstage it again with the staged diff.
	sd, err := ParseDiff(staged)
	must(t, err)
	p, err = sd.Patch(0, nil, true)
	must(t, err)
	must(t, c.ApplyPatch(ctx, p, PatchUnstage))
	if st, _ = c.Status(ctx); len(st.Staged) != 0 {
		t.Fatalf("after unstaging: %+v", st)
	}
	// Stage one line of the first hunk: the "+CHANGED1" line only.
	text, _, _ = c.Diff(ctx, []string{"big.asm"}, false)
	d, _ = ParseDiff(text)
	sel := map[int]bool{}
	for i, l := range d.Lines {
		if l == "+CHANGED1" {
			sel[i] = true
		}
	}
	p, err = d.Patch(d.HunkAt(firstKey(sel)), sel, false)
	must(t, err)
	must(t, c.ApplyPatch(ctx, p, PatchStage))
	staged, _, _ = c.Diff(ctx, []string{"big.asm"}, true)
	if !strings.Contains(staged, "+CHANGED1\n") || strings.Contains(staged, "CHANGED2") {
		t.Fatalf("one-line stage:\n%s", staged)
	}
	// Discard the second hunk in the work tree.
	text, _, _ = c.Diff(ctx, []string{"big.asm"}, false)
	d, _ = ParseDiff(text)
	last := len(d.Hunks) - 1
	p, err = d.Patch(last, nil, true)
	must(t, err)
	must(t, c.ApplyPatch(ctx, p, PatchDiscard))
	b, _ := os.ReadFile(filepath.Join(c.Root, "big.asm"))
	if strings.Contains(string(b), "CHANGED26") || !strings.Contains(string(b), "CHANGED2") {
		t.Fatalf("after discarding a hunk:\n%s", b)
	}
	if err := c.ApplyPatch(ctx, "", PatchStage); !IsKind(err, KindUsage) {
		t.Fatalf("empty patch: %v", err)
	}
}

func firstKey(m map[int]bool) int {
	for k := range m {
		return k
	}
	return -1
}

func TestShowStashIncludesUntracked(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	write(t, c.Root, "ut.asm", "brk\n")
	must(t, c.StashPush(ctx, "away", true))
	text, _, err := c.ShowStash(ctx, 0)
	must(t, err)
	if !strings.Contains(text, "ut.asm") || !strings.Contains(text, "+brk") {
		t.Fatalf("patch misses the untracked file: %q", text)
	}
	old, _, err := c.showStashLegacy(ctx, 0, "stash@{0}")
	must(t, err)
	if !strings.Contains(old, "+brk") {
		t.Fatalf("legacy patch misses the untracked file: %q", old)
	}
	names, n, err := c.StashUntracked(ctx, 0)
	must(t, err)
	if n != 1 || len(names) != 1 || names[0] != "ut.asm" {
		t.Fatalf("untracked %v %d", names, n)
	}
	// A stash without untracked files has none.
	write(t, c.Root, "main.asm", "lda #1\n")
	must(t, c.StashPush(ctx, "tracked", false))
	if names, n, err = c.StashUntracked(ctx, 0); err != nil || n != 0 || len(names) != 0 {
		t.Fatalf("tracked stash: %v %d %v", names, n, err)
	}
}

func TestStashRefusalFiles(t *testing.T) {
	msg := "error: Your local changes to the following files would be overwritten by merge:\n\tmain.asm\n\tsrc/a b.asm\nPlease commit your changes or stash them before you merge.\nut.asm already exists, no checkout\nut.asm already exists, no checkout"
	got := StashRefusalFiles(msg, 10)
	if len(got) != 3 || got[0] != "main.asm" || got[1] != "src/a b.asm" || got[2] != "ut.asm" {
		t.Fatalf("files %v", got)
	}
	if got := StashRefusalFiles(msg, 2); len(got) != 2 {
		t.Fatalf("not bounded: %v", got)
	}
	if got := StashRefusalFiles("\t"+strings.Repeat("x", 400), 5); len(got) != 0 {
		t.Fatalf("long name taken: %v", got)
	}
}

func TestStashClashes(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	write(t, c.Root, "ut.asm", "brk\n")
	write(t, c.Root, "sub/ut2.asm", "brk\n")
	write(t, c.Root, "ut3.asm", "brk\n")
	must(t, c.StashPush(ctx, "away", true))
	if got, _, err := c.StashClashes(ctx, 0, 8); err != nil || len(got) != 0 {
		t.Fatalf("clean tree: %v %v", got, err)
	}
	write(t, c.Root, "ut.asm", "mine\n")
	write(t, c.Root, "sub/ut2.asm", "mine\n")
	got, _, err := c.StashClashes(ctx, 0, 8)
	must(t, err)
	if len(got) != 2 || got[0] != "sub/ut2.asm" && got[1] != "sub/ut2.asm" {
		t.Fatalf("clashes %v", got)
	}
	if got, _, _ = c.StashClashes(ctx, 0, 1); len(got) != 1 {
		t.Fatalf("limit: %v", got)
	}
}

// A file where the stash needs a folder is a clash, and git's own refusal for
// it ("cannot create directory") is read as a file in the way.
func TestStashClashesFileWhereFolderIsNeeded(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	write(t, c.Root, "a/b/c.txt", "x\n")
	must(t, c.StashPush(ctx, "away", true))
	write(t, c.Root, "a", "a file\n")
	got, partial, err := c.StashClashes(ctx, 0, 8)
	must(t, err)
	if partial || len(got) != 1 || got[0] != "a" {
		t.Fatalf("clashes %v partial %v", got, partial)
	}
	err = c.StashApply(ctx, 0)
	if err == nil {
		t.Fatal("git applied over a file")
	}
	var ge *Error
	if !errors.As(err, &ge) {
		t.Fatalf("error %v", err)
	}
	if files := StashRefusalFiles(ge.Msg, 8); len(files) != 1 || files[0] != "a" {
		t.Fatalf("refusal files %v from %q", files, ge.Msg)
	}
}

// A long list of names is checked in part only, and says so.
func TestStashClashesPartial(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	long := strings.Repeat("n", 100)
	for i := 0; i < 2800; i++ {
		write(t, c.Root, "d/"+long+strconv.Itoa(i), "x")
	}
	must(t, c.StashPush(ctx, "away", true))
	_, partial, err := c.StashClashes(ctx, 0, 8)
	must(t, err)
	if !partial {
		t.Fatal("a stash with names past the read limit is not marked partial")
	}
}

// A stash that merges with conflicts is neither a refusal nor a success.
func TestStashApplyPopConflictIsMarked(t *testing.T) {
	for _, op := range []string{"apply", "pop"} {
		t.Run(op, func(t *testing.T) {
			prog := gitEnv(t)
			ctx := context.Background()
			c := newRepo(t, prog)
			write(t, c.Root, "main.asm", "stashed\n")
			must(t, c.StashPush(ctx, "away", true))
			write(t, c.Root, "main.asm", "other\n")
			_, err := c.Run(ctx, RunOpts{}, "commit", "-qam", "other")
			must(t, err)
			if op == "apply" {
				err = c.StashApply(ctx, 0)
			} else {
				err = c.StashPop(ctx, 0)
			}
			var ge *Error
			if !errors.As(err, &ge) || ge.Reason != StashConflictReason {
				t.Fatalf("error %#v", err)
			}
			if got, _ := c.Stashes(ctx); len(got) != 1 {
				t.Fatalf("stash dropped: %v", got)
			}
			if st, _ := c.Status(ctx); len(st.Conflicted) != 1 || st.Conflicted[0].Path != "main.asm" {
				t.Fatalf("status %+v", st)
			}
		})
	}
}

// R64B-P2: StashVerify tells whether stash@{i} still is the entry listed.
func TestStashVerify(t *testing.T) {
	prog := gitEnv(t)
	ctx := context.Background()
	c := newRepo(t, prog)
	write(t, c.Root, "main.asm", "one\n")
	must(t, c.StashPush(ctx, "first", false))
	list, err := c.Stashes(ctx)
	must(t, err)
	if len(list) != 1 || ValidHash(list[0].Hash) != nil {
		t.Fatalf("stashes %+v", list)
	}
	first := list[0]
	must(t, c.StashVerify(ctx, first))
	// A new entry moves the first one to stash@{1}.
	write(t, c.Root, "main.asm", "two\n")
	must(t, c.StashPush(ctx, "second", false))
	if err := c.StashVerify(ctx, first); !IsKind(err, KindUsage) {
		t.Fatalf("a moved entry passed: %v", err)
	}
	var ge *Error
	if err := c.StashVerify(ctx, first); !errors.As(err, &ge) || ge.Reason != StashChangedReason {
		t.Fatalf("reason: %v", err)
	}
	first.Index = 1
	must(t, c.StashVerify(ctx, first))
	// An entry that is gone, and one without a hash.
	if err := c.StashVerify(ctx, Stash{Index: 5, Hash: first.Hash}); !IsKind(err, KindUsage) {
		t.Fatalf("a missing entry passed: %v", err)
	}
	if err := c.StashVerify(ctx, Stash{Index: 0}); !IsKind(err, KindUsage) {
		t.Fatalf("no hash passed: %v", err)
	}
}
