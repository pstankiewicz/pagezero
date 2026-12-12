package extools

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCurlArgs(t *testing.T) {
	got := strings.Join(CurlArgs("https://example.org/a.zip", 1000), " ")
	for _, want := range []string{"--proto =https", "--proto-redir =https", "--max-redirs 10", "--max-filesize 1000", "--fail", "-- https://example.org/a.zip"} {
		if !strings.Contains(got, want) {
			t.Errorf("args %q lack %q", got, want)
		}
	}
	if !strings.HasPrefix(got, "-q ") || !strings.HasSuffix(got, "-- https://example.org/a.zip") {
		t.Errorf("-q must be first and the address last: %q", got)
	}
}

// fakeCurl is a script standing for curl: it prints body and exits with code.
func fakeCurl(t *testing.T, body string, code int, stderr string) func(string) (string, error) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "curl")
	script := "#!/bin/sh\nprintf '%s' '" + body + "'\nprintf '%s\\n' '" + stderr + "' >&2\nexit " + string(rune('0'+code)) + "\n"
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return func(string) (string, error) { return p, nil }
}

func TestCurlGetter(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script stands for curl")
	}
	dir := t.TempDir()
	ctx := context.Background()
	body := "hello"
	if err := Fetch(ctx, Curl(fakeCurl(t, body, 0, "")), "https://x.org/a", sum([]byte(body)), 5, 100, filepath.Join(dir, "a"), nil); err != nil {
		t.Errorf("good download: %v", err)
	}
	// curl refused (a redirect to http, an HTTP error): its message, not a short file.
	err := Fetch(ctx, Curl(fakeCurl(t, "", 1, "curl: (1) Protocol \"http\" disabled")), "https://x.org/a", sum([]byte(body)), 5, 100, filepath.Join(dir, "b"), nil)
	if err == nil || !strings.Contains(err.Error(), "Protocol") {
		t.Errorf("refused redirect: %v", err)
	}
	// More than the cap: stopped, refused.
	if err := Fetch(ctx, Curl(fakeCurl(t, strings.Repeat("x", 300), 0, "")), "https://x.org/a", sum([]byte(body)), 0, 100, filepath.Join(dir, "c"), nil); !errors.Is(err, ErrTooLarge) {
		t.Errorf("cap: %v", err)
	}
	if _, err := Curl(func(string) (string, error) { return "", errors.New("no") })(ctx, "https://x.org/a", 1); !errors.Is(err, ErrNoCurl) {
		t.Errorf("no curl: %v", err)
	}
	if _, err := Curl(fakeCurl(t, "", 0, ""))(ctx, "http://x.org/a", 1); !errors.Is(err, ErrNotHTTPS) {
		t.Errorf("http: %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("failed downloads left files: %v", entries)
	}
}
