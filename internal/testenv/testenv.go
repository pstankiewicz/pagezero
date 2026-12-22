// Package testenv keeps tests away from the user's real PageZero files.
// A test binary that imports it (from a _test.go file) runs with HOME, the
// XDG folders, APPDATA, LOCALAPPDATA and USERPROFILE pointing into a fresh
// temporary folder, so os.UserConfigDir, os.UserCacheDir and os.UserHomeDir
// never reach the settings, the session or the Vim configuration of the
// person running the tests. Only tests import it.
package testenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pagezero/internal/leakcheck"
)

const (
	prefix  = "pagezero-testenv-"
	rootEnv = "PAGEZERO_TESTENV_ROOT"
)

// Real is what the OS reported before the isolation: the folders tests must
// never touch. A field is empty when the OS had no answer.
var Real struct{ Config, Cache, Home string }

// owned is true when this process made Root (a child process did not).
var owned bool

// maxStaleRemoved bounds the folders one test binary deletes at start-up.
const maxStaleRemoved = 20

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
	go removeStale()
	root, err := os.MkdirTemp("", prefix)
	if err != nil {
		panic("testenv: " + err.Error())
	}
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	Root = root
	owned = true
	leakcheck.AtExit = append(leakcheck.AtExit, Cleanup)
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
	shareGoCaches()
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

// shareGoCaches points child go processes at the real module and build
// caches. With the isolated HOME each of them would otherwise download or
// copy a module cache of hundreds of megabytes into the test home. It runs
// before HOME is changed. Variables the person already set stay.
func shareGoCaches() {
	mod, build := os.Getenv("GOMODCACHE"), os.Getenv("GOCACHE")
	if mod != "" && build != "" {
		return
	}
	if _, err := exec.LookPath("go"); err != nil {
		return // caches stay isolated
	}
	out, err := exec.Command("go", "env", "GOMODCACHE", "GOCACHE").Output()
	if err != nil {
		return
	}
	lines := strings.Split(strings.ReplaceAll(string(out), "\r", ""), "\n")
	if len(lines) < 2 {
		return
	}
	if mod == "" && filepath.IsAbs(lines[0]) {
		_ = os.Setenv("GOMODCACHE", lines[0])
	}
	if build == "" && filepath.IsAbs(lines[1]) {
		_ = os.Setenv("GOCACHE", lines[1])
	}
}

// Cleanup removes the folder of this test binary. It does nothing in a child
// process that inherited the folder. Call it from TestMain after m.Run (Exit
// and Main do), because an init function cannot do it on exit.
func Cleanup() {
	if !owned || Root == "" || !ours(filepath.Base(Root)) {
		return
	}
	owned = false
	removeAll(Root)
}

// Exit cleans up and exits; use it as testenv.Exit(m.Run()).
func Exit(code int) {
	Cleanup()
	os.Exit(code)
}

// Main is a whole TestMain for a package that needs nothing else.
func Main(m *testing.M) { Exit(m.Run()) }

// ours reports whether a folder name is one this package makes: the prefix
// and a random decimal number, nothing else.
func ours(name string) bool {
	rest, ok := strings.CutPrefix(name, prefix)
	if !ok || rest == "" {
		return false
	}
	for _, c := range rest {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// removeStale deletes folders of earlier test runs that a binary could not
// remove (it was killed, or has no TestMain cleanup). It runs in the
// background, is limited to maxStaleRemoved folders per run and only touches
// folders old enough to be dead and named like this package names its own.
func removeStale() {
	entries, err := os.ReadDir(os.TempDir())
	if err != nil {
		return
	}
	removed := 0
	for _, e := range entries {
		if removed >= maxStaleRemoved {
			return
		}
		if !e.IsDir() || !ours(e.Name()) {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > 6*time.Hour {
			removeAll(filepath.Join(os.TempDir(), e.Name()))
			removed++
		}
	}
}

// removeAll deletes a folder of an earlier run. A test that runs the go tool
// leaves a module cache in its home folder, whose folders are read-only, so a
// plain RemoveAll fails on it every time and the folders (100 MB each) pile
// up, and every test binary spends its start-up retrying them. The folders
// are made writable first.
func removeAll(dir string) {
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if d != nil && d.IsDir() {
			_ = os.Chmod(p, 0o700)
		}
		return nil
	})
	_ = os.RemoveAll(dir)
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
