package ide

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"pagezero/internal/project"
)

// ErrNoMainSource is returned by GuessMainSource when a folder has no
// source file that builds on its own.
var ErrNoMainSource = errors.New("no source file found")

// ErrAmbiguousSource is returned by GuessMainSource when several source files
// are there and none is the obvious main one.
var ErrAmbiguousSource = errors.New("several source files, none is main")

// maxGuessEntries bounds how many directory entries one folder is read for.
const maxGuessEntries = 4096

// GuessMainSource looks for the main source file of a folder that has no
// pagezero.toml. It reads the folder and its src folder (no deeper) and
// returns the slash-separated path relative to dir. A file named main.* wins,
// then one named like the folder, then the only candidate. It never reads
// file contents.
func GuessMainSource(dir string) (string, error) {
	var cands []string
	for _, sub := range []string{"", "src"} {
		es, err := os.ReadDir(filepath.Join(dir, sub))
		if err != nil {
			continue
		}
		if len(es) > maxGuessEntries {
			es = es[:maxGuessEntries]
		}
		for _, e := range es {
			if !e.Type().IsRegular() || !implicitExts[strings.ToLower(filepath.Ext(e.Name()))] {
				continue
			}
			cands = append(cands, path.Join(sub, e.Name()))
		}
		if len(cands) > 0 && sub == "" {
			break // sources in the folder itself: src is not looked at
		}
	}
	if len(cands) == 0 {
		return "", ErrNoMainSource
	}
	sort.Strings(cands)
	stem := func(p string) string {
		b := path.Base(p)
		return strings.ToLower(strings.TrimSuffix(b, path.Ext(b)))
	}
	folder := strings.ToLower(filepath.Base(dir))
	for _, want := range []string{"main", folder} {
		var hit []string
		for _, c := range cands {
			if stem(c) == want {
				hit = append(hit, c)
			}
		}
		if len(hit) == 1 {
			return hit[0], nil
		}
	}
	if len(cands) == 1 {
		return cands[0], nil
	}
	return "", ErrAmbiguousSource
}

// WriteDefaultProject creates dir/pagezero.toml with one target that builds
// the main source file GuessMainSource finds, and returns that file's
// relative path. It never replaces an existing pagezero.toml. The file names
// no program: tools come from the user's settings.
func WriteDefaultProject(dir string) (string, error) {
	src, err := GuessMainSource(dir)
	if err != nil {
		return "", err
	}
	name := sanitize(filepath.Base(dir))
	base := path.Base(src)
	tname := sanitize(strings.TrimSuffix(base, path.Ext(base)))
	raw := implicitFile{Name: name, Targets: []implicitTarget{{Name: tname, Output: "build/" + tname + ".prg", Sources: []string{src}}}}
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(raw); err != nil {
		return "", err
	}
	if _, err := project.Parse(buf.Bytes(), dir); err != nil {
		return "", fmt.Errorf("default project: %w", err)
	}
	f, err := os.OpenFile(filepath.Join(dir, project.FileName), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(buf.Bytes()); err != nil {
		_ = f.Close()
		return "", err
	}
	return src, f.Close()
}
