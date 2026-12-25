package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const winReadme = `PageZero for Windows
====================

Needs 64-bit Windows (amd64 or arm64; use the package that matches).

Zip: unzip the folder anywhere and double-click pagezero.exe. No installation
is needed.
Installer (pagezero-*-setup.exe), when present: run it. It installs for the
current user only, needs no administrator rights, adds PageZero to the Start
menu and can be removed in Settings > Apps.

This build is not code-signed with a certificate Windows trusts, so Windows
SmartScreen may show "Windows protected your PC" on first launch: click
"More info", then "Run anyway". (If a downloaded file is blocked, right-click
it > Properties > Unblock; for a zip, do this before unzipping.)

VICE: PageZero runs programs in the VICE emulator and ships no ROMs. Unzip
VICE (3.10 or later) from vice-emu.sourceforge.io and, unless x64sc.exe is on
your PATH, set its full path in %AppData%\pagezero\settings.toml:

  [vice]
  c64 = 'C:\Tools\GTK3VICE-3.10\bin\x64sc.exe'

The interface language follows Windows; to force it, start PageZero with
"-lang pl" or "-lang en".

The full user manual is MANUAL.md in this folder.

PageZero is licensed under the GPL-3.0-or-later; see LICENSE,
THIRD_PARTY_NOTICES.md and LICENSES-THIRD-PARTY.txt.
`

// winVersionInfo is the version resource for the given version.
func winVersionInfo(version string) versionInfo {
	v4 := parseVersion4(version)
	return versionInfo{
		file:    v4,
		product: v4,
		strings: [][2]string{
			{"CompanyName", "PageZero"},
			{"FileDescription", "PageZero, an IDE for Commodore 64 development"},
			{"FileVersion", version},
			{"InternalName", "pagezero"},
			{"LegalCopyright", "GPL-3.0-or-later"},
			{"OriginalFilename", "pagezero.exe"},
			{"ProductName", "PageZero"},
			{"ProductVersion", version},
		},
	}
}

// buildWindows builds one zip per architecture and, when makensis exists, an
// installer. The binary has C and C++ in it (reSIDfp, miniaudio), so it is
// built with cgo in a Linux container that holds a MinGW-w64 cross toolchain
// (tools/release/windows); the resources, packaging and signing stay on the
// host.
func buildWindows(c *config) error {
	ico, err := os.ReadFile(filepath.Join(c.root, "assets", "icons", "pagezero.ico"))
	if err != nil {
		return err
	}
	if c.winCert != "" && !have("osslsigncode") {
		return fmt.Errorf("-win-cert needs osslsigncode (brew install osslsigncode)")
	}
	if err := dockerReady(); err != nil {
		fmt.Println("Windows packages skipped:", err)
		return fmt.Errorf("skipped: %v", err)
	}
	haveNSIS := have("makensis")
	if !haveNSIS {
		fmt.Println("makensis not found: the installers are skipped (install: brew install makensis);")
		fmt.Println("the installer scripts are still written next to the staged files.")
	}
	var problems []string
	for _, arch := range []string{"amd64", "arm64"} {
		if err := buildWindowsArch(c, arch, ico, haveNSIS); err != nil {
			fmt.Fprintf(os.Stderr, "release: windows-%s: %v\n", arch, err)
			problems = append(problems, arch)
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("failed for %s", strings.Join(problems, ", "))
	}
	return nil
}

func buildWindowsArch(c *config, arch string, ico []byte, haveNSIS bool) error {
	stage := filepath.Join(c.stageDir, "windows-"+arch)
	if err := resetDir(stage); err != nil {
		return err
	}
	// The resource object goes into the main package directory for the
	// build only; *.syso is git-ignored and removed afterwards.
	syso, err := windowsSyso(arch, ico, winVersionInfo(c.version))
	if err != nil {
		return err
	}
	sysoPath := filepath.Join(c.root, "cmd", "pagezero", "rsrc_windows_"+arch+".syso")
	if err := os.WriteFile(sysoPath, syso, 0o644); err != nil {
		return err
	}
	exe := filepath.Join(stage, "pagezero.exe")
	buildErr := buildWindowsExe(c, arch)
	_ = os.Remove(sysoPath)
	if buildErr != nil {
		return buildErr
	}
	if err := signWindows(c, exe); err != nil {
		return err
	}

	top := fmt.Sprintf("pagezero-%s-windows-%s", c.version, arch)
	if err := os.WriteFile(filepath.Join(stage, "README.txt"), []byte(winReadme), 0o644); err != nil {
		return err
	}
	files := []srcFile{{src: exe, name: "pagezero.exe", exec: true}, {src: filepath.Join(stage, "README.txt"), name: "README.txt"}}
	files = append(files, c.licenseFiles()...)
	zipPath := filepath.Join(c.outDir, top+".zip")
	if err := writeZip(zipPath, top, files, c.epoch); err != nil {
		return err
	}
	fmt.Println("windows package:", zipPath)

	// The installer script and its inputs.
	for _, f := range c.licenseFiles() {
		if err := copyFile(f.src, filepath.Join(stage, f.name), 0o644); err != nil {
			return err
		}
	}
	setup := top + "-setup.exe"
	nsi := nsisScript(nsisParams{
		Version:    c.version,
		Version4:   parseVersion4(c.version),
		Arch:       arch,
		Icon:       filepath.Join(c.root, "assets", "icons", "pagezero.ico"),
		OutFile:    filepath.Join(c.outDir, setup),
		StageFiles: []string{"pagezero.exe", "README.txt", manualName, "LICENSE", "THIRD_PARTY_NOTICES.md", licensesName},
	})
	nsiPath := filepath.Join(stage, "installer.nsi")
	if err := os.WriteFile(nsiPath, []byte(nsi), 0o644); err != nil {
		return err
	}
	if !haveNSIS {
		return nil
	}
	// makensis converts the Unicode script with the C library; in the "C"
	// locale (an unset LANG, as in a plain launchd or CI environment) it
	// dies with std::bad_alloc, so it always runs in a UTF-8 locale.
	if err := run(stage, []string{"LC_ALL=C.UTF-8"}, "makensis", "-V2", "installer.nsi"); err != nil {
		return err
	}
	if err := signWindows(c, filepath.Join(c.outDir, setup)); err != nil {
		return err
	}
	fmt.Println("windows installer:", filepath.Join(c.outDir, setup))
	return nil
}

// windowsImage builds (or reuses) the container image with the cross
// toolchain.
func windowsImage(c *config) (string, error) {
	image := "pagezero-release-windows"
	dir := filepath.Join(c.root, "tools", "release", "windows")
	if err := run(c.root, nil, "docker", "build", "-t", image, dir); err != nil {
		return "", err
	}
	return image, nil
}

// buildWindowsExe runs the cgo build of pagezero.exe in the container. The
// result is /stage/windows-<arch>/pagezero.exe, that is c.stageDir on the host.
func buildWindowsExe(c *config, arch string) error {
	image, err := windowsImage(c)
	if err != nil {
		return err
	}
	modCache, err := capture(c.root, "go", "env", "GOMODCACHE")
	if err != nil {
		return err
	}
	args := []string{
		"run", "--rm",
		"-e", "VERSION=" + c.version,
		"-e", "COMMIT=" + c.vcs.commit,
		"-e", "COMMIT_DATE=" + c.vcs.date,
		"-e", "DIRTY=" + strconv.FormatBool(c.vcs.dirty),
		// Modules come from the host's module cache; no network inside.
		"-e", "GOPROXY=off",
		"-v", c.root + ":/src:ro",
		"-v", c.stageDir + ":/stage",
		"-v", modCache + ":/go/pkg/mod",
		"-v", "pagezero-release-gocache-windows-" + arch + ":/root/.cache/go-build",
		image, "sh", "/src/tools/release/windows/build.sh", arch,
	}
	return run(c.root, nil, "docker", args...)
}

// signWindows signs an .exe in place with osslsigncode when -win-cert is set.
// The certificate password comes from $PAGEZERO_WIN_CERT_PASSWORD.
func signWindows(c *config, path string) error {
	if c.winCert == "" {
		return nil
	}
	signed := path + ".signed"
	args := []string{"sign", "-pkcs12", c.winCert, "-n", "PageZero", "-h", "sha256", "-t", c.winTS, "-in", path, "-out", signed}
	if pass := os.Getenv("PAGEZERO_WIN_CERT_PASSWORD"); pass != "" {
		args = append(args, "-pass", pass)
	}
	if err := run(c.root, nil, "osslsigncode", args...); err != nil {
		return err
	}
	if err := run(c.root, nil, "osslsigncode", "verify", "-in", signed); err != nil {
		fmt.Fprintln(os.Stderr, "release: osslsigncode verify failed (a self-signed certificate does that):", err)
	}
	return os.Rename(signed, path)
}
