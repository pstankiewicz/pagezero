package lsp

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
)

// stderrKeep is how much of a server's standard error is remembered, to say
// why it died.
const stderrKeep = 4 << 10

// Proc is a server process; it is an io.ReadWriteCloser over the server's
// standard output and input.
type Proc struct {
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    io.ReadCloser
	exited chan struct{}
	err    error // the result of Wait; valid after exited is closed

	mu   sync.Mutex
	tail []byte
}

// StartProc starts program with args in dir. The program is the caller's
// responsibility: it comes from the user's settings, never from a project.
func StartProc(program string, args []string, dir string) (*Proc, error) {
	cmd := exec.Command(program, args...)
	cmd.Dir = dir
	cmd.Env = os.Environ()
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	p := &Proc{cmd: cmd, in: in, out: out, exited: make(chan struct{})}
	cmd.Stderr = tailWriter{p}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	go func() {
		// Wait must not run before the output is read to the end, but our
		// reader may stop early; Close kills the process, so Wait returns.
		p.err = cmd.Wait()
		close(p.exited)
	}()
	return p, nil
}

type tailWriter struct{ p *Proc }

func (w tailWriter) Write(b []byte) (int, error) {
	w.p.mu.Lock()
	w.p.tail = append(w.p.tail, b...)
	if len(w.p.tail) > stderrKeep {
		w.p.tail = bytes.Clone(w.p.tail[len(w.p.tail)-stderrKeep:])
	}
	w.p.mu.Unlock()
	return len(b), nil
}

// Read reads the server's standard output.
func (p *Proc) Read(b []byte) (int, error) { return p.out.Read(b) }

// Write writes to the server's standard input.
func (p *Proc) Write(b []byte) (int, error) { return p.in.Write(b) }

// Close stops the server for good: standard input is closed and the process
// killed (a polite shutdown is the caller's business, before Close).
func (p *Proc) Close() error {
	p.in.Close()
	if p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
	return nil
}

// Exited is closed when the process has ended.
func (p *Proc) Exited() <-chan struct{} { return p.exited }

// ExitErr is how the process ended; valid after Exited is closed.
func (p *Proc) ExitErr() error { return p.err }

// StderrTail returns the last lines the server printed on its standard error.
func (p *Proc) StderrTail() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := strings.TrimSpace(string(p.tail))
	if len(s) > 400 {
		s = s[len(s)-400:]
	}
	return strings.ToValidUTF8(s, "?")
}
