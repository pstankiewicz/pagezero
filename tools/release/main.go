// Command release builds the PageZero release packages on the local machine.
//
// Run from the repository root:
//
//	go run ./tools/release [-os macos,windows,linux] [-version X]
//	    [-mac-identity ID] [-win-cert FILE]
//
// Packages and SHA256SUMS land in dist/release/<version>/. See
// docs/release.md for prerequisites and what is verified per OS.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// config is what every packaging step needs.
type config struct {
	root     string // repository root
	outDir   string // dist/release/<version>: finished packages
	stageDir string // dist/release/.stage/<version>: scratch space
	version  string // full version, e.g. 0.3.0-dev+abc1234
	epoch    int64  // commit time, used as the timestamp inside packages

	macIdentity string // codesign identity; empty means ad-hoc
	winCert     string // PKCS#12 file for osslsigncode; empty means unsigned
	winTS       string // RFC 3161 timestamp server for osslsigncode
	runBench    bool   // macOS: run the budget bench from inside the bundle
	linuxTests  bool   // Linux: run go test ./... in the arm64 container
}

func main() {
	osList := flag.String("os", "macos,windows,linux", "comma-separated target systems: macos, windows, linux")
	version := flag.String("version", "", "version to embed (default: from git, see docs/release.md)")
	macIdentity := flag.String("mac-identity", "", "macOS codesign identity (Developer ID Application: ...); default is ad-hoc signing")
	winCert := flag.String("win-cert", "", "PKCS#12 (.pfx) certificate to sign Windows files with osslsigncode; password in $PAGEZERO_WIN_CERT_PASSWORD")
	winTS := flag.String("win-timestamp", "http://timestamp.digicert.com", "timestamp server used when signing Windows files")
	bench := flag.Bool("mac-bench", true, "macOS: run the budget bench on the bundle binary")
	linuxTests := flag.Bool("linux-tests", true, "Linux: run go test ./... once in the arm64 container")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}

	targets := map[string]bool{}
	for _, name := range strings.Split(*osList, ",") {
		name = strings.TrimSpace(name)
		switch name {
		case "macos", "windows", "linux":
			targets[name] = true
		case "":
		default:
			fatalf("unknown -os value %q (want macos, windows or linux)", name)
		}
	}
	if len(targets) == 0 {
		fatalf("-os is empty")
	}

	root, err := repoRoot()
	if err != nil {
		fatalf("%v", err)
	}
	ver := *version
	if ver == "" {
		var how string
		ver, how = gitVersion(root)
		fmt.Printf("version %s (%s)\n", ver, how)
	}
	if strings.ContainsAny(ver, "/\\ \t") || ver == "" {
		fatalf("invalid version %q", ver)
	}
	cfg := &config{
		root:        root,
		outDir:      filepath.Join(root, "dist", "release", ver),
		stageDir:    filepath.Join(root, "dist", "release", ".stage", ver),
		version:     ver,
		epoch:       commitEpoch(root),
		macIdentity: *macIdentity,
		winCert:     *winCert,
		winTS:       *winTS,
		runBench:    *bench,
		linuxTests:  *linuxTests,
	}
	for _, d := range []string{cfg.outDir, cfg.stageDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			fatalf("%v", err)
		}
	}
	// One licenses file serves every package.
	lic, err := thirdPartyLicenses(root)
	if err != nil {
		fatalf("licenses: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cfg.stageDir, licensesName), []byte(lic), 0o644); err != nil {
		fatalf("%v", err)
	}

	failed := false
	for _, step := range []struct {
		name string
		fn   func(*config) error
	}{
		{"macos", buildMacOS},
		{"windows", buildWindows},
		{"linux", buildLinux},
	} {
		if !targets[step.name] {
			continue
		}
		fmt.Printf("\n=== %s ===\n", step.name)
		if err := step.fn(cfg); err != nil {
			fmt.Fprintf(os.Stderr, "release: %s: %v\n", step.name, err)
			failed = true
		}
	}

	if err := writeChecksums(cfg.outDir); err != nil {
		fatalf("checksums: %v", err)
	}
	fmt.Printf("\npackages and SHA256SUMS: %s\n", cfg.outDir)
	if failed {
		os.Exit(1)
	}
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "release: "+format+"\n", args...)
	os.Exit(1)
}

// repoRoot returns the directory holding go.mod, searching upward from the
// working directory.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found: run from inside the repository")
		}
		dir = parent
	}
}

// ldflags returns the linker flags that embed the version.
func (c *config) ldflags(extra ...string) string {
	flags := append([]string{"-s", "-w"}, extra...)
	flags = append(flags, "-X", "main.version="+c.version)
	return strings.Join(flags, " ")
}

// licenseFiles are the files copied into every package next to the binary.
func (c *config) licenseFiles() []srcFile {
	return []srcFile{
		{src: filepath.Join(c.root, "LICENSE"), name: "LICENSE"},
		{src: filepath.Join(c.root, "THIRD_PARTY_NOTICES.md"), name: "THIRD_PARTY_NOTICES.md"},
		{src: filepath.Join(c.stageDir, licensesName), name: licensesName},
	}
}
