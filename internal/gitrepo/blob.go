package gitrepo

import (
	"context"
	"errors"
	"strings"
)

// Blob reading: the bytes of one file at a revision, for the visual diff of
// graphics and music files. The caller runs it in the Worker, never on the
// UI goroutine.

// MaxBlobBytes bounds one blob the window reads for a visual diff.
const MaxBlobBytes = 512 << 10

// ErrBlobTooBig is returned when a blob is longer than the limit given.
var ErrBlobTooBig = errors.New("gitrepo: file is too big")

// BlobHook, when set (tests only), is called with the revision and the path
// at the start of every Blob call, on the goroutine that calls it.
var BlobHook func(rev, path string)

// Blob names for the revisions Blob takes besides a commit hash.
const (
	// RevIndex reads the file of the index (the staged version).
	RevIndex = ""
	// RevHEAD reads the file of the last commit.
	RevHEAD = "HEAD"
)

// validBlobRev accepts "" (the index), "HEAD", a commit name, and a commit
// name with "^" (its first parent).
func validBlobRev(rev string) error {
	if rev == RevIndex || rev == RevHEAD {
		return nil
	}
	return ValidHash(strings.TrimSuffix(rev, "^"))
}

// Blob returns the contents of path at rev (see validBlobRev). exists is
// false when there is no such file at that revision (a new or a deleted
// file, a repository without a commit, a root commit with no parent). A
// file longer than max bytes (MaxBlobBytes when max <= 0) gives
// ErrBlobTooBig. The bytes are what git stores: no filters, no conversion.
func (c *Client) Blob(ctx context.Context, rev, path string, max int) (data []byte, exists bool, err error) {
	if BlobHook != nil {
		BlobHook(rev, path)
	}
	if err := validBlobRev(rev); err != nil {
		return nil, false, err
	}
	if err := ValidPath(path); err != nil {
		return nil, false, err
	}
	if max <= 0 {
		max = MaxBlobBytes
	}
	spec := rev + ":" + path
	if _, err := c.Run(ctx, RunOpts{Limit: 1 << 10, ReadOnly: true, Literal: true}, "cat-file", "-e", spec); err != nil {
		var ge *Error
		if errors.As(err, &ge) && ge.Kind == KindOther && ge.Code != -1 {
			return nil, false, nil // git says there is no such object
		}
		return nil, false, err
	}
	res, err := c.Run(ctx, RunOpts{Limit: max, ReadOnly: true, Literal: true}, "cat-file", "blob", spec)
	if err != nil {
		return nil, false, err
	}
	if res.Truncated {
		return nil, true, ErrBlobTooBig
	}
	return res.Stdout, true, nil
}
