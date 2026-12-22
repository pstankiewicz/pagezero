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
result is `X.Y.Z-dev+<shortsha>` (with `.dirty` appended for a modified
tree); with a tag, the tag without its leading `v`. The value is embedded
with `-ldflags "-X main.version=..."` and printed by `pagezero -version`.
The `X.Y.Z` base is `baseVersion` in `tools/release/util.go`; change it when
the next release number changes. The `.deb` uses `X.Y.Z~dev+<sha>` so a
development build sorts before the release.

## Prerequisites

| System | Needs |
| --- | --- |
| all | Go (version of `go.mod`), a populated module cache (`go mod download` once) |
| macOS package | macOS with the Xcode command line tools: `clang`, `clang++`, `lipo`, `codesign`, `hdiutil`, `ditto` |
| Windows packages | Docker with a running daemon (the binary has C and C++ in it, so it is built with cgo in a container with a MinGW-w64 cross toolchain). Optional on the host: `makensis` (installer), `osslsigncode` (signing) |
| Linux packages | Docker with a running daemon. The image `golang:1.27.4-bookworm` and Debian packages (`g++` among them) are pulled by `docker build`; nothing else uses the network |

Install the optional tools with `brew install makensis osslsigncode`.

## What it builds

| File | Contents |
| --- | --- |
| `pagezero-<v>-macos-universal.dmg` | `PageZero.app` (arm64 + x86_64), `Applications` link, README with the full Gatekeeper steps, `MANUAL.md`, licenses |
| `pagezero-<v>-windows-{amd64,arm64}.zip` | `pagezero.exe` (GUI subsystem, icon and version resource), README, licenses |
| `pagezero-<v>-windows-{amd64,arm64}-setup.exe` | NSIS installer: per user, no admin rights, Start menu shortcut, uninstaller. Needs `makensis`, which runs with `LC_ALL=C.UTF-8` (in the "C" locale it crashes with `std::bad_alloc`) |
| `pagezero-<v>-linux-{amd64,arm64}.tar.gz` | binary, `.desktop` file, hicolor icons, licenses |
| `pagezero_<debv>_{amd64,arm64}.deb` | `/usr/bin/pagezero`, desktop entry, hicolor icons, copyright and licenses; `Depends` computed by `dpkg-shlibdeps` |
| `pagezero-<v>-linux-{x86_64,aarch64}.AppImage` | always (a missing AppImage fails the Linux step), see below |

Every package contains `LICENSE`, `THIRD_PARTY_NOTICES.md` and
`LICENSES-THIRD-PARTY.txt`. The last one is generated from
`go list -m all` plus the license files in the module cache, and the Go
distribution's own license. Nothing from VICE, no ROM and no VICE palette is
packaged; the packages hold only the binary, the project icons and the files
above.

### macOS

Both slices are built natively on the Mac with cgo (`GOARCH=amd64` uses
`clang -arch x86_64` and `clang++ -arch x86_64`, the Apple toolchain), joined with `lipo`, wrapped in
`PageZero.app` (bundle id `dev.pagezero.PageZero`, category developer-tools,
high-resolution capable, minimum macOS 13.0: Gio 0.10.3 needs Metal, the Go
1.27 toolchain needs 13), and signed.

- Default: ad-hoc signature, `codesign --force --deep -s -`. Not notarized.
  Users authorize it with System Settings > Privacy & Security > Open Anyway, or `xattr -dr com.apple.quarantine`
  (the DMG's README says so).
- `-mac-identity "Developer ID Application: Name (TEAMID)"`: signs the app
  with that identity, hardened runtime (`--options runtime`) and a secure
  timestamp, and signs the DMG too. Notarization is not done by the tool:
  run `xcrun notarytool submit <dmg> --keychain-profile <profile> --wait`
  and `xcrun stapler staple <dmg>` afterwards.

Checks done on every run: `codesign --verify --deep --strict`, `lipo -archs`
(both slices), the bundle binary runs with `-version` and reports the
version (the x86_64 slice only with `PZ_RELEASE_ROSETTA=1`, under Rosetta;
by default it is not run, because macOS shows its Rosetta deprecation notice
each time, and the output says so), `hdiutil
verify`, and the budget bench from inside the bundle
(`go run ./tools/bench -bin <bundle binary> -runner macos-<arch> -out
dist/release/<v>/verify/bench-macos-<arch>.json`; switch off with
`-mac-bench=false`). A bench over budget is reported but does not fail the
build: the numbers are noisy on a busy machine, and each slice of the
universal binary is about 24 MiB stripped (23.8 MiB for arm64); the 40 MB
budget is for one slice. The bench also measures RAM with a 50-file
project; to check the size of the finished packages run
`go run ./tools/bench -bin <binary> -packages dist/release/<v>` (the DMG is
about 18.7 MB; the package sizes are checked against 40 MB, and formats that
were not built are skipped). The bench needs an active display: with the
screen asleep or locked the app waits for one and the bench times out.

Before the final release run it once with `PZ_RELEASE_ROSETTA=1 go run ./tools/release ...`
so that the amd64 slice of the universal binary is started too; a release
built without it has never run that slice.

### Windows

The binary contains C and C++ (reSIDfp, miniaudio; see `third_party/README.md`),
so Windows is built with cgo, in a Linux container that runs on the host's own
architecture (`tools/release/windows/Dockerfile`, golang image tag pinned to the
Go version of `go.mod`). The container holds **llvm-mingw 20261202**
(UCRT flavour, https://github.com/mstorsjo/llvm-mingw, the release tarball for
the container's architecture, sha256 pinned in the Dockerfile and checked while
the image is built): clang, lld, libc++ and winpthreads for both
`x86_64-w64-mingw32` and `aarch64-w64-mingw32`, so one install builds the amd64
and the arm64 binary, with no emulation. `windows/build.sh` copies the
repository (read-only mount) and runs `go build` with `CGO_ENABLED=1`,
`CC=<triple>-clang` and `CXX=<triple>-clang++`. The C and C++ runtime is linked
statically (`-static` in `internal/sid/chip_cgo.go`), so `pagezero.exe` has no
DLL beside the system ones. The container gets the host module cache
(`GOPROXY=off`) and `dist/release/.stage/<v>` as `/stage`.

Everything else stays on the host: the icon and the version information come
from a `.syso` COFF resource that the tool writes itself
(`tools/release/winres.go`, no `windres`/`llvm-rc`) into `cmd/pagezero/` for
the build only (`*.syso` is git-ignored; it is removed afterwards, and the
container sees it in the copy of the repository). A test builds Windows
executables with it for both architectures and reads the resources back from
the linked file (that test uses `CGO_ENABLED=0` and a small program, so it needs
no container).

- `-win-cert FILE.pfx` signs `pagezero.exe` and the installer with
  `osslsigncode` (SHA-256, timestamp server `-win-timestamp`, default
  `http://timestamp.digicert.com`). The password comes from the environment
  variable `PAGEZERO_WIN_CERT_PASSWORD`. The tool stops with an error when
  `-win-cert` is given and `osslsigncode` is missing.
- Without `makensis` the installers are skipped. The script
  `installer.nsi` is still written to `dist/release/.stage/<v>/windows-<arch>/`.
- Without a running Docker daemon the Windows packages are skipped and the exit
  status is 1.
- To check the Windows build with cgo without packaging: run the image with
  `sh /src/tools/release/windows/build.sh amd64 vet` (and `arm64`), which runs
  `go vet ./...` with the cross compilers. `GOOS=windows go vet ./...` on the
  host (cgo off) works too and checks the build without cgo.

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

AppImage: every release ships both AppImages, and the Linux step fails when
one is not built (there is no opt-out). The tool prepares
`.stage/<v>/linux-<arch>/AppDir` and builds the image from it with the pinned
appimagetool, in the same container as the other Linux packages (x86_64 for
amd64, aarch64 for arm64; extract-and-run, no FUSE needed). Before the
containers start, `tools/release/appimage.go` downloads whatever is missing
into `tools/release/linux/` (git-ignored, never committed) and checks the
SHA-256 of every file against the pins in that file. A file with another
checksum is refused (delete it and run again); a failed download stops the
step with the exact `curl` command to run by hand. The pins:

- appimagetool 1.9.1 (https://github.com/AppImage/appimagetool/releases/tag/1.9.1),
  `appimagetool-x86_64.AppImage` sha256
  `ed4ce84f0d9caff66f50bcca6ff6f35aae54ce8135408b3fa33abfc3cb384eb0`,
  `appimagetool-aarch64.AppImage` sha256
  `f0837e7448a0c1e4e650a93bb3e85802546e60654ef287576f46c71c126a9158`.
- type2-runtime `20251108` (https://github.com/AppImage/type2-runtime/releases/tag/20251108),
  `runtime-x86_64` sha256
  `2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d`,
  `runtime-aarch64` sha256
  `00cbdfcf917cc6c0ff6d3347d59e0ca1f7f45a6df1a428a0d6d8a78664d87444`.

To change a version, change the constants and checksums in `appimage.go`
only; `build.sh` gets the checksums through the environment and checks them
again inside the container. The AppImage names are in `SHA256SUMS` and in the
assets `-publish` uploads like every other package. `AppRun` is a small shell script that
starts `usr/bin/pagezero`; the image also has the `.desktop` file, the 256 px
icon (`pagezero.png`, `.DirIcon`) and the hicolor icons from `assets/icons`.
After building, `build.sh` extracts the image and runs `AppRun -version`
(a smoke test: the version must match, the desktop file and icon must be
there); the build fails otherwise. The smoke test uses a copy of the image
with the type-2 magic zeroed when the emulator refuses to exec it; the
shipped image is not changed. `build.sh` works on a copy of the tool and, if the emulator refuses to exec it, zeroes the 3 AppImage type-2 magic bytes at ELF offset 8 in that copy. The runtime file goes to appimagetool with `--runtime-file`, so the build makes no network call for it. The image needs `xauth` (for `xvfb-run`) and `file` (for `appimagetool`). Gio loads X11, Wayland and
GL libraries from the host, so the AppImage depends on the host's graphics
stack like the other packages. The oldest supported system is Debian 12
(glibc 2.36).

## What is verified, per OS

| | Verified by the tool or its tests | Not verified |
| --- | --- | --- |
| macOS | build of both slices with cgo (C and C++), codesign, lipo, `-version` (both slices), DMG checksum, budget bench from the bundle | launching the GUI after the DMG is mounted from a quarantined download; Developer ID signing and notarization (no identity) |
| Windows | build of both architectures with cgo in the llvm-mingw container (PE headers, `.rsrc` section present, imports only `KERNEL32` and the UCRT `api-ms-win-crt-*` DLLs), `go vet ./...` with the cross compilers, zip contents and checksums, generated NSIS script text, installers built by `makensis` | running the exe or the installer, the audio output on Windows (no Windows here); signing (`osslsigncode` not installed) |
| Linux | image builds, `go test ./...` in the arm64 container (the SID and audio tests included, on the null audio backend), tarball, `.deb` and AppImage for both architectures (`dpkg-shlibdeps` adds `libstdc++6`; the AppImage is built with the pinned `appimagetool` and a run of `pagezero -version` from it), checksums; the SID golden hashes are the same on arm64 and amd64 | a real sound output on Linux; running on a desktop |

Last full run: 1.5.0 (2026-12-19), macOS, Windows and Linux (arm64 and amd64)
all built from the `f27-int` branch on an Apple-silicon Mac with Docker
Desktop.

## Publishing a release

Releases are built locally and uploaded with the GitHub CLI (`gh`); no GitHub
Actions are involved. The repository is private, so `gh auth login` must have
been run once on the publishing machine.

1. Set `baseVersion` in `tools/release/util.go` to the new number.
   Also set the `Version` on the third line of `docs/manual.md`; a test fails
   when the manual is older than `baseVersion`. Also update the Status
   section of `README.md` (version, date and the short summary of the release)
   and the "Current state" list of `docs/HANDOVER.md`; no test checks these
   two.
2. `go run ./tools/release -changelog` prints a draft of the commits since the
   last `v*` tag, grouped into Added, Changed, Fixed, Removed and Internal
   (merge commits are skipped; `feat:`/`fix:` and `path:` prefixes and a
   leading verb such as "Add" or "Fix" decide the group). Edit it into a
   `## [X.Y.Z] - YYYY-MM-DD` section of `CHANGELOG.md`, leave an empty
   `## [Unreleased]` above it, and drop the Internal items. The draft is a
   list of every commit, so it is long and still holds internal commits that
   the prefixes did not catch (rule changes, loanword lists, audit fixes of
   the tests). Do not copy it: start from the `## [Unreleased]` section that
   was kept up to date during development, and use the draft only to find a
   user-visible change that has no bullet yet. Each bullet is in user
   language and at most 400 characters.
3. Run the checks below, then commit `CHANGELOG.md`, `baseVersion`, the
   manual version, `README.md` and `docs/HANDOVER.md`. The
   worktree must be clean and HEAD is what gets released. Push the branch
   yourself if you want it on GitHub; the tool never pushes branches.
4. Build and publish:

        go run ./tools/release -version X.Y.Z -publish

   With `-publish` the tool builds, then checks and publishes. To publish
   packages that were built earlier, or built on several machines into the
   same `dist/release/X.Y.Z/`, use `-publish-only -version X.Y.Z`.
5. Per system: the macOS DMG is built on the Mac. Linux packages are built in
   Docker from the Mac (`-os linux`). Windows packages are cross-built from
   the Mac (`-os windows`). A full run on the Mac, `-os macos,windows,linux`
   (the default), produces all of them; run subsets first if you like, since
   a subset keeps earlier packages and recomputes `SHA256SUMS`.

Checks done before anything is changed: the version is plain semver and not a
dev build; `gh` is installed and logged in; the worktree is clean; the
packages match `SHA256SUMS` and nothing is unlisted; `CHANGELOG.md` has a
non-empty `## [X.Y.Z]` section (CRLF is fine); an existing local or remote tag
`vX.Y.Z` points at HEAD. Then the tool prints the plan and asks `Proceed?
[y/N]` (`-yes` skips the question):

1. `git tag -a vX.Y.Z -m "PageZero X.Y.Z"` if the tag is missing locally
   (`-s` when `tag.gpgSign` is true in your git config).
2. `git push origin refs/tags/vX.Y.Z`: only the tag, never a branch, and
   skipped when the remote already has it at HEAD.
3. `gh release create vX.Y.Z --title "PageZero X.Y.Z" --notes-file <section>
   --verify-tag [--draft] [--prerelease] <every file of the directory>`.

Flags: `-draft` (default true; `-draft=false` publishes at once) and
`-prerelease` (default true for 0.x and for versions with a pre-release part
such as `1.0.0-rc.1`; `-prerelease=false` to clear it). A draft is visible
only to people with write access; review the notes and files on GitHub and
press Publish there. The release notes are the body of the `CHANGELOG.md`
section, followed by a fixed `## Installing` section for every version: the
steps to start the unsigned apps (macOS Gatekeeper with Open Anyway and
`xattr -dr com.apple.quarantine /Applications/PageZero.app`, Windows
SmartScreen, Linux `.deb` and `.tar.gz`) and how to check `SHA256SUMS`. The
macOS part comes from the same data as `README.txt` in the DMG
(`tools/release/install.go`), so they cannot drift. A missing or empty
changelog section stops the run.

To rewrite the notes of a release that is already published, without
building, tagging or uploading anything:

    go run ./tools/release -version X.Y.Z -update-notes

It prints the notes, asks `Proceed? [y/N]` (`-yes` skips the question) and
runs `gh release edit vX.Y.Z --notes-file <notes>`. It needs `gh` logged in
and the `## [X.Y.Z]` section in `CHANGELOG.md`; it cannot be combined with
`-publish` or `-publish-only`.

The exact sequence for a release X.Y.Z:

    # baseVersion is already X.Y.Z; set the date in CHANGELOG.md
    go run ./tools/release -changelog        # compare with the X.Y.Z section
    go run ./tools/verify -all               # gofmt, vet, tests, Gio module tests, race, bench
    git commit -am "Release X.Y.Z"
    go run ./tools/release -version X.Y.Z -publish

## Checks before a release

    go run ./tools/verify -all
    go run ./tools/release
    (cd dist/release/<version> && shasum -a 256 -c SHA256SUMS)

### `tools/verify`

`go run ./tools/verify` is the local replacement for CI. It runs, in order:
`gofmt -l` (cmd, internal, tools, third_party/gioui.org), `go vet ./...` on
the host and with `GOOS=windows` and `GOOS=linux`, `go test -count=1 -p 1
./...`, the tests of the patched Gio module (`./app/ ./io/...`), `go test
-race` on the concurrency-heavy packages, and the bench (a stripped build, then
`tools/bench -packages none`). It prints one line per step (PASS, FAIL or
SKIP, duration, counts), the tail of every failed step, and how many tests
were skipped because an opt-in variable was not set. Full output of each step
is in the log directory (a new directory under the temp dir, printed at the
end). The exit status is 1 when a step failed.

- `-quick`: gofmt, vet and tests only.
- `-race=false`, `-race-pkgs a,b`: skip the race step or change its packages.
  The default list takes a few minutes; `-race-pkgs=all` adds the slow ones
  (ui, editor/view, preview, build, sid; about 10 minutes more).
- `-bench=false`, `-bench-packages DIR`: skip the bench, or check the release
  packages in DIR (default `none`). The bench needs an awake display: when the
  app gets no window the step is reported as `SKIP display asleep`.
- `-vice`, `-real`, `-asm`, `-c`, `-all`: also run the full test suite with
  `PAGEZERO_VICE_TESTS`, `PAGEZERO_REAL_TOOLS`, `PAGEZERO_ASM_TOOLS` or
  `PAGEZERO_C_TOOLS` set to 1 (VICE runs with `-sounddev dummy`, as the tests
  do). Tool paths such as `PAGEZERO_DASM` or `PAGEZERO_KICKASS_JAR` still come
  from your environment.
- `-json`: the summary as JSON; `-log-dir DIR`: keep the logs there.
