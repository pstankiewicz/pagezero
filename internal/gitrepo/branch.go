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

// branchFormat reads the name from the full refname, not %(refname:short):
// the short form turns "feat" into "heads/feat" when a tag "feat" exists.
const branchFormat = "%(HEAD)%1f%(refname)%1f%(refname:lstrip=2)%1f%(upstream:lstrip=2)%1f%(upstream:track,nobracket)%1f%(objectname:short)%1f%(contents:subject)"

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
		full := f[1]
		var b Branch
		var name string
		switch {
		case strings.HasPrefix(full, "refs/heads/"):
			name = strings.TrimPrefix(full, "refs/heads/")
		case strings.HasPrefix(full, "refs/remotes/"):
			if strings.HasSuffix(full, "/HEAD") {
				continue
			}
			name = strings.TrimPrefix(full, "refs/remotes/")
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
// local branch that tracks it. git switch takes only branch names, so a tag
// of the same name does not get in the way; a remote branch is named by its
// full ref, so a local branch called "origin/x" does not either.
func (c *Client) SwitchBranch(ctx context.Context, name string, remote bool) error {
	if err := ValidRef(name); err != nil {
		return err
	}
	args := []string{"switch"}
	if remote {
		args = append(args, "--track", "refs/remotes/"+name)
	} else {
		args = append(args, name)
	}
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

// StartKind says what a start point names.
type StartKind int

const (
	StartBranch StartKind = iota // a local branch
	StartRemote                  // a remote-tracking branch ("origin/x")
	StartTag
)

// startRef returns the full name of a start point, so a branch and a tag of
// the same name cannot be mixed up.
func startRef(kind StartKind, name string) (string, error) {
	if err := ValidRef(name); err != nil {
		return "", err
	}
	switch kind {
	case StartBranch:
		return "refs/heads/" + name, nil
	case StartRemote:
		return "refs/remotes/" + name, nil
	case StartTag:
		return "refs/tags/" + name, nil
	}
	return "", usage("ref", "unknown kind of start point")
}

// CreateBranchFrom makes a branch at a branch or a tag; switchTo also
// checks it out.
func (c *Client) CreateBranchFrom(ctx context.Context, name string, kind StartKind, start string, switchTo bool) error {
	if err := ValidRef(name); err != nil {
		return err
	}
	ref, err := startRef(kind, start)
	if err != nil {
		return err
	}
	if switchTo {
		_, err = c.Run(ctx, RunOpts{}, "switch", "-c", name, ref)
	} else {
		_, err = c.Run(ctx, RunOpts{}, "branch", name, ref)
	}
	return err
}

// RenameBranch renames a local branch, the current one too.
func (c *Client) RenameBranch(ctx context.Context, oldName, newName string) error {
	if err := ValidRef(oldName); err != nil {
		return err
	}
	if err := ValidRef(newName); err != nil {
		return err
	}
	_, err := c.Run(ctx, RunOpts{}, "branch", "-m", oldName, newName)
	return err
}

// CheckoutTag checks a tag out with a detached HEAD: no branch is checked
// out afterwards. Git refuses when local changes would be lost.
func (c *Client) CheckoutTag(ctx context.Context, name string) error {
	ref, err := startRef(StartTag, name)
	if err != nil {
		return err
	}
	_, err = c.Run(ctx, RunOpts{}, "switch", "--detach", ref)
	return err
}
