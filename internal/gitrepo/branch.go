package gitrepo

import (
	"bytes"
	"context"
	"strings"
)

// MaxBranches bounds the branches listed.
const MaxBranches = 2000

// Branch is a local or remote-tracking branch.
type Branch struct {
	// Name is the short name: "main", or "origin/main" for a remote branch.
	Name    string
	Current bool
	Remote  bool
	// Upstream is the branch a local branch tracks; Track says how far apart
	// they are ("ahead 1", "behind 2", "gone").
	Upstream string
	Track    string
	// Hash is the abbreviated commit and Subject its first line.
	Hash    string
	Subject string
}

const branchFormat = "%(HEAD)%1f%(refname)%1f%(refname:short)%1f%(upstream:short)%1f%(upstream:track,nobracket)%1f%(objectname:short)%1f%(contents:subject)"

// ParseBranches parses the output of for-each-ref with branchFormat: one
// line per ref, fields separated by 0x1f. Lines it cannot read are skipped.
func ParseBranches(data []byte) []Branch {
	var out []Branch
	for len(data) > 0 && len(out) < MaxBranches {
		var line []byte
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			line, data = data[:i], data[i+1:]
		} else {
			line, data = data, nil
		}
		f := strings.Split(string(line), "\x1f")
		if len(f) != 7 {
			continue
		}
		full, name := f[1], f[2]
		var b Branch
		switch {
		case strings.HasPrefix(full, "refs/heads/"):
		case strings.HasPrefix(full, "refs/remotes/"):
			if strings.HasSuffix(full, "/HEAD") {
				continue
			}
			b.Remote = true
		default:
			continue
		}
		if name == "" || ValidRef(name) != nil {
			continue
		}
		b.Name = name
		b.Current = f[0] == "*"
		b.Upstream = Printable(f[3])
		b.Track = Printable(f[4])
		b.Hash = Printable(f[5])
		b.Subject = Printable(f[6])
		out = append(out, b)
	}
	return out
}

// Branches lists the local branches, then the remote ones.
func (c *Client) Branches(ctx context.Context) ([]Branch, error) {
	res, err := c.Run(ctx, RunOpts{Limit: 2 << 20, ReadOnly: true},
		"for-each-ref", "--sort=refname", "--format="+branchFormat, "refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}
	bs := ParseBranches(res.Stdout)
	// Local branches first, the current one on top of them.
	var local, remote []Branch
	for _, b := range bs {
		if b.Remote {
			remote = append(remote, b)
		} else if b.Current {
			local = append([]Branch{b}, local...)
		} else {
			local = append(local, b)
		}
	}
	return append(local, remote...), nil
}

// SwitchBranch checks a branch out. A remote branch ("origin/x") gets a
// local branch that tracks it.
func (c *Client) SwitchBranch(ctx context.Context, name string, remote bool) error {
	if err := ValidRef(name); err != nil {
		return err
	}
	args := []string{"switch"}
	if remote {
		args = append(args, "--track")
	}
	args = append(args, name)
	_, err := c.Run(ctx, RunOpts{}, args...)
	return err
}

// CreateBranch makes a branch at the current commit and switches to it.
func (c *Client) CreateBranch(ctx context.Context, name string) error {
	if err := ValidRef(name); err != nil {
		return err
	}
	_, err := c.Run(ctx, RunOpts{}, "switch", "-c", name)
	return err
}

// DeleteBranch deletes a local branch; force deletes it even when it is not
// merged.
func (c *Client) DeleteBranch(ctx context.Context, name string, force bool) error {
	if err := ValidRef(name); err != nil {
		return err
	}
	flag := "-d"
	if force {
		flag = "-D"
	}
	_, err := c.Run(ctx, RunOpts{}, "branch", flag, name)
	return err
}
