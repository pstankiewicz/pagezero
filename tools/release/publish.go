package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// semver is a parsed MAJOR.MINOR.PATCH[-prerelease] version.
type semver struct {
	major, minor, patch int
	pre                 string
}

// parseSemver parses a release version. Build metadata ("+...") is rejected
// because release tags and file names never carry it.
func parseSemver(v string) (semver, error) {
	var s semver
	core := v
	if i := strings.IndexByte(v, '-'); i >= 0 {
		core, s.pre = v[:i], v[i+1:]
		if s.pre == "" {
			return s, fmt.Errorf("version %q: empty pre-release", v)
		}
	}
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return s, fmt.Errorf("version %q is not MAJOR.MINOR.PATCH", v)
	}
	nums := [3]*int{&s.major, &s.minor, &s.patch}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || p != strconv.Itoa(n) {
			return s, fmt.Errorf("version %q: %q is not a plain number", v, p)
		}
		*nums[i] = n
	}
	for _, r := range s.pre {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '.' || r == '-') {
			return s, fmt.Errorf("version %q: invalid character %q", v, r)
		}
	}
	return s, nil
}

// isDevVersion reports whether v is a development build: build metadata, a
// dev pre-release or a describe-style suffix.
func isDevVersion(v string) bool {
	return strings.Contains(v, "+") || strings.Contains(v, "-dev") || strings.HasSuffix(v, "-dirty")
}

// checkPublishVersion accepts only a clean semver, not a dev build.
func checkPublishVersion(v string) error {
	if isDevVersion(v) {
		return fmt.Errorf("version %q is a development build; publish needs a release version such as 0.3.0", v)
	}
	_, err := parseSemver(v)
	return err
}

// defaultPrerelease is the -prerelease default: 0.x and any pre-release tag.
func defaultPrerelease(v string) bool {
	s, err := parseSemver(v)
	return err != nil || s.major == 0 || s.pre != ""
}

// publishOpts is everything a publish run needs; in and out are injectable
// for tests.
type publishOpts struct {
	root       string
	dir        string // dist/release/<version>
	version    string
	remote     string // git remote that receives the tag
	draft      bool
	prerelease bool
	yes        bool
	in         io.Reader
	out        io.Writer
}

// verifySums checks SHA256SUMS in dir: every listed file matches, and every
// file in dir is listed. It returns the names of the packages (without
// SHA256SUMS).
func verifySums(dir string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "SHA256SUMS"))
	if err != nil {
		return nil, fmt.Errorf("SHA256SUMS: %v", err)
	}
	listed := map[string]bool{}
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		sum, name, ok := strings.Cut(line, "  ")
		if !ok {
			sum, name, ok = strings.Cut(line, " *")
		}
		if !ok || len(sum) != 64 || name == "" {
			return nil, fmt.Errorf("SHA256SUMS: bad line %q", line)
		}
		if name != filepath.Base(name) || strings.ContainsAny(name, `/\`) {
			return nil, fmt.Errorf("SHA256SUMS: %q is not a plain file name", name)
		}
		got, err := fileSHA256(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("SHA256SUMS: %v", err)
		}
		if !strings.EqualFold(got, sum) {
			return nil, fmt.Errorf("SHA256SUMS: %s does not match its checksum", name)
		}
		listed[name] = true
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.Type().IsRegular() || e.Name() == "SHA256SUMS" {
			continue
		}
		if !listed[e.Name()] {
			return nil, fmt.Errorf("SHA256SUMS does not list %s", e.Name())
		}
		names = append(names, e.Name())
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%s holds no packages", dir)
	}
	sort.Strings(names)
	return names, nil
}

// requirePackages fails when names lacks a package every release ships: the
// macOS dmg, a Windows zip, a Linux tarball, a .deb and an AppImage for each
// architecture. Releases always ship AppImages, so a folder without them
// (an old run, or a partial -os build) is never published. The Windows setup
// is optional because it needs makensis.
func requirePackages(version string, names []string) error {
	have := map[string]bool{}
	for _, n := range names {
		have[n] = true
	}
	var missing []string
	need := func(name string) {
		if !have[name] {
			missing = append(missing, name)
		}
	}
	hasDeb := func(arch string) bool {
		for _, n := range names {
			if strings.HasPrefix(n, "pagezero_") && strings.HasSuffix(n, "_"+arch+".deb") {
				return true
			}
		}
		return false
	}
	need("pagezero-" + version + "-macos-universal.dmg")
	for _, arch := range []string{"amd64", "arm64"} {
		need("pagezero-" + version + "-windows-" + arch + ".zip")
		need("pagezero-" + version + "-linux-" + arch + ".tar.gz")
		need(appimageName(version, appimageArchs[arch]))
		if !hasDeb(arch) {
			missing = append(missing, "pagezero_*_"+arch+".deb")
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("the release folder is incomplete, every release ships all packages (AppImages included); missing: %s", strings.Join(missing, ", "))
	}
	return nil
}

// publish runs the checks, prints the plan, asks for confirmation, then
// creates the tag, pushes only the tag and creates the GitHub release.
func publish(o publishOpts) error {
	tag := "v" + o.version
	if err := checkPublishVersion(o.version); err != nil {
		return err
	}
	if !have("gh") {
		return fmt.Errorf("gh not found on PATH: install the GitHub CLI (https://cli.github.com)")
	}
	if out, err := exec.Command("gh", "auth", "status").CombinedOutput(); err != nil {
		return fmt.Errorf("gh is not logged in (run `gh auth login`): %v: %s", err, strings.TrimSpace(string(out)))
	}
	if status, err := capture(o.root, "git", "status", "--porcelain"); err != nil {
		return err
	} else if status != "" {
		return fmt.Errorf("worktree is not clean; commit or stash first:\n%s", status)
	}
	head, err := capture(o.root, "git", "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	names, err := verifySums(o.dir)
	if err != nil {
		return err
	}
	cl, err := os.ReadFile(filepath.Join(o.root, "CHANGELOG.md"))
	if err != nil {
		return err
	}
	notes, err := releaseNotes(string(cl), o.version)
	if err != nil {
		return err
	}
	if err := requirePackages(o.version, names); err != nil {
		return err
	}

	// Local tag: must point at HEAD when present.
	tagCommit, tagErr := capture(o.root, "git", "rev-parse", "-q", "--verify", "refs/tags/"+tag+"^{commit}")
	haveTag := tagErr == nil
	if haveTag && tagCommit != head {
		return fmt.Errorf("tag %s points at %s, not at HEAD %s", tag, short(tagCommit), short(head))
	}
	// Remote tag: must be absent or the same commit.
	remoteTag, err := remoteTagCommit(o.root, o.remote, tag)
	if err != nil {
		return err
	}
	if remoteTag != "" && remoteTag != head {
		return fmt.Errorf("%s on %s points at %s, not at HEAD %s", tag, o.remote, short(remoteTag), short(head))
	}

	sign := false
	if v, err := capture(o.root, "git", "config", "--type=bool", "--get", "tag.gpgSign"); err == nil && v == "true" {
		sign = true
	}
	tagFlag := "-a"
	if sign {
		tagFlag = "-s"
	}

	ghArgs := []string{"release", "create", tag, "--title", "PageZero " + o.version,
		"--notes-file", "<notes>", "--verify-tag"}
	if o.draft {
		ghArgs = append(ghArgs, "--draft")
	}
	if o.prerelease {
		ghArgs = append(ghArgs, "--prerelease")
	}
	files := make([]string, 0, len(names)+1)
	for _, n := range names {
		files = append(files, filepath.Join(o.dir, n))
	}
	files = append(files, filepath.Join(o.dir, "SHA256SUMS"))

	w := o.out
	fmt.Fprintf(w, "\nPublish PageZero %s from commit %s\n", o.version, short(head))
	fmt.Fprintf(w, "  draft: %v, prerelease: %v\n", o.draft, o.prerelease)
	step := 1
	if haveTag {
		fmt.Fprintf(w, "  %d. tag %s exists at HEAD (kept)\n", step, tag)
	} else {
		fmt.Fprintf(w, "  %d. git tag %s -m %q %s   (local)\n", step, tagFlag, "PageZero "+o.version, tag)
	}
	step++
	if remoteTag == head {
		fmt.Fprintf(w, "  %d. tag %s already on %s at HEAD (nothing to push)\n", step, tag, o.remote)
	} else {
		fmt.Fprintf(w, "  %d. git push %s refs/tags/%s   (only the tag; no branch is pushed)\n", step, o.remote, tag)
	}
	step++
	fmt.Fprintf(w, "  %d. gh %s\n", step, strings.Join(ghArgs, " "))
	for _, f := range files {
		fmt.Fprintf(w, "       upload %s\n", f)
	}
	fmt.Fprintf(w, "Release notes:\n%s\n", indent(notes))

	if err := confirm(o); err != nil {
		return err
	}

	if !haveTag {
		if err := run(o.root, nil, "git", "tag", tagFlag, "-m", "PageZero "+o.version, tag); err != nil {
			return fmt.Errorf("git tag: %v", err)
		}
	}
	if remoteTag != head {
		if err := run(o.root, nil, "git", "push", o.remote, "refs/tags/"+tag); err != nil {
			return fmt.Errorf("git push of tag: %v", err)
		}
	}
	notesFile, cleanup, err := writeNotesFile(notes)
	if err != nil {
		return err
	}
	defer cleanup()
	for i, a := range ghArgs {
		if a == "<notes>" {
			ghArgs[i] = notesFile
		}
	}
	if err := run(o.root, nil, "gh", append(ghArgs, files...)...); err != nil {
		return fmt.Errorf("gh release create: %v", err)
	}
	fmt.Fprintf(w, "\nreleased %s\n", tag)
	return nil
}

// remoteTagCommit returns the commit a tag points at on the remote, or "".
func remoteTagCommit(root, remote, tag string) (string, error) {
	out, err := capture(root, "git", "ls-remote", remote, "refs/tags/"+tag, "refs/tags/"+tag+"^{}")
	if err != nil {
		return "", err
	}
	// An annotated tag lists the tag object and, with ^{}, the commit; the
	// peeled line wins.
	commit := ""
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) != 2 {
			continue
		}
		if strings.HasSuffix(f[1], "^{}") || commit == "" {
			commit = f[0]
		}
	}
	return commit, nil
}

func short(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}

func indent(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, l := range lines {
		lines[i] = "  | " + l
	}
	return strings.Join(lines, "\n")
}

// releaseNotes is the CHANGELOG section of version followed by the fixed
// install steps, so every release page says how to start the unsigned apps.
func releaseNotes(changelog, version string) (string, error) {
	notes, err := extractNotes(changelog, version)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(notes, "\n") + "\n\n" + installNotes(version), nil
}

// confirm asks "Proceed? [y/N]" unless o.yes is set.
func confirm(o publishOpts) error {
	if o.yes {
		return nil
	}
	fmt.Fprint(o.out, "Proceed? [y/N] ")
	line, _ := bufio.NewReader(o.in).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return nil
	}
	return fmt.Errorf("aborted")
}

// writeNotesFile writes notes to a temporary file for gh --notes-file.
func writeNotesFile(notes string) (name string, cleanup func(), err error) {
	tmp, err := os.CreateTemp("", "pagezero-notes-*.md")
	if err != nil {
		return "", nil, err
	}
	cleanup = func() { os.Remove(tmp.Name()) }
	if _, err := tmp.WriteString(notes); err != nil {
		tmp.Close()
		cleanup()
		return "", nil, err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return "", nil, err
	}
	return tmp.Name(), cleanup, nil
}

// updateNotes rewrites the notes of an already published release (CHANGELOG
// section plus the install steps) without building, tagging or uploading.
func updateNotes(o publishOpts) error {
	tag := "v" + o.version
	if err := checkPublishVersion(o.version); err != nil {
		return err
	}
	if !have("gh") {
		return fmt.Errorf("gh not found on PATH: install the GitHub CLI (https://cli.github.com)")
	}
	if out, err := exec.Command("gh", "auth", "status").CombinedOutput(); err != nil {
		return fmt.Errorf("gh is not logged in (run `gh auth login`): %v: %s", err, strings.TrimSpace(string(out)))
	}
	cl, err := os.ReadFile(filepath.Join(o.root, "CHANGELOG.md"))
	if err != nil {
		return err
	}
	notes, err := releaseNotes(string(cl), o.version)
	if err != nil {
		return err
	}
	fmt.Fprintf(o.out, "\nRewrite the notes of the published release %s:\n", tag)
	fmt.Fprintf(o.out, "  gh release edit %s --notes-file <notes>\n", tag)
	fmt.Fprintf(o.out, "Release notes:\n%s\n", indent(notes))
	if err := confirm(o); err != nil {
		return err
	}
	file, cleanup, err := writeNotesFile(notes)
	if err != nil {
		return err
	}
	defer cleanup()
	if err := run(o.root, nil, "gh", "release", "edit", tag, "--notes-file", file); err != nil {
		return fmt.Errorf("gh release edit: %v", err)
	}
	fmt.Fprintf(o.out, "\nupdated notes of %s\n", tag)
	return nil
}
