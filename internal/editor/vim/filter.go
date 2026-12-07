package vim

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// The commands the user types after "!" and ":!" run in the system shell
// ("sh -c" on Unix, "cmd /c" on Windows). They come from the keystrokes of
// the user and nowhere else: never from a project file. A command gets a
// time limit, and what it writes is capped and checked to be text before it
// reaches the buffer.

const (
	// ShellTimeout is how long a command may run.
	ShellTimeout = 10 * time.Second
	// maxShellInput caps the text sent to a filter, maxShellOutput what a
	// command may write (stdout and stderr each), maxShellCmd the command.
	maxShellInput  = 8 << 20
	maxShellOutput = 4 << 20
	maxShellCmd    = 4096
	// shellWaitDelay is how long after a kill the pipes are given before
	// they are closed (a grandchild may hold them open).
	shellWaitDelay = 500 * time.Millisecond
	// maxShellMsg caps the output ":!cmd" shows as a message.
	maxShellMsg = 2000
)

// ShellFunc runs the shell command line cmd in dir ("" for the current
// directory) with input on its stdin. It returns the stdout of the command
// and, when it did not succeed, what went wrong. It stops the command when
// ctx is done (MsgFilterCancelled).
type ShellFunc func(ctx context.Context, cmd, dir string, input []byte, timeout time.Duration) ([]byte, *ShellFail)

// ShellFail says why a command did not succeed.
type ShellFail struct {
	ID MsgID
	S  string
	N  int
	// Out is what the command wrote before it failed (capped).
	Out []byte
}

// capBuffer keeps the first max bytes written to it; past that it asks for
// the command to be stopped and drops the rest.
type capBuffer struct {
	buf    bytes.Buffer
	max    int
	over   bool
	cancel context.CancelFunc
}

func (c *capBuffer) Write(p []byte) (int, error) {
	if room := c.max - c.buf.Len(); len(p) > room {
		c.buf.Write(p[:max(room, 0)])
		if !c.over {
			c.over = true
			c.cancel()
		}
		return len(p), nil
	}
	return c.buf.Write(p)
}

// RunShell is the ShellFunc of the editor.
func RunShell(parent context.Context, cmdText, dir string, input []byte, timeout time.Duration) ([]byte, *ShellFail) {
	if len(input) > maxShellInput || len(cmdText) > maxShellCmd {
		return nil, &ShellFail{ID: MsgFilterTooBig}
	}
	if strings.IndexByte(cmdText, 0) >= 0 {
		return nil, &ShellFail{ID: MsgInvalidArgument, S: "NUL"}
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	cmd := shellCommand(ctx, cmdText)
	if dir != "" {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			cmd.Dir = dir
		}
	}
	cmd.WaitDelay = shellWaitDelay
	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}
	out := &capBuffer{max: maxShellOutput, cancel: cancel}
	errOut := &capBuffer{max: maxShellOutput, cancel: cancel}
	cmd.Stdout, cmd.Stderr = out, errOut
	err := cmd.Run()
	switch {
	case out.over || errOut.over:
		return nil, &ShellFail{ID: MsgFilterTooBig}
	case parent.Err() != nil:
		return nil, &ShellFail{ID: MsgFilterCancelled}
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return nil, &ShellFail{ID: MsgFilterTimeout, N: int(timeout / time.Second)}
	case err != nil:
		var ee *exec.ExitError
		msg := firstLine(errOut.buf.Bytes())
		if msg == "" {
			msg = firstLine(out.buf.Bytes())
		}
		if msg == "" {
			if errors.As(err, &ee) {
				msg = "exit status " + strconv.Itoa(ee.ExitCode())
			} else {
				msg = clip(err.Error(), 200)
			}
		}
		return nil, &ShellFail{ID: MsgFilterFailed, S: msg, Out: out.buf.Bytes()}
	}
	return out.buf.Bytes(), nil
}

// firstLine returns the first non-blank line of command output, cut short;
// invalid UTF-8 is replaced so the message is text.
func firstLine(b []byte) string {
	for len(b) > 0 {
		line := b
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			line, b = b[:i], b[i+1:]
		} else {
			b = nil
		}
		line = bytes.TrimSpace(line)
		if len(line) > 0 {
			if len(line) > 200 {
				line = line[:200]
			}
			return strings.ToValidUTF8(string(line), "�")
		}
	}
	return ""
}

// filterText checks the output of a command to be text and ends its lines
// with "\n" (CRLF and lone CR become LF). It reports false for NUL bytes and
// invalid UTF-8.
func filterText(out []byte) (string, bool) {
	if bytes.IndexByte(out, 0) >= 0 || !utf8.Valid(out) {
		return "", false
	}
	if bytes.IndexByte(out, '\r') < 0 {
		return string(out), true
	}
	var b strings.Builder
	b.Grow(len(out))
	for i := 0; i < len(out); i++ {
		c := out[i]
		if c == '\r' {
			if i+1 < len(out) && out[i+1] == '\n' {
				continue // the "\n" follows
			}
			c = '\n'
		}
		b.WriteByte(c)
	}
	return b.String(), true
}

// expandBang replaces an unescaped "!" in the command with the last command
// ("\!" is a literal "!"), as Vim does. It reports false when there is no
// last command to put in.
func expandBang(arg, last string) (string, bool) {
	if !strings.Contains(arg, "!") {
		return arg, true
	}
	var b strings.Builder
	for i := 0; i < len(arg) && b.Len() <= maxShellCmd; i++ {
		switch {
		case arg[i] == '\\' && i+1 < len(arg) && arg[i+1] == '!':
			b.WriteByte('!')
			i++
		case arg[i] == '!':
			if last == "" {
				return "", false
			}
			b.WriteString(last)
		default:
			b.WriteByte(arg[i])
		}
	}
	return b.String(), true
}
