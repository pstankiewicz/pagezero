// Command smoke runs the Linux smoke test of PageZero in Docker (proposal X3
// of docs/audit-1.0.md): a real window on a virtual X server (and, with
// -wayland, under a headless Weston), driven like a user.
//
//	go run ./tools/smoke -out /tmp/smoke
//	go run ./tools/smoke -arch arm64 -vice-data /opt/homebrew/share/vice -out /tmp/smoke
//
// Everything runs inside containers built on the release image of
// tools/release; nothing is installed on the host and no x86-64 binary runs
// on an Apple silicon host unless you ask for -arch amd64 (then under Docker's
// emulation, which is slow). The checks are in tools/smoke/check, the XDND
// drag source in tools/smoke/xdnd. See tools/smoke/README.md.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func main() {
	arch := flag.String("arch", runtime.GOARCH, "arm64 or amd64 (the Docker platform)")
	out := flag.String("out", "", "folder for screenshots and logs (required; created)")
	viceData := flag.String("vice-data", "", "your VICE data folder (the one with C64/ and DRIVES/): its ROMs are copied into the container's VICE at run time, never into the repository; without it the VICE run check is skipped")
	wayland := flag.Bool("wayland", true, "also run the Wayland check")
	flag.Parse()
	if *out == "" {
		fmt.Fprintln(os.Stderr, "smoke: -out is required")
		os.Exit(2)
	}
	if err := run(*arch, *out, *viceData, *wayland); err != nil {
		fmt.Fprintln(os.Stderr, "smoke:", err)
		os.Exit(1)
	}
}

func docker(args ...string) error {
	c := exec.Command("docker", args...)
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	return c.Run()
}

func run(arch, out, viceData string, wayland bool) error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		return fmt.Errorf("run it from the repository root")
	}
	if out, err = filepath.Abs(out); err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	modCache, err := exec.Command("go", "env", "GOMODCACHE").Output()
	if err != nil {
		return err
	}
	platform := "linux/" + arch
	base := "pagezero-release-" + arch
	image := "pagezero-smoke-" + arch
	if err := docker("build", "-q", "--platform", platform, "-t", base, filepath.Join(root, "tools", "release", "linux")); err != nil {
		return err
	}
	if err := docker("build", "-q", "--platform", platform, "--build-arg", "BASE="+base+":latest", "-t", image, filepath.Join(root, "tools", "smoke")); err != nil {
		return err
	}
	args := []string{
		"run", "--rm", "--platform", platform,
		"-e", "GOPROXY=off", "-e", "VICE_ROMS=" + boolStr(viceData != ""), "-e", "WAYLAND=" + boolStr(wayland),
		"-v", root + ":/src:ro",
		"-v", strings.TrimSpace(string(modCache)) + ":/go/pkg/mod",
		"-v", "pagezero-release-gocache-" + arch + ":/root/.cache/go-build",
		"-v", out + ":/out",
	}
	if viceData != "" {
		args = append(args, "-v", viceData+":/vice-data:ro")
	}
	args = append(args, "-w", "/src", image, "sh", "/src/tools/smoke/container.sh")
	return docker(args...)
}

func boolStr(b bool) string {
	if b {
		return "1"
	}
	return "0"
}
