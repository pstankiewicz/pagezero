package gitrepo

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"pagezero/internal/fsutil"
)

// Limits of a parsed status.
const (
	// MaxEntries bounds the changed files kept; the rest is dropped and
	// Status.Truncated is set.
	MaxEntries = 5000
	// maxStatusBytes bounds the output read from git status.
	maxStatusBytes = 8 << 20
)

// Entry is one changed file in one of the groups of a Status.
type Entry struct {
	// Path is relative to the repository root, slash separated, as git
	// prints it.
	Path string
	// Orig is the old path of a rename or a copy ("" otherwise).
	Orig string
	// Code is the status letter of the group the entry is in: M modified, A
	// added, D deleted, R renamed, C copied, T type changed, U unmerged, ?
	// untracked.
	Code byte
}

// Status is what `git status --porcelain=v2 --branch` says.
type Status struct {
	// Branch is the current branch, "" when HEAD is detached.
	Branch   string
	Detached bool
	// OID is the commit HEAD points to, "" before the first commit.
	OID     string
	Initial bool
	// Upstream is the branch Branch tracks ("origin/main"), "" for none.
	Upstream string
	// Ahead and Behind count the commits against Upstream; they are valid
	// when HasAB is set.
	Ahead, Behind int
	HasAB         bool

	Staged     []Entry
	Unstaged   []Entry
	Untracked  []Entry
	Conflicted []Entry
	// Truncated says there were more than MaxEntries changed files.
	Truncated bool
	// Operation is what is half done in the repository: "merge", "rebase",
	// "cherry-pick" or "revert"; "" for none.
	Operation string
	// Replayed is, during a rebase, the number of commits already replayed
	// before the one that stopped (0 for anything else). Abort drops them.
	Replayed int
}

// Clean reports whether nothing is changed.
func (s *Status) Clean() bool {
	return len(s.Staged)+len(s.Unstaged)+len(s.Untracked)+len(s.Conflicted) == 0
}

// Total is the number of entries in all groups.
func (s *Status) Total() int {
	return len(s.Staged) + len(s.Unstaged) + len(s.Untracked) + len(s.Conflicted)
}

// errStatus is returned for output that does not look like porcelain v2.
var errStatus = errors.New("gitrepo: unexpected status output")

// ParseStatus parses the output of `git status --porcelain=v2 -z --branch`.
// It reads the data once from the start, takes no more than MaxEntries
// entries, and fails on a record it cannot read rather than guessing.
func ParseStatus(data []byte) (*Status, error) {
	st := &Status{}
	n := 0
	for len(data) > 0 {
		rec, rest := cutNUL(data)
		data = rest
		if len(rec) == 0 {
			continue
		}
		switch rec[0] {
		case '#':
			if err := st.header(string(rec)); err != nil {
				return nil, err
			}
		case '1', '2', 'u':
			// A rename or copy has the original path as the next field.
			var orig []byte
			if rec[0] == '2' {
				orig, data = cutNUL(data)
				if len(orig) == 0 {
					return nil, errStatus
				}
			}
			e1, e2, conflict, err := parseChange(rec, orig)
			if err != nil {
				return nil, err
			}
			n++
			if n > MaxEntries {
				st.Truncated = true
				continue
			}
			switch {
			case conflict:
				st.Conflicted = append(st.Conflicted, e1)
			default:
				if e1.Code != 0 {
					st.Staged = append(st.Staged, e1)
				}
				if e2.Code != 0 {
					st.Unstaged = append(st.Unstaged, e2)
				}
			}
		case '?':
			if len(rec) < 3 || rec[1] != ' ' {
				return nil, errStatus
			}
			n++
			if n > MaxEntries {
				st.Truncated = true
				continue
			}
			st.Untracked = append(st.Untracked, Entry{Path: string(rec[2:]), Code: '?'})
		case '!':
			// Ignored files were not asked for.
		default:
			return nil, errStatus
		}
	}
	return st, nil
}

// cutNUL splits data at the first NUL.
func cutNUL(data []byte) (field, rest []byte) {
	if i := bytes.IndexByte(data, 0); i >= 0 {
		return data[:i], data[i+1:]
	}
	return data, nil
}

// header reads a "# branch.x value" line.
func (st *Status) header(line string) error {
	key, val, ok := strings.Cut(strings.TrimPrefix(line, "# "), " ")
	if !ok {
		return nil // an unknown header without a value
	}
	switch key {
	case "branch.oid":
		if val == "(initial)" {
			st.Initial = true
		} else if len(val) > 64 {
			return errStatus
		} else {
			st.OID = val
		}
	case "branch.head":
		if val == "(detached)" {
			st.Detached = true
		} else {
			st.Branch = Printable(val)
		}
	case "branch.upstream":
		st.Upstream = Printable(val)
	case "branch.ab":
		a, b, ok := strings.Cut(val, " ")
		if !ok || len(a) < 2 || len(b) < 2 || a[0] != '+' || b[0] != '-' {
			return errStatus
		}
		ahead, err1 := strconv.Atoi(a[1:])
		behind, err2 := strconv.Atoi(b[1:])
		if err1 != nil || err2 != nil || ahead < 0 || behind < 0 {
			return errStatus
		}
		st.Ahead, st.Behind, st.HasAB = ahead, behind, true
	}
	return nil
}

// statusCode checks a letter of the XY field: '.' (unchanged) maps to 0.
func statusCode(c byte) (byte, bool) {
	switch c {
	case '.':
		return 0, true
	case 'M', 'A', 'D', 'R', 'C', 'T', 'U':
		return c, true
	}
	return 0, false
}

// parseChange reads an ordinary ("1"), renamed or copied ("2") or unmerged
// ("u") record. The fields before the path are separated by single spaces;
// the path is the rest and may have spaces.
func parseChange(rec, orig []byte) (staged, unstaged Entry, conflict bool, err error) {
	// "1 XY sub mH mI mW hH hI path": 8 fields, then the path.
	// "2 XY sub mH mI mW hH hI Xscore path": 9.
	// "u XY sub m1 m2 m3 mW h1 h2 h3 path": 10.
	fields := 8
	switch rec[0] {
	case '2':
		fields = 9
	case 'u':
		fields = 10
	}
	rest := rec
	var xy []byte
	for i := 0; i < fields; i++ {
		j := bytes.IndexByte(rest, ' ')
		if j < 0 {
			return staged, unstaged, false, errStatus
		}
		if i == 1 {
			xy = rest[:j]
		}
		rest = rest[j+1:]
	}
	if len(rest) == 0 || len(xy) != 2 {
		return staged, unstaged, false, errStatus
	}
	x, okx := statusCode(xy[0])
	y, oky := statusCode(xy[1])
	if !okx || !oky {
		return staged, unstaged, false, errStatus
	}
	path := string(rest)
	if rec[0] == 'u' {
		return Entry{Path: path, Code: 'U'}, Entry{}, true, nil
	}
	if x == 0 && y == 0 {
		return staged, unstaged, false, errStatus
	}
	o := string(orig)
	if x != 0 {
		staged = Entry{Path: path, Code: x}
		if x == 'R' || x == 'C' {
			staged.Orig = o
		}
	}
	if y != 0 {
		unstaged = Entry{Path: path, Code: y}
		if y == 'R' || y == 'C' {
			unstaged.Orig = o
		}
	}
	return staged, unstaged, false, nil
}

// Client works on one repository.
type Client struct {
	Runner
	// Root is the top of the work tree.
	Root string
	// GitDir is the git folder of the work tree ("" when unknown).
	GitDir string
	// Project is the folder the panel was opened on (Root or a folder in it);
	// paths PageZero makes must stay inside it.
	Project string
}

// Open finds the work tree that holds dir. It returns a *Error of KindNotRepo
// when dir is not inside one (or the repository is bare).
func Open(ctx context.Context, prog, dir string) (*Client, error) {
	r := Runner{Prog: prog, Dir: dir}
	res, err := r.Run(ctx, RunOpts{Limit: 16 << 10, ReadOnly: true}, "rev-parse", "--show-toplevel")
	if err != nil {
		var ge *Error
		if errors.As(err, &ge) && ge.Kind == KindOther && ge.Code != -1 {
			ge.Kind = KindNotRepo
		}
		return nil, err
	}
	top := strings.TrimRight(string(res.Stdout), "\r\n")
	if top == "" || strings.ContainsAny(top, "\x00\n") {
		return nil, &Error{Op: "rev-parse", Kind: KindNotRepo, Code: -1}
	}
	top = filepath.Clean(filepath.FromSlash(top))
	if !filepath.IsAbs(top) {
		return nil, &Error{Op: "rev-parse", Kind: KindOther, Code: -1, Msg: "git gave a relative top folder"}
	}
	c := &Client{Runner: Runner{Prog: prog, Dir: top}, Root: top, Project: top}
	if abs, err := filepath.Abs(dir); err == nil {
		if real, err := filepath.EvalSymlinks(abs); err == nil {
			c.Project = real
		}
	}
	if res, err := c.Run(ctx, RunOpts{Limit: 16 << 10, ReadOnly: true}, "rev-parse", "--absolute-git-dir"); err == nil {
		if g := filepath.Clean(filepath.FromSlash(strings.TrimRight(string(res.Stdout), "\r\n"))); filepath.IsAbs(g) {
			c.GitDir = g
		}
	}
	return c, nil
}

// Status reads the state of the work tree.
func (c *Client) Status(ctx context.Context) (*Status, error) {
	res, err := c.Run(ctx, RunOpts{Limit: maxStatusBytes, ReadOnly: true},
		"status", "--porcelain=v2", "-z", "--branch", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	if res.Truncated {
		return nil, &Error{Op: "status", Code: -1, Msg: "the list of changes is too big"}
	}
	st, err := ParseStatus(res.Stdout)
	if err != nil {
		return nil, &Error{Op: "status", Code: -1, Msg: "git printed a status PageZero cannot read"}
	}
	st.Operation = c.operation()
	if st.Operation == "rebase" {
		st.Replayed = c.replayed()
	}
	return st, nil
}

// maxReplayed bounds the commit count read from a rebase's state files.
const maxReplayed = 1 << 20

// replayed is the number of commits a rebase has finished before the current
// one: the number of the current commit (rebase-merge/msgnum, or
// rebase-apply/next) minus one. The files are tiny; anything else is 0.
func (c *Client) replayed() int {
	for _, f := range []string{filepath.Join("rebase-merge", "msgnum"), filepath.Join("rebase-apply", "next")} {
		b, err := readSmall(filepath.Join(c.GitDir, f), 32)
		if err != nil {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil || n < 2 || n > maxReplayed {
			return 0
		}
		return n - 1
	}
	return 0
}

// readSmall reads at most max bytes of a file.
func readSmall(path string, max int) ([]byte, error) {
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, max)
	n, err := f.Read(buf)
	if err != nil && n == 0 {
		return nil, err
	}
	return buf[:n], nil
}

// operation tells from the marker files in the git folder what is half done.
func (c *Client) operation() string {
	if c.GitDir == "" {
		return ""
	}
	for _, m := range []struct{ file, op string }{
		{"rebase-merge", "rebase"}, {"rebase-apply", "rebase"}, {"MERGE_HEAD", "merge"},
		{"CHERRY_PICK_HEAD", "cherry-pick"}, {"REVERT_HEAD", "revert"},
	} {
		if _, err := os.Stat(filepath.Join(c.GitDir, m.file)); err == nil {
			return m.op
		}
	}
	return ""
}

// Abort gives up the merge, rebase, cherry-pick or revert that is under way.
func (c *Client) Abort(ctx context.Context, op string) error {
	switch op {
	case "merge", "rebase", "cherry-pick", "revert":
		_, err := c.Run(ctx, RunOpts{}, op, "--abort")
		return err
	}
	return usage("abort", "nothing to abort")
}

// Continue finishes the operation under way once the conflicts are resolved
// and staged (the message of a merge is kept).
func (c *Client) Continue(ctx context.Context, op string) error {
	switch op {
	case "merge":
		_, err := c.Run(ctx, RunOpts{}, "commit", "--no-edit")
		return err
	case "rebase", "cherry-pick", "revert":
		_, err := c.Run(ctx, RunOpts{}, op, "--continue")
		return err
	}
	return usage("continue", "nothing to continue")
}
