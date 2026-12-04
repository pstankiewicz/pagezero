# Release packaging

`tools/release` builds the release packages on the local machine (there is no
CI for releases). It is a Go program that uses only the standard library.

    go run ./tools/release [-os macos,windows,linux] [-version X]
        [-mac-identity ID] [-win-cert FILE]

Run it from the repository root on an Apple-silicon or Intel Mac. Output goes
to `dist/release/<version>/` (git-ignored) with a `SHA256SUMS` file; scratch
files are in `dist/release/.stage/<version>/`. Running a subset of systems
keeps the packages of earlier runs and recomputes `SHA256SUMS` over all of
them. The exit status is 1 when a requested system failed or was skipped.

## Version

`-version X` sets it. By default it comes from
`git describe --tags --always --dirty`. While the repository has no tags the
result is `0.3.0-dev+<shortsha>` (with `.dirty` appended for a modified
tree); with a tag, the tag without its leading `v`. The value is embedded
with `-ldflags "-X main.version=..."` and printed by `pagezero -version`.
The `0.3.0` base is `baseVersion` in `tools/release/util.go`; change it when
the next release number changes. The `.deb` uses `0.3.0~dev+<sha>` so a
development build sorts before the release.

## Prerequisites

| System | Needs |
| --- | --- |
| all | Go (version of `go.mod`), a populated module cache (`go mod download` once) |
| macOS package | macOS with the Xcode command line tools: `clang`, `lipo`, `codesign`, `hdiutil`, `ditto` |
| Windows packages | nothing extra; Gio needs no cgo on Windows. Optional: `makensis` (installer), `osslsigncode` (signing) |
| Linux packages | Docker with a running daemon. The image `golang:1.27.4-bookworm` and Debian packages are pulled by `docker build`; nothing else uses the network |

Install the optional tools with `brew install makensis osslsigncode`.

## What it builds

| File | Contents |
| --- | --- |
| `pagezero-<v>-macos-universal.dmg` | `PageZero.app` (arm64 + x86_64), `Applications` link, README with the Gatekeeper note, licenses |
| `pagezero-<v>-windows-{amd64,arm64}.zip` | `pagezero.exe` (GUI subsystem, icon and version resource), README, licenses |
| `pagezero-<v>-windows-{amd64,arm64}-setup.exe` | NSIS installer: per user, no admin rights, Start menu shortcut, uninstaller. Needs `makensis`, which runs with `LC_ALL=C.UTF-8` (in the "C" locale it crashes with `std::bad_alloc`) |
| `pagezero-<v>-linux-{amd64,arm64}.tar.gz` | binary, `.desktop` file, hicolor icons, licenses |
| `pagezero_<debv>_{amd64,arm64}.deb` | `/usr/bin/pagezero`, desktop entry, hicolor icons, copyright and licenses; `Depends` computed by `dpkg-shlibdeps` |
| `PageZero-<v>-{x86_64,aarch64}.AppImage` | only when an `appimagetool` is supplied, see below |

Every package contains `LICENSE`, `THIRD_PARTY_NOTICES.md` and
`LICENSES-THIRD-PARTY.txt`. The last one is generated from
`go list -m all` plus the license files in the module cache, and the Go
distribution's own license. Nothing from VICE, no ROM and no VICE palette is
packaged; the packages hold only the binary, the project icons and the files
above.

### macOS

Both slices are built natively on the Mac with cgo (`GOARCH=amd64` uses
`clang -arch x86_64`, the Apple toolchain), joined with `lipo`, wrapped in
`PageZero.app` (bundle id `dev.pagezero.PageZero`, category developer-tools,
high-resolution capable, minimum macOS 13.0: Gio 0.10.3 needs Metal, the Go
1.27 toolchain needs 13), and signed.

- Default: ad-hoc signature, `codesign --force --deep -s -`. Not notarized.
  Users open it with right-click, Open, or `xattr -d com.apple.quarantine`
  (the DMG's README says so).
- `-mac-identity "Developer ID Application: Name (TEAMID)"`: signs the app
  with that identity, hardened runtime (`--options runtime`) and a secure
  timestamp, and signs the DMG too. Notarization is not done by the tool:
  run `xcrun notarytool submit <dmg> --keychain-profile <profile> --wait`
  and `xcrun stapler staple <dmg>` afterwards.

Checks done on every run: `codesign --verify --deep --strict`, `lipo -archs`
(both slices), the bundle binary runs with `-version` and reports the
version (the x86_64 slice too, under Rosetta when installed), `hdiutil
verify`, and the budget bench from inside the bundle
(`go run ./tools/bench -bin <bundle binary> -runner macos-<arch> -out
dist/release/<v>/verify/bench-macos-<arch>.json`; switch off with
`-mac-bench=false`). A bench over budget is reported but does not fail the
build: the numbers are noisy on a busy machine, and the universal binary is
about 24 MB against a 25 MB budget meant for one slice.

### Windows

Built from macOS with `GOOS=windows CGO_ENABLED=0 -H windowsgui`. The icon
and the version information come from a `.syso` COFF resource that the tool
writes itself (`tools/release/winres.go`, no `windres`/`llvm-rc`): an icon
group with the PNG images of `assets/icons/pagezero.ico`, and a
`VS_VERSIONINFO` block. It is written to `cmd/pagezero/` for the build only
(`*.syso` is git-ignored) and removed afterwards. A test builds Windows
executables with it for both architectures and reads the resources back from
the linked file.

- `-win-cert FILE.pfx` signs `pagezero.exe` and the installer with
  `osslsigncode` (SHA-256, timestamp server `-win-timestamp`, default
  `http://timestamp.digicert.com`). The password comes from the environment
  variable `PAGEZERO_WIN_CERT_PASSWORD`. The tool stops with an error when
  `-win-cert` is given and `osslsigncode` is missing.
- Without `makensis` the installers are skipped. The script
  `installer.nsi` is still written to `dist/release/.stage/<v>/windows-<arch>/`.

### Linux

Each architecture is built in a Linux container with a native toolchain
(`tools/release/linux/Dockerfile`, golang image tag pinned to the Go version
of `go.mod`; to pin a digest too, see the comment in the file). arm64 runs
natively on Apple silicon, amd64 under Docker's emulation, so cgo is never
cross-compiled. The container gets the repository read-only, the host module
cache (with `GOPROXY=off`) and `dist/release/.stage/<v>` as `/stage`. The
first (arm64) run executes `go test ./...` under `xvfb-run` first
(`-linux-tests=false` skips it); the log is in
`.stage/<v>/linux-arm64/go-test.log`.

AppImage: the tool prepares `.stage/<v>/linux-<arch>/AppDir`. To get the
`.AppImage`, download `appimagetool-x86_64.AppImage` and
`appimagetool-aarch64.AppImage` from the appimagetool releases and put them
in `tools/release/linux/` (git-ignored); the next run uses them
(extract-and-run, no FUSE needed). `build.sh` checks the tool's sha256 against the pinned appimagetool 1.9.1 values, works on a copy for the container's architecture (x86_64 for amd64, aarch64 for arm64) and, if the emulator refuses to exec it, zeroes the 3 AppImage type-2 magic bytes at ELF offset 8 in that copy. appimagetool downloads the AppImage runtime for the target architecture from GitHub while it builds, so the AppImage step needs network access inside the container (the runtime is not checksum-pinned). The image needs `xauth` (for `xvfb-run`) and `file` (for `appimagetool`). Gio loads X11, Wayland and
GL libraries from the host, so the AppImage depends on the host's graphics
stack like the other packages. The oldest supported system is Debian 12
(glibc 2.36).

## What is verified, per OS

| | Verified by the tool or its tests | Not verified |
| --- | --- | --- |
| macOS | build of both slices, codesign, lipo, `-version` (both slices), DMG checksum, budget bench from the bundle | launching the GUI after the DMG is mounted from a quarantined download; Developer ID signing and notarization (no identity) |
| Windows | builds for both architectures, resource section parsed back from a linked exe (icons, version strings), zip contents, generated NSIS script text | running the exe or the installer (no Windows here); compiling the NSIS script and signing (`makensis`, `osslsigncode` not installed) |
| Linux | nothing yet on a machine without a running Docker daemon: the script is checked with `sh -n` only | everything else: image build, `go test`, tarball, `.deb` (`dpkg-deb --info`), `dpkg-shlibdeps` result, AppImage |

On the last run on the development Mac the Docker daemon was not running, so
the Linux part was skipped. Run `go run ./tools/release -os linux` with
Docker Desktop started and fix what the first real run shows.

## Checks before a release

    gofmt -l .
    go vet ./...
    GOOS=windows go vet ./...
    go test ./...
    go run ./tools/release
    (cd dist/release/<version> && shasum -a 256 -c SHA256SUMS)
