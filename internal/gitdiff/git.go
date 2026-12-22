package gitdiff

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"pagezero/internal/fsutil"
	"pagezero/internal/gitenv"
)

// Status says what became of an attempt to read a file at HEAD.
type Status uint8

const (
	// StatusOK: Text is the content of the file at HEAD.
	StatusOK Status = iota
	// StatusNoGit: there is no git program.
	StatusNoGit
	// StatusNotRepo: the file is not inside a git work tree.
	StatusNotRepo
	// StatusUntracked: the file is not in HEAD (new file, or no commit yet).
	StatusUntracked
	// StatusTooBig: the file at HEAD is over MaxBytes.
	StatusTooBig
	// StatusError: git failed in another way (timeout, odd output).
	StatusError
)

// Limits of one git call.
const (
	// Timeout bounds one git process.
	Timeout = 5 * time.Second
	// maxStderr is how much of the error output is kept.
	maxStderr = 4 << 10
	// maxMeta bounds the output of rev-parse (two paths).
	maxMeta = 16 << 10
)

// Base is the text of a file at HEAD, as git has it (it may have CRLF).
type Base struct {
	Text   string
	Status Status
	// GitDir is the absolute git directory of the repository ("" unless the
	// file is in a repository); the stamp of HEAD is taken from it.
	GitDir string
}

// Fetch reads the content of the file abs at HEAD with the git program prog
// (an absolute path, or "" for none). It runs `git rev-parse` and `git show`
// in the directory of the file, so the path needs no translation (spaces,
// drive letters and backslashes stay out of git's way), and never blocks for
// longer than Timeout. Output is capped.
func Fetch(ctx context.Context, prog, abs string) Base {
	if prog == "" {
		return Base{Status: StatusNoGit}
	}
	dir, name := filepath.Split(abs)
	if dir == "" || name == "" {
		return Base{Status: StatusNotRepo}
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return Base{Status: StatusNotRepo}
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()

	out, ok, err := run(ctx, prog, dir, maxMeta, "rev-parse", "--show-toplevel", "--absolute-git-dir")
	if err != nil {
		return Base{Status: StatusError}
	}
	if !ok {
		return Base{Status: StatusNotRepo}
	}
	lines := strings.Split(strings.TrimRight(string(out), "\r\n"), "\n")
	if len(lines) != 2 || lines[1] == "" {
		return Base{Status: StatusNotRepo} // a bare repository has no work tree
	}
	gitDir := filepath.Clean(filepath.FromSlash(strings.TrimRight(lines[1], "\r")))
	if !filepath.IsAbs(gitDir) {
		return Base{Status: StatusError}
	}

	// "HEAD:./name" is relative to the directory git runs in.
	data, ok, err := run(ctx, prog, dir, MaxBytes+1, "show", "HEAD:./"+name)
	switch {
	case err != nil:
		return Base{Status: StatusError, GitDir: gitDir}
	case !ok:
		return Base{Status: StatusUntracked, GitDir: gitDir}
	case len(data) > MaxBytes:
		return Base{Status: StatusTooBig, GitDir: gitDir}
	}
	return Base{Text: string(data), Status: StatusOK, GitDir: gitDir}
}

// run starts git in dir with a fixed, quiet environment and returns at most
// limit bytes of its output. ok is false when git ran and exited with an
// error (not a repository, no such path in HEAD, ...); err when it could not
// be run or timed out. Standard error is kept only to the first maxStderr
// bytes and dropped.
func run(ctx context.Context, prog, dir string, limit int, args ...string) (out []byte, ok bool, err error) {
	// The shared settings keep the repository's own configuration from
	// starting programs (see gitenv).
	full := append([]string{"-C", dir}, gitenv.Config(true)...)
	// A filter driver named by the repository is a program: switch them off.
	fa, ferr := gitenv.FilterArgs(ctx, prog, dir, hideWindow)
	if ferr != nil {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		return nil, false, ferr
	}
	full = append(full, fa...)
	full = append(full, "--no-pager")
	full = append(full, gitenv.ReadOnlyArgs(args)...)
	cmd := exec.CommandContext(ctx, prog, full...)
	cmd.Env = gitenv.Environ(true, false)
	cmd.Stdin = nil
	var errBuf cappedBuffer
	errBuf.max = maxStderr
	cmd.Stderr = &errBuf
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, false, err
	}
	cmd.WaitDelay = time.Second
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		return nil, false, err
	}
	data, rerr := io.ReadAll(io.LimitReader(pipe, int64(limit)))
	if rerr == nil && len(data) >= limit {
		// Over the cap: stop git instead of draining the pipe.
		_ = cmd.Process.Kill()
	}
	werr := cmd.Wait()
	if ctx.Err() != nil {
		return nil, false, ctx.Err()
	}
	if rerr != nil {
		return nil, false, rerr
	}
	if len(data) >= limit {
		return data, true, nil // the caller sees len(data) > its own cap
	}
	var ee *exec.ExitError
	if werr != nil {
		if errors.As(werr, &ee) {
			return nil, false, nil
		}
		return nil, false, werr
	}
	return data, true, nil
}

// cappedBuffer keeps the first max bytes written to it.
type cappedBuffer struct {
	bytes.Buffer
	max int
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	if room := c.max - c.Len(); room > 0 {
		c.Buffer.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

// Stamp identifies the state of HEAD cheaply: the modification times and
// sizes of the files that change when a commit is made or another branch is
// checked out. Two equal stamps mean HEAD did not move.
type Stamp struct{ head, ref, packed fileStamp }

type fileStamp struct {
	mod  int64
	size int64
}

func stampOf(path string) fileStamp {
	st, err := os.Stat(path)
	if err != nil {
		return fileStamp{}
	}
	return fileStamp{st.ModTime().UnixNano(), st.Size()}
}

// StampOf takes the stamp of the repository with the git directory gitDir:
// HEAD, the branch file HEAD points to and packed-refs (the last two live in
// the common directory of a linked work tree). It reads a few bytes and does
// three stats; it is meant to be called on demand, never in a loop.
func StampOf(gitDir string) Stamp {
	var s Stamp
	if gitDir == "" {
		return s
	}
	headPath := filepath.Join(gitDir, "HEAD")
	s.head = stampOf(headPath)
	common := gitDir
	if b := readSmall(filepath.Join(gitDir, "commondir")); b != "" {
		if filepath.IsAbs(b) {
			common = filepath.Clean(b)
		} else {
			common = filepath.Join(gitDir, b)
		}
	}
	if ref, ok := strings.CutPrefix(readSmall(headPath), "ref:"); ok {
		ref = strings.TrimSpace(ref)
		// A ref name never has "..", and the path stays under the git dir.
		if ref != "" && !strings.Contains(ref, "..") && !filepath.IsAbs(ref) {
			s.ref = stampOf(filepath.Join(common, filepath.FromSlash(ref)))
		}
	}
	s.packed = stampOf(filepath.Join(common, "packed-refs"))
	return s
}

// readSmall returns the first line of a small file, "" when it cannot be
// read.
func readSmall(path string) string {
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	var buf [512]byte
	n, _ := io.ReadFull(f, buf[:])
	line, _, _ := strings.Cut(string(buf[:n]), "\n")
	return strings.TrimSpace(line)
}
