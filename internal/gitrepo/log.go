package gitrepo

import (
	"bytes"
	"context"
	"strconv"
	"strings"
	"time"
)

// Limits of the history.
const (
	// PageSize is how many commits one request reads.
	PageSize = 100
	// MaxCommits bounds what the window keeps.
	MaxCommits = 2000
)

// Commit is one line of the history.
type Commit struct {
	Hash    string
	Author  string
	Time    time.Time
	Refs    string // "HEAD -> main, origin/main"
	Subject string
}

// Short is the abbreviated hash.
func (c Commit) Short() string { return c.Hash[:min(len(c.Hash), 8)] }

const logFormat = "--format=%H%x1f%an%x1f%ct%x1f%D%x1f%s"

// ParseLog parses `git log -z` with logFormat: records end with NUL, fields
// are separated by 0x1f. A record it cannot read is skipped.
func ParseLog(data []byte, limit int) []Commit {
	var out []Commit
	for len(data) > 0 && len(out) < limit {
		var rec []byte
		if i := bytes.IndexByte(data, 0); i >= 0 {
			rec, data = data[:i], data[i+1:]
		} else {
			rec, data = data, nil
		}
		rec = bytes.TrimLeft(rec, "\n")
		f := strings.Split(string(rec), "\x1f")
		if len(f) != 5 || ValidHash(f[0]) != nil {
			continue
		}
		secs, err := strconv.ParseInt(f[2], 10, 64)
		if err != nil || secs < 0 || secs > 1<<40 {
			secs = 0
		}
		out = append(out, Commit{
			Hash: f[0], Author: Printable(f[1]), Time: time.Unix(secs, 0),
			Refs: Printable(f[3]), Subject: Printable(f[4]),
		})
	}
	return out
}

// Log reads up to n commits of the current branch after skipping skip of
// them. A repository without a commit has an empty history.
func (c *Client) Log(ctx context.Context, skip, n int) ([]Commit, error) {
	return c.LogRef(ctx, StartBranch, "", skip, n)
}

// LogRef is Log for the branch name ("" for the current one): a local or a
// remote-tracking branch (by kind), so a commit of another branch can be
// picked. The branch goes to git as a full ref, so a tag of the same name is
// not taken.
func (c *Client) LogRef(ctx context.Context, kind StartKind, name string, skip, n int) ([]Commit, error) {
	n = min(max(n, 1), PageSize)
	skip = min(max(skip, 0), MaxCommits)
	args := []string{"log", "-z", logFormat, "--max-count=" + strconv.Itoa(n), "--skip=" + strconv.Itoa(skip)}
	if name != "" {
		ref, err := startRef(kind, name)
		if err != nil {
			return nil, err
		}
		args = append(args, ref, "--")
	}
	res, err := c.Run(ctx, RunOpts{Limit: 4 << 20, ReadOnly: true}, args...)
	if err != nil {
		if strings.Contains(err.Error(), "does not have any commits yet") {
			return nil, nil
		}
		return nil, err
	}
	return ParseLog(res.Stdout, n), nil
}

// Show returns the message and the diff of a commit.
func (c *Client) Show(ctx context.Context, hash string) (string, bool, error) {
	if err := ValidHash(hash); err != nil {
		return "", false, err
	}
	args := append([]string{"show", "--format=fuller", "--stat", "-p", "-M"}, diffFlags...)
	args = append(args, hash, "--")
	res, err := c.Run(ctx, RunOpts{Limit: MaxDiffBytes, ReadOnly: true}, args...)
	if err != nil {
		return "", false, err
	}
	return Printable2(res.Stdout), res.Truncated, nil
}
