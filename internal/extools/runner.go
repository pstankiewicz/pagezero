package extools

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"pagezero/internal/settings"
)

// Limits of the install log.
const (
	MaxLogLines   = 2000
	MaxLogLineLen = 400
)

// Log is the text of the install log pane: a capped list of lines that a
// running install writes to (it is an io.Writer) and the window reads. The
// oldest lines go first when it is full. A carriage return starts the line
// again (progress bars), control characters are dropped, and nothing in it
// grows without bound. Safe for one writer and any number of readers.
type Log struct {
	mu      sync.Mutex
	lines   []string
	cur     []byte
	dropped int
	seq     uint64
	// The bytes of the running download and its size (0: not known), for a
	// progress bar.
	got, size int64
	// Notify is called (without the lock) after each write; the window
	// uses it to repaint.
	Notify func()
}

// ReportBytes records how far a download is: n bytes of total (0: not
// known). Fetch calls it on the writer it reports to.
func (l *Log) ReportBytes(n, total int64) {
	l.mu.Lock()
	l.got, l.size = max(n, 0), max(total, 0)
	l.mu.Unlock()
}

// Bytes returns the progress of the running download: the bytes so far and
// its size (0: not known or no download).
func (l *Log) Bytes() (n, total int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.got, l.size
}

// Write adds output.
func (l *Log) Write(p []byte) (int, error) {
	l.mu.Lock()
	for _, c := range p {
		switch {
		case c == '\n':
			l.push()
		case c == '\r':
			l.cur = l.cur[:0]
		case c == '\t':
			if len(l.cur) < MaxLogLineLen {
				l.cur = append(l.cur, ' ')
			}
		case c < 0x20 || c == 0x7f:
		default:
			if len(l.cur) < MaxLogLineLen {
				l.cur = append(l.cur, c)
			}
		}
	}
	l.seq++
	n := l.Notify
	l.mu.Unlock()
	if n != nil {
		n()
	}
	return len(p), nil
}

// Printf adds a line of PageZero's own.
func (l *Log) Printf(format string, args ...any) {
	fmt.Fprintf(l, format+"\n", args...)
}

func (l *Log) push() {
	l.lines = append(l.lines, strings.ToValidUTF8(string(l.cur), "?"))
	l.cur = l.cur[:0]
	if len(l.lines) > MaxLogLines {
		k := len(l.lines) - MaxLogLines
		l.dropped += k
		l.lines = append(l.lines[:0], l.lines[k:]...)
	}
}

// Lines returns a copy of the lines, with the unfinished last one, and a
// number that changes with every write.
func (l *Log) Lines() ([]string, uint64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := append([]string(nil), l.lines...)
	if len(l.cur) > 0 {
		out = append(out, strings.ToValidUTF8(string(l.cur), "?"))
	}
	return out, l.seq
}

// Text returns all lines joined, for Copy.
func (l *Log) Text() string {
	ls, _ := l.Lines()
	return strings.Join(ls, "\n")
}

// Reset empties the log.
func (l *Log) Reset() {
	l.mu.Lock()
	l.lines, l.cur, l.dropped = nil, l.cur[:0], 0
	l.got, l.size = 0, 0
	l.seq++
	l.mu.Unlock()
}

// ExecFunc starts a program (path, arguments) and waits for it, writing
// its stdout and stderr to out. Tests replace it with a fake.
type ExecFunc func(ctx context.Context, path string, args []string, out io.Writer) error

// Exec is the real ExecFunc: no shell, no input (a package manager that
// asks a question gets end of file and stops), and the output goes to out
// as it comes.
func Exec(ctx context.Context, path string, args []string, out io.Writer) error {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Stdin = nil
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = append(os.Environ(), "HOMEBREW_NO_ENV_HINTS=1", "HOMEBREW_NO_INSTALL_CLEANUP=1")
	return cmd.Run()
}

// ErrNotRunnable is returned for a recipe PageZero only shows (apt, dnf,
// Scoop) or one for another OS.
var ErrNotRunnable = errors.New("this install method is shown, not run")

// Runner runs the package manager recipes.
type Runner struct {
	Exec ExecFunc
	// Resolve finds the package manager ("brew", "winget"); nil means
	// settings.Resolve in PATH and the usual folders.
	Resolve func(name string) (string, error)
	GOOS    string
}

// Run runs every command of r in order, writing the output to log. It
// stops at the first command that fails.
func (rn Runner) Run(ctx context.Context, r Recipe, log *Log) error {
	if !r.Method.Runs() || r.Method == Download || (rn.GOOS != "" && r.OS != rn.GOOS) {
		return ErrNotRunnable
	}
	run := rn.Exec
	if run == nil {
		run = Exec
	}
	resolve := rn.Resolve
	if resolve == nil {
		resolve = func(name string) (string, error) { return settings.Resolve("", name) }
	}
	for _, argv := range r.Commands() {
		if len(argv) == 0 || argv[0] == "sudo" {
			return ErrNotRunnable
		}
		exe, err := resolve(argv[0])
		if err != nil {
			return fmt.Errorf("%s was not found: %w", argv[0], err)
		}
		log.Printf("$ %s", Display(argv))
		if err := run(ctx, exe, argv[1:], log); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("%s: %w", Display(argv), err)
		}
	}
	return nil
}
