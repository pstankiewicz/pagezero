// Package testenv keeps tests away from the user's real PageZero files.
// A test binary that imports it (from a _test.go file) runs with HOME, the
// XDG folders, APPDATA, LOCALAPPDATA and USERPROFILE pointing into a fresh
// temporary folder, so os.UserConfigDir, os.UserCacheDir and os.UserHomeDir
// never reach the settings, the session or the Vim configuration of the
// person running the tests. Only tests import it.
package testenv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	prefix  = "pagezero-testenv-"
	rootEnv = "PAGEZERO_TESTENV_ROOT"
)

// Real is what the OS reported before the isolation: the folders tests must
// never touch. A field is empty when the OS had no answer.
var Real struct{ Config, Cache, Home string }

// Root is the temporary folder all the user folders of this test binary are in.
var Root string

func init() {
	Real.Config, _ = os.UserConfigDir()
	Real.Cache, _ = os.UserCacheDir()
	Real.Home, _ = os.UserHomeDir()

	// A child process (a test binary run as a fake tool) inherits the
	// isolation of its parent and makes no folder of its own.
	if r := os.Getenv(rootEnv); r != "" {
		Root = r
		return
	}
	removeStale()
	root, err := os.MkdirTemp("", prefix)
	if err != nil {
		panic("testenv: " + err.Error())
	}
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	Root = root
	if err := os.Setenv(rootEnv, root); err != nil {
		panic("testenv: " + err.Error())
	}
	set := map[string]string{
		"HOME":            filepath.Join(root, "home"),
		"USERPROFILE":     filepath.Join(root, "home"),
		"APPDATA":         filepath.Join(root, "appdata"),
		"LOCALAPPDATA":    filepath.Join(root, "localappdata"),
		"XDG_CONFIG_HOME": filepath.Join(root, "config"),
		"XDG_CACHE_HOME":  filepath.Join(root, "cache"),
		"XDG_DATA_HOME":   filepath.Join(root, "data"),
		"XDG_STATE_HOME":  filepath.Join(root, "state"),
	}
	for k, v := range set {
		// The folders exist for the whole run: code falls back to the home
		// folder as a working directory.
		if err := os.MkdirAll(v, 0o755); err != nil {
			panic("testenv: " + err.Error())
		}
		if err := os.Setenv(k, v); err != nil {
			panic("testenv: " + err.Error())
		}
	}
}

// removeStale deletes folders of earlier test runs: a test binary cannot
// remove its folder on exit from an init function.
func removeStale() {
	entries, err := os.ReadDir(os.TempDir())
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), prefix) {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > 24*time.Hour {
			_ = os.RemoveAll(filepath.Join(os.TempDir(), e.Name()))
		}
	}
}

// RequireIsolated fails the test when a user folder resolves outside Root,
// that is, possibly to the real one.
func RequireIsolated(t testing.TB) {
	t.Helper()
	for name, f := range map[string]func() (string, error){
		"os.UserConfigDir": os.UserConfigDir,
		"os.UserCacheDir":  os.UserCacheDir,
		"os.UserHomeDir":   os.UserHomeDir,
	} {
		d, err := f()
		if err != nil {
			continue
		}
		if !within(Root, d) {
			t.Errorf("%s = %q is outside the test root %q: tests would touch the real user files", name, d, Root)
		}
	}
}

// within reports whether path is dir or lies under it.
func within(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
