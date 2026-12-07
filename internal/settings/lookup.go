package settings

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrNotFound is returned when a program cannot be located.
var ErrNotFound = errors.New("program not found")

// Resolve returns the absolute path of a program.
//
// explicit is the value from the user's settings. When non-empty it is used:
// an absolute path must name an executable file; a plain name (no directory
// part) is looked up in PATH. A relative path with a directory part is
// refused because it would depend on the current directory. When explicit is
// empty, name is looked up in PATH. Only absolute PATH entries are honoured
// (exec.LookPath refuses the current directory). When PATH has no match, on
// macOS and Linux the standard install folders are searched too (see
// standardDirs). On Windows ".exe" is added
// when the name has no extension.
func Resolve(explicit, name string) (string, error) {
	want := explicit
	if want == "" {
		want = name
	}
	if want == "" || strings.ContainsRune(want, 0) {
		return "", fmt.Errorf("%w: empty name", ErrNotFound)
	}
	if runtime.GOOS == "windows" && isScript(want) {
		return "", fmt.Errorf("%w: %q is a script; name the program itself", ErrNotFound, want)
	}
	if hasDir(want) {
		if !filepath.IsAbs(want) {
			return "", fmt.Errorf("%w: %q must be an absolute path or a plain program name", ErrNotFound, want)
		}
		return checkExecutable(want)
	}
	if runtime.GOOS == "windows" && filepath.Ext(want) == "" {
		want += ".exe"
	}
	p, err := exec.LookPath(want)
	if err != nil {
		// Not in PATH: try the usual install folders (Homebrew, MacPorts,
		// the official VICE bundle), which a Finder-started app lacks.
		q, ok := findInDirs(extraDirs(), want)
		if !ok {
			return "", fmt.Errorf("%w: %s", ErrNotFound, want)
		}
		return q, nil
	}
	if !filepath.IsAbs(p) {
		if p, err = filepath.Abs(p); err != nil {
			return "", fmt.Errorf("%w: %s", ErrNotFound, want)
		}
	}
	return p, nil
}

// isScript reports whether p names a Windows batch file. Those run through
// cmd.exe, which would read the command line as a shell command line, so they
// are never started.
func isScript(p string) bool {
	if len(p) < 4 {
		return false
	}
	switch strings.ToLower(p[len(p)-4:]) {
	case ".bat", ".cmd":
		return true
	}
	return false
}

func hasDir(p string) bool {
	if strings.ContainsAny(p, `/`+string(os.PathSeparator)) {
		return true
	}
	// A drive-relative name such as "C:tool" has no separator but is not plain.
	return runtime.GOOS == "windows" && strings.ContainsAny(p, `\:`)
}

func checkExecutable(p string) (string, error) {
	if runtime.GOOS == "windows" && filepath.Ext(p) == "" {
		p += ".exe"
	}
	st, err := os.Stat(p)
	if err != nil || st.IsDir() {
		return "", fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0o111 == 0 {
		return "", fmt.Errorf("%w: %s is not executable", ErrNotFound, p)
	}
	return p, nil
}

// ViceProgram resolves the emulator for a machine: the vice.<machineID> setting,
// else defaultBinary (the profile's VICE program) from PATH.
func (s Settings) ViceProgram(machineID, defaultBinary string) (string, error) {
	return Resolve(s.Vice[machineID], defaultBinary)
}
