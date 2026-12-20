package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		in      string
		ok      bool
		section string
		scope   string
		text    string
	}{
		{"Add piece table buffer with undo", true, secAdded, "", "Add piece table buffer with undo"},
		{"Fix Colodore palette to match VICE", true, secFixed, "", ""},
		{"Remove leftover closure", true, secRemoved, "", ""},
		{"Test the debugger key bindings", true, secInternal, "", ""},
		{"Put the debugger in the window", true, secChanged, "", ""},
		{"Merge f1-debugger-core", false, "", "", ""},
		{"Merge branch 'm4' into m5", false, "", "", ""},
		{"", false, "", "", ""},
		{"tools/release: macOS 13 is the floor", true, secChanged, "tools/release", "macOS 13 is the floor"},
		{"ui: set window title", true, secChanged, "ui", "set window title"},
		{"debugger: fake-VICE unit tests", true, secChanged, "debugger", ""},
		{"gfx/source: golden tests", true, secChanged, "gfx/source", ""},
		{"gfx: Add drawing tools", true, secAdded, "gfx", "Add drawing tools"},
		{"feat(editor): fold lines", true, secAdded, "editor", "fold lines"},
		{"fix!: crash on open", true, secFixed, "", "crash on open"},
		{"docs: release guide", true, secInternal, "", "release guide"},
		{"Add the thing: with details", true, secAdded, "", ""},
	}
	for _, c := range cases {
		e, ok := classify(c.in)
		if ok != c.ok {
			t.Errorf("classify(%q) ok = %v", c.in, ok)
			continue
		}
		if !ok {
			continue
		}
		if e.section != c.section || e.scope != c.scope || (c.text != "" && e.text != c.text) {
			t.Errorf("classify(%q) = %+v, want section %s scope %q text %q", c.in, e, c.section, c.scope, c.text)
		}
	}
}

func TestFormatDraft(t *testing.T) {
	got := formatDraft([]string{
		"Merge f1-x",
		"Fix a crash",
		"ui: apply title changes",
		"Add a widget",
		"docs: guide",
		"tools/release: add publish",
		"Remove old thing",
	}, "v0.2.0")
	for _, want := range []string{
		"<!-- commits since v0.2.0 -->", "## [Unreleased]",
		"### Added\n\n- Add a widget\n- tools/release: Add publish\n",
		"### Changed\n\n- ui: Apply title changes\n",
		"### Fixed\n\n- Fix a crash\n", "### Removed\n\n- Remove old thing\n", "### Internal\n\n- Guide\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("draft lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Merge") {
		t.Errorf("merge commit in draft:\n%s", got)
	}
	if !strings.Contains(formatDraft(nil, ""), "no v* tag yet") {
		t.Error("draft without tag should say so")
	}
}

const sampleChangelog = "# Changelog\r\n\r\n## [Unreleased]\r\n\r\n- next thing\r\n\r\n" +
	"## [0.3.0] - 2026-01-01\r\n\r\n### Added\r\n\r\n- big thing\r\n\r\n### Fixed\r\n\r\n- bug\r\n\r\n" +
	"## [0.2.0] - 2025-01-01\r\n\r\n### Added\r\n\r\n## [0.1.0]\n\n- old\n\n[0.1.0]: https://example.invalid/x\n"

func TestExtractNotes(t *testing.T) {
	got, err := extractNotes(sampleChangelog, "0.3.0")
	if err != nil {
		t.Fatal(err)
	}
	if want := "### Added\n\n- big thing\n\n### Fixed\n\n- bug\n"; got != want {
		t.Errorf("notes = %q, want %q", got, want)
	}
	if got, err := extractNotes(sampleChangelog, "0.3.0-dev+abc.dirty"); err != nil || got != "- next thing\n" {
		t.Errorf("dev notes = %q, %v", got, err)
	}
	if _, err := extractNotes(sampleChangelog, "0.9.9"); err == nil {
		t.Error("missing section accepted")
	}
	if _, err := extractNotes(sampleChangelog, "0.2.0"); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Errorf("headings-only section: %v", err)
	}
	if got, err := extractNotes(sampleChangelog, "0.1.0"); err != nil || got != "- old\n" {
		t.Errorf("link reference not stripped: %q, %v", got, err)
	}
}

func TestVersionChecks(t *testing.T) {
	for _, v := range []string{"0.3.0", "1.0.0", "1.2.3-rc.1"} {
		if err := checkPublishVersion(v); err != nil {
			t.Errorf("%s rejected: %v", v, err)
		}
	}
	for _, v := range []string{"0.3.0-dev+abc1234", "0.3.0-dev", "0.3.0+x", "1.2", "1.2.x", "01.2.3", "1.2.3-", "v1.2.3", "1.2.3-4-gabc-dirty"} {
		if err := checkPublishVersion(v); err == nil {
			t.Errorf("%s accepted", v)
		}
	}
	if !defaultPrerelease("0.3.0") || defaultPrerelease("1.0.0") || !defaultPrerelease("1.0.0-rc.1") {
		t.Error("defaultPrerelease")
	}
}

// fullPackageSet lists the file names of a complete release folder.
func fullPackageSet(v string) []string {
	return []string{
		"pagezero-" + v + "-macos-universal.dmg",
		"pagezero-" + v + "-windows-amd64.zip", "pagezero-" + v + "-windows-arm64.zip",
		"pagezero-" + v + "-linux-amd64.tar.gz", "pagezero-" + v + "-linux-arm64.tar.gz",
		"pagezero_" + v + "_amd64.deb", "pagezero_" + v + "_arm64.deb",
		appimageName(v, "x86_64"), appimageName(v, "aarch64"),
	}
}

func TestRequirePackages(t *testing.T) {
	full := fullPackageSet("1.2.3")
	if err := requirePackages("1.2.3", full); err != nil {
		t.Fatalf("full set: %v", err)
	}
	var noImage []string
	for _, n := range full {
		if !strings.HasSuffix(n, ".AppImage") {
			noImage = append(noImage, n)
		}
	}
	err := requirePackages("1.2.3", noImage)
	if err == nil || !strings.Contains(err.Error(), "AppImage") || !strings.Contains(err.Error(), "pagezero-1.2.3-linux-x86_64.AppImage") {
		t.Errorf("folder without AppImages: %v", err)
	}
	if err := requirePackages("1.2.3", full[:1]); err == nil {
		t.Error("partial folder accepted")
	}
	if err := requirePackages("1.2.4", full); err == nil {
		t.Error("packages of another version accepted")
	}
}

func TestPublishRefusesFolderWithoutAppImages(t *testing.T) {
	installFakeGh(t)
	f := newReleaseFixture(t)
	os.Remove(filepath.Join(f.dir, appimageName("0.3.0", "x86_64")))
	os.Remove(filepath.Join(f.dir, appimageName("0.3.0", "aarch64")))
	if err := writeChecksums(f.dir); err != nil {
		t.Fatal(err)
	}
	opts, _ := f.opts("y\n")
	if err := publish(opts); err == nil || !strings.Contains(err.Error(), "AppImage") {
		t.Errorf("publish without AppImages: %v", err)
	}
}

func TestVerifySums(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.zip"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := verifySums(dir); err == nil {
		t.Error("missing SHA256SUMS accepted")
	}
	if err := writeChecksums(dir); err != nil {
		t.Fatal(err)
	}
	if names, err := verifySums(dir); err != nil || len(names) != 1 || names[0] != "a.zip" {
		t.Errorf("verifySums = %v, %v", names, err)
	}
	// CRLF line endings are tolerated.
	sums, _ := os.ReadFile(filepath.Join(dir, "SHA256SUMS"))
	os.WriteFile(filepath.Join(dir, "SHA256SUMS"), bytes.ReplaceAll(sums, []byte("\n"), []byte("\r\n")), 0o644)
	if _, err := verifySums(dir); err != nil {
		t.Errorf("CRLF sums: %v", err)
	}
	// A file that is not listed.
	os.WriteFile(filepath.Join(dir, "b.zip"), []byte("b"), 0o644)
	if _, err := verifySums(dir); err == nil || !strings.Contains(err.Error(), "b.zip") {
		t.Errorf("unlisted file: %v", err)
	}
	// A changed file.
	writeChecksums(dir)
	os.WriteFile(filepath.Join(dir, "a.zip"), []byte("changed"), 0o644)
	if _, err := verifySums(dir); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Errorf("changed file: %v", err)
	}
}

// --- end to end against a fake gh and a bare repository as origin ---

const fakeGhSource = `package main

import (
	"os"
	"strings"
)

func main() {
	f, err := os.OpenFile(os.Getenv("GH_LOG"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		os.Exit(3)
	}
	f.WriteString(strings.Join(os.Args[1:], "\x1f") + "\n")
	f.Close()
	if len(os.Args) > 1 && os.Args[1] == "auth" && os.Getenv("GH_AUTH_FAIL") != "" {
		os.Exit(1)
	}
	if len(os.Args) > 2 && os.Args[1] == "release" {
		// Keep a copy of the notes file, gh's caller removes it.
		for i, a := range os.Args {
			if a == "--notes-file" && i+1 < len(os.Args) {
				b, _ := os.ReadFile(os.Args[i+1])
				os.WriteFile(os.Getenv("GH_LOG")+".notes", b, 0o644)
			}
		}
	}
}
`

var fakeGhBinary string

// installFakeGh builds the stub once per test and puts it first in PATH.
func installFakeGh(t *testing.T) (logFile string) {
	t.Helper()
	bin := t.TempDir()
	src := filepath.Join(t.TempDir(), "main.go")
	if err := os.WriteFile(src, []byte(fakeGhSource), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(bin, "gh")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", exe, src)
	cmd.Env = append(os.Environ(), "GOFLAGS=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fake gh: %v\n%s", err, out)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	logFile = filepath.Join(t.TempDir(), "gh.log")
	t.Setenv("GH_LOG", logFile)
	return logFile
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := capture(dir, "git", args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// releaseFixture is a clone with an empty bare origin, a CHANGELOG with a
// 0.3.0 section, and a dist/release/0.3.0 directory with checksums.
type releaseFixture struct {
	clone, origin, dir string
}

func newReleaseFixture(t *testing.T) *releaseFixture {
	t.Helper()
	if !have("git") {
		t.Skip("git not available")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, k := range []string{"GIT_AUTHOR", "GIT_COMMITTER"} {
		t.Setenv(k+"_NAME", "Test")
		t.Setenv(k+"_EMAIL", "test@example.invalid")
	}
	base := t.TempDir()
	f := &releaseFixture{origin: filepath.Join(base, "origin.git"), clone: filepath.Join(base, "clone")}
	gitIn(t, base, "init", "--bare", "-q", f.origin)
	gitIn(t, base, "init", "-q", f.clone)
	gitIn(t, f.clone, "remote", "add", "origin", f.origin)
	os.WriteFile(filepath.Join(f.clone, "CHANGELOG.md"),
		[]byte("# Changelog\r\n\r\n## [Unreleased]\r\n\r\n## [0.3.0] - 2026-01-01\r\n\r\n### Added\r\n\r\n- thing\r\n"), 0o644)
	os.WriteFile(filepath.Join(f.clone, ".gitignore"), []byte("/dist/\n"), 0o644)
	gitIn(t, f.clone, "add", ".")
	gitIn(t, f.clone, "commit", "-q", "-m", "init")
	f.dir = filepath.Join(f.clone, "dist", "release", "0.3.0")
	os.MkdirAll(f.dir, 0o755)
	for _, n := range fullPackageSet("0.3.0") {
		os.WriteFile(filepath.Join(f.dir, n), []byte(n), 0o644)
	}
	if err := writeChecksums(f.dir); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *releaseFixture) opts(answer string) (publishOpts, *bytes.Buffer) {
	out := &bytes.Buffer{}
	return publishOpts{
		root: f.clone, dir: f.dir, version: "0.3.0", remote: "origin",
		draft: true, prerelease: true, in: strings.NewReader(answer), out: out,
	}, out
}

func readLog(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimRight(string(b), "\n"), "\n")
}

func TestPublishEndToEnd(t *testing.T) {
	logFile := installFakeGh(t)
	f := newReleaseFixture(t)
	opts, out := f.opts("y\n")
	if err := publish(opts); err != nil {
		t.Fatalf("publish: %v\n%s", err, out)
	}
	head := gitIn(t, f.clone, "rev-parse", "HEAD")
	if got := gitIn(t, f.clone, "cat-file", "-t", "v0.3.0"); got != "tag" {
		t.Errorf("tag type %q, want annotated tag", got)
	}
	if got := gitIn(t, f.clone, "rev-parse", "v0.3.0^{commit}"); got != head {
		t.Errorf("local tag at %s, want %s", got, head)
	}
	if got := gitIn(t, f.origin, "rev-parse", "v0.3.0^{commit}"); got != head {
		t.Errorf("remote tag at %s, want %s", got, head)
	}
	if refs := gitIn(t, f.origin, "for-each-ref", "refs/heads"); refs != "" {
		t.Errorf("a branch was pushed: %s", refs)
	}
	lines := readLog(t, logFile)
	if len(lines) != 2 || lines[0] != "auth\x1fstatus" {
		t.Fatalf("gh calls = %q", lines)
	}
	args := strings.Split(lines[1], "\x1f")
	if strings.Join(args[:5], " ") != "release create v0.3.0 --title PageZero 0.3.0" {
		t.Errorf("gh args = %q", args)
	}
	joined := " " + strings.Join(args, " ") + " "
	for _, want := range []string{" --draft ", " --prerelease ", " --verify-tag ",
		filepath.Join(f.dir, "pagezero-0.3.0-linux-amd64.tar.gz"),
		filepath.Join(f.dir, "pagezero-0.3.0-macos-universal.dmg"),
		filepath.Join(f.dir, "SHA256SUMS")} {
		if !strings.Contains(joined, want) {
			t.Errorf("gh args lack %q: %q", want, args)
		}
	}
	notes, _ := os.ReadFile(logFile + ".notes")
	if !strings.HasPrefix(string(notes), "### Added\n\n- thing\n\n## Installing\n") {
		t.Errorf("notes = %q", notes)
	}
	if !strings.Contains(string(notes), "xattr -dr com.apple.quarantine /Applications/PageZero.app") {
		t.Errorf("notes lack the xattr line:\n%s", notes)
	}
	if !strings.Contains(out.String(), "Proceed? [y/N]") {
		t.Errorf("no confirmation prompt:\n%s", out)
	}

	// A second run reuses the local and the remote tag.
	opts, out = f.opts("")
	opts.yes, opts.draft, opts.prerelease = true, false, false
	if err := publish(opts); err != nil {
		t.Fatalf("second publish: %v\n%s", err, out)
	}
	if !strings.Contains(out.String(), "nothing to push") {
		t.Errorf("second run would push again:\n%s", out)
	}
	lines = readLog(t, logFile)
	if last := lines[len(lines)-1]; strings.Contains(last, "--draft") || strings.Contains(last, "--prerelease") {
		t.Errorf("flags not honoured: %q", last)
	}
}

func TestPublishDeclined(t *testing.T) {
	logFile := installFakeGh(t)
	f := newReleaseFixture(t)
	for _, answer := range []string{"\n", "n\n", ""} {
		opts, _ := f.opts(answer)
		if err := publish(opts); err == nil || !strings.Contains(err.Error(), "aborted") {
			t.Errorf("answer %q: err = %v", answer, err)
		}
	}
	if tags := gitIn(t, f.clone, "tag", "-l"); tags != "" {
		t.Errorf("tag created without consent: %s", tags)
	}
	for _, l := range readLog(t, logFile) {
		if strings.HasPrefix(l, "release") {
			t.Errorf("gh release ran: %q", l)
		}
	}
}

func TestPublishRefusals(t *testing.T) {
	logFile := installFakeGh(t)
	f := newReleaseFixture(t)
	expect := func(name, want string, mutate func(o *publishOpts)) {
		t.Helper()
		opts, _ := f.opts("y\n")
		opts.yes = true
		if mutate != nil {
			mutate(&opts)
		}
		err := publish(opts)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", name, err, want)
		}
		if tags := gitIn(t, f.clone, "tag", "-l"); tags != "" {
			t.Errorf("%s: tag created: %s", name, tags)
		}
		for _, l := range readLog(t, logFile) {
			if strings.HasPrefix(l, "release") {
				t.Errorf("%s: gh release ran", name)
			}
		}
	}
	expect("dev version", "development build", func(o *publishOpts) { o.version = "0.3.0-dev+abc" })

	// Missing CHANGELOG section.
	expect("no changelog section", "no section", func(o *publishOpts) { o.version = "0.4.0" })

	// Checksum mismatch.
	pkg := filepath.Join(f.dir, "pagezero-0.3.0-linux-amd64.tar.gz")
	os.WriteFile(pkg, []byte("tampered"), 0o644)
	expect("checksum", "does not match", nil)
	os.WriteFile(pkg, []byte(filepath.Base(pkg)), 0o644)

	// Dirty worktree.
	os.WriteFile(filepath.Join(f.clone, "extra.txt"), []byte("x"), 0o644)
	expect("dirty", "not clean", nil)
	os.Remove(filepath.Join(f.clone, "extra.txt"))

	// Tag at another commit, locally and on the remote.
	gitIn(t, f.clone, "tag", "v0.3.0")
	os.WriteFile(filepath.Join(f.clone, "more.txt"), []byte("x"), 0o644)
	gitIn(t, f.clone, "add", ".")
	gitIn(t, f.clone, "commit", "-q", "-m", "more")
	opts, _ := f.opts("")
	opts.yes = true
	if err := publish(opts); err == nil || !strings.Contains(err.Error(), "not at HEAD") {
		t.Errorf("stale local tag: %v", err)
	}
	gitIn(t, f.clone, "push", "-q", "origin", "refs/tags/v0.3.0")
	gitIn(t, f.clone, "tag", "-d", "v0.3.0")
	os.WriteFile(filepath.Join(f.clone, "more2.txt"), []byte("x"), 0o644)
	gitIn(t, f.clone, "add", ".")
	gitIn(t, f.clone, "commit", "-q", "-m", "more2")
	opts, _ = f.opts("")
	opts.yes = true
	if err := publish(opts); err == nil || !strings.Contains(err.Error(), "origin points at") {
		t.Errorf("stale remote tag: %v", err)
	}
}

func TestPublishGhNotLoggedIn(t *testing.T) {
	installFakeGh(t)
	t.Setenv("GH_AUTH_FAIL", "1")
	f := newReleaseFixture(t)
	opts, _ := f.opts("y\n")
	if err := publish(opts); err == nil || !strings.Contains(err.Error(), "not logged in") {
		t.Errorf("err = %v", err)
	}
}

func TestPublishNoGh(t *testing.T) {
	f := newReleaseFixture(t)
	t.Setenv("PATH", t.TempDir())
	opts, _ := f.opts("y\n")
	if err := publish(opts); err == nil || !strings.Contains(err.Error(), "gh not found") {
		t.Errorf("err = %v", err)
	}
}

func TestRepoChangelogHasBaseVersion(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "CHANGELOG.md"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := extractNotes(string(data), baseVersion); err != nil {
		t.Errorf("CHANGELOG.md: %v", err)
	}
}

func TestReleaseNotesInstallSteps(t *testing.T) {
	notes, err := releaseNotes(sampleChangelog, "0.3.0")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := extractNotes(sampleChangelog, "0.3.0")
	if !strings.HasPrefix(notes, body+"\n## Installing\n") {
		t.Errorf("notes do not start with the changelog body:\n%s", notes)
	}
	for _, want := range []string{
		"```\nxattr -dr com.apple.quarantine /Applications/PageZero.app\n```",
		"Open Anyway", "Privacy & Security", "about an hour", "Move to Bin", "macOS 26 Tahoe",
		"right-click", "\"damaged\"", "After each update", "ad-hoc signed and not notarized",
		"Windows protected your PC", "More info", "Run anyway",
		"sudo apt install ./pagezero_0.3.0_amd64.deb", "tar xzf pagezero-0.3.0-linux-amd64.tar.gz",
		"shasum -a 256 -c SHA256SUMS --ignore-missing", "Get-FileHash",
	} {
		if !strings.Contains(notes, want) {
			t.Errorf("notes lack %q", want)
		}
	}
}

// The DMG README and the release notes render the same macOS data.
func TestReadmeAndNotesShareText(t *testing.T) {
	readme := strings.Join(strings.Fields(macReadme()), " ")
	notes := installNotes("0.3.0")
	for _, s := range macInstall() {
		for _, b := range s.blocks {
			if b.kind == blockCode {
				continue
			}
			for _, l := range b.lines {
				want := strings.Join(strings.Fields(l), " ")
				if !strings.Contains(readme, want) {
					t.Errorf("README lacks %q", want)
				}
				if !strings.Contains(notes, l) {
					t.Errorf("notes lack %q", l)
				}
			}
		}
		if s.title != "" && !strings.Contains(notes, "#### "+s.title+"\n") {
			t.Errorf("notes lack heading %q", s.title)
		}
	}
}

func TestUpdateNotes(t *testing.T) {
	logFile := installFakeGh(t)
	f := newReleaseFixture(t)
	opts, out := f.opts("y\n")
	if err := updateNotes(opts); err != nil {
		t.Fatalf("updateNotes: %v\n%s", err, out)
	}
	lines := readLog(t, logFile)
	if len(lines) != 2 || lines[0] != "auth\x1fstatus" {
		t.Fatalf("gh calls = %q", lines)
	}
	args := strings.Split(lines[1], "\x1f")
	if len(args) != 5 || strings.Join(args[:3], " ") != "release edit v0.3.0" || args[3] != "--notes-file" {
		t.Errorf("gh args = %q", args)
	}
	notes, _ := os.ReadFile(logFile + ".notes")
	if !strings.Contains(string(notes), "- thing") || !strings.Contains(string(notes), "xattr -dr com.apple.quarantine") {
		t.Errorf("notes = %q", notes)
	}
	if !strings.Contains(out.String(), "Proceed? [y/N]") {
		t.Errorf("no prompt:\n%s", out)
	}
	if tags := gitIn(t, f.clone, "tag", "-l"); tags != "" {
		t.Errorf("a tag was created: %q", tags)
	}

	// Declined: no gh edit call.
	_ = os.Remove(logFile)
	opts, _ = f.opts("n\n")
	if err := updateNotes(opts); err == nil || !strings.Contains(err.Error(), "aborted") {
		t.Errorf("declined: err = %v", err)
	}
	if lines := readLog(t, logFile); len(lines) != 1 {
		t.Errorf("gh calls after decline = %q", lines)
	}
	// -yes skips the prompt.
	opts, out = f.opts("")
	opts.yes = true
	if err := updateNotes(opts); err != nil || strings.Contains(out.String(), "Proceed?") {
		t.Errorf("yes: err = %v\n%s", err, out)
	}
}

// TestChangelogListsAreContinuous checks that no blank line splits a list of
// the Unreleased section and that no entry is listed twice.
func TestChangelogListsAreContinuous(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "CHANGELOG.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	i := strings.Index(text, "## [Unreleased]")
	j := strings.Index(text, "\n## [1.")
	if i < 0 || j < i {
		t.Fatal("no Unreleased section")
	}
	lines := strings.Split(text[i:j], "\n")
	seen := map[string]bool{}
	for n, l := range lines {
		if n > 1 && l == "" && strings.HasPrefix(lines[n-1], "- ") && n+1 < len(lines) && strings.HasPrefix(lines[n+1], "- ") {
			t.Errorf("blank line between two entries: %.60s", lines[n+1])
		}
		if strings.HasPrefix(l, "- ") {
			if seen[l] {
				t.Errorf("entry listed twice: %.60s", l)
			}
			seen[l] = true
		}
	}
}

// The Linux part of the notes names both AppImage files.
func TestInstallNotesMentionAppImage(t *testing.T) {
	notes := installNotes("1.2.3")
	for _, want := range []string{
		"chmod +x pagezero-1.2.3-linux-x86_64.AppImage",
		"./pagezero-1.2.3-linux-x86_64.AppImage",
		"aarch64",
		"--appimage-extract-and-run",
	} {
		if !strings.Contains(notes, want) {
			t.Errorf("notes lack %q", want)
		}
	}
	if appimageName("1.2.3", "aarch64") == "" || !strings.Contains(appimageName("1.2.3", "x86_64"), "linux-x86_64.AppImage") {
		t.Error("appimageName changed")
	}
}
