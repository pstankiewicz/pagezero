package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// macMinVersion is the oldest macOS the bundle claims to run on. Gio 0.10.3
// needs Metal (macOS 10.14 and later); the Go 1.27 toolchain needs macOS 13, so that sets the floor.
// The binaries are linked with the same value.
const macMinVersion = "13.0"

const macBundleID = "dev.pagezero.PageZero"

// infoPlist renders the app bundle's Info.plist.
func infoPlist(version string) string {
	esc := func(s string) string {
		var b bytes.Buffer
		_ = xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	num := numericVersion(version)
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
`)
	kv := func(key, val string) {
		fmt.Fprintf(&b, "\t<key>%s</key>\n\t<string>%s</string>\n", key, esc(val))
	}
	flag := func(key string, val bool) {
		fmt.Fprintf(&b, "\t<key>%s</key>\n\t<%t/>\n", key, val)
	}
	kv("CFBundleDevelopmentRegion", "en")
	kv("CFBundleExecutable", "pagezero")
	kv("CFBundleIconFile", "pagezero")
	kv("CFBundleIdentifier", macBundleID)
	kv("CFBundleInfoDictionaryVersion", "6.0")
	kv("CFBundleName", "PageZero")
	kv("CFBundleDisplayName", "PageZero")
	kv("CFBundlePackageType", "APPL")
	kv("CFBundleShortVersionString", num)
	kv("CFBundleVersion", num)
	kv("LSApplicationCategoryType", "public.app-category.developer-tools")
	kv("LSMinimumSystemVersion", macMinVersion)
	kv("NSHumanReadableCopyright", "PageZero "+version+". GPL-3.0-or-later.")
	kv("NSPrincipalClass", "NSApplication")
	flag("NSHighResolutionCapable", true)
	b.WriteString("</dict>\n</plist>\n")
	return b.String()
}

const macReadme = `PageZero for macOS
==================

Needs macOS 13 or later (Apple silicon or Intel). Drag PageZero.app to the
Applications folder, then eject this disk image.

This build is ad-hoc signed and not notarized (no Apple Developer ID), so
Gatekeeper blocks the first start with a message that Apple cannot check the
app. That is expected. Do this once for each new version you download.

macOS 15 Sequoia and later (right-click > Open no longer works)
---------------------------------------------------------------
  1. In Finder open Applications and double-click PageZero.app. Click Done
     (or OK) in the message. Do not move the app to the Bin.
  2. Open Apple menu > System Settings > Privacy & Security.
  3. Scroll to the Security section, where PageZero is listed as blocked,
     and click "Open Anyway". (The button is there for about an hour after
     the attempt; if it is gone, try to open the app again.)
  4. Confirm with your password or Touch ID.
  5. Click "Open Anyway" (or Open) in the last dialog. PageZero starts, and
     from then on it opens with a double-click.

macOS 13 Ventura and 14 Sonoma
------------------------------
  In Finder, right-click (or Control-click) PageZero.app, choose Open, then
  Open again in the dialog. If that is refused, use the steps above.

Any macOS version, in Terminal
------------------------------
  Remove the quarantine mark, then open the app normally:

    xattr -dr com.apple.quarantine /Applications/PageZero.app

  If macOS says the app is "damaged", this is the fix.

Checking (nothing here changes the app)
---------------------------------------
    codesign -dv /Applications/PageZero.app     (shows Signature=adhoc)
    spctl -a -vv /Applications/PageZero.app     (shows "rejected": expected
                                                 for an ad-hoc, not notarized app)
    xattr /Applications/PageZero.app            (com.apple.quarantine until removed)

After each update
-----------------
  Every new download is quarantined again: replace the app in Applications
  and repeat the steps above. Settings and projects are kept.

VICE
----
  PageZero runs programs in the VICE emulator and ships no ROMs. Install VICE
  (3.10 or later, for example "brew install vice"). PageZero finds x64sc in
  your PATH and in /opt/homebrew/bin, /usr/local/bin, /opt/local/bin and the
  official VICE folders in /Applications. For another place, set the full path
  in ~/Library/Application Support/pagezero/settings.toml:

    [vice]
    c64 = "/path/to/x64sc"

The full user manual is MANUAL.md on this disk image (and inside the app, in
Contents/Resources).

PageZero is licensed under the GPL-3.0-or-later; see LICENSE,
THIRD_PARTY_NOTICES.md and LICENSES-THIRD-PARTY.txt.
`

// buildMacOS builds the universal app bundle, signs it, packs the .dmg and
// verifies the result.
func buildMacOS(c *config) error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("the macOS package must be built on macOS (cgo, codesign, lipo, hdiutil)")
	}
	for _, tool := range []string{"clang", "lipo", "codesign", "hdiutil"} {
		if !have(tool) {
			return fmt.Errorf("%s not found (install the Xcode command line tools: xcode-select --install)", tool)
		}
	}
	stage := filepath.Join(c.stageDir, "macos")
	if err := resetDir(stage); err != nil {
		return err
	}

	// Two native builds with the Apple toolchain, one per slice; clang's
	// -arch picks the C target. This is not cgo cross-compilation to another OS.
	minFlag := "-mmacosx-version-min=" + macMinVersion
	slices := map[string]string{}
	for _, arch := range []struct{ goarch, clang string }{{"arm64", "arm64"}, {"amd64", "x86_64"}} {
		out := filepath.Join(stage, "pagezero-"+arch.goarch)
		env := []string{
			"GOOS=darwin", "GOARCH=" + arch.goarch, "CGO_ENABLED=1",
			"CC=clang -arch " + arch.clang, "CXX=clang++ -arch " + arch.clang,
			"CGO_CFLAGS=" + minFlag, "CGO_CXXFLAGS=" + minFlag, "CGO_LDFLAGS=" + minFlag,
		}
		if err := run(c.root, env, "go", "build", "-trimpath", "-ldflags="+c.ldflags(), "-o", out, "./cmd/pagezero"); err != nil {
			return fmt.Errorf("build %s: %w", arch.goarch, err)
		}
		slices[arch.goarch] = out
	}
	universal := filepath.Join(stage, "pagezero")
	if err := run(c.root, nil, "lipo", "-create", "-output", universal, slices["arm64"], slices["amd64"]); err != nil {
		return err
	}

	// The bundle.
	app := filepath.Join(stage, "PageZero.app")
	contents := filepath.Join(app, "Contents")
	if err := copyFile(universal, filepath.Join(contents, "MacOS", "pagezero"), 0o755); err != nil {
		return err
	}
	if err := copyFile(filepath.Join(c.root, "assets", "icons", "pagezero.icns"), filepath.Join(contents, "Resources", "pagezero.icns"), 0o644); err != nil {
		return err
	}
	for _, f := range c.licenseFiles() {
		if err := copyFile(f.src, filepath.Join(contents, "Resources", f.name), 0o644); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(infoPlist(c.version)), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(contents, "PkgInfo"), []byte("APPL????"), 0o644); err != nil {
		return err
	}

	if err := signMacApp(c, app); err != nil {
		return err
	}
	if err := verifyMacApp(c, app); err != nil {
		return err
	}

	// The disk image: app, Applications link, README and licenses.
	disk := filepath.Join(stage, "dmg")
	if err := os.MkdirAll(disk, 0o755); err != nil {
		return err
	}
	if err := run(c.root, nil, "ditto", app, filepath.Join(disk, "PageZero.app")); err != nil {
		return err
	}
	if err := os.Symlink("/Applications", filepath.Join(disk, "Applications")); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(disk, "README.txt"), []byte(macReadme), 0o644); err != nil {
		return err
	}
	for _, f := range c.licenseFiles() {
		if err := copyFile(f.src, filepath.Join(disk, f.name), 0o644); err != nil {
			return err
		}
	}
	dmg := filepath.Join(c.outDir, fmt.Sprintf("pagezero-%s-macos-universal.dmg", c.version))
	_ = os.Remove(dmg)
	if err := run(c.root, nil, "hdiutil", "create", "-volname", "PageZero", "-srcfolder", disk, "-ov", "-format", "UDZO", dmg); err != nil {
		return err
	}
	if c.macIdentity != "" {
		if err := run(c.root, nil, "codesign", "--force", "--timestamp", "-s", c.macIdentity, dmg); err != nil {
			return err
		}
	}
	if err := run(c.root, nil, "hdiutil", "verify", dmg); err != nil {
		return err
	}
	fmt.Println("macOS package:", dmg)

	if c.runBench {
		// Non-fatal: the report is part of the verification, not a gate here.
		benchOut := filepath.Join(c.outDir, "verify")
		if err := os.MkdirAll(benchOut, 0o755); err != nil {
			return err
		}
		bin := filepath.Join(app, "Contents", "MacOS", "pagezero")
		runner := "macos-" + runtime.GOARCH
		if err := run(c.root, nil, "go", "run", "./tools/bench", "-bin", bin, "-runner", runner,
			"-out", filepath.Join(benchOut, "bench-"+runner+".json")); err != nil {
			fmt.Fprintf(os.Stderr, "release: bench from the bundle reported a problem: %v\n", err)
		}
	}
	return nil
}

// signMacApp signs the bundle: ad-hoc by default, with a real identity,
// hardened runtime and a secure timestamp when one is given.
func signMacApp(c *config, app string) error {
	if c.macIdentity == "" {
		return run(c.root, nil, "codesign", "--force", "--deep", "-s", "-", app)
	}
	return run(c.root, nil, "codesign", "--force", "--deep", "--options", "runtime", "--timestamp", "-s", c.macIdentity, app)
}

// verifyMacApp checks the signature, the slices, and that the binary starts.
func verifyMacApp(c *config, app string) error {
	if err := run(c.root, nil, "codesign", "--verify", "--deep", "--strict", "--verbose=2", app); err != nil {
		return fmt.Errorf("codesign verify: %w", err)
	}
	bin := filepath.Join(app, "Contents", "MacOS", "pagezero")
	archs, err := capture(c.root, "lipo", "-archs", bin)
	if err != nil {
		return err
	}
	fmt.Println("lipo -archs:", archs)
	if !strings.Contains(archs, "arm64") || !strings.Contains(archs, "x86_64") {
		return fmt.Errorf("bundle binary is not universal: %q", archs)
	}
	got, err := capture(c.root, bin, "-version")
	if err != nil {
		return err
	}
	fmt.Println("bundle binary:", got)
	if !strings.HasSuffix(got, c.version) {
		return fmt.Errorf("bundle binary reports %q, want version %s", got, c.version)
	}
	// Running the amd64 slice needs Rosetta, and on Apple Silicon macOS shows
	// its Rosetta deprecation notice each time, so it is opt-in.
	if os.Getenv("PZ_RELEASE_ROSETTA") != "1" {
		fmt.Println("amd64 slice not run (set PZ_RELEASE_ROSETTA=1 to run it under Rosetta)")
	} else if have("arch") {
		if got, err := capture(c.root, "arch", "-x86_64", bin, "-version"); err == nil {
			fmt.Println("amd64 slice (Rosetta):", got)
		} else {
			fmt.Println("amd64 slice not run (no Rosetta?):", err)
		}
	}
	return nil
}
