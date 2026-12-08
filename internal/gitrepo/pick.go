package gitrepo

import (
	"context"
	"strings"
)

// parentCount tells how many parents a commit has (0 for a root commit).
func (c *Client) parentCount(ctx context.Context, hash string) (int, error) {
	res, err := c.Run(ctx, RunOpts{Limit: 4 << 10, ReadOnly: true}, "rev-list", "--parents", "-n", "1", hash, "--")
	if err != nil {
		return 0, err
	}
	f := strings.Fields(string(res.Stdout))
	if len(f) == 0 {
		return 0, &Error{Op: "rev-list", Code: -1, Msg: "git did not know this commit"}
	}
	return min(len(f)-1, 64), nil
}

// pickArgs builds cherry-pick or revert for a commit. The mainline of a
// merge commit is its first parent, as git's own advice says for a branch
// that was merged in.
func (c *Client) pickArgs(ctx context.Context, op, hash string) ([]string, error) {
	if err := ValidHash(hash); err != nil {
		return nil, err
	}
	n, err := c.parentCount(ctx, hash)
	if err != nil {
		return nil, err
	}
	args := []string{op}
	if n > 1 {
		args = append(args, "-m", "1")
	}
	if op == "revert" {
		args = append(args, "--no-edit")
	}
	return append(args, hash), nil
}

// CherryPick applies the change of a commit on top of the current branch as
// a new commit. A conflict is an error; the repository is then in the middle
// of a cherry-pick (Status.Operation) and Continue or Abort finish it.
func (c *Client) CherryPick(ctx context.Context, hash string) error {
	args, err := c.pickArgs(ctx, "cherry-pick", hash)
	if err != nil {
		return err
	}
	_, err = c.Run(ctx, RunOpts{}, args...)
	return err
}

// Revert makes a new commit that undoes the change of a commit. A conflict
// is an error; the repository is then in the middle of a revert
// (Status.Operation) and Continue or Abort finish it.
func (c *Client) Revert(ctx context.Context, hash string) error {
	args, err := c.pickArgs(ctx, "revert", hash)
	if err != nil {
		return err
	}
	_, err = c.Run(ctx, RunOpts{}, args...)
	return err
}
