package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// baseVersion is the version of the next release; development builds are
// named <baseVersion>-dev+<commit>.
const baseVersion = "1.10.1"

// licensesName is the generated third-party licenses file in each package.
const licensesName = "LICENSES-THIRD-PARTY.txt"

// srcFile is a file to put in a package: src on disk, name inside the package.
type srcFile struct {
	src  string
	name string
	exec bool
}

// run executes a command, streaming its output. env entries are added to the
// process environment.
func run(dir string, env []string, name string, args ...string) error {
	fmt.Printf("$ %s %s\n", name, strings.Join(args, " "))
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// capture executes a command and returns its trimmed standard output.
func capture(dir string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s %s: %v: %s", name, strings.Join(args, " "), err, strings.TrimSpace(errb.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

// have reports whether an executable is on PATH.
func have(tool string) bool {
	_, err := exec.LookPath(tool)
	return err == nil
}

// formatVersion turns the output of `git describe --tags --always --dirty`
// into a version. With a tag, the tag (without a leading "v") is used as is.
// Without any tag, describe prints only the abbreviated commit, optionally
// followed by "-dirty", and the result is <baseVersion>-dev+<commit>, with
// ".dirty" appended for a modified tree.
func formatVersion(describe string, hasTag bool) string {
	if hasTag {
		return strings.TrimPrefix(describe, "v")
	}
	sha := strings.TrimSuffix(describe, "-dirty")
	v := baseVersion + "-dev+" + sha
	if sha != describe {
		v += ".dirty"
	}
	return v
}

// gitVersion derives the default version from git and says how.
func gitVersion(root string) (version, how string) {
	describe, err := capture(root, "git", "describe", "--tags", "--always", "--dirty")
	if err != nil {
		return baseVersion + "-dev", "git unavailable"
	}
	_, tagErr := capture(root, "git", "describe", "--tags", "--abbrev=0")
	hasTag := tagErr == nil
	how = "git describe --tags --always --dirty"
	if !hasTag {
		how += "; no tags, so " + baseVersion + "-dev+<commit>"
	}
	return formatVersion(describe, hasTag), how
}

// commitEpoch is the commit time of HEAD, or 0 when unknown. Packages use it
// as the file timestamp so rebuilding the same commit gives the same bytes.
func commitEpoch(root string) int64 {
	s, err := capture(root, "git", "log", "-1", "--format=%ct")
	if err != nil {
		return 0
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

// numericVersion returns the leading dotted-number part of v ("0.3.0-dev+x"
// gives "0.3.0"), for formats that only accept numbers.
func numericVersion(v string) string {
	end := 0
	for end < len(v) && (v[end] == '.' || v[end] >= '0' && v[end] <= '9') {
		end++
	}
	return strings.Trim(v[:end], ".")
}

// copyFile copies src to dst with the given mode, creating directories.
func copyFile(src, dst string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// resetDir removes dir and creates it empty.
func resetDir(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return os.MkdirAll(dir, 0o755)
}

// writeZip writes files into a zip, all under the folder top.
func writeZip(path, top string, files []srcFile, epoch int64) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	mod := time.Unix(epoch, 0).UTC()
	for _, sf := range files {
		data, err := os.ReadFile(sf.src)
		if err != nil {
			f.Close()
			return err
		}
		mode := os.FileMode(0o644)
		if sf.exec {
			mode = 0o755
		}
		hdr := &zip.FileHeader{Name: top + "/" + sf.name, Method: zip.Deflate, Modified: mod}
		hdr.SetMode(mode)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			f.Close()
			return err
		}
		if _, err := w.Write(data); err != nil {
			f.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// fileSHA256 returns the hex SHA-256 of a file.
func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// writeChecksums writes SHA256SUMS for every regular file directly inside dir
// (the format `shasum -a 256 -c` reads).
func writeChecksums(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && e.Name() != "SHA256SUMS" {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	var b strings.Builder
	for _, n := range names {
		sum, err := fileSHA256(filepath.Join(dir, n))
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "%s  %s\n", sum, n)
	}
	return os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(b.String()), 0o644)
}

// vcsInfo is what the release stamps into every binary, so all systems print
// the same build line. Go's own vcs.* stamps are off (-buildvcs=false): they
// count untracked files as modified and are missing in the read-only container.
type vcsInfo struct {
	commit string // full hash of HEAD; empty when unknown
	date   string // commit time, UTC, RFC 3339 with a Z
	dirty  bool   // tracked files differ from HEAD
}

// gitVCS reads the build information from git; zero value when unavailable.
func gitVCS(root string) vcsInfo {
	commit, err := capture(root, "git", "rev-parse", "HEAD")
	if err != nil {
		return vcsInfo{}
	}
	v := vcsInfo{commit: commit}
	if s, err := capture(root, "git", "log", "-1", "--format=%cI"); err == nil {
		v.date = utcTime(s)
	}
	st, err := capture(root, "git", "status", "--porcelain", "--untracked-files=no")
	v.dirty = err != nil || st != ""
	return v
}

// utcTime converts a strict ISO 8601 time to UTC RFC 3339; "" if unparsable.
func utcTime(s string) string {
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(s))
	if err != nil {
		return ""
	}
	return t.UTC().Format("2006-01-02T15:04:05Z")
}

// ldflags are the -X settings for internal/buildinfo; none without a commit.
func (v vcsInfo) ldflags() []string {
	if v.commit == "" {
		return nil
	}
	const pkg = "pagezero/internal/buildinfo."
	return []string{"-X", pkg + "commit=" + v.commit, "-X", pkg + "date=" + v.date, "-X", pkg + "dirty=" + strconv.FormatBool(v.dirty)}
}

// versionLineOK reports whether the output of `pagezero -version` is
// "pagezero <version>", optionally followed by " (commit ..., ...)".
func versionLineOK(got, version string) bool {
	rest, ok := strings.CutPrefix(strings.TrimSpace(got), "pagezero "+version)
	if !ok {
		return false
	}
	return rest == "" || strings.HasPrefix(rest, " (") && strings.HasSuffix(rest, ")")
}
