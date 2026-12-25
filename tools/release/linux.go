package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// debVersion converts a version to Debian syntax: a pre-release marker sorts
// before the release with "~" (0.3.0~dev+abc sorts before 0.3.0).
func debVersion(v string) string {
	if i := strings.Index(v, "-"); i >= 0 {
		v = v[:i] + "~" + v[i+1:]
	}
	return strings.ReplaceAll(v, "-", ".")
}

// dockerReady reports whether the Docker daemon answers.
func dockerReady() error {
	if !have("docker") {
		return fmt.Errorf("docker not found")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", "info", "--format", "{{.ServerVersion}}").CombinedOutput()
	if err != nil {
		return fmt.Errorf("the Docker daemon does not answer (start Docker Desktop): %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// buildLinux builds the Linux packages inside Linux containers: each
// architecture runs a native Linux toolchain (arm64 natively on Apple
// silicon, amd64 under Docker's emulation), so cgo is never cross-compiled.
func buildLinux(c *config) error {
	if err := dockerReady(); err != nil {
		fmt.Println("Linux packages skipped:", err)
		return fmt.Errorf("skipped: %v", err)
	}
	dockerfileDir := filepath.Join(c.root, "tools", "release", "linux")
	// Every release ships AppImages: fetch the pinned tools first and fail
	// before the long container builds when they cannot be had.
	if err := ensureAppImageTools(dockerfileDir, []string{"x86_64", "aarch64"}, downloadFile); err != nil {
		return err
	}
	modCache, err := capture(c.root, "go", "env", "GOMODCACHE")
	if err != nil {
		return err
	}
	testsRun := false
	var problems []string
	for _, arch := range []string{"arm64", "amd64"} {
		runTests := c.linuxTests && !testsRun
		if err := buildLinuxArch(c, arch, dockerfileDir, modCache, runTests); err != nil {
			fmt.Fprintf(os.Stderr, "release: linux-%s: %v\n", arch, err)
			problems = append(problems, arch)
		}
		testsRun = true
	}
	if len(problems) > 0 {
		return fmt.Errorf("failed for %s", strings.Join(problems, ", "))
	}
	return nil
}

func buildLinuxArch(c *config, arch, dockerfileDir, modCache string, runTests bool) error {
	image := "pagezero-release-" + arch
	platform := "linux/" + arch
	if err := run(c.root, nil, "docker", "build", "--platform", platform, "-t", image, dockerfileDir); err != nil {
		return err
	}
	tests := "0"
	if runTests {
		tests = "1"
	}
	args := []string{
		"run", "--rm", "--platform", platform,
		"-e", "VERSION=" + c.version,
		"-e", "COMMIT=" + c.vcs.commit,
		"-e", "COMMIT_DATE=" + c.vcs.date,
		"-e", "DIRTY=" + strconv.FormatBool(c.vcs.dirty),
		"-e", "DEB_VERSION=" + debVersion(c.version),
		"-e", "RUN_TESTS=" + tests,
		"-e", "APPIMAGETOOL_SHA256=" + appimageTools[appimageArchs[arch]].SHA256,
		"-e", "RUNTIME_SHA256=" + appimageRuntimes[appimageArchs[arch]].SHA256,
		"-e", fmt.Sprintf("SOURCE_DATE_EPOCH=%d", c.epoch),
		// Modules come from the host's module cache; no network inside.
		"-e", "GOPROXY=off",
		"-v", c.root + ":/src:ro",
		"-v", c.stageDir + ":/stage",
		"-v", modCache + ":/go/pkg/mod",
		"-v", "pagezero-release-gocache-" + arch + ":/root/.cache/go-build",
		image, "sh", "/src/tools/release/linux/build.sh",
	}
	if err := run(c.root, nil, "docker", args...); err != nil {
		return err
	}
	out := filepath.Join(c.stageDir, "linux-"+arch)
	if runTests {
		fmt.Println("go test ./... in the", arch, "container: passed (log:", filepath.Join(out, "go-test.log")+")")
	}
	if err := checkAppImages(out, c.version, appimageArchs[arch]); err != nil {
		return err
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		return err
	}
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !hasSuffixAny(n, ".tar.gz", ".deb", ".AppImage") {
			continue
		}
		if err := copyFile(filepath.Join(out, n), filepath.Join(c.outDir, n), 0o644); err != nil {
			return err
		}
		fmt.Println("linux package:", filepath.Join(c.outDir, n))
	}
	if _, err := os.Stat(filepath.Join(out, "AppDir")); err == nil {
		fmt.Println("AppDir prepared:", filepath.Join(out, "AppDir"))
	}
	return nil
}
