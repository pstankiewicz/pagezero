package gitrepo

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"pagezero/internal/fsutil"
)

// PullMode says how a pull joins what it fetched.
type PullMode string

const (
	// PullFFOnly only moves the branch forward and refuses anything else.
	PullFFOnly PullMode = "ff-only"
	// PullRebase replays the local commits on top.
	PullRebase PullMode = "rebase"
	// PullMerge makes a merge commit when needed.
	PullMerge PullMode = "merge"
)

// ParsePullMode reads the setting git.pull; empty means PullFFOnly. ok is
// false for a value that is none of the three.
func ParsePullMode(s string) (PullMode, bool) {
	switch PullMode(strings.ToLower(strings.TrimSpace(s))) {
	case "", PullFFOnly:
		return PullFFOnly, true
	case PullRebase:
		return PullRebase, true
	case PullMerge:
		return PullMerge, true
	}
	return PullFFOnly, false
}

// maxArgBytes bounds the paths of one command line (Windows allows 32 KB).
const maxArgBytes = 16 << 10

// batches splits paths so each command line stays short, checking each path.
func batches(paths []string) ([][]string, error) {
	if len(paths) == 0 {
		return nil, usage("path", "no file is chosen")
	}
	var out [][]string
	var cur []string
	size := 0
	for _, p := range paths {
		if err := ValidPath(p); err != nil {
			return nil, err
		}
		if size+len(p)+1 > maxArgBytes && len(cur) > 0 {
			out = append(out, cur)
			cur, size = nil, 0
		}
		cur = append(cur, p)
		size += len(p) + 1
	}
	return append(out, cur), nil
}

// withPaths runs git with the leading args, "--" and the paths, batch by
// batch.
func (c *Client) withPaths(ctx context.Context, paths []string, head ...string) error {
	bs, err := batches(paths)
	if err != nil {
		return err
	}
	for _, b := range bs {
		args := append(append(append([]string{}, head...), "--"), b...)
		if _, err := c.Run(ctx, RunOpts{Literal: true}, args...); err != nil {
			return err
		}
	}
	return nil
}

// Stage adds the paths to the index (a deleted file is staged as deleted).
func (c *Client) Stage(ctx context.Context, paths []string) error {
	return c.withPaths(ctx, paths, "add")
}

// StageAll stages every change, new files included.
func (c *Client) StageAll(ctx context.Context) error {
	_, err := c.Run(ctx, RunOpts{}, "add", "-A")
	return err
}

// StageTracked stages the changes of the files git already tracks (edits and
// deletions); new files stay untracked.
func (c *Client) StageTracked(ctx context.Context) error {
	_, err := c.Run(ctx, RunOpts{}, "add", "-u")
	return err
}

// Unstage takes the paths out of the index; the files keep their content.
// initial says the repository has no commit yet.
func (c *Client) Unstage(ctx context.Context, paths []string, initial bool) error {
	if initial {
		return c.withPaths(ctx, paths, "rm", "--cached", "-r", "-q", "--ignore-unmatch")
	}
	return c.withPaths(ctx, paths, "reset", "-q")
}

// UnstageAll empties the index.
func (c *Client) UnstageAll(ctx context.Context, initial bool) error {
	if initial {
		_, err := c.Run(ctx, RunOpts{}, "read-tree", "--empty")
		return err
	}
	_, err := c.Run(ctx, RunOpts{}, "reset", "-q")
	return err
}

// Discard throws away the changes of tracked files in the work tree (they
// go back to what the index has). It cannot be undone.
func (c *Client) Discard(ctx context.Context, paths []string) error {
	return c.withPaths(ctx, paths, "checkout")
}

// DiscardUntracked deletes untracked files. It cannot be undone.
func (c *Client) DiscardUntracked(ctx context.Context, paths []string) error {
	return c.withPaths(ctx, paths, "clean", "-f", "-q")
}

// Commit commits the index. With amend the last commit is replaced; an empty
// message then keeps the old one.
func (c *Client) Commit(ctx context.Context, message string, amend bool) error {
	if amend && strings.TrimSpace(message) == "" {
		_, err := c.Run(ctx, RunOpts{}, "commit", "--amend", "--no-edit")
		return err
	}
	if err := ValidMessage(message); err != nil {
		return err
	}
	args := []string{"commit", "-F", "-"}
	if amend {
		args = append(args, "--amend")
	}
	_, err := c.Run(ctx, RunOpts{Stdin: message}, args...)
	return err
}

// Remotes lists the names of the remotes.
func (c *Client) Remotes(ctx context.Context) ([]string, error) {
	res, err := c.Run(ctx, RunOpts{Limit: 64 << 10, ReadOnly: true}, "remote")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, l := range strings.Split(string(res.Stdout), "\n") {
		l = strings.TrimSpace(l)
		if l != "" && ValidRef(l) == nil && len(out) < 100 {
			out = append(out, l)
		}
	}
	return out, nil
}

func noRemote(op string) error {
	return &Error{Op: op, Kind: KindUsage, Code: -1, Reason: "no_remote", Msg: "the repository has no remote"}
}

// Fetch downloads from the remotes.
func (c *Client) Fetch(ctx context.Context) error {
	rs, err := c.Remotes(ctx)
	if err != nil {
		return err
	}
	if len(rs) == 0 {
		return noRemote("fetch")
	}
	_, err = c.Run(ctx, RunOpts{Timeout: NetworkTimeout}, "fetch", "--prune")
	return err
}

// Pull fetches and joins the upstream of the current branch.
func (c *Client) Pull(ctx context.Context, mode PullMode) error {
	rs, err := c.Remotes(ctx)
	if err != nil {
		return err
	}
	if len(rs) == 0 {
		return noRemote("pull")
	}
	args := []string{"pull"}
	switch mode {
	case PullRebase:
		args = append(args, "--rebase")
	case PullMerge:
		args = append(args, "--no-rebase", "--no-edit")
	default:
		args = append(args, "--ff-only")
	}
	_, err = c.Run(ctx, RunOpts{Timeout: NetworkTimeout}, args...)
	if mode != PullRebase && mode != PullMerge {
		err = markDiverged(err)
	}
	return err
}

// markDiverged tags the refusal of a fast-forward-only pull with the reason
// "diverged", so the window can offer a merge or a rebase. Other errors pass
// unchanged.
func markDiverged(err error) error {
	var ge *Error
	if !errors.As(err, &ge) || ge.Kind != KindOther {
		return err
	}
	m := strings.ToLower(ge.Msg)
	if strings.Contains(m, "fast-forward") || strings.Contains(m, "diverging") || strings.Contains(m, "divergent") {
		d := *ge
		d.Reason = "diverged"
		return &d
	}
	return err
}

// Push sends the current branch. A branch without an upstream is pushed to
// "origin" (else the only or first remote) and set to track it.
func (c *Client) Push(ctx context.Context, branch string, hasUpstream bool) error {
	if hasUpstream {
		_, err := c.Run(ctx, RunOpts{Timeout: NetworkTimeout}, "push")
		return markPushBehind(err)
	}
	if branch == "" {
		return &Error{Op: "push", Kind: KindUsage, Code: -1, Reason: "detached", Msg: "HEAD is not on a branch"}
	}
	if err := ValidRef(branch); err != nil {
		return err
	}
	rs, err := c.Remotes(ctx)
	if err != nil {
		return err
	}
	if len(rs) == 0 {
		return noRemote("push")
	}
	remote := rs[0]
	for _, r := range rs {
		if r == "origin" {
			remote = r
		}
	}
	_, err = c.Run(ctx, RunOpts{Timeout: NetworkTimeout}, "push", "--set-upstream", remote, branch)
	return markPushBehind(err)
}

// markPushBehind tags a push the remote refused because it has commits the
// branch lacks (non-fast-forward) with the reason "behind", so the window can
// offer a pull. Other errors pass unchanged. A push is never forced.
func markPushBehind(err error) error {
	var ge *Error
	if !errors.As(err, &ge) || ge.Kind != KindOther {
		return err
	}
	m := strings.ToLower(ge.Msg)
	if strings.Contains(m, "non-fast-forward") || strings.Contains(m, "fetch first") ||
		strings.Contains(m, "tip of your current branch is behind") {
		d := *ge
		d.Reason = "behind"
		return &d
	}
	return err
}

// Init makes a repository in dir (an existing folder). It needs no trusted
// folder: git reads no configuration of the folder to do it.
func Init(ctx context.Context, prog, dir string) error {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return &Error{Op: "init", Kind: KindUsage, Code: -1, Reason: "name", Msg: "the folder does not exist"}
	}
	// Run from a neutral folder: no repository around dir is looked at, so
	// no configuration of one is read.
	_, err := Runner{Prog: prog, Dir: os.TempDir()}.Run(ctx, RunOpts{}, "init", "-q", "--", dir)
	return err
}

// Clone copies the repository at url into the new folder parent/name and
// returns that folder.
func Clone(ctx context.Context, prog, url, parent, name string) (string, error) {
	if err := ValidURL(url); err != nil {
		return "", err
	}
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\:\x00") || name[0] == '-' {
		return "", &Error{Op: "clone", Kind: KindUsage, Code: -1, Reason: "name", Msg: "the folder name is not usable"}
	}
	if st, err := os.Stat(parent); err != nil || !st.IsDir() {
		return "", &Error{Op: "clone", Kind: KindUsage, Code: -1, Reason: "name", Msg: "the parent folder does not exist"}
	}
	if abs, err := filepath.Abs(parent); err == nil {
		parent = abs
	}
	dest := filepath.Join(parent, name)
	// The folder is made here, and Mkdir is exclusive: whatever else makes it
	// first is refused, and only a folder this call made is ever removed
	// (R67A-R2). git clone takes an empty existing folder.
	if err := os.Mkdir(dest, 0o777); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return "", &Error{Op: "clone", Kind: KindUsage, Code: -1, Reason: "exists", Msg: "the folder exists already"}
		}
		return "", &Error{Op: "clone", Kind: KindUsage, Code: -1, Reason: "name", Msg: "the folder cannot be made"}
	}
	_, err := Runner{Prog: prog, Dir: os.TempDir()}.Run(ctx, RunOpts{Timeout: CloneTimeout}, "clone", "--", url, dest)
	if err != nil {
		// A cancelled or timed out clone is killed, and git does not clean
		// up after a kill. This call made dest, so what is there now is the
		// remains of this clone (never a link).
		if st, serr := os.Lstat(dest); serr == nil && st.IsDir() {
			_ = os.RemoveAll(dest)
		}
		return "", err
	}
	return dest, nil
}

// ---- diffs ----

// MaxDiffBytes bounds the text of a diff.
const MaxDiffBytes = 2 << 20

var diffFlags = []string{"--no-color", "--no-ext-diff", "--no-textconv", "-U3"}

// Diff returns the unified diff of the paths: the index against HEAD when
// staged, else the work tree against the index. orig names may be given as
// extra paths so that a rename shows as one.
func (c *Client) Diff(ctx context.Context, paths []string, staged bool) (string, bool, error) {
	raw, trunc, err := c.DiffRaw(ctx, paths, staged)
	if err != nil {
		return "", false, err
	}
	return Printable2(raw), trunc, nil
}

// DiffRaw is Diff without the cleaning for display: the bytes git wrote,
// with carriage returns and non-ASCII bytes intact. Patches for hunk and line
// staging must be made from these (ParseDiff), never from the shown text.
func (c *Client) DiffRaw(ctx context.Context, paths []string, staged bool) ([]byte, bool, error) {
	if len(paths) == 0 || len(paths) > 2 {
		return nil, false, usage("path", "one or two paths")
	}
	for _, p := range paths {
		if err := ValidPath(p); err != nil {
			return nil, false, err
		}
	}
	args := append([]string{"diff"}, diffFlags...)
	if staged {
		args = append(args, "--cached", "-M")
	}
	args = append(args, "--")
	args = append(args, paths...)
	res, err := c.Run(ctx, RunOpts{Limit: MaxDiffBytes, ReadOnly: true, Literal: true}, args...)
	if err != nil {
		return nil, false, err
	}
	return res.Stdout, res.Truncated, nil
}

// DiffHead returns the unified diff of a path in the work tree against HEAD.
func (c *Client) DiffHead(ctx context.Context, path string) (string, bool, error) {
	if err := ValidPath(path); err != nil {
		return "", false, err
	}
	args := append([]string{"diff"}, diffFlags...)
	args = append(args, "HEAD", "--", path)
	res, err := c.Run(ctx, RunOpts{Limit: MaxDiffBytes, ReadOnly: true, Literal: true}, args...)
	if err != nil {
		return "", false, err
	}
	return Printable2(res.Stdout), res.Truncated, nil
}

// MaxUntrackedBytes bounds the file a diff of an untracked file reads.
const MaxUntrackedBytes = 256 << 10

// DiffUntracked shows an untracked file as a diff that adds all of it. It
// reads the file itself, without following a symbolic link.
func (c *Client) DiffUntracked(path string) (string, error) {
	if err := ValidPath(path); err != nil {
		return "", err
	}
	abs := filepath.Join(c.Root, filepath.FromSlash(path))
	st, err := os.Lstat(abs)
	if err != nil {
		return "", &Error{Op: "diff", Code: -1, Msg: err.Error()}
	}
	if !st.Mode().IsRegular() {
		return "diff --git a/" + path + " b/" + path + "\nnot a regular file\n", nil
	}
	f, err := fsutil.OpenRegular(abs)
	if err != nil {
		return "", &Error{Op: "diff", Code: -1, Msg: err.Error()}
	}
	defer f.Close()
	buf := make([]byte, MaxUntrackedBytes+1)
	n := 0
	for n < len(buf) {
		m, err := f.Read(buf[n:])
		n += m
		if err != nil {
			break
		}
	}
	data := buf[:n]
	var b strings.Builder
	b.WriteString("diff --git a/" + Printable(path) + " b/" + Printable(path) + "\nnew file\n")
	if bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 {
		b.WriteString("Binary file\n")
		return b.String(), nil
	}
	truncated := len(data) > MaxUntrackedBytes
	if truncated {
		data = data[:MaxUntrackedBytes]
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	b.WriteString("--- /dev/null\n+++ b/" + Printable(path) + "\n")
	b.WriteString("@@ -0,0 +1," + strconv.Itoa(len(lines)) + " @@\n")
	for _, l := range lines {
		b.WriteString("+" + Printable(l) + "\n")
	}
	if truncated {
		b.WriteString("... (the rest of the file is not shown)\n")
	}
	return b.String(), nil
}

// Printable2 makes the output of a diff fit for display: invalid UTF-8 and
// control characters other than newline and tab are replaced, CRLF is kept
// as a plain newline.
func Printable2(data []byte) string {
	s := strings.ReplaceAll(string(data), "\r\n", "\n")
	if lines := strings.Split(s, "\n"); len(lines) > 0 {
		for i, l := range lines {
			lines[i] = Printable(l)
		}
		return strings.Join(lines, "\n")
	}
	return s
}
