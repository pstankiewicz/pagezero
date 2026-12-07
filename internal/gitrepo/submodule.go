package gitrepo

import (
	"bytes"
	"context"
	"strings"
)

// MaxSubmodules bounds the submodules listed.
const MaxSubmodules = 500

// Submodule is a submodule of the repository, as `git submodule status` shows it.
type Submodule struct {
	Path string // slash separated, relative to the repository root
	Hash string // the commit the superproject records (abbreviated)
	// State: "ok" (checked out at the recorded commit), "uninit" (not
	// initialised or not checked out), "modified" (another commit is checked
	// out) or "conflict" (a merge conflict).
	State string
	Desc  string // what git describes the commit as, if it does
}

// ParseSubmodules parses `git submodule status --recursive`: one line per
// submodule, a state character, the hash, the path and maybe "(description)".
func ParseSubmodules(data []byte) []Submodule {
	var out []Submodule
	for len(data) > 0 && len(out) < MaxSubmodules {
		var line []byte
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			line, data = data[:i], data[i+1:]
		} else {
			line, data = data, nil
		}
		if len(line) < 43 || len(line) > 4096 {
			continue
		}
		var state string
		switch line[0] {
		case ' ':
			state = "ok"
		case '-':
			state = "uninit"
		case '+':
			state = "modified"
		case 'U':
			state = "conflict"
		default:
			continue
		}
		hash, rest, ok := strings.Cut(string(line[1:]), " ")
		if !ok || ValidHash(hash) != nil {
			continue
		}
		path, desc := rest, ""
		if i := strings.LastIndex(rest, " ("); i >= 0 && strings.HasSuffix(rest, ")") {
			path, desc = rest[:i], rest[i+2:len(rest)-1]
		}
		if ValidPath(path) != nil {
			continue
		}
		if len(hash) > 12 {
			hash = hash[:12]
		}
		out = append(out, Submodule{Path: path, Hash: hash, State: state, Desc: Printable(desc)})
	}
	return out
}

// Submodules lists the submodules, nested ones included. A repository without
// submodules gives an empty list.
func (c *Client) Submodules(ctx context.Context) ([]Submodule, error) {
	res, err := c.Run(ctx, RunOpts{Limit: 1 << 20, ReadOnly: true}, "submodule", "status", "--recursive")
	if err != nil {
		return nil, err
	}
	return ParseSubmodules(res.Stdout), nil
}

// SubmoduleUpdate initialises the submodules and checks out the recorded
// commits (all levels when recursive). It fetches from the addresses in
// .gitmodules under git's own protocol rules: ext:: is always refused, and
// file:// stays as git's default (protocol.file.allow) has it.
func (c *Client) SubmoduleUpdate(ctx context.Context, recursive bool) error {
	args := []string{"submodule", "update", "--init"}
	if recursive {
		args = append(args, "--recursive")
	}
	_, err := c.Run(ctx, RunOpts{Timeout: CloneTimeout}, args...)
	return err
}
