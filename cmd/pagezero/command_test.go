package main

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"pagezero/internal/cli"
)

// Every command answers -h, --help and "help <command>" with its usage on
// standard output and exit code 0, without reading its input: stdin here is a
// pipe that never closes, so a server that started would hang.
func TestEveryCommandHelpNeverTouchesStdin(t *testing.T) {
	t.Setenv("LC_ALL", "en_US.UTF-8")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var cases [][]string
	for _, name := range cli.Commands {
		if name != "help" {
			cases = append(cases, []string{name, "--help"}, []string{name, "-h"}, []string{"help", name})
		}
	}
	cases = append(cases, []string{"help", "--help"}, []string{"help", "-h"}, []string{"help"})
	for _, args := range cases {
		pr, pw := io.Pipe() // never written to, never closed until the test ends
		type result struct {
			code     int
			out, err string
		}
		done := make(chan result, 1)
		go func() {
			var out, errOut bytes.Buffer
			code := runCommand(args, pr, &out, &errOut, "test")
			done <- result{code, out.String(), errOut.String()}
		}()
		select {
		case r := <-done:
			if r.code != cli.ExitOK || strings.TrimSpace(r.out) == "" || r.err != "" {
				t.Errorf("%v: code %d, stdout %q, stderr %q", args, r.code, r.out, r.err)
			}
		case <-time.After(2 * time.Second):
			t.Errorf("%v: still running after 2 s (reading stdin?)", args)
		}
		pw.Close()
	}
}

// An unknown flag of a server prints the usage on standard error and exits 2.
func TestServerUnknownFlagPrintsUsage(t *testing.T) {
	t.Setenv("LC_ALL", "en_US.UTF-8")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, name := range []string{"mcp", "lsp", "dap"} {
		var out, errOut bytes.Buffer
		code := runCommand([]string{name, "--bogus"}, strings.NewReader(""), &out, &errOut, "test")
		if code != cli.ExitUsage || out.Len() != 0 || !strings.Contains(errOut.String(), "usage: pagezero "+name) {
			t.Errorf("%s: code %d, stdout %q, stderr %q", name, code, out.String(), errOut.String())
		}
	}
}
