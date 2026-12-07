# PageZero 1.0 requirements audit (DRAFT)

Audited commit: `3aade6d` (`release-1.0`, branch `f5-audit`), 2026-12-07.
Spec: `docs/spec-en.md` (final 1.0, dated 2026-12-03). Nothing in the code was
changed for this audit.

## 0. How to read this

- **Status**: `Done` (code present and tested), `Partial` (works but with a
  stated gap, or a part of the sentence is missing), `Missing` (not in the
  code), `N/A` (the spec itself defers it, or it is a decision, not a feature).
- **Evidence**: package or `file:line` for the code, then the test that proves
  it. `real:` marks a test that runs a real tool and is skipped without it
  (`PAGEZERO_VICE_TESTS`, `PAGEZERO_REAL_TOOLS`, `PAGEZERO_ASM_TOOLS`,
  `PAGEZERO_C_TOOLS`, `PAGEZERO_CLANGD_TESTS`, `PAGEZERO_MOSPEED_TESTS`, ...).
  Gio-headless UI tests send synthetic events only.
- **unverified** = I could not confirm it from the code or a test and it rests
  on `HANDOVER.md`, `CHANGELOG.md` or the manual alone.
- How the audit was done: the spec was read in full; every row was checked by
  finding the implementing package and test files (symbol search, file
  listing); a sample of the code was read. `go build ./...` and
  `go test -p 2 ./...` (86 packages, all `ok`, macOS arm64, some from the test
  cache) pass on this checkout. Opt-in real-tool tests were run for a subset
  (see 0.1). Windows and Linux behaviour was not run.
- The code has no `TODO`, `FIXME` or `HACK` comment (grep over `internal`,
  `cmd`, `tools`; the only `XXX` hits are `$XXXX` format comments).

### 0.1 Real-tool runs made for this audit

See the end of section 1 ("Audit-time test run") for the result.

## 1. Requirements matrix

Row ids are `Section.Number`. Spec section names are in the headings.

### 1.1 Name and principles

| # | Requirement (spec) | Status | Evidence | Note |
| --- | --- | --- | --- | --- |
| P1 | "Hard lightness budgets (measured in CI on every commit)" | Partial | `tools/bench` (`main.go`, `project.go`, `packages.go`), `tools/bench/budgets.toml`; tests `tools/bench/*_test.go` | The harness exists and is run locally. CI workflow `.github/workflows/ci.yml` exists but Actions minutes are used up, so nothing is measured in CI now (project rule: local only). See section 2 |
| P2 | Cold start < 300 ms | Partial | bench `startup_ms = 300` | Met on a quiet Mac per owner notes; over 300 ms on a loaded machine (see 3). No fresh run in this audit |
| P3 | RAM no project < 60 MB | Done | bench `ram_no_project_mb = 60`; `internal/ui/metallayer_darwin.go` (2 drawables); `docs/notes/macos-drawables-ram.md` | 46-56 MB over 20 runs (HANDOVER). Measure is the macOS lifetime peak (owner decision). Linux runners get 100 MB override (no GPU) |
| P4 | RAM with a 50-file project < 120 MB | Partial | `tools/bench/project.go`, `-bench-project` | 110.8-118.1 MB: passes, margin thin |
| P5 | Installer < 25 MB (without VICE/compilers) | Partial | `tools/bench/packages.go` | DMG about 18.7 MB (release.md). The macOS universal binary is about 29.6 MB, two slices of 14-15 MB; the budget "meant for one slice" per release.md. Other package sizes not measured here |
| P6 | Key to pixel < 8 ms | Done | bench `key_p99_ms = 8`; `TestKeyLatency1MB` (`internal/ui`) | Measured without a window (own work only); frame drawing is reported, not budgeted (see budgets.toml). Timing test flaky under load |
| P7 | Open 1 MB file < 100 ms with full highlighting | Done | bench `open_1mb_ms = 100` | No number in the docs: unverified until the bench is run |
| P8 | CPU idle 0 % (no render loop without events) | Done | bench `idle_cpu_percent = 0.5`, `idle_fps = 0.5`; native drop targets "sleep in poll" (CHANGELOG) | Budget is 0.5 %, not 0 (Go runtime timers) |
| P9 | One native binary, no Electron/browser/Python at runtime | Done | `cmd/pagezero`; cgo only for SID and audio (`third_party/`) | Packages ship `MANUAL.md` next to it |
| P10 | Always offline: help, memory map, opcodes, KERNAL docs built in | Done | `internal/helpref`, `internal/memdoc`, `internal/c64`; `go:embed` data | Only network code: `internal/ultimate` (LAN HTTP, user-started) |
| P11 | Built-in BASIC tokenizer, 6502 assembler, converters, disk images | Done | `internal/lang/basic`, `internal/zpasm`, `internal/gfx/convert`, `internal/disk` | |
| P12 | External programs only from user settings, never from the project | Done | `internal/settings`, `internal/project/paths.go`; project parser rejects unknown keys (manual 5) | Tests in `internal/project`, `internal/settings` |
| P13 | Heavy work off the UI thread, debounce with stale-view check, size limits | Done | workers in `internal/ide`, `internal/ui` (symbol index, gitdiff, preview); caps such as `zpasm.MaxLiveSource` 256 KB | Not audited per call site; spot-checked |
| P14 | No telemetry, no accounts, no background updates | Done | `net/http` is imported only by `internal/ultimate` | HVSC never downloads |
| P15 | English base + Polish localization, go-i18n TOML in `embed`, language from system, manual choice | Done | `internal/i18n` (`detect_*.go`, `locales/`), View > Language | `i18n_test.go`: "IDs of the base language: none missing, none left over". Polish quality needs a native review (section 4) |
| P16 | Command/setting identifiers not translated | Done | `internal/ide/keymap.go` (ids such as `go.address`) | |
| P17 | CI detects missing/unused translation keys | Partial | `internal/i18n/i18n_test.go:68` | It is a `go test`, so it runs locally; CI is not active |

### 1.2 Architecture and technology stack

| # | Requirement (spec) | Status | Evidence | Note |
| --- | --- | --- | --- | --- |
| A1 | One process; VICE, compilers, clangd, Ultimate separate processes; a crash does not close the IDE | Done | `internal/vice`, `internal/toolchain`, `internal/lsp`, `internal/ultimate` | Crash isolation: fake-VICE tests (`PAGEZERO_FAKE_VICE`); not stress-tested on a real VICE kill (unverified) |
| A2 | Core modules are separate Go packages tested without a GUI (`m6502`, `lang`, `gfx`, `vice`, `debuginfo`, `sid`) | Done | all present, 689 test files | |
| A3 | Go, version pinned in `go.mod`, one module, packages in `internal/` | Done | `go.mod`, 59 packages | |
| A4 | Gio, draws only on events | Done | Gio 0.10.3 vendored in `third_party/gioui.org` with a Wayland patch | A vendored patched Gio needs re-applying on upgrade |
| A5 | Own piece table + own editor widget | Done | `internal/editor/buffer/buffer.go:1` (piece table), `internal/editor/view` | |
| A6 | Hand-written incremental lexers per language, no tree-sitter | Done | `internal/lang/{asm,basic,clang,prog8,sbasic}/lexer.go`, `internal/syntax` | |
| A7 | LSP client for clangd (optional) | Done | `internal/lsp`; real: `PAGEZERO_CLANGD_TESTS` (`internal/lsp/clangd_*_test.go`) | clangd 21 only |
| A8 | Audio: miniaudio via cgo, ring buffer in C, system libs loaded at run time | Done | `third_party/miniaudio`, `internal/audio`; real: `PAGEZERO_AUDIO_TESTS` (`device_test.go`) | Real sound output on Windows/Linux never heard (3) |
| A9 | SID: reSIDfp via cgo behind a thin interface | Done | `third_party/libresidfp` 1.3.0, `internal/sid/chip_cgo.go`, `chip_nocgo.go` | Golden hashes equal on arm64 and amd64 (release.md) |
| A10 | VICE binary monitor over TCP 127.0.0.1 | Done | `internal/vice/binmon`; real: `internal/vice/real_*_test.go` | |
| A11 | TOML configuration, user + project, project cannot choose programs | Done | `internal/settings`, `internal/project` | |
| A12 | User scripts: gopher-lua, "later phase" | N/A | no Lua anywhere | Spec defers it; not in 1.0 scope |
| A13 | Tests: golden files, UI tests without a window, real-tool tests skipped when tools are missing | Done | 136 `TestReal*`/`TestVice*` functions across 74 files, all gated by env | Skipped tests are invisible in a normal run |
| A14 | Three platforms are a requirement (macOS/Windows/Linux, amd64+arm64) | Partial | `GOOS=windows go vet`; `tools/release` builds all; nativedrop per OS; `ide/trash_windows.go` | Only macOS arm64 was run by hand. Linux: tests in a container, X11 and Sway drop. Windows: cross-vet, installer built, never run (3) |
| A15 | CI builds and tests every commit on native runners of the three systems | Missing | `.github/workflows/ci.yml` exists | Not exercised: Actions minutes used up (owner rule). Contradicts the spec sentence until it is active again |
| A16 | Paths via `path/filepath`, CRLF, case-insensitive names, `x64sc.exe` on Windows | Done | `internal/project/paths.go:53`, `internal/vice/config.go:130` | Windows runtime unverified (not run) |
| A17 | Packages: `.zip` and installer on Windows | Done | `tools/release` (NSIS), `docs/release.md` | Built, never run on Windows |
| A18 | Signed and notarized `.dmg` on macOS | Missing | `docs/release.md:63`: ad-hoc signature, not notarized | Owner decision: no Apple ID, owner signs himself. Manual section 24 says so |
| A19 | AppImage, `.tar.gz`, `.deb` on Linux | Partial | `tools/release/linux/build.sh`, CHANGELOG (AppImage "smoke-tested in the container") | AppImage never run on a real desktop |
| A20 | Windows code signing | Missing | manual section 24 | Not in the spec text; listed in "not in this version" |

### 1.3 Text editor

| # | Requirement (spec) | Status | Evidence | Note |
| --- | --- | --- | --- | --- |
| E1 | Unlimited highlight decorations (no 8-slot limit) | Done | `internal/editor/view`, `internal/syntax` | |
| E2 | Multiple carets | Done | `internal/editor/view/cursor.go:126`; `multi_test.go` | |
| E3 | Column selection | Done | `internal/editor/view/cursor.go:564` | Test file not located by name; covered through `internal/editor` tests (unverified which) |
| E4 | Unlimited undo with grouping | Done | `internal/editor/buffer/undo.go` | |
| E5 | Find/replace with regex (RE2, linear), also across project files | Done | `internal/search`, `internal/ui/find.go`, `findfiles.go`; fuzz tests | `noregexp` package guards quadratic patterns |
| E6 | Block folding | Done | `internal/editor/fold/fold.go`, `view/fold.go`, session keeps folds (`ide/session.go:307`) | |
| E7 | Minimap | Done | `internal/editor/view/minimap.go`, View > Minimap | |
| E8 | 2x2 split view | Done | `internal/ide/layout.go`, `internal/ui/tabs.go` | Tabs can be dragged between groups since f5-gfx-ui |
| E9 | Tabs; session restored after restart | Done | `internal/ide/session.go:386` (`SaveSession`), `ui/shell_test.go` | |
| E10 | Gutter: line number | Done | `internal/gutter`, `internal/editor/view` | |
| E11 | Gutter: 6502 cycles (`4`, `4+`, `2+`) | Done | `internal/gutter` (3 files, 11 tests), `docs/zpasm.md` "Gutter" | zpasm sources only; KickAssembler, ca65 and DASM get address columns from the last build, no live cycles |
| E12 | Gutter: bytes, address from the listing | Done | same; `ide/linetable.go` for build maps | |
| E13 | Gutter: breakpoint dot, diamond when conditional | Done | `internal/ide/breakpoints.go:42` | Test: `internal/ui/debug_test.go` |
| E14 | Gutter: change marker relative to git | Done | `internal/gitdiff`, `ui/gitmarks.go` | Gap: a file not in HEAD shows no markers (not "all added") |
| E15 | Inlay: address under a label | Done | `internal/ide/inlay.go`, `ui/inlay.go`, `ui/inlay_test.go` | |
| E16 | Inlay: data block size, constant value | Done | same | |
| E17 | Inlay: colour name at `poke 53280,` | Done | `internal/langedit/hint.go:106` | |
| E18 | Inlay: BASIC short name (`score` to `SC`) | Done | `internal/lang/sbasic/names.go`, inlay | |
| E19 | Hover: opcode with modes and flags | Done | `internal/editor/view/hover.go`, `langedit/asm.go`, `m6502` | |
| E20 | Hover: number in hex/dec/bin with memory map | Done | `internal/addrref`, `internal/memdoc`, `ui/memdoc.go` | Tests: `ui/memdoc_test.go`, `memdoc_lang_test.go` |
| E21 | Hover: BASIC keyword with token | Done | `internal/lang/basic/describe.go`, `langedit/basic.go` | |
| E22 | Hover: PETSCII control code | Done | `internal/lang/basic/controlcodes.go` | |
| E23 | Go to definition (F12), references (Shift+F12) | Done | `ide/symrefs.go`, `ide/keymap.go:109` | Assembler, structured BASIC, C, Prog8 only (CHANGELOG) |
| E24 | File and project symbols (Ctrl+T) | Done | `internal/symidx`, `ide/symindex.go` | |
| E25 | Go to address (`$c000` to source line) | Done | `ide/gotoaddr.go`, `ui/gotoaddr.go`, `ide/addr.go:30` | |
| E26 | Go to BASIC line | Done | `go.basicLine` in `ide/keymap.go:546` | |
| E27 | Completion: instructions, directives, project labels | Done | `internal/langedit/asm.go` | |
| E28 | Completion: BASIC keywords and control codes (`{` in a string) | Done | `langedit/basic.go` | |
| E29 | Completion: I/O registers by name (`VIC_BORDER`) | Partial | `langedit/asm.go:314` `registerItems()` offers `VIC_EXTCOL`-style names in assembler | Not offered in BASIC, C or Prog8 (C goes through clangd/index). Spec example `VIC_BORDER` is not literally a generated name (`VIC_EXTCOL`) |
| E30 | Live diagnostics: squiggle, F8, Problems panel | Done | `internal/problems`, `ide/controller.go:1027`, `ui/assist*.go` | |
| E31 | Diagnostics: compiler errors + own checks (BASIC GOTO into void, name collisions, keyword in name) | Done | `internal/lang/basic/assist*.go`, `analyze.go` | See 1.5 |
| E32 | Built-in C64-style font as an option, own glyphs | Done | `internal/c64/pixfont`, View > Use C64-Style Font | Look needs the owner's eye (4) |
| E33 | Graphic PETSCII in strings shown as glyphs, entered via palette or CBM/Shift shortcuts | Done | `internal/ui/petscii.go`, `c64/petscii` | HANDOVER: "PETSCII glyph table is approximate". Real keyboard in C64 mode untested (4) |
| E34 | Formatting: auto-indent | Done | `internal/editor/view/view_test.go` (auto-indent) | |
| E35 | Assembler column alignment, structured BASIC formatter | Done | `internal/format`, Edit > Format Document | |
| E36 | Command palette (Ctrl+Shift+P), fully remappable shortcuts | Done | `ide/fuzzy.go`, `ui/palette.go`, `ide/keymap.go` | |
| E37 | VS Code / JetBrains presets | Done | `ide/keymap.go:33` | Preset key decisions pending (4) |

### 1.4 IDE window

| # | Requirement (spec) | Status | Evidence | Note |
| --- | --- | --- | --- | --- |
| W1 | Project explorer (Ctrl+B), draggable separator, folders first, case-insensitive, lazy expansion | Done | `internal/ui/explorer.go`, `ui/shell.go:274` | `ui/shell_test.go` |
| W2 | Hidden/output folders greyed or skipped | Done | `ui/explorer.go` | unverified in detail |
| W3 | Context menu: new file/folder, rename, delete to system trash, reveal | Done | `ide/files.go:193`, `ide/trash_unix.go`, `trash_windows.go`, `ide/reveal.go` | Windows trash (`SHFileOperationW`) never run |
| W4 | Refresh on focus and after build, no polling | Done | `internal/watch` | |
| W5 | Paths never leave the project folder | Done | `internal/project/paths.go` | Tests `internal/project` |
| W6 | Menu bar drawn by Gio, all nine menus, commands from the registry, greyed when unavailable | Done | `ui/menu.go`, `ide/commands.go` | Alt/F10 keyboard operation: `ui/shell_test.go` (synthetic events) |
| W7 | Native file and folder pickers; recent files and folders | Partial | recent: `ide/session.go:180`; pickers: `docs/notes/gio-menu-key.md` area | Pickers use OS dialogs; never exercised on Windows/Linux by hand (4) |
| W8 | Tabs: change marker, close button, middle click, Ctrl+Tab, save prompt | Done | `ui/tabs.go`, `tabsview.go`; `ui/shell_test.go` | |
| W9 | Graphics editors are tabs like files | Done | `internal/ui/gfxed`, `tab.bt`, `tab.dt` | |
| W10 | Same document in two groups (shared buffer, separate view) | Done | `ide/layout.go`, CHANGELOG | |
| W11 | Ctrl+P opens a project file by name (lazy index off the UI thread) | Done | `ide/quickopen.go` | |
| W12 | Session: tabs, active, split, bar width, expanded folders; missing files skipped | Done | `ide/session.go` | |
| W13 | Keymaps: VS Code default, JetBrains preset, `keymap.toml` | Done | `ide/keymap.go:254` | |
| W14 | (extra, HANDOVER/manual) Tab strip scrolls | Missing | manual section 24, HANDOVER "Not done in the shell" | Manual and CHANGELOG disagree: CHANGELOG says the debug *dock* tab strip scrolls; editor tab strip does not |

### 1.5 Vim mode

| # | Requirement (spec) | Status | Evidence | Note |
| --- | --- | --- | --- | --- |
| V1 | Option: setting or `:set vim`, full-fledged | Done | `internal/editor/vim` (30 files), `ui/vim.go` | Tests: engine, scale test, fuzz for key/ex parsers |
| V2 | Modes normal/insert/replace/visual/V-line/V-block/cmdline/operator-pending, shown in status bar and cursor shape | Done | `vim/exec.go`, `insert.go`, `visual.go`, `cmdline.go` | |
| V3 | Motions and text objects (`w b e W B E f t F T ; , % gg G { } H M L * #`, `iw aw i" a( it`), counts, operators `d c y > < = g~ gu gU`, `.` | Done | `vim/motion.go`, `textobj.go:19` | `=` semantics not verified (unverified) |
| V4 | Registers, `"+` clipboard, macros, marks, jumps | Done | `vim/register.go`, `marks.go` | |
| V5 | `/ ? n N`, `:s`, `:%s` flags `g c i`, `:g`/`:v`, linear regex | Done | `vim/subst.go`, `vsearch.go`, `internal/search/vim.go`; `scale_test.go` | RE2: no back-references, look-around (message names them) |
| V6 | Ex commands mapped to the IDE (`:w :q :e :sp :vs :bn :build :run :debug :renumber :dis`), every palette command as `:name` | Done | `vim/ex.go`, `ui/vim.go:322` | |
| V7 | C64 objects: `il al ib ]l [l gd K Ctrl-A/Ctrl-X` | Done | `vim/c64.go` | |
| V8 | `vim.toml` with `map/noremap/set`, leader; optional `.vimrc` subset | Done | `vim/config.go`, `mapping.go` | |
| V9 | Multiple carets from visual block, relative line numbers, `hjkl` in graphics editors and memory view | Partial | `ui/vim.go:666` (gfxhjkl option) | hjkl in the memory view needs a click on the dock first (HANDOVER) |
| V10 | Own implementation, no Neovim; key to buffer state test suite | Done | `vim/*_test.go` ("hundreds of cases") | |
| V11 | (implied) Same Ctrl keys as the IDE | Partial | `ide/keymap.go` `VimShift`, `VimShadowed` | On Windows/Linux Vim takes Ctrl+letter; Ctrl+G (Go to Address) is lost in Vim mode (3) |
| V12 | Not supported: `!` filters, `gq`, `gw`, `zf`, Vimscript expressions | Missing | HANDOVER | Beyond the spec list; informational |
