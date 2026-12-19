package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// TestManualIsPackaged checks that the user manual goes into every package:
// the shared file list (macOS app and disk image, Windows zip and installer
// stage) and the Linux build script (tar.gz, deb, AppDir).
func TestManualIsPackaged(t *testing.T) {
	root, err := repoRoot()
	if err != nil {
		t.Skip(err)
	}
	c := &config{root: root, stageDir: t.TempDir()}
	var found *srcFile
	for _, f := range c.licenseFiles() {
		if f.name == manualName {
			f := f
			found = &f
		}
	}
	if found == nil {
		t.Fatal("licenseFiles has no manual")
	}
	data, err := os.ReadFile(found.src)
	if err != nil || len(data) < 10000 {
		t.Fatalf("docs/manual.md missing or too short: %v, %d bytes", err, len(data))
	}
	for _, want := range []string{"Open Anyway", "xattr -dr com.apple.quarantine", "More info", "Run anyway", "x64sc"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("manual lacks %q", want)
		}
	}
	// The Windows installer lists the manual.
	win, err := os.ReadFile(filepath.Join(root, "tools", "release", "windows.go"))
	if err != nil || !strings.Contains(string(win), "README.txt\", manualName") {
		t.Errorf("installer file list lacks the manual: %v", err)
	}
	// A zip made from the list holds it.
	zp := filepath.Join(t.TempDir(), "p.zip")
	if err := writeZip(zp, "top", []srcFile{*found}, 0); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(zp); !bytes.Contains(b, []byte("top/MANUAL.md")) {
		t.Error("zip has no top/MANUAL.md")
	}
	// Linux: tar.gz, deb and AppDir.
	sh, err := os.ReadFile(filepath.Join(root, "tools", "release", "linux", "build.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(sh), "/build/docs/manual.md"); n < 3 {
		t.Errorf("build.sh installs the manual %d times, want 3", n)
	}
}

// TestReadmesHaveRunSteps checks the per-system READMEs.
func TestReadmesHaveRunSteps(t *testing.T) {
	for _, want := range []string{
		"Open Anyway", "Privacy & Security", "Touch ID", "xattr -dr com.apple.quarantine /Applications/PageZero.app",
		"codesign -dv", "spctl -a -vv", "macOS 13", "right-click", "After each update", "ad-hoc",
	} {
		if !strings.Contains(macReadme(), want) {
			t.Errorf("macOS README lacks %q", want)
		}
	}
	for _, want := range []string{"More info", "Run anyway", "pagezero.exe", "setup.exe", "x64sc.exe"} {
		if !strings.Contains(winReadme, want) {
			t.Errorf("Windows README lacks %q", want)
		}
	}
	root, err := repoRoot()
	if err != nil {
		t.Skip(err)
	}
	sh, _ := os.ReadFile(filepath.Join(root, "tools", "release", "linux", "build.sh"))
	for _, want := range []string{"./pagezero", "apt install ./pagezero", "AppImage", "x64sc"} {
		if !strings.Contains(string(sh), want) {
			t.Errorf("Linux README lacks %q", want)
		}
	}
}

// manualHeading is one heading of docs/manual.md outside code fences.
type manualHeading struct {
	level  int
	number string // "7.8a", "14b"; empty for an unnumbered #### heading
	title  string
	anchor string
}

// manualAnchor makes the GitHub anchor of a heading: lower case, spaces
// become hyphens, everything but letters, digits, "-" and "_" is dropped.
func manualAnchor(title string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(title) {
		switch {
		case r == ' ':
			b.WriteByte('-')
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// parseManual returns the headings after the contents and the anchors the
// contents link to, in order.
func parseManual(t *testing.T) (heads []manualHeading, toc []string, text string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "manual.md"))
	if err != nil {
		t.Fatal(err)
	}
	text = string(data)
	inTOC, fence := false, false
	for _, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(l, "```") {
			fence = !fence
			continue
		}
		if fence {
			continue
		}
		if l == "Contents:" {
			inTOC = true
			continue
		}
		if inTOC {
			if strings.HasPrefix(l, "Quick links:") {
				inTOC = false
				continue
			}
			if i := strings.Index(l, "](#"); i >= 0 {
				rest := l[i+3:]
				if j := strings.IndexByte(rest, ')'); j >= 0 {
					toc = append(toc, rest[:j])
				}
			}
			continue
		}
		level := 0
		for level < len(l) && l[level] == '#' {
			level++
		}
		if level < 2 || level > 4 || len(l) <= level || l[level] != ' ' {
			continue
		}
		title := strings.TrimSpace(l[level+1:])
		h := manualHeading{level: level, title: title, anchor: manualAnchor(title)}
		if level < 4 {
			num, _, _ := strings.Cut(title, " ")
			h.number = strings.TrimSuffix(num, ".")
		}
		heads = append(heads, h)
	}
	return heads, toc, text
}

// numberKey splits "7.8a" into its numeric parts and trailing letter.
func numberKey(n string) (parts []int, letter string) {
	if n != "" && n[len(n)-1] >= 'a' && n[len(n)-1] <= 'z' {
		letter = n[len(n)-1:]
		n = n[:len(n)-1]
	}
	for _, p := range strings.Split(n, ".") {
		v, err := strconv.Atoi(p)
		if err != nil {
			return nil, letter
		}
		parts = append(parts, v)
	}
	return parts, letter
}

// numberLess reports whether number a comes strictly before b.
func numberLess(a, b string) bool {
	pa, la := numberKey(a)
	pb, lb := numberKey(b)
	for i := 0; i < len(pa) && i < len(pb); i++ {
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	if len(pa) != len(pb) {
		return len(pa) < len(pb)
	}
	return la < lb
}

// TestManualContents checks that the manual's contents lists every heading
// (levels 2 to 4) in document order, names no heading that is missing, and
// that the section numbers rise without repeating.
func TestManualContents(t *testing.T) {
	heads, toc, _ := parseManual(t)
	if len(heads) < 100 || len(toc) == 0 {
		t.Fatalf("manual parse failed: %d headings, %d contents entries", len(heads), len(toc))
	}
	var want []string
	last := map[int]string{}
	for _, h := range heads {
		want = append(want, h.anchor)
		if h.level == 4 {
			continue
		}
		if parts, _ := numberKey(h.number); parts == nil {
			t.Errorf("heading %q has no section number", h.title)
			continue
		}
		if prev := last[h.level]; prev != "" && !numberLess(prev, h.number) {
			t.Errorf("section number %s after %s: repeated or going backwards (%q)", h.number, prev, h.title)
		}
		last[h.level] = h.number
		if h.level == 2 {
			delete(last, 3)
		}
	}
	have := map[string]bool{}
	for _, a := range want {
		have[a] = true
	}
	got := map[string]bool{}
	for _, a := range toc {
		got[a] = true
		if !have[a] {
			t.Errorf("contents names #%s but no heading has that anchor", a)
		}
	}
	for _, a := range want {
		if !got[a] {
			t.Errorf("heading #%s is missing from the contents", a)
		}
	}
	if len(toc) != len(want) {
		t.Errorf("contents has %d entries, manual has %d headings", len(toc), len(want))
		return
	}
	for i := range want {
		if toc[i] != want[i] {
			t.Errorf("contents entry %d is #%s, the heading order says #%s", i+1, toc[i], want[i])
			break
		}
	}
}

// TestManualLinks checks that every (#anchor) link in the manual resolves.
func TestManualLinks(t *testing.T) {
	heads, _, text := parseManual(t)
	have := map[string]bool{}
	for _, h := range heads {
		have[h.anchor] = true
	}
	for rest := text; ; {
		i := strings.Index(rest, "](#")
		if i < 0 {
			break
		}
		rest = rest[i+3:]
		j := strings.IndexByte(rest, ')')
		if j < 0 {
			break
		}
		if a := rest[:j]; !have[a] {
			t.Errorf("link (#%s) has no heading", a)
		}
	}
}

// TestManualVersionNotOlder checks that the version on the manual's third
// line is not older than the base version of the next release.
func TestManualVersionNotOlder(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "manual.md"))
	if err != nil {
		t.Fatal(err)
	}
	line := strings.SplitN(string(data), "\n", 4)[2]
	rest, ok := strings.CutPrefix(line, "Version ")
	if !ok {
		t.Fatalf("manual line 3 does not start with Version: %q", line)
	}
	ver, _, _ := strings.Cut(rest, " ")
	ver = strings.TrimSuffix(ver, ".")
	if parts, _ := numberKey(ver); len(parts) != 3 {
		t.Fatalf("manual version %q is not X.Y.Z", ver)
	}
	if numberLess(ver, baseVersion) {
		t.Errorf("manual says version %s, older than baseVersion %s", ver, baseVersion)
	}
}

// TestManualHasNoRelativeDocLinks checks that every link to a Markdown file
// is a full URL: the manual is also shipped as MANUAL.md inside the packages,
// where the other documents do not exist.
func TestManualHasNoRelativeDocLinks(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "manual.md"))
	if err != nil {
		t.Fatal(err)
	}
	inFence := false
	for i, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
		}
		if inFence {
			continue
		}
		for rest := line; ; {
			j := strings.Index(rest, "](")
			if j < 0 {
				break
			}
			rest = rest[j+2:]
			end := strings.IndexByte(rest, ')')
			if end < 0 {
				break
			}
			target := rest[:end]
			if path, _, _ := strings.Cut(target, "#"); strings.HasSuffix(path, ".md") && !strings.Contains(path, "://") {
				t.Errorf("manual line %d: relative link to %q; use the GitHub URL", i+1, target)
			}
		}
	}
}

// TestChangelogBulletLength keeps every bullet of the top (Unreleased)
// section to one topic and at most 400 characters.
func TestChangelogBulletLength(t *testing.T) {
	root, err := repoRoot()
	if err != nil {
		t.Skip(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		t.Skip(err)
	}
	sections := 0
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "## [") {
			sections++
			if sections > 1 {
				break
			}
		}
		if sections == 1 && strings.HasPrefix(line, "- ") {
			if n := len([]rune(line)); n > 400 {
				t.Errorf("CHANGELOG bullet is %d characters (limit 400): %.70s...", n, line)
			}
		}
	}
	if sections == 0 {
		t.Error("CHANGELOG has no version section")
	}
}
