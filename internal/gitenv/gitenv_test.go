package gitenv

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestEnvironment(t *testing.T) {
	t.Setenv("GIT_DIR", "/nonexistent")
	t.Setenv("GIT_TERMINAL_PROMPT", "1")
	t.Setenv("GIT_EDITOR", "vim")
	env := Environ(true, true)
	has := map[string]bool{}
	for _, kv := range env {
		has[kv] = true
		if strings.HasPrefix(kv, "GIT_DIR=") {
			t.Errorf("GIT_DIR passed on: %s", kv)
		}
	}
	for _, want := range []string{"GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "GIT_EDITOR=true", "GIT_LITERAL_PATHSPECS=1"} {
		if !has[want] {
			t.Errorf("%s missing", want)
		}
	}
	// With the later entry winning, the user's value is gone for good.
	last := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		last[k] = v
	}
	if last["GIT_TERMINAL_PROMPT"] != "0" || last["GIT_EDITOR"] != "true" {
		t.Errorf("effective: %q %q", last["GIT_TERMINAL_PROMPT"], last["GIT_EDITOR"])
	}
	if has["GIT_OPTIONAL_LOCKS=0"] == false || len(Environ(false, true)) >= len(env) {
		t.Error("optional locks only for read-only calls")
	}
}

func TestConfig(t *testing.T) {
	rw := Config(false)
	ro := Config(true)
	for _, want := range []string{"core.fsmonitor=false", "protocol.ext.allow=never", "core.pager=cat"} {
		if !slices.Contains(rw, want) || !slices.Contains(ro, want) {
			t.Errorf("%s missing", want)
		}
	}
	hooks := "core.hooksPath=" + os.DevNull
	if slices.Contains(rw, hooks) {
		t.Error("a call the user starts must keep the hooks")
	}
	if !slices.Contains(ro, hooks) {
		t.Error("a read-only call must run no hooks")
	}
}

func TestReadOnlyArgs(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"diff -U3 -- a", "diff --no-ext-diff --no-textconv -U3 -- a"},
		{"show HEAD:./x", "show --no-ext-diff --no-textconv HEAD:./x"},
		{"log -z --max-count=5", "log --no-ext-diff --no-textconv -z --max-count=5"},
		{"diff --no-ext-diff -U3", "diff --no-ext-diff --no-textconv -U3"},
		{"rev-parse --show-toplevel", "rev-parse --show-toplevel"},
		{"status --porcelain=v2", "status --porcelain=v2"},
	} {
		got := strings.Join(ReadOnlyArgs(strings.Fields(c.in)), " ")
		if got != c.want {
			t.Errorf("%q: got %q, want %q", c.in, got, c.want)
		}
	}
	if len(ReadOnlyArgs(nil)) != 0 {
		t.Error("nil")
	}
}
