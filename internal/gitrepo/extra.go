package gitrepo

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Merge joins the branch name (a local or a remote-tracking one, by kind)
// into the current one (a merge commit when it is not a fast-forward). The
// branch goes to git as a full ref: with a plain name git would take a tag
// of the same name first. A conflict is an error; the repository is then in
// the middle of a merge (Status.Operation) and Abort or Continue finish it.
func (c *Client) Merge(ctx context.Context, kind StartKind, name string) error {
	ref, err := startRef(kind, name)
	if err != nil {
		return err
	}
	// The message git would write for the plain name; for the full ref it
	// would say "Merge branch 'refs/heads/x'".
	msg := "Merge branch '" + name + "'"
	switch kind {
	case StartRemote:
		msg = "Merge remote-tracking branch '" + name + "'"
	case StartTag:
		msg = "Merge tag '" + name + "'"
	}
	_, err = c.Run(ctx, RunOpts{}, "merge", "--no-edit", "-m", msg, ref)
	return err
}

// ---- tags ----

// MaxTags bounds the tags listed.
const MaxTags = 2000

// Tag is a tag of the repository.
type Tag struct {
	Name      string
	Annotated bool
	Hash      string // the commit or tag object, abbreviated
	Subject   string // the message of an annotated tag, the commit subject of a lightweight one
}

// tagFormat reads the name with lstrip=2: %(refname:short) gives
// "tags/x" when a branch "x" exists.
const tagFormat = "%(refname:lstrip=2)%1f%(objecttype)%1f%(objectname:short)%1f%(contents:subject)"

// ParseTags parses for-each-ref output made with tagFormat.
func ParseTags(data []byte) []Tag {
	var out []Tag
	for len(data) > 0 && len(out) < MaxTags {
		var line []byte
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			line, data = data[:i], data[i+1:]
		} else {
			line, data = data, nil
		}
		f := strings.Split(string(line), "\x1f")
		if len(f) != 4 || ValidRef(f[0]) != nil {
			continue
		}
		out = append(out, Tag{Name: f[0], Annotated: f[1] == "tag", Hash: Printable(f[2]), Subject: Printable(f[3])})
	}
	return out
}

// Tags lists the tags, the newest first.
func (c *Client) Tags(ctx context.Context) ([]Tag, error) {
	res, err := c.Run(ctx, RunOpts{Limit: 2 << 20, ReadOnly: true},
		"for-each-ref", "--sort=-creatordate", "--format="+tagFormat, "refs/tags")
	if err != nil {
		return nil, err
	}
	return ParseTags(res.Stdout), nil
}

// CreateTag makes a tag at the current commit: an annotated one when message
// is not empty, else a lightweight one.
func (c *Client) CreateTag(ctx context.Context, name, message string) error {
	if err := ValidRef(name); err != nil {
		return err
	}
	if strings.TrimSpace(message) == "" {
		_, err := c.Run(ctx, RunOpts{}, "tag", name)
		return err
	}
	if err := ValidMessage(message); err != nil {
		return err
	}
	_, err := c.Run(ctx, RunOpts{Stdin: message}, "tag", "-a", "-F", "-", name)
	return err
}

// DeleteTag deletes a local tag.
func (c *Client) DeleteTag(ctx context.Context, name string) error {
	if err := ValidRef(name); err != nil {
		return err
	}
	_, err := c.Run(ctx, RunOpts{}, "tag", "-d", name)
	return err
}

// PushTags sends all tags to "origin" (else the only or first remote).
func (c *Client) PushTags(ctx context.Context) error {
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
	_, err = c.Run(ctx, RunOpts{Timeout: NetworkTimeout}, "push", remote, "--tags")
	return err
}

// ---- stash ----

// MaxStashes bounds the stash entries listed.
const MaxStashes = 500

// Stash is one entry of the stash.
type Stash struct {
	Index   int
	Message string // "WIP on main: abc1234 subject" or the message given
	// Hash is the commit of the entry. The index moves when an entry is
	// added or dropped; StashVerify tells whether stash@{Index} still is
	// this entry.
	Hash string
}

// stashFormat is the format of the stash list ParseStashes reads.
const stashFormat = "--format=%gd%x1f%H%x1f%s"

// ParseStashes parses `git stash list` made with stashFormat.
func ParseStashes(data []byte) []Stash {
	var out []Stash
	for _, line := range strings.Split(string(data), "\n") {
		if len(out) >= MaxStashes {
			break
		}
		ref, rest, ok := strings.Cut(line, "\x1f")
		hash, msg, ok2 := strings.Cut(rest, "\x1f")
		if !ok || !ok2 || !strings.HasPrefix(ref, "stash@{") || !strings.HasSuffix(ref, "}") || ValidHash(hash) != nil {
			continue
		}
		n, err := strconv.Atoi(ref[len("stash@{") : len(ref)-1])
		if err != nil || n < 0 || n >= MaxStashes {
			continue
		}
		out = append(out, Stash{Index: n, Message: Printable(msg), Hash: hash})
	}
	return out
}

// Stashes lists the stash, the newest first.
func (c *Client) Stashes(ctx context.Context) ([]Stash, error) {
	res, err := c.Run(ctx, RunOpts{Limit: 1 << 20, ReadOnly: true}, "stash", "list", stashFormat)
	if err != nil {
		return nil, err
	}
	return ParseStashes(res.Stdout), nil
}

// StashPush puts the changes away. Untracked files go with it when
// untracked is set. The message may be empty.
func (c *Client) StashPush(ctx context.Context, message string, untracked bool) error {
	args := []string{"stash", "push"}
	if untracked {
		args = append(args, "--include-untracked")
	}
	if m := strings.TrimSpace(message); m != "" {
		if len(m) > 500 || strings.ContainsAny(m, "\x00\r\n") {
			return usage("commit", "the message is not valid")
		}
		args = append(args, "-m", m)
	}
	_, err := c.Run(ctx, RunOpts{}, args...)
	return err
}

// StashChangedReason is the Reason of the error of StashVerify: the entry
// at the index is not the one the list showed.
const StashChangedReason = "stash_changed"

// StashVerify checks that stash@{s.Index} still is the entry s (by its
// commit), so an Apply, Pop or Drop does not act on another entry after the
// stash list changed (a stash made in a terminal moves every index).
func (c *Client) StashVerify(ctx context.Context, s Stash) error {
	ref, err := stashRef("stash", s.Index)
	if err != nil {
		return err
	}
	changed := &Error{Op: "stash", Kind: KindUsage, Code: -1, Reason: StashChangedReason, Msg: "the stash list changed"}
	if ValidHash(s.Hash) != nil {
		return changed
	}
	res, err := c.Run(ctx, RunOpts{ReadOnly: true, Limit: 1 << 10}, "rev-parse", "--verify", "--quiet", ref)
	if err != nil {
		if IsKind(err, KindCanceled) || IsKind(err, KindTimeout) {
			return err
		}
		return changed // no such entry any more
	}
	if strings.TrimSpace(string(res.Stdout)) != s.Hash {
		return changed
	}
	return nil
}

func stashRef(op string, i int) (string, error) {
	if i < 0 || i >= MaxStashes {
		return "", usage(op, "no such stash entry")
	}
	return "stash@{" + strconv.Itoa(i) + "}", nil
}

// StashApply applies an entry and keeps it.
func (c *Client) StashApply(ctx context.Context, i int) error { return c.stashOp(ctx, "apply", i) }

// StashPop applies an entry and drops it.
func (c *Client) StashPop(ctx context.Context, i int) error { return c.stashOp(ctx, "pop", i) }

// StashDrop deletes an entry.
func (c *Client) StashDrop(ctx context.Context, i int) error { return c.stashOp(ctx, "drop", i) }

// maxStashUntracked bounds the list of untracked files read from a stash.
const maxStashUntracked = 200

// StashUntracked lists the untracked files a stash entry holds (the tree of
// its third parent), at most maxStashUntracked of them; n is the full count
// when it fits the read. An entry without untracked files gives none.
func (c *Client) StashUntracked(ctx context.Context, i int) (names []string, n int, err error) {
	all, _, err := c.stashThirdNames(ctx, i)
	if err != nil {
		return nil, 0, err
	}
	for _, f := range all {
		if len(names) < maxStashUntracked {
			names = append(names, Printable(f))
		}
	}
	return names, len(all), nil
}

// stashThirdNames reads the raw names of the third parent's tree of a stash
// entry (its untracked files), none when there is no third parent. partial
// says the list was cut by the read limit (the cut last name is dropped).
func (c *Client) stashThirdNames(ctx context.Context, i int) (names []string, partial bool, err error) {
	ref, err := stashRef("show", i)
	if err != nil {
		return nil, false, err
	}
	third := ref + "^3"
	if _, err := c.Run(ctx, RunOpts{ReadOnly: true, Limit: 1 << 10}, "rev-parse", "--verify", "--quiet", third); err != nil {
		if IsKind(err, KindCanceled) || IsKind(err, KindTimeout) {
			return nil, false, err
		}
		return nil, false, nil // no third parent: nothing untracked
	}
	res, err := c.Run(ctx, RunOpts{ReadOnly: true, Limit: stashNamesLimit}, "ls-tree", "-r", "--name-only", "-z", third)
	if err != nil {
		return nil, false, err
	}
	parts := strings.Split(string(res.Stdout), "\x00")
	if res.Truncated && len(parts) > 0 {
		parts = parts[:len(parts)-1] // the last name may be cut in the middle
	}
	var out []string
	for _, f := range parts {
		if f != "" {
			out = append(out, f)
		}
	}
	return out, res.Truncated, nil
}

// maxStashClashChecks bounds how many untracked names of a stash are looked
// up in the working tree.
const maxStashClashChecks = 5000

// stashNamesLimit bounds the read of the names of a stash's untracked files.
const stashNamesLimit = 256 << 10

// StashClashes lists, at most limit of them, the untracked files of a stash
// entry that cannot be put back because the working tree has a file there
// already, or a file where the stash needs a folder: git refuses to restore
// them and has by then applied the tracked part. Names that would leave the
// repository are skipped. partial says not every name was checked (the list is
// longer than maxStashClashChecks or than the read limit).
func (c *Client) StashClashes(ctx context.Context, i, limit int) (out []string, partial bool, err error) {
	all, cut, err := c.stashThirdNames(ctx, i)
	if err != nil {
		return nil, false, err
	}
	partial = cut || len(all) > maxStashClashChecks
	seen := map[string]bool{}
	add := func(f string) {
		if !seen[f] && len(out) < limit {
			seen[f] = true
			out = append(out, Printable(f))
		}
	}
	for k, f := range all {
		if k >= maxStashClashChecks || len(out) >= limit {
			break
		}
		if !filepath.IsLocal(filepath.FromSlash(f)) {
			continue
		}
		if bad := c.stashClash(f); bad != "" {
			add(bad)
		}
	}
	return out, partial, nil
}

// stashClash returns what stands in the way of the stash file name (slash
// separated, relative): a parent that is not a folder, or the file itself.
func (c *Client) stashClash(name string) string {
	parts := strings.Split(name, "/")
	for k := 1; k < len(parts); k++ {
		prefix := strings.Join(parts[:k], "/")
		fi, err := os.Lstat(filepath.Join(c.Root, filepath.FromSlash(prefix)))
		if err != nil {
			return "" // a missing parent: the folder can be made
		}
		if !fi.IsDir() {
			return prefix
		}
	}
	if _, err := os.Lstat(filepath.Join(c.Root, filepath.FromSlash(name))); err == nil {
		return name
	}
	return ""
}

// ShowStash returns the patch of a stash entry (the stat and the diff),
// untracked files included. Git older than 2.32 has no --include-untracked
// for stash show; then the untracked part is read from the third parent.
func (c *Client) ShowStash(ctx context.Context, i int) (string, bool, error) {
	ref, err := stashRef("show", i)
	if err != nil {
		return "", false, err
	}
	args := append([]string{"stash", "show", "--stat", "-p", "--include-untracked"}, diffFlags...)
	args = append(args, ref, "--")
	res, err := c.Run(ctx, RunOpts{Limit: MaxDiffBytes, ReadOnly: true}, args...)
	if err == nil {
		return Printable2(res.Stdout), res.Truncated, nil
	}
	if IsKind(err, KindCanceled) || IsKind(err, KindTimeout) {
		return "", false, err
	}
	// The option is unknown to this git: tracked part, then the untracked tree.
	return c.showStashLegacy(ctx, i, ref)
}

func (c *Client) showStashLegacy(ctx context.Context, i int, ref string) (string, bool, error) {
	args := append([]string{"stash", "show", "--stat", "-p"}, diffFlags...)
	args = append(args, ref, "--")
	res, err := c.Run(ctx, RunOpts{Limit: MaxDiffBytes, ReadOnly: true}, args...)
	if err != nil {
		return "", false, err
	}
	text, trunc := Printable2(res.Stdout), res.Truncated
	names, _, err := c.StashUntracked(ctx, i)
	if err != nil || len(names) == 0 || trunc {
		return text, trunc, nil
	}
	sargs := append([]string{"show", "--format=", "--stat", "-p"}, diffFlags...)
	sargs = append(sargs, ref+"^3", "--")
	r2, err := c.Run(ctx, RunOpts{Limit: MaxDiffBytes, ReadOnly: true}, sargs...)
	if err != nil {
		return text, trunc, nil
	}
	return text + Printable2(r2.Stdout), r2.Truncated, nil
}

// StashRefusalFiles reads the file names out of the text git gives when
// stash apply or pop refuses ("would be overwritten by merge", "already
// exists, no checkout"). At most limit names, each capped; the text is taken
// as untrusted.
func StashRefusalFiles(msg string, limit int) []string {
	var out []string
	add := func(f string) {
		f = strings.TrimSpace(f)
		if f == "" || len(f) > 300 || len(out) >= limit {
			return
		}
		for _, o := range out {
			if o == f {
				return
			}
		}
		out = append(out, Printable(f))
	}
	for _, line := range strings.Split(strings.ReplaceAll(msg, "\r\n", "\n"), "\n") {
		switch {
		case strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "    "):
			add(line)
		case strings.HasSuffix(line, " already exists, no checkout"):
			add(strings.TrimSuffix(line, " already exists, no checkout"))
		case strings.HasPrefix(line, "fatal: cannot create directory at '"):
			// a file stands where the stash needs a folder
			if f, _, ok := strings.Cut(strings.TrimPrefix(line, "fatal: cannot create directory at '"), "'"); ok {
				add(f)
			}
		}
	}
	return out
}

func (c *Client) stashOp(ctx context.Context, op string, i int) error {
	ref, err := stashRef(op, i)
	if err != nil {
		return err
	}
	res, err := c.Run(ctx, RunOpts{}, "stash", op, ref)
	var ge *Error
	if err != nil && (op == "apply" || op == "pop") && errors.As(err, &ge) && ge.Kind == KindOther && hasConflictLine(res.Stdout) {
		// git merged and left conflict markers: not a refusal.
		return &Error{Op: ge.Op, Kind: ge.Kind, Code: ge.Code, Reason: StashConflictReason, Msg: ge.Msg}
	}
	return err
}

// StashConflictReason is the Reason of the error of a stash Apply or Pop that
// was applied with merge conflicts (the stash is kept).
const StashConflictReason = "stash_conflict"

// hasConflictLine reports whether git's output holds a "CONFLICT (" line.
func hasConflictLine(out []byte) bool {
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "CONFLICT (") {
			return true
		}
	}
	return false
}

// ---- patches ----

// PatchMode says where ApplyPatch puts a patch.
type PatchMode uint8

const (
	// PatchStage applies it to the index (stages the hunk).
	PatchStage PatchMode = iota
	// PatchUnstage applies it backwards to the index.
	PatchUnstage
	// PatchDiscard applies it backwards to the work tree.
	PatchDiscard
)

// MaxPatchBytes bounds a patch given to git apply.
const MaxPatchBytes = 4 << 20

// ApplyPatch applies a unified diff made by Patch.
func (c *Client) ApplyPatch(ctx context.Context, patch string, mode PatchMode) error {
	if patch == "" || len(patch) > MaxPatchBytes || strings.IndexByte(patch, 0) >= 0 {
		return usage("apply", "the patch is empty or too big")
	}
	args := []string{"apply", "--recount", "--whitespace=nowarn"}
	switch mode {
	case PatchStage:
		args = append(args, "--cached")
	case PatchUnstage:
		args = append(args, "--cached", "-R")
	case PatchDiscard:
		args = append(args, "-R")
	}
	args = append(args, "-")
	_, err := c.Run(ctx, RunOpts{Stdin: patch}, args...)
	return err
}

// Rebase replays the commits of the current branch on top of the branch
// onto (local or remote-tracking, by kind; a full ref, so a tag of the same
// name is not taken). A conflict is an error; the repository is then in the
// middle of a rebase (Status.Operation) and Continue or Abort finish it.
func (c *Client) Rebase(ctx context.Context, kind StartKind, onto string) error {
	ref, err := startRef(kind, onto)
	if err != nil {
		return err
	}
	_, err = c.Run(ctx, RunOpts{}, "rebase", ref)
	return err
}
