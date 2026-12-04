# Handover

State of PageZero as of 2026-12-04, for whoever continues the work. Read this
file, `CLAUDE.md` (working rules) and `docs/spec-en.md` (or the original
`docs/spec-pl.md`) before anything else.

## Where the code is

The newest work is on the local branch **`f3-integration`**. It contains
everything below; continue from it.

Nothing after F0 has been pushed. Only `main`, `m1-editor` and the F0 branches
are on GitHub (`pstankiewicz/pagezero`, private), with open PRs #1–#6 (`m1-editor`
→ `main`, then `m2-basic-tokenizer`, `m2-sbas`, `m3-build-core`, `m4-vice-launch`,
`m5-integration` → `m1-editor`). None is merged; merging is the owner's call.

Branch history, oldest first. Each phase branched from the end of the
previous one and merged its parallel branches with `git merge --no-ff`.

| Branch | What it holds |
| --- | --- |
| `m1-editor` … `m5-integration` | F0 foundation: editor core, BASIC tokenizer, `.sbas`, build core, VICE launch, integration |
| `f1-debuginfo`, `f1-debugger-core`, `f1-c64-view` → `f1-debugger-ui` → `f1-history` → `f1-stopwatch` | F1 debugger |
| `f2-gfx-core`, `f2-gfx-convert`, `f2-gfx-source` → `f2-gfx-ui` → `perf-ram` | F2 graphics, then the RAM fix (Gio macOS Configure scale bug, see `docs/notes/gio-macos-configure-scale.md`) |
| `f2-logo` | Logo and icons (`assets/logo`, `assets/icons`, `tools/icons`) |
| `release-pkg` | `perf-ram` + `f2-logo` + packaging (`tools/release`, `docs/release.md`) + `CHANGELOG.md` and `-publish` |
| `f3-zpasm`, `f3-lang-c`, `f3-prog8` | F3 wave 1: built-in assembler, C compilers, Prog8 |
| `editor-core2` | Multi-carets, column selection, folding, minimap |
| `ui-shell` | IDE window shell: explorer, menu bar, tabs, 2×2 split, palette, quick open, dialogs, session, keymaps |
| **`f3-integration`** | `release-pkg` + all five branches above, wired together |

Old `ci-fix-m*` and `worktree-agent-*` branches are leftovers and can be
deleted. Worktrees live under `.claude/worktrees/agent-*`.

## Phase status (spec section "Roadmap")

- **F0 Foundation**: done.
- **F1 Debugger**: done.
- **F2 Graphics**: done.
- **IDE shell**: done. It was missing from both the spec and the code until
  2026-12-04. The spec now has an "Okno IDE" / "IDE window" section.
- **F3 Languages**: wave 1 done (zpasm, C, Prog8). Wave 2 not started:
  - the 6502 panel (spec "6502 preview"): generated machine code per source
    file, cycles, bytes, two-way line sync, raster budget, live compile;
  - the visual memory map (spec "Project, build, media");
  - the zpasm gutter (addresses, cycles and bytes on every keystroke; the API
    is ready: `zpasm.Assemble` with in-memory sources, `Result.ItemsAt`);
  - project templates;
  - clangd/LSP for C;
  - parity with C64 Studio: the ported plugin tests must pass. That is the
    F3 gate.
- **F4 Completeness**: not started.

## Release and packaging

- `go run ./tools/release [-os darwin|windows|linux]` builds into
  `dist/release/<version>/` with `SHA256SUMS`. See `docs/release.md`.
- Last verified build (`release-pkg` at 49d413a), all with valid checksums:
  - macOS: universal dmg;
  - Windows: zip and NSIS installer, amd64 and arm64;
  - Linux: tar.gz, deb and AppImage, amd64 and arm64.
- Nothing was published yet. Publishing 0.3.0 is the owner's decision:
  1. set the date in `CHANGELOG.md`;
  2. commit;
  3. run `go run ./tools/release -version 0.3.0 -publish`.

  The last command creates a draft prerelease through `gh`, pushes only the
  tag and asks for y/N confirmation. No GitHub Actions are needed.
- No Apple Developer ID: builds are ad-hoc signed; the owner signs them
  himself.
- Tools needed on the Mac:
  - Docker Desktop (Linux builds);
  - `brew install makensis osslsigncode`;
  - appimagetool 1.9.1 in `tools/release/linux/` (gitignored; sha256s pinned
    in `build.sh`).

## Budgets

`go run ./tools/bench -bin <stripped build of ./cmd/pagezero>`:

| Measure | Budget |
| --- | --- |
| Cold start | 300 ms |
| RAM (macOS lifetime peak footprint) | 60 MB |
| Idle CPU | 0.5 % |
| Idle frame rate | 0.5 fps |
| Open 1 MB file and colour it | 100 ms |
| Key p99 | 8 ms |
| Binary size | 25 MB |

The owner decided to keep measuring the lifetime peak.

## Known problems and open decisions

- **RAM is bimodal on `f3-integration`.**
  - Most runs give about 50 MB.
  - Some give about 61 MB (over budget): a focus change makes Gio allocate a
    second IOSurface drawable (about 11.8 MB at 2048×1440).
  - `release-pkg` shows the same mode sometimes.
  - Options: accept it, shrink the default window (1024×720 dp), or find a
    way to keep one drawable.
- **Timing-sensitive tests** fail on a heavily loaded machine. They pass with
  `go test -p 1 ./...` or on a quiet machine:
  - `TestKeyLatency1MB`;
  - `TestAssembleSpeed` (zpasm);
  - `TestManyLinesAreLinear`;
  - `TestOscar64DebugPathological`.

  The full `go test -race ./...` was not re-run after the last test change.
- **Not verified with real tools:**
  - oscar64, llvm-mos and prog8c (not installed): their formats come from
    their sources and docs, see `docs/c-compilers.md` and the Prog8 notes in
    `internal/toolchain/prog8.go`;
  - the Windows and Linux runtime behaviour: only cross-vetted, and the
    installers were never run;
  - real keyboard and mouse input in the window: tests drive Gio headless.
- **Default assembler.** When a project names none, an installed ACME or 64tass wins, and zpasm is used only when
  none is installed. The spec does not settle it, so the owner may want zpasm
  always.
- **Not done in the shell:**
  - tabs cannot be dragged between groups;
  - the tab strip does not scroll;
  - a graphics tab does not follow a file rename;
  - the minimap check mark in the View menu is not visible in screenshots.
- **Other follow-ups:**
  - breakpoints live only in memory, they are not saved;
  - DASM has no debuginfo loader;
  - the KickAssembler formats are unverified;
  - the PETSCII glyph table is approximate;
  - the Gio macOS scale bug note has not been filed upstream;
  - real-window visual checks of the debugger and the graphics editors have
    not been done.

## How to verify locally

GitHub Actions minutes are used up, so all checks run on the Mac:

```bash
gofmt -l .
go vet ./...
GOOS=windows go vet ./...
go test ./...
go test -race ./...
go run ./tools/bench -bin <binary>
```

VICE tests are opt-in (`PAGEZERO_VICE_TESTS=1`, VICE with `-sounddev dummy`;
ROMs come from the local VICE install, never from the repo). The headless
screenshots run with `PZ_SHOTS=<dir> go test ./internal/ui -run
TestShellScreenshots`.
