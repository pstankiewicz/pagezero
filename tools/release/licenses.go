package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// module is the part of `go list -m -json` output this tool reads.
type module struct {
	Path    string
	Version string
	Dir     string
	Main    bool
	Replace *module
}

// licenseBase lists the lowercase name prefixes that mark a license file.
var licenseBase = []string{"license", "licence", "copying", "notice", "unlicense", "patents"}

// isLicenseFile reports whether a file name looks like a license text.
func isLicenseFile(name string) bool {
	lower := strings.ToLower(name)
	for _, p := range licenseBase {
		if strings.HasPrefix(lower, p) {
			return true
		}
	}
	return false
}

// thirdPartyLicenses builds the text of LICENSES-THIRD-PARTY.txt from the
// module graph (`go list -m all`) and the license files in the module cache,
// plus the Go distribution's own license (the binary contains the Go runtime
// and standard library). Modules of the graph that are not in the module
// cache are listed by name only.
func thirdPartyLicenses(root string) (string, error) {
	cmd := exec.Command("go", "list", "-m", "-json", "all")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("go list -m all: %w", err)
	}
	var mods []module
	dec := json.NewDecoder(bytes.NewReader(out))
	for dec.More() {
		var m module
		if err := dec.Decode(&m); err != nil {
			return "", err
		}
		if !m.Main {
			mods = append(mods, m)
		}
	}
	goroot, err := capture(root, "go", "env", "GOROOT")
	if err != nil {
		return "", err
	}
	return renderLicenses(mods, goroot)
}

// renderLicenses formats the licenses file for mods.
func renderLicenses(mods []module, goroot string) (string, error) {
	sort.Slice(mods, func(i, j int) bool { return mods[i].Path < mods[j].Path })
	var b strings.Builder
	b.WriteString("PageZero third-party licenses\n")
	b.WriteString("=============================\n\n")
	b.WriteString("PageZero itself is licensed under the GPL-3.0-or-later (see LICENSE).\n")
	b.WriteString("It is built from the Go modules and the Go distribution below. Their\n")
	b.WriteString("license texts follow, as found in each module's source tree. The list is\n")
	b.WriteString("generated from `go list -m all`.\n\n")

	var missing []string
	for _, m := range mods {
		dir := m.Dir
		if m.Replace != nil && m.Replace.Dir != "" {
			dir = m.Replace.Dir
		}
		if dir == "" {
			missing = append(missing, m.Path+" "+m.Version)
			continue
		}
		files, err := readLicenseFiles(dir)
		if err != nil {
			return "", err
		}
		header(&b, m.Path+" "+m.Version)
		if len(files) == 0 {
			b.WriteString("(no license file in the module; see the module's repository)\n\n")
			continue
		}
		for _, f := range files {
			fmt.Fprintf(&b, "--- %s ---\n%s\n", f.name, strings.TrimRight(f.text, "\n"))
			b.WriteString("\n")
		}
	}

	header(&b, "The Go distribution (runtime and standard library)")
	// Some distributions (Homebrew) keep the file next to libexec/.
	var goLicense []byte
	var readErr error
	for _, p := range []string{filepath.Join(goroot, "LICENSE"), filepath.Join(goroot, "..", "LICENSE")} {
		if goLicense, readErr = os.ReadFile(p); readErr == nil {
			break
		}
	}
	if readErr != nil {
		return "", fmt.Errorf("Go license: %w", readErr)
	}
	b.WriteString(strings.TrimRight(string(goLicense), "\n"))
	b.WriteString("\n\n")

	if len(missing) > 0 {
		header(&b, "Modules in the module graph without source in the build cache")
		b.WriteString("These are named by the module graph (go.mod files) but no package of\n")
		b.WriteString("them is compiled into PageZero:\n")
		for _, m := range missing {
			b.WriteString("  " + m + "\n")
		}
	}
	return b.String(), nil
}

type licenseText struct{ name, text string }

// readLicenseFiles returns the license files at the top of dir, sorted by name.
func readLicenseFiles(dir string) ([]licenseText, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []licenseText
	for _, e := range entries {
		if e.IsDir() || !isLicenseFile(e.Name()) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		out = append(out, licenseText{e.Name(), string(data)})
	}
	return out, nil
}

func header(b *strings.Builder, title string) {
	rule := strings.Repeat("=", len(title))
	fmt.Fprintf(b, "%s\n%s\n%s\n\n", rule, title, rule)
}
