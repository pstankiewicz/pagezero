package toolchain

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Default limits for Run.
const (
	DefaultTimeout   = 60 * time.Second
	DefaultMaxOutput = 1 << 20
)

// ErrTimeout is wrapped in the error of a run that exceeded its time limit.
var ErrTimeout = errors.New("tool timed out")

// RunOptions bounds a run. Zero values mean the defaults.
type RunOptions struct {
	Timeout   time.Duration // for the whole plan
	MaxOutput int           // bytes kept per step
}

// StepResult is the outcome of one command.
type StepResult struct {
	Command   Command
	Output    string // combined stdout and stderr, truncated to MaxOutput
	Truncated bool
	ExitCode  int // -1 when the process did not run to an exit
	Skipped   bool
}

// Result is the outcome of a plan.
type Result struct {
	Steps []StepResult
	// OK is true when every command that ran exited with status 0.
	OK bool
}

// Output returns the concatenated output of every step.
func (r Result) Output() string {
	s := ""
	for _, st := range r.Steps {
		s += st.Output
	}
	return s
}

// limitedBuffer keeps the first max bytes and discards the rest. It never
// returns a short write, so the child cannot block on a full pipe.
type limitedBuffer struct {
	buf       []byte
	max       int
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if room := b.max - len(b.buf); room > 0 {
		if len(p) > room {
			b.buf = append(b.buf, p[:room]...)
			b.truncated = true
		} else {
			b.buf = append(b.buf, p...)
		}
	} else if len(p) > 0 {
		b.truncated = true
	}
	return len(p), nil
}

// Run creates the plan's directories and runs its commands in order under ctx.
// A command that fails does not stop the following ones unless they have
// NeedsPrevious. The error is non-nil only when something could not run at all
// (cannot start, timeout, cancelled); a tool that merely exits with an error
// gives Result.OK == false and no error.
func Run(ctx context.Context, plan Plan, opts RunOptions) (Result, error) {
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	if opts.MaxOutput <= 0 {
		opts.MaxOutput = DefaultMaxOutput
	}
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	for _, d := range plan.Dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return Result{}, fmt.Errorf("toolchain: %w", err)
		}
	}
	res := Result{OK: true}
	for _, c := range plan.Steps {
		if c.NeedsPrevious && !res.OK {
			res.Steps = append(res.Steps, StepResult{Command: c, Skipped: true, ExitCode: -1})
			continue
		}
		if !filepath.IsAbs(c.Path) {
			return res, fmt.Errorf("toolchain: program path %q is not absolute", c.Path)
		}
		out := &limitedBuffer{max: opts.MaxOutput}
		cmd := exec.CommandContext(ctx, c.Path, c.Args...)
		cmd.Dir = c.Dir
		if len(c.Env) > 0 {
			cmd.Env = append(os.Environ(), c.Env...)
		}
		cmd.Stdout, cmd.Stderr = out, out
		cmd.WaitDelay = 2 * time.Second
		err := cmd.Run()
		st := StepResult{Command: c, Output: string(out.buf), Truncated: out.truncated, ExitCode: 0}
		res.Steps = append(res.Steps, st)
		last := &res.Steps[len(res.Steps)-1]
		if err != nil {
			res.OK = false
			var ee *exec.ExitError
			switch {
			case ctx.Err() != nil:
				last.ExitCode = -1
				if errors.Is(ctx.Err(), context.DeadlineExceeded) {
					return res, fmt.Errorf("toolchain: %s: %w after %s", filepath.Base(c.Path), ErrTimeout, opts.Timeout)
				}
				return res, ctx.Err()
			case errors.As(err, &ee):
				last.ExitCode = ee.ExitCode()
			default:
				last.ExitCode = -1
				return res, fmt.Errorf("toolchain: cannot run %s: %w", filepath.Base(c.Path), err)
			}
		}
	}
	return res, nil
}

// Diagnostics parses every step's output with adapter a.
func Diagnostics(a Adapter, res Result, m Mapper) []Diagnostic {
	var out []Diagnostic
	for _, st := range res.Steps {
		if st.Skipped {
			continue
		}
		out = append(out, a.Parse(st.Command.Tool, st.Output, m)...)
	}
	if len(out) > maxDiagnostics {
		out = out[:maxDiagnostics]
	}
	return out
}
