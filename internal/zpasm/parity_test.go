package zpasm

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// dirSource reads sources from a folder on disk.
type dirSource string

func (d dirSource) ReadFile(name string) ([]byte, error) {
	return os.ReadFile(filepath.Join(string(d), filepath.FromSlash(name)))
}

func findTool(t *testing.T, names ...string) string {
	t.Helper()
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
		for _, dir := range []string{"/opt/homebrew/bin", "/usr/local/bin"} {
			p := filepath.Join(dir, n)
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	return ""
}

// runExternal assembles entry in dir with the real tool and returns the PRG.
func runExternal(t *testing.T, d Dialect, tool, dir, entry string) ([]byte, string, bool) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.prg")
	var cmd *exec.Cmd
	if d == ACME {
		cmd = exec.Command(tool, "--format", "cbm", "-o", out, entry)
	} else {
		cmd = exec.Command(tool, "-q", "--cbm-prg", "-o", out, entry)
	}
	cmd.Dir = dir
	msg, err := cmd.CombinedOutput()
	if err != nil {
		return nil, string(msg), false
	}
	b, rerr := os.ReadFile(out)
	if rerr != nil {
		return nil, string(msg), false
	}
	return b, string(msg), true
}

func parityDir(t *testing.T, d Dialect, subdir, toolName string) {
	tool := findTool(t, toolName)
	if tool == "" {
		t.Skipf("%s is not installed", toolName)
	}
	root := filepath.Join("testdata", "parity", subdir)
	files, _ := filepath.Glob(filepath.Join(root, "*.asm"))
	if len(files) == 0 {
		t.Fatalf("no parity sources in %s", root)
	}
	for _, f := range files {
		name := filepath.Base(f)
		t.Run(strings.TrimSuffix(name, ".asm"), func(t *testing.T) {
			want, toolMsg, toolOK := runExternal(t, d, tool, root, name)
			res := Assemble(Options{Dialect: d, Entry: name, Files: dirSource(root)})
			if strings.HasPrefix(name, "err_") {
				if toolOK {
					t.Fatalf("test bug: %s accepted %s", toolName, name)
				}
				if res.OK() {
					t.Fatalf("zpasm accepted %s that %s rejects:\n%s", name, toolName, toolMsg)
				}
				return
			}
			if !toolOK {
				t.Fatalf("test bug: %s rejects %s:\n%s", toolName, name, toolMsg)
			}
			if !res.OK() {
				t.Fatalf("zpasm errors:\n%s", diagText(res))
			}
			got := res.PRG()
			if !bytes.Equal(got, want) {
				t.Fatalf("output differs from %s\n%s", toolName, hexDiff(got, want))
			}
		})
	}
}

func diagText(r *Result) string {
	var sb strings.Builder
	for _, d := range r.Diagnostics {
		sb.WriteString(d.String())
		sb.WriteByte('\n')
	}
	return sb.String()
}

func hexDiff(got, want []byte) string {
	n := len(got)
	if len(want) < n {
		n = len(want)
	}
	first := -1
	for i := 0; i < n; i++ {
		if got[i] != want[i] {
			first = i
			break
		}
	}
	if first < 0 {
		first = n
	}
	lo := first - 8
	if lo < 0 {
		lo = 0
	}
	show := func(b []byte) string {
		hi := lo + 24
		if hi > len(b) {
			hi = len(b)
		}
		if lo > hi {
			return ""
		}
		return fmt.Sprintf("% x", b[lo:hi])
	}
	return fmt.Sprintf("lengths got %d want %d, first difference at offset %d\n got:  %s\n want: %s", len(got), len(want), first, show(got), show(want))
}

func TestParityACME(t *testing.T)   { parityDir(t, ACME, "acme", "acme") }
func TestParityTass64(t *testing.T) { parityDir(t, Tass64, "tass", "64tass") }
