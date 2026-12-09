package extools

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"pagezero/internal/settings"
)

// ErrNoCurl is returned when the system has no curl program. macOS, Windows
// 10 (1803) and later and almost every Linux have one.
var ErrNoCurl = errors.New("curl was not found; download the file by hand from the address shown")

// CurlArgs are the arguments of a download: https only, also for every
// redirect, at most ten redirects, a size limit, a time limit, an error for
// an HTTP error status, no configuration file (-q must come first) and the
// body on standard output. The address is the last argument, after "--",
// so it can never be read as an option.
func CurlArgs(rawURL string, max int64) []string {
	return []string{
		"-q", "--silent", "--show-error", "--fail", "--location",
		"--proto", "=https", "--proto-redir", "=https",
		"--max-redirs", strconv.Itoa(maxRedirects),
		"--max-filesize", strconv.FormatInt(max, 10),
		"--max-time", strconv.Itoa(downloadTimeout),
		"--output", "-",
		"--", rawURL,
	}
}

// Curl returns the Getter that runs the system's curl (found like every
// other program: PATH and the usual folders) with CurlArgs, without a
// shell. resolve may be nil.
func Curl(resolve func(name string) (string, error)) Getter {
	if resolve == nil {
		resolve = func(name string) (string, error) { return settings.Resolve("", name) }
	}
	return func(ctx context.Context, rawURL string, max int64) (io.ReadCloser, error) {
		if CheckURL(rawURL) != nil {
			return nil, ErrNotHTTPS
		}
		exe, err := resolve("curl")
		if err != nil {
			return nil, ErrNoCurl
		}
		ctx, cancel := context.WithCancel(ctx)
		cmd := exec.CommandContext(ctx, exe, CurlArgs(rawURL, max)...)
		cmd.WaitDelay = 2 * time.Second
		stderr := &capWriter{max: 2048}
		cmd.Stderr = stderr
		out, err := cmd.StdoutPipe()
		if err != nil {
			cancel()
			return nil, err
		}
		if err := cmd.Start(); err != nil {
			cancel()
			return nil, err
		}
		return &curlBody{r: out, cmd: cmd, cancel: cancel, stderr: stderr}, nil
	}
}

// curlBody reads curl's output; at the end of it the exit status of curl
// becomes the read error, so a refused redirect or an HTTP error is not
// taken for a short file.
type curlBody struct {
	r      io.Reader
	cmd    *exec.Cmd
	cancel context.CancelFunc
	stderr *capWriter
	once   sync.Once
	err    error
}

func (b *curlBody) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if err == io.EOF {
		if werr := b.wait(); werr != nil {
			return n, werr
		}
	}
	return n, err
}

func (b *curlBody) wait() error {
	b.once.Do(func() {
		if err := b.cmd.Wait(); err != nil {
			msg := firstLine(b.stderr.b.String())
			if msg == "" {
				msg = err.Error()
			}
			b.err = fmt.Errorf("curl: %s", msg)
		}
		b.cancel()
	})
	return b.err
}

// Close stops curl when the body was not read to the end.
func (b *curlBody) Close() error {
	b.cancel()
	_ = b.wait()
	return nil
}
