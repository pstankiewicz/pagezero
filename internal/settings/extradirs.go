package settings

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
)

// extraDirs lists the folders searched after PATH. A program started from
// Finder or the Dock gets a minimal PATH without Homebrew, so the usual
// install places are tried too. It is a variable so tests can point it at a
// fake tree.
var extraDirs = func() []string { return standardDirs("", runtime.GOOS) }

// standardDirs returns the fixed install folders for goos, below root (empty
// for the real file system). Patterns are globbed, never run through a shell.
// Windows has none: its PATH is the user's own.
func standardDirs(root, goos string) []string {
	if goos != "darwin" && goos != "linux" {
		return nil
	}
	fixed := []string{"/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin"}
	if goos == "linux" {
		fixed = append(fixed, "/home/linuxbrew/.linuxbrew/bin", "/snap/bin")
	}
	var dirs []string
	for _, d := range fixed {
		dirs = append(dirs, filepath.Join(root, d))
	}
	if goos == "darwin" {
		// The official VICE macOS builds: vice-*/bin/x64sc, plus the x64sc.app
		// bundles inside that folder or a VICE*.app bundle.
		for _, pat := range []string{
			"/Applications/vice-*/bin",
			"/Applications/vice-*/x64sc.app/Contents/MacOS",
			"/Applications/VICE*.app/Contents/MacOS",
			"/Applications/VICE*/bin",
			"/Applications/VICE*/x64sc.app/Contents/MacOS",
			// The Commander X16 emulator's macOS zip unpacks to a folder
			// with x16emu and its ROM.
			"/Applications/x16emu*",
		} {
			m, err := filepath.Glob(filepath.Join(root, pat))
			if err != nil {
				continue
			}
			sort.SliceStable(m, func(i, j int) bool { return versionLess(m[j], m[i]) }) // newest version first
			dirs = append(dirs, m...)
		}
	}
	return dirs
}

// findInDirs returns the first executable regular file called name in dirs.
func findInDirs(dirs []string, name string) (string, bool) {
	for _, d := range dirs {
		p := filepath.Join(d, name)
		st, err := os.Stat(p)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		if runtime.GOOS != "windows" && st.Mode().Perm()&0o111 == 0 {
			continue
		}
		return p, true
	}
	return "", false
}

// SetExtraDirs replaces the folders searched after PATH and returns a
// function that restores the old list. Tests that want an empty or fake
// program environment use it; production code does not.
func SetExtraDirs(f func() []string) (restore func()) {
	old := extraDirs
	extraDirs = f
	return func() { extraDirs = old }
}

// versionLess orders two names so that numbers inside compare by value
// ("vice-3.9" < "vice-3.10"). One pass, no pattern matching.
func versionLess(a, b string) bool {
	for a != "" && b != "" {
		da, db := isDigit(a[0]), isDigit(b[0])
		if da && db {
			na, ra := digitRun(a)
			nb, rb := digitRun(b)
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			a, b = ra, rb
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// digitRun splits the leading digits off s and returns them without leading
// zeros (so a longer run is a bigger number) and the rest.
func digitRun(s string) (num string, rest string) {
	i := 0
	for i < len(s) && isDigit(s[i]) {
		i++
	}
	n := s[:i]
	for len(n) > 1 && n[0] == '0' {
		n = n[1:]
	}
	return n, s[i:]
}
