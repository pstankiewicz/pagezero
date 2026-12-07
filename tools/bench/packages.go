package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// packageFormats are the package types tools/release builds, by file name
// suffix. A format with no file in the directory is skipped: the host that
// ran tools/release could not build it (Docker, makensis and the like are
// optional).
var packageFormats = []struct {
	Name   string
	Suffix string
}{
	{"dmg", ".dmg"},
	{"zip", ".zip"},
	{"setup.exe", "-setup.exe"},
	{"AppImage", ".AppImage"},
	{"tar.gz", ".tar.gz"},
	{"deb", ".deb"},
}

// pkgFile is one package found in a release directory.
type pkgFile struct {
	Name   string // file name
	Format string // an entry of packageFormats
	Bytes  int64
}

// findPackages lists the packages in dir (not recursive, so the .stage
// scratch directory is never read) and the formats that have none.
func findPackages(dir string) (found []pkgFile, missing []string, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	have := map[string]bool{}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		name := e.Name()
		for _, f := range packageFormats {
			if !strings.HasSuffix(name, f.Suffix) {
				continue
			}
			info, err := e.Info()
			if err != nil {
				return nil, nil, err
			}
			found = append(found, pkgFile{
				Name: name, Format: f.Name, Bytes: info.Size(),
			})
			have[f.Name] = true
			break
		}
	}
	sort.Slice(found, func(i, j int) bool { return found[i].Name < found[j].Name })
	for _, f := range packageFormats {
		if !have[f.Name] {
			missing = append(missing, f.Name)
		}
	}
	return found, missing, nil
}

// latestReleaseDir returns the newest version directory under
// root/dist/release (the one tools/release wrote last), or "" when there is
// none. The hidden .stage directory is not a release.
func latestReleaseDir(root string) string {
	base := filepath.Join(root, "dist", "release")
	entries, err := os.ReadDir(base)
	if err != nil {
		return ""
	}
	best, bestTime := "", int64(0)
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if t := info.ModTime().UnixNano(); best == "" || t > bestTime {
			best, bestTime = filepath.Join(base, e.Name()), t
		}
	}
	return best
}

// packageResults turns the packages into results against the installer
// budget.
func packageResults(pkgs []pkgFile, budgetMB float64) []Result {
	var out []Result
	for _, p := range pkgs {
		mb := float64(p.Bytes) / (1 << 20)
		r := Result{Name: "package " + p.Format, Value: round(mb), Budget: budgetMB, Unit: "MB", OK: mb <= budgetMB, Note: p.Name}
		out = append(out, r)
	}
	return out
}

// skipNote says which formats were not found, or "" when all were.
func skipNote(missing []string) string {
	if len(missing) == 0 {
		return ""
	}
	return fmt.Sprintf("package formats not found, skipped: %s", strings.Join(missing, ", "))
}
