package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const winReadme = `PageZero for Windows
====================

Unzip the folder anywhere and run pagezero.exe. No installation is needed.
The installer (pagezero-*-setup.exe), when present, installs for the
current user only and needs no administrator rights.

This build is not code-signed unless it says so in its release notes, so
Windows SmartScreen may warn on first launch: choose "More info", then
"Run anyway".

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
// installer. Gio uses no cgo on Windows, so building from macOS is fine.
func buildWindows(c *config) error {
	ico, err := os.ReadFile(filepath.Join(c.root, "assets", "icons", "pagezero.ico"))
	if err != nil {
		return err
	}
	if c.winCert != "" && !have("osslsigncode") {
		return fmt.Errorf("-win-cert needs osslsigncode (brew install osslsigncode)")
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
	buildErr := run(c.root, []string{"GOOS=windows", "GOARCH=" + arch, "CGO_ENABLED=0"},
		"go", "build", "-trimpath", "-ldflags="+c.ldflags("-H", "windowsgui"), "-o", exe, "./cmd/pagezero")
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
		StageFiles: []string{"pagezero.exe", "README.txt", "LICENSE", "THIRD_PARTY_NOTICES.md", licensesName},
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
