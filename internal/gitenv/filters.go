package gitenv

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"pagezero/internal/fsutil"
)

// MaxFilters is how many filter drivers a repository may name before the
// IDE refuses its automatic git calls. Past it the IDE would have to run
// unfiltered, which is the thing the switch-off exists to prevent.
const MaxFilters = 64

// maxConfigList caps what "git config --get-regexp" may print.
const maxConfigList = 256 << 10

// ErrTooManyFilters and ErrUnsafeFilter are why FilterArgs refuses.
var (
	ErrTooManyFilters = errors.New("the repository configures too many filter drivers")
	ErrUnsafeFilter   = errors.New("the repository names a filter driver that cannot be switched off")
)

type filterEntry struct {
	sig  string
	args []string
	err  error
}

var (
	filterMu    sync.Mutex
	filterCache = map[string]filterEntry{}
)

// FilterArgs returns the "-c" arguments that switch off every filter driver
// (filter.<name>.clean, .smudge, .process) named in the configuration git
// sees from dir, for the read-only calls. A filter is a program the
// repository's own .git/config (which can come in a zip) names and that
// status, diff and the like run through .gitattributes. An empty command
// means "no filter" to git, and required=false keeps git from failing for
// the missing one. Calls the user starts do not use this.
//
// The names come from one "git config" call, which runs no filter. The answer
// is cached per repository while .git/config keeps its size and mtime, so
// polling does not double the process count. prep, when not nil, adjusts the
// command before it starts (hides the console window on Windows).
func FilterArgs(ctx context.Context, prog, dir string, prep func(*exec.Cmd)) ([]string, error) {
	key, sig := configSignature(dir)
	if key != "" {
		filterMu.Lock()
		e, ok := filterCache[key]
		filterMu.Unlock()
		if ok && e.sig == sig {
			return e.args, e.err
		}
	}
	names, err := listFilters(ctx, prog, dir, prep)
	var args []string
	if err == nil {
		args, err = filterArgs(names)
	}
	if key != "" && ctx.Err() == nil && (err == nil || errors.Is(err, ErrTooManyFilters) || errors.Is(err, ErrUnsafeFilter)) {
		filterMu.Lock()
		if len(filterCache) >= 64 {
			clear(filterCache)
		}
		filterCache[key] = filterEntry{sig: sig, args: args, err: err}
		filterMu.Unlock()
	}
	return args, err
}

func filterArgs(names []string) ([]string, error) {
	if len(names) > MaxFilters {
		return nil, fmt.Errorf("%w (%d, at most %d)", ErrTooManyFilters, len(names), MaxFilters)
	}
	args := make([]string, 0, len(names)*8)
	for _, n := range names {
		// "-c name=value" splits at the first "=", so such a name cannot be
		// set; running without the switch-off is not an option.
		if strings.ContainsAny(n, "=\n\r\x00") {
			return nil, fmt.Errorf("%w: %q", ErrUnsafeFilter, n)
		}
		for _, kv := range []string{".clean=", ".smudge=", ".process=", ".required=false"} {
			args = append(args, "-c", "filter."+n+kv)
		}
	}
	return args, nil
}

func listFilters(ctx context.Context, prog, dir string, prep func(*exec.Cmd)) ([]string, error) {
	args := []string{}
	if dir != "" {
		args = append(args, "-C", dir)
	}
	args = append(args, Config(true)...)
	args = append(args, "--no-pager", "config", "-z", "--get-regexp", `^filter\.`)
	cmd := exec.CommandContext(ctx, prog, args...)
	cmd.Env = Environ(true, false)
	cmd.WaitDelay = 2 * time.Second
	if prep != nil {
		prep(cmd)
	}
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	data, rerr := io.ReadAll(io.LimitReader(pipe, maxConfigList+1))
	if len(data) > maxConfigList {
		_ = cmd.Process.Kill()
	}
	_ = cmd.Wait() // exit 1 is "no match", other failures fail the real call too
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if rerr != nil {
		return nil, rerr
	}
	if len(data) > maxConfigList {
		return nil, fmt.Errorf("%w (list over %d bytes)", ErrTooManyFilters, maxConfigList)
	}
	return ParseFilterNames(data), nil
}

// ParseFilterNames reads the "key\nvalue\0" records of "git config -z
// --get-regexp" and returns the distinct driver names of the filter.<name>.<var>
// keys, in first-seen order. A name may hold dots; the variable is what
// follows the last one.
func ParseFilterNames(data []byte) []string {
	var names []string
	seen := map[string]bool{}
	for len(data) > 0 {
		rec := data
		if i := bytes.IndexByte(data, 0); i >= 0 {
			rec, data = data[:i], data[i+1:]
		} else {
			data = nil
		}
		key := rec
		if i := bytes.IndexByte(rec, '\n'); i >= 0 {
			key = rec[:i]
		}
		k := string(key)
		if len(k) < len("filter.a.b") || !strings.EqualFold(k[:7], "filter.") {
			continue
		}
		rest := k[7:]
		dot := strings.LastIndexByte(rest, '.')
		if dot <= 0 {
			continue // filter.<var> without a name: not a driver
		}
		name := rest[:dot]
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	return names
}

// configSignature finds the repository above dir and returns a cache key and
// the size and mtime of its config files. An empty key means "no cache".
func configSignature(dir string) (key, sig string) {
	if dir == "" {
		return "", ""
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", ""
	}
	for d := abs; ; {
		g := filepath.Join(d, ".git")
		fi, err := os.Stat(g)
		if err == nil {
			gitDir, common := g, g
			if !fi.IsDir() {
				gitDir = readGitFile(g, d)
				if gitDir == "" {
					return "", ""
				}
				common = gitDir
				if b, err := os.ReadFile(filepath.Join(gitDir, "commondir")); err == nil && len(b) < 4096 {
					c := strings.TrimSpace(string(b))
					if !filepath.IsAbs(c) {
						c = filepath.Join(gitDir, c)
					}
					common = c
				}
			}
			var sb strings.Builder
			for _, f := range []string{filepath.Join(common, "config"), filepath.Join(gitDir, "config.worktree")} {
				if st, err := os.Stat(f); err == nil {
					sb.WriteString(strconv.FormatInt(st.Size(), 10) + "@" + strconv.FormatInt(st.ModTime().UnixNano(), 10) + ";")
				} else {
					sb.WriteString("-;")
				}
			}
			return common + "|" + gitDir, sb.String()
		}
		parent := filepath.Dir(d)
		if parent == d {
			return "", ""
		}
		d = parent
	}
}

// readGitFile returns the directory a ".git" file ("gitdir: path") points at.
func readGitFile(path, base string) string {
	f, err := fsutil.OpenRegular(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, 4096))
	rest, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir:")
	if !ok {
		return ""
	}
	p := strings.TrimSpace(rest)
	if p == "" {
		return ""
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(base, p)
	}
	return p
}
