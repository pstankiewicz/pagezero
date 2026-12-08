// Package gitrepo is the Git client of PageZero: it runs the user's own git
// program (settings tools.git) and parses what it prints. There is no git
// library and no credential store here: git asks its own credential helpers,
// ssh agent or keychain, and a git that needs to ask the user something
// fails at once (GIT_TERMINAL_PROMPT=0, no controlling terminal) with a
// message the window shows.
//
// Every command is started with an argument list, never through a shell.
// Paths and ref names come in through the validators of this package and
// follow a "--" separator; outputs are capped and parsed in one pass with
// hand-written scanners (porcelain v2 with -z).
package gitrepo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Limits of one git call.
const (
	// LocalTimeout bounds a command that does not use the network.
	LocalTimeout = 30 * time.Second
	// NetworkTimeout bounds fetch, pull and push.
	NetworkTimeout = 2 * time.Minute
	// CloneTimeout bounds a clone.
	CloneTimeout = 15 * time.Minute

	// DefaultLimit is how much standard output is kept.
	DefaultLimit = 4 << 20
	// maxStderr is how much of the error output is read.
	maxStderr = 16 << 10
	// maxMessage is how long the message of an Error may be.
	maxMessage      = 1500
	maxMessageLines = 12
)

// Kind classifies a failure so the window can say what to do about it.
type Kind uint8

const (
	// KindOther is any failure git reports.
	KindOther Kind = iota
	// KindAuth: git needed a user name, a password or a key it could not
	// get without asking. PageZero never asks; see the manual for how to set
	// up a credential helper or ssh.
	KindAuth
	// KindTimeout: git ran for too long and was stopped.
	KindTimeout
	// KindCanceled: the user cancelled.
	KindCanceled
	// KindNoGit: there is no git program.
	KindNoGit
	// KindNotRepo: the folder is not in a repository.
	KindNotRepo
	// KindHostKey: ssh does not know the host of the remote (or its key
	// changed) and cannot ask, as there is no terminal.
	KindHostKey
	// KindUsage: the input was refused before git ran (a path, a ref name,
	// an empty message).
	KindUsage
)

// Error is a failed git command. Msg is what git said, cleaned and capped.
type Error struct {
	Op   string // the git command, "push"
	Kind Kind
	Code int // the exit code, -1 when git did not exit by itself
	Msg  string
	// Reason names what a KindUsage input was refused for ("path", "ref",
	// "hash", "clone", "commit", "no_remote", "detached", "name"); the window
	// translates it.
	Reason string
}

func (e *Error) Error() string {
	if e.Msg == "" {
		return "git " + e.Op + " failed"
	}
	return "git " + e.Op + ": " + e.Msg
}

// IsKind reports whether err is a *Error of the kind k.
func IsKind(err error, k Kind) bool {
	var ge *Error
	return errors.As(err, &ge) && ge.Kind == k
}

func usage(op, format string, args ...any) error {
	return &Error{Op: op, Kind: KindUsage, Code: -1, Reason: op, Msg: fmt.Sprintf(format, args...)}
}

// Runner starts git in Dir.
type Runner struct {
	// Prog is the path of the git program ("" for none).
	Prog string
	// Dir is the working directory of every command (git -C Dir).
	Dir string
}

// RunOpts tunes one call.
type RunOpts struct {
	// Stdin is given to git on its standard input; empty for none.
	Stdin string
	// Limit caps the standard output kept; 0 means DefaultLimit.
	Limit int
	// Timeout bounds the call; 0 means LocalTimeout.
	Timeout time.Duration
	// Literal makes git read the paths of the command line literally.
	Literal bool
	// ReadOnly keeps git from taking optional locks (status must not fight
	// with the user's own git).
	ReadOnly bool
	// OKCodes are exit codes besides 0 that are not failures.
	OKCodes []int
	// Config are "key=value" settings given to this one call (git -c), after
	// the fixed ones. Only literals of this package go here, never user text.
	Config []string
}

// Result is the output of a call.
type Result struct {
	Stdout []byte
	// Truncated says the output was longer than the limit.
	Truncated bool
	Stderr    string
}

// dropEnv are variables that would send git somewhere other than Dir.
var dropEnv = []string{
	"GIT_DIR=", "GIT_WORK_TREE=", "GIT_INDEX_FILE=", "GIT_OBJECT_DIRECTORY=", "GIT_NAMESPACE=",
	"GIT_COMMON_DIR=", "GIT_ALTERNATE_OBJECT_DIRECTORIES=", "GIT_CEILING_DIRECTORIES=",
	"GIT_PREFIX=", "GIT_EXTERNAL_DIFF=", "GIT_PAGER=", "GIT_EDITOR=", "GIT_SEQUENCE_EDITOR=",
}

// environ is the environment of git: the user's own (credential helpers, ssh
// agent, proxies and the config of the user all work through it) with the
// variables that would redirect git removed, and the ones that make it
// non-interactive added.
func environ(readOnly, literal bool) []string {
	var env []string
next:
	for _, kv := range os.Environ() {
		for _, d := range dropEnv {
			if len(kv) >= len(d) && strings.EqualFold(kv[:len(d)], d) {
				continue next
			}
		}
		env = append(env, kv)
	}
	env = append(env,
		"GIT_TERMINAL_PROMPT=0", // never wait for a password on a terminal
		"GIT_PAGER=cat", "GIT_EDITOR=true", "GIT_SEQUENCE_EDITOR=true", "GIT_MERGE_AUTOEDIT=no",
		"LC_ALL=C",
	)
	if readOnly {
		env = append(env, "GIT_OPTIONAL_LOCKS=0")
	}
	if literal {
		// A path is a path, never a glob or a magic pathspec. Only for the
		// commands that are given paths: git runs its own pathspecs (stash,
		// clean) through the same variable.
		env = append(env, "GIT_LITERAL_PATHSPECS=1")
	}
	return env
}

// Run runs git with args. A failure is a *Error. The result is valid also
// when err is not nil (what git printed before it failed).
func (r Runner) Run(ctx context.Context, o RunOpts, args ...string) (Result, error) {
	op := ""
	if len(args) > 0 {
		op = args[0]
	}
	if r.Prog == "" {
		return Result{}, &Error{Op: op, Kind: KindNoGit, Code: -1}
	}
	limit := o.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	timeout := o.Timeout
	if timeout <= 0 {
		timeout = LocalTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// core.fsmonitor and the pager would start programs named by the
	// repository's own configuration; protocol.ext is the transport that
	// runs a command named by a URL.
	full := make([]string, 0, len(args)+12)
	full = append(full, "-c", "core.fsmonitor=false", "-c", "core.pager=cat", "-c", "color.ui=false",
		"-c", "core.quotepath=off", "-c", "protocol.ext.allow=never", "--no-pager")
	for _, kv := range o.Config {
		full = append(full, "-c", kv)
	}
	if r.Dir != "" {
		full = append(full, "-C", r.Dir)
	}
	full = append(full, args...)

	cmd := exec.CommandContext(ctx, r.Prog, full...)
	cmd.Env = environ(o.ReadOnly, o.Literal)
	if o.Stdin != "" {
		cmd.Stdin = strings.NewReader(o.Stdin)
	}
	var errBuf cappedBuffer
	errBuf.max = maxStderr
	cmd.Stderr = &errBuf
	cmd.WaitDelay = 2 * time.Second
	configure(cmd)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return Result{}, &Error{Op: op, Code: -1, Msg: err.Error()}
	}
	if err := cmd.Start(); err != nil {
		if ctx.Err() != nil {
			return Result{}, ctxError(ctx, op, "")
		}
		return Result{}, &Error{Op: op, Kind: KindNoGit, Code: -1, Msg: err.Error()}
	}
	data, rerr := io.ReadAll(io.LimitReader(pipe, int64(limit)+1))
	res := Result{Stdout: data}
	if len(data) > limit {
		res.Stdout, res.Truncated = data[:limit], true
		_ = cmd.Process.Kill() // do not drain what nobody wants
	}
	werr := cmd.Wait()
	res.Stderr = errBuf.String()

	switch {
	case ctx.Err() != nil:
		return res, ctxError(ctx, op, res.Stderr)
	case rerr != nil:
		return res, &Error{Op: op, Code: -1, Msg: rerr.Error()}
	case res.Truncated:
		return res, nil // killed by us; the caller sees Truncated
	case werr == nil:
		return res, nil
	}
	var ee *exec.ExitError
	if !errors.As(werr, &ee) {
		return res, &Error{Op: op, Code: -1, Msg: werr.Error()}
	}
	code := ee.ExitCode()
	for _, ok := range o.OKCodes {
		if code == ok {
			return res, nil
		}
	}
	msg := Clean(res.Stderr)
	if msg == "" {
		msg = Clean(string(res.Stdout)) // some commands explain themselves on stdout
	}
	return res, &Error{Op: op, Kind: classify(res.Stderr), Code: code, Msg: msg}
}

// ctxError is the failure of a call whose context ended.
func ctxError(ctx context.Context, op, stderr string) error {
	kind := KindCanceled
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		kind = KindTimeout
	}
	return &Error{Op: op, Kind: kind, Code: -1, Msg: Clean(stderr)}
}

// classify tells from git's own words whether it failed for lack of a
// credential. The strings are the ones of git, curl and ssh with LC_ALL=C.
func classify(stderr string) Kind {
	l := strings.ToLower(stderr)
	if strings.Contains(l, "host key verification failed") {
		return KindHostKey
	}
	for _, s := range authMarks {
		if strings.Contains(l, s) {
			return KindAuth
		}
	}
	return KindOther
}

var authMarks = []string{
	"terminal prompts disabled",
	"could not read username",
	"could not read password",
	"authentication failed",
	"invalid username or password",
	"permission denied (publickey",
	"no anonymous write access",
	"http basic: access denied",
	"the requested url returned error: 401",
	"the requested url returned error: 403",
}

// Clean makes a text from a process fit for the window: no control
// characters but newlines, at most maxMessageLines lines and maxMessage bytes.
func Clean(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n") // progress lines
	var b strings.Builder
	lines := 0
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimRight(line, " \t")
		if line == "" {
			continue
		}
		if lines == maxMessageLines || b.Len() >= maxMessage {
			b.WriteString("\n...")
			break
		}
		if lines > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(Printable(line))
		lines++
	}
	out := b.String()
	if len(out) > maxMessage+8 {
		out = strings.ToValidUTF8(out[:maxMessage], "?") + "..."
	}
	return out
}

// Printable replaces what must not reach the screen (control characters,
// invalid UTF-8) with "?"; tabs stay.
func Printable(s string) string {
	clean := true
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 && s[i] != '\t' || s[i] == 0x7f || s[i] >= 0x80 {
			clean = false
			break
		}
	}
	if clean {
		return s
	}
	s = strings.ToValidUTF8(s, "?")
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return r
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0):
			return '?'
		}
		return r
	}, s)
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
