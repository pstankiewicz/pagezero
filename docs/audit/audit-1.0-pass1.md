# PageZero 1.0 audit: spec requirements vs. implementation

Date: 2026-12-06. Audited state: `f4-integration4` (72500e7) merged locally
(detached HEAD in the auditor's worktree, nothing committed to any branch,
nothing pushed) with `f4-startup-fixes` (which contains `release-manual`),
`f5-find-replace`, `f5-disk-images` and `f4-sid-vice`. All four merged without
conflicts. Authoritative spec: `docs/spec-pl.md` (final 1.0, 2026-12-03).

Branch markers used below: **[FR]** only on `f5-find-replace`, **[DI]** only on
`f5-disk-images`, **[SF]** only on `f4-startup-fixes`/`release-manual`,
**[SV]** only on `f4-sid-vice`. Unmarked = already in `f4-integration4`.

## 1. Summary

### Verification run on the merged state

- `gofmt -l .`: clean. `go vet ./...` and `GOOS=windows go vet ./...`: clean.
- `go test -p 1 ./...`: **all 70 packages pass** (macOS arm64).
- `go test -race -p 1 ./...`: all pass except `internal/search` `TestLinear` [FR] (timing limit under `-race`, see section 6). **Blocks the CLAUDE.md verification on `f5-find-replace`.**
- Not run: VICE/real-tool opt-in tests, `tools/bench` (no display), installers.

### Counts (183 requirements)

| Status | Count |
| --- | --- |
| Done | 119 |
| Partial | 27 |
| Missing | 30 |
| Deviates | 6 |
| Out of scope (spec says later) | 1 |

### Top risks for 1.0

1. **The F4 gate says "release 1.0" but a whole spec section is absent:** Vim
   mode (R-063..R-071, 9 rows, all Missing). The manual (§24) is honest about
   it, but the spec lists it as a 1.0 feature with no "later" marker.
2. **C files have no syntax colouring at all** (`internal/lang/lang.go:36-50`
   has no `.c`/`.h` case; they open as `PlainText`). Spec: "each language has
   the same level of support: colouring, …" and "hand-written incremental
   lexers per language". Highest visible gap for C users; cheap to fix.
3. **Debugger features exist in the core but are unreachable from the UI:**
   stop on IRQ/NMI/BRK (`debugger.Session.StopOnInterrupts`,
   `internal/debugger/basic.go:36`), run to raster line (`RunToRaster`), step
   one frame (`StepFrame`), VICE snapshots (`SaveSnapshot`/`LoadSnapshot`),
   sprite pointer table export (`gfx.SpriteSet.PointerTable`,
   `internal/gfx/sprite.go:323`). No command, menu item or call site in
   `internal/ui`/`internal/ide`. Cheap wins.
4. **The whole "Tools" section is missing** (table generator, raster bar
   designer, scroller/PETSCII converter, calculator, hex editor, `.prg`
   disassembler, 6502 performance lint), plus packers (exomizer), hot reload,
   file inspector, FLI/AFLI/IFLI/NUFLI, tiles/maps (CharPad `.ctm`),
   multiplexer preview and the displayer export.
5. **i18n leaks of English text into the Polish UI:** diagnostics of the
   built-in tools (BASIC tokenizer/lint, `.sbas` compiler, dialect
   directive, zpasm) are English strings passed straight to Problems
   (`internal/build/builtin/sbasic.go:76-107`,
   `internal/lang/basic/dialect.go:317-319`); opcode titles in hover
   (`internal/langedit/asm.go:208`, `in.Title`); `ide.ParseWatch` errors
   (`internal/ide/addr.go:73-94`) shown via `dbg_err_value`; gfx
   `ConstraintError.Msg` (`internal/ui/gfxed/editor.go:422,428`);
   `errors.New("not a folder")` (`internal/ui/shell.go:553`).
6. **Budgets are not enforced in CI** (spec: "measured in CI on every
   commit"): `.github/workflows/ci.yml` exists but Actions minutes are used
   up; only local `tools/bench`. RAM with a 50-file project (< 120 MB) and
   installer size (< 25 MB) are not measured at all (bench measures binary
   size and no-project RAM only, `tools/bench/main.go:28-53`).
7. **Platform verification gap:** Windows and Linux runtime, installers and
   audio were never run on real desktops (manual §25, HANDOVER). Spec: "A
   feature that does not work on one system does not enter the release."
8. **Manual contradicts itself after `f4-startup-fixes`:** §20 documents
   `[ui] language` and a runtime switch, §24 (`docs/manual.md:1318`) still
   says choosing the language in the settings is not implemented.
9. **macOS package is ad-hoc signed, not notarized** (spec: signed and
   notarized `.dmg`). Owner decision, but it is a spec deviation and a
   first-run friction point.
10. **Go-to-definition, references and label completion are single-file**
    (`internal/langedit/asm.go:89-117` parses only the current text), while the
    spec promises project labels and project symbols (Ctrl+T).

## 2. Requirements table

Legend: D = Done, P = Partial, M = Missing, X = Deviates, O = Out of scope.

### 2.1 Name, budgets and principles (spec "Nazwa i założenia")

| ID | Sec | Requirement | St | Evidence | Gap |
| --- | --- | --- | --- | --- | --- |
| R-001 | Nazwa | Product name PageZero; name check (GitHub module path, TM, domains) before publication | P | name used everywhere; open question unchecked in spec:320 | Owner action: TM/domain check; Go module path is `pagezero` (go.mod), not a GitHub path |
| R-002 | Budżety | Budgets measured in CI on every commit, regression = red build | X | `.github/workflows/ci.yml:73` runs bench; Actions minutes exhausted, verification is local only (CLAUDE.md) | No automatic enforcement; depends on manual `tools/bench` runs |
| R-003 | Budżety | Cold start to editable window < 300 ms | D | `tools/bench/main.go` (startup), budgets.toml | Not re-run in this audit |
| R-004 | Budżety | RAM without project < 60 MB | D | bench `RAMNoProjectMB`, macOS lifetime peak; `internal/ui/metallayer_darwin.go` fix | Not re-run |
| R-005 | Budżety | RAM with 50-file project < 120 MB | M | bench has no such measurement (`tools/bench/main.go:28-53`) | Add a bench scenario |
| R-006 | Budżety | Installer < 25 MB (without VICE/compilers) | P | bench checks the binary size (`BinaryMB`) | Installer/dmg/AppImage sizes not checked |
| R-007 | Budżety | Key to pixel < 8 ms | D | bench `KeyP99MS`; `internal/editor/view/latency_test.go` | — |
| R-008 | Budżety | Open 1 MB generated file < 100 ms with full colouring | D | bench `Open1MBMS` | — |
| R-009 | Budżety | Idle CPU 0 %, no render loop without events | D | bench idle CPU 0.5 % + idle fps 0.5 | Threshold 0.5 % vs spec 0 % (measurement tolerance) |
| R-010 | Zasady | One native binary, no Electron/browser/Python; macOS, Windows, Linux | D | `cmd/pagezero`, `tools/release` builds all three | Windows/Linux not run on real desktops |
| R-011 | Zasady | Offline always: help, memory map, opcodes, KERNAL docs built in | D | `internal/memdoc` (embedded data), `internal/m6502`, `internal/lang/basic/describe.go` | — |
| R-012 | Zasady | Built in: BASIC tokenizer, 6502 assembler, gfx converters, disk images | D | `internal/lang/basic`, `internal/zpasm`, `internal/gfx/convert`, `internal/disk` | d71/d81/t64/tap [DI] |
| R-013 | Zasady | External programs only from user settings, never from project | D | `internal/project/project.go:1-8` (unknown keys are errors), `TestParity*` in build | — |
| R-014 | Zasady | Heavy work off UI thread, debounce with stale-view check, size limits everywhere | D | gutter/preview services, `zpasm.MaxLiveSource`, `io.LimitReader` everywhere | — |
| R-015 | Zasady | No telemetry, no accounts, no background updates | D | only `net/http` user is `internal/ultimate` (LAN-only dialer `client.go:110`) | — |
| R-016 | Zasady | English base, TOML go-i18n locales embedded, Polish shipped | D | `internal/i18n/locales/{en,pl}.toml` (1606 lines each) | Leaks, see R-170 |
| R-017 | Zasady | Language from system, manual choice in settings | D [SF] | `internal/ui/language.go`, `[ui] language`, View > Language | Manual §24 still says it is missing |
| R-018 | Zasady | Command IDs and setting keys never translated | D | `ide.Command.TitleKey` (`internal/ide/commands.go:17`) | — |
| R-019 | Zasady | CI detects missing and unused translation keys | D | `internal/i18n/i18n_test.go:69 TestLocalesComplete`, `:96 TestMessagesUsed` | Runs locally, not in CI (R-002) |

### 2.2 Architecture and stack

| ID | Sec | Requirement | St | Evidence | Gap |
| --- | --- | --- | --- | --- | --- |
| R-020 | Architektura | VICE, compilers, clangd as separate processes; their hang ends in a message, not an IDE crash | D | `internal/vice/session.go`, `internal/lsp/proc.go`, `toolchain/run.go` (timeouts, WaitDelay) | — |
| R-021 | Architektura | Core modules as Go packages tested without GUI | D | 45 `internal/*` packages, all with tests | — |
| R-022 | Stos | Own piece table + own editor widget | D | `internal/editor/buffer/buffer.go:1` | — |
| R-023 | Stos | Hand-written incremental lexers per language | P | asm, BASIC, sbas, Prog8 lexers (`internal/lang/lang.go:20-31`) | **No C lexer**: `.c/.h` are PlainText |
| R-024 | Stos | clangd LSP client (optional) | D | `internal/lsp` | — |
| R-025 | Stos | miniaudio + reSIDfp through cgo | D | `third_party/`, `internal/audio`, `internal/sid` | — |
| R-026 | Stos | Config TOML: user + project; project cannot pick programs | D | `internal/settings`, `internal/project` | — |
| R-027 | Stos | gopher-lua user scripts | O | spec: "later phase" | — |
| R-028 | Stos | Tests: go test, golden files, headless Gio UI tests, real-tool tests skipped without tools | D | `internal/ui/*_test.go`, `PAGEZERO_*` opt-in tests | — |
| R-029 | Platformy | amd64 and arm64 on three OSes | D | `tools/release` builds all six | Win/Linux not run |
| R-030 | Platformy | CI builds and tests each commit on native runners; red OS blocks merge | X | ci.yml has 6 native runners; not running (no minutes) | — |
| R-031 | Platformy | Feature that does not work on one OS does not ship | P | — | No evidence of runtime on Windows/Linux (manual §25) |
| R-032 | Platformy | filepath only, CRLF, case-insensitive names on Win/macOS, `x64sc.exe` | D | `project/paths.go:18 FoldCase`, `buffer` CRLF, `settings/trust.go:64` | — |
| R-033 | Platformy | Packages: zip+installer (Win), signed+notarized dmg, AppImage/tar.gz/deb | X | `tools/release` (`docs/release.md`) | dmg ad-hoc signed, not notarized (owner decision) |
| R-034 | Procesy | VICE or clangd crash does not take down the IDE | D | session/proc wrappers; `TestRealProfileTune` VICE-quit fix | — |

### 2.3 Editor (spec "Edytor tekstu")

| ID | Sec | Requirement | St | Evidence | Gap |
| --- | --- | --- | --- | --- | --- |
| R-035 | Edytor | One editor core for all languages; unlimited own decorations | D | `internal/editor/view` | — |
| R-036 | Podstawy | Multiple carets, column selection | D | `view/cursor.go`, `multi_test.go` | — |
| R-037 | Podstawy | Unlimited undo with grouping | D | `buffer/undo.go:8-35` | — |
| R-038 | Podstawy | Find/replace with regex (RE2) | D [FR] | `internal/search/search.go`, `internal/ui/find.go`, `findfiles.go` | — |
| R-039 | Podstawy | Folding, minimap, 2x2 split, session restore | D | `view/fold.go`, `view/minimap.go`, `ide/layout.go`, `ide/session.go` | — |
| R-040 | Rynna | Gutter: line no., cycles (`4`,`4+`,`2+`), bytes, address from listing, breakpoint dot / diamond when conditional, git marker | P | `internal/gutter`, `view/marks.go:13-40`, `internal/gitdiff` | Address/cycles only for zpasm-assembled asm; no columns from listings of KickAss/ca65/DASM or for C/Prog8 |
| R-041 | Inlay | Inlay hints (address under label, data size, colour name at `poke 53280,`, const value, BASIC short name) | M | no "inlay" anywhere in `internal` | — |
| R-042 | Hover | Opcode with all modes and flags; number hex/dec/bin with memory map; BASIC keyword with token; PETSCII control code | D | `langedit/asm.go:200`, `langedit/common.go:28`, `langedit/basic.go:124-218` | Opcode title text English only |
| R-043 | Nawigacja | Go to definition (F12), references (Shift+F12) | P | `langedit/asm.go:308`, `basic.go:532` | Single file only (no cross-file/include) |
| R-044 | Nawigacja | File and project symbols (Ctrl+T) | M | no command in `ide/commands.go` | — |
| R-045 | Nawigacja | Go to address (`$c000` to source line), go to BASIC line | M | `ui/shell.go:129 askGoToLine` = editor line only | Debug info has address-to-line; only UI missing |
| R-046 | Completion | Instructions, directives of selected assembler, project labels, BASIC keywords and control codes (`{` in string), I/O registers by name | P | `langedit/asm.go:233-306`, `basic.go:385-445` | Labels of the current file only, not the project |
| R-047 | Diagnostyka | Live squiggles, F8, Problems; own checks (GOTO to nowhere, 2-letter collision, keyword in name) | D | `lang/basic/lint.go:11-15`, `ui` problems | Messages of built-in checks English only (R-170) |
| R-048 | Font | Built-in C64-style font (own, not ROM) as option | M | no font asset/option | — |
| R-049 | Font | PETSCII graphics in strings shown as glyphs; typed via palette or CBM/Shift shortcuts | M | — | `{code}` completion exists (partial substitute) |
| R-050 | Format | Auto-indent | D | `view/cursor.go:335`, `TestAutoIndentAndHome` | — |
| R-051 | Format | Assembler column alignment (label / instr / operand / comment) | M | — | — |
| R-052 | Format | Structured BASIC formatter | M | — | — |
| R-053 | Paleta | Command palette (Ctrl+Shift+P), fully remappable keys, VS Code / JetBrains presets | D | `ui/palette.go`, `ide/keymap.go:144,267` | — |

### 2.4 IDE window

| ID | Sec | Requirement | St | Evidence | Gap |
| --- | --- | --- | --- | --- | --- |
| R-054 | Okno | Shell drawn by Gio, same on all OSes | D | `internal/ui/shell.go` | — |
| R-055 | Eksplorator | Tree, Ctrl+B, draggable separator, folders first, case-insensitive, lazy, hidden/build dimmed, keys, context menu (new file/folder, rename, delete to trash or confirm, reveal), refresh on focus/after build, never escapes root | D | `ui/explorer.go:27,417-545`, `ide/files.go:117 JoinInside`, `ide/trash_*.go`, `ide/reveal.go` | Bug: Prog8 chip uses `.prg8` instead of `.p8` (`explorer.go:575`) |
| R-056 | Menu | In-window menu: File, Edit, Selection, View, Go, Build, Debug, Tools, Help; commands with shortcuts; disabled greyed; mouse + keyboard (Alt/F10, arrows, Enter, Esc) | D | `ui/menu.go:180-240`, `:499-503` (lone Alt), keymap F10/Alt+F10 | Extra Music menu (fine) |
| R-057 | Dialogi | Native open file/folder/save as; recent files/folders | D | `ui/dialogs.go:16` (gioui x/explorer), `menu.go:251 recentItems` | — |
| R-058 | Zakładki | Tab per document with undo, dirty mark, close button, middle-click, Ctrl+Tab, ask to save; graphics editors as tabs | D | `ui/tabsview.go:172,227`, `ui/gfx.go` | No tab drag, no scroll (not required) |
| R-059 | Podział | 2x2, up to four groups, same doc in two groups (shared buffer) | D | `ui/tabs.go`, `ide/layout.go` | — |
| R-060 | Paleta | Fuzzy command search; Ctrl+P quick open, lazy index off UI thread | D | `ide/fuzzy.go`, `ide/quickopen.go` | — |
| R-061 | Sesja | Tabs, active, split, sidebar width/visibility, expanded folders; missing files skipped | D | `ide/session.go:83-108` | — |
| R-062 | Klawisze | VS Code default, JetBrains preset, `keymap.toml` | D | `ide/keymap.go`; Help > Keyboard Shortcuts File | — |

### 2.5 Vim mode

| ID | Sec | Requirement | St | Evidence | Gap |
| --- | --- | --- | --- | --- | --- |
| R-063 | Vim | Vim mode via setting or `:set vim` | M | no vim code (`rg -i vim internal` empty) | Manual §24 lists as not in this version |
| R-064 | Vim | Modes normal/insert/replace/visual/line/block/cmdline/op-pending, shown in status and caret | M | — | — |
| R-065 | Vim | Motions/text objects/counts/operators/`.` | M | — | — |
| R-066 | Vim | Registers, `"+`, macros, marks, jumps | M | — | — |
| R-067 | Vim | `/ ? n N`, `:s`, `:%s` with g c i, `:g`/`:v` | M | — | — |
| R-068 | Vim | Ex commands mapped to IDE; each palette command as `:name` | M | — | — |
| R-069 | Vim | C64 text objects (`il/al`, `ib`, `]l/[l`, `gd`, `K`, Ctrl-A/X on `$hex`/`%bin`) | M | — | — |
| R-070 | Vim | `vim.toml` config, optional `.vimrc` subset import | M | — | — |
| R-071 | Vim | Own implementation, key-to-buffer test suite; visual block to multi-caret, relative numbers, `hjkl` in gfx/memory | M | — | — |

### 2.6 Languages and compilers

| ID | Sec | Requirement | St | Evidence | Gap |
| --- | --- | --- | --- | --- | --- |
| R-072 | Języki | Every language: colouring, diagnostics, one-key build, source-level debug, 6502 preview | P | see rows below | C has no colouring (R-023) |
| R-073 | BASIC V2 | `.bas` petcat text; tokenizer byte-identical to `petcat -w2`, detokenizer, renumber | D | `lang/basic/tokenize.go`, `detokenize.go`, `renumber.go`; parity tests | — |
| R-074 | BASIC V2 | Debug: BASIC lines, variables, errors (`?SYNTAX ERROR`) | D | `debugger/basic.go` (`$A7D8`/`$A437` hooks), `StopOnBasicError` used in `ide/controller.go` | — |
| R-075 | .sbas | Own compiler to numbered V2; debug line mapping and long-to-short names | D | `lang/sbasic/sbasic.go:1-38`, `debuginfo/basic.go:43 AddSBasic` | — |
| R-076 | Dialekty | Simons' BASIC, TSB: `.sbs`, `.tsb`, `#dialect`, own token tables ($64 xx) | D | `lang/basic/dialect.go:52-58` (+TSBneo) | Not run against real extension images |
| R-077 | Dialekty | BASIC 3.5 / 7.0 words via `#dialect` (syntax for porting) | M | `dialect.go:58` lists v2, simons, tsb, tsbneo only | — |
| R-078 | Asm | zpasm built in (ACME and 64tass syntax); external ACME, 64tass, KickAss, ca65/ld65, DASM | D | `internal/zpasm`, `toolchain/adapters.go:499` | DASM has no debuginfo loader (HANDOVER) |
| R-079 | Asm | Source debug: lines, labels, macro expansions visible in preview | D | `debuginfo/*`, preview zpasm provider | — |
| R-080 | C | cc65, llvm-mos, oscar64; source debug lines, globals, locals where debug info allows | P | `build/c.go`, `debugger/linestep.go`, `ide/inspect.go:392 fetchCVars` | C stack locals open (HANDOVER); C++ not verified |
| R-081 | Prog8 | prog8c to 64tass; lines via 64tass listing | D | `build/prog8.go`, `debuginfo/prog8.go` | — |
| R-082 | Dane | `.bin .prg .koa .spd .ctm .sid` built-in editors | P | koa/spd/sid editors exist | `.ctm` (R-109), `.prg` inspector (R-163), `.bin` hex editor (R-174) missing |
| R-083 | Wybór | Compiler from settings or content detection (`!to`, `.cpu`, `BasicUpstart2`, ca65) | D | `toolchain/detect.go:13-24,112` | — |
| R-084 | Trust | KickAss builds only in trusted folder; elsewhere ask trust+build or cancel | D | `build/build.go:367`, `ui/commands.go:93`, `ui/trust.go:190` | — |
| R-085 | Trust | Other assemblers build anywhere; cc65 check on save only in trusted folder | D | `build.CheckC`, trust tests | — |
| R-086 | zpasm | Incremental assembly per keystroke (gutter), address-line map, macro expansions, illegal opcodes, `.prg/.bin`, VICE labels, debug file | D | `internal/gutter`, `internal/zpasm`, `docs/zpasm.md` | — |
| R-087 | zpasm | Same sources through ACME/64tass and zpasm give identical bytes (tests) | D | `toolchain/parity_*_test.go`, zpasm tests | Real-tool comparisons opt-in |
| R-088 | .sbas | Labels, indentation, if/else/end if, do/loop until, while/wend, for block, sub to GOSUB, const, long names, include, asm/end asm, data label + restore label | D | `lang/sbasic/sbasic.go:6-31`, `compile.go:191-791` | Compiler messages English (R-170) |

### 2.7 6502 preview

| ID | Sec | Requirement | St | Evidence | Gap |
| --- | --- | --- | --- | --- | --- |
| R-089 | Podgląd | Panel per source file with code, cycles, bytes, two-way line highlight | D | `internal/preview`, `ui/preview.go` | — |
| R-090 | Podgląd | Providers: C (cc65/llvm-mos/oscar64), Prog8, asm (zpasm live), sbas, BASIC tokens, MOSpeed | D | `preview/{c,prog8,mospeed}.go`, `provider.go` | Rows from disassembly + debug files, not `-S` text (documented) |
| R-091 | Podgląd | Selection sum `Σ cycles · bytes`, also for high-level selection | D | `preview_sum` (`en.toml:506`) | — |
| R-092 | Podgląd | Raster budget with passes, PAL 63/NTSC 65, minus badlines | D | `preview/raster.go`, `ui/preview.go:85 noBadlines` | — |
| R-093 | Podgląd | Diff two versions or two compilers (size and cycles side by side) | P | `preview.Differ`, `ui/preview_compare.go` | Compiler comparison only; no version-to-version diff |
| R-094 | Podgląd | Live compile with debounce, only when visible; trusted folders `[trust] folders`, File > Trust; project never trusts itself | D | `settings/trust.go`, `ui/trust.go` | — |
| R-095 | Podgląd | Click instruction sets breakpoint on its address | X | `ui/preview.go:507-511` | Sets a breakpoint on the row's source line, not the instruction address (by design) |
| R-096 | Podgląd | Hover row highlights source; click moves caret; tooltip with cycles/bytes; cc65 runtime routine help | D | `ui/preview_hover.go`, `preview/runtime.go` | — |
| R-097 | Podgląd | C optimisation level per tab, never changes project | D | `ui/preview_opt.go` | — |

### 2.8 Graphics

| ID | Sec | Requirement | St | Evidence | Gap |
| --- | --- | --- | --- | --- | --- |
| R-098 | Grafika | One engine for all VIC-II modes with real colour limits; conflicts shown in red | D | `gfx/core.go:64-79 Conflict`, `ui/gfxed/editor.go:119,202` | Conflict text English |
| R-099 | Tryby | Standard text (PETSCII): `.petmate`, `.c`, `.bin`, source asm/C/BASIC DATA | P | `gfxfile/petmate.go`, `raw.go`, `gfx/source` | No standalone `.c` file export found |
| R-100 | Tryby | Multicolour text | D | `gfx/textscreen.go:18-20` | — |
| R-101 | Tryby | ECM | D | `gfx/textscreen.go:21-23` | — |
| R-102 | Tryby | Hires bitmap: Art Studio `.art/.hpi`, `.bin`, PNG | D | `gfxfile/bitmaps.go:46`, `raw.go:116`, `png.go` | — |
| R-103 | Tryby | MC bitmap: Koala `.koa`, Advanced Art Studio `.ocp`, PNG | D | `gfxfile/bitmaps.go:98` | — |
| R-104 | Tryby | FLI / AFLI + displayer | M | no FLI code | — |
| R-105 | Tryby | IFLI / NUFLI with 50 Hz flicker preview | M | — | — |
| R-106 | Tryby | Charset 256x8x8 hires/MC: `.bin`, `.64c`, source | D | `gfxfile/raw.go:43-63` | — |
| R-107 | Tryby | Sprites hires/MC, X/Y expand, hires overlay on MC, animations; `.spd`, `.bin`, source | D | `gfx/sprite.go:11-71`, `gfxfile/spd.go` | `.spd` "never checked against a real file" (`spd.go:33`) |
| R-108 | Narzędzia | Pencil, line, rect, ellipse, fill, select/copy/paste, shift with wrap, flip, rotate, swap colours, grid/cell/raster overlays, unlimited undo | D | `gfx/tools.go` (Pencil … RasterLines) | — |
| R-109 | Tryby | Tiles and maps; CharPad `.ctm` | M | no tile/map model or `.ctm` reader | — |
| R-110 | Import | PNG/GIF/JPG, palettes Pepto/Colodore/VICE, dithering FS/Bayer/none, mode and best background, before/after | D | `gfx/convert/decode.go:19-21`, `color.go:13-22`, `convert.go:62`, `ui/gfx_import.go` | — |
| R-111 | Źródło | Edit `!byte`/C array/`DATA` in place keeping format; `!binary`/`.incbin` | D | `gfx/source/*`, golden tests | — |
| R-112 | Live | Pixel change goes to VICE memory at once | D | `gfx/live`, `ui/gfx.go` | — |
| R-113 | Animacje | Frame timeline, ping-pong, PAL-speed preview, export pointer table | P | `gfx/sprite.go:48-71`, `:320 PointerTable` | Pointer table export has no caller in UI |
| R-114 | Multiplekser | Sprites on screen per raster line, limit 8 warning | M | — | — |
| R-115 | Displayer | Export picture + display code as `.prg`, run with one key | M | — | — |
| R-116 | ROM | ROMs only from the user's VICE install | D | `internal/vicerom`, `ide/chargen.go`; no ROM files in git | — |

### 2.9 Music and SID

| ID | Sec | Requirement | St | Evidence | Gap |
| --- | --- | --- | --- | --- | --- |
| R-117 | SID | Native `.sid` playback with reSIDfp 6581/8580 | D | `internal/sid`, `internal/sidplay` | Accuracy work [SV] in progress |
| R-118 | Odtwarzacz | PSID/RSID, subtune, PAL/NTSC, model, mute, per-voice scope, live `$D400-$D418`, loop of a fragment | D | `ui/sid_player.go`, `sid_panel.go` (A-B loop) | — |
| R-119 | Info | Load/init/play, pages, speed VBI/CIA, author/title; warning on overlap with code/gfx/VIC bank | D | `music/info.go:44-114`, `ui/music_memmap.go`, `en.toml:1179 music_row` | — |
| R-120 | HVSC | Local copy, search author/title, STIL, Songlengths, no download | D | `internal/hvsc` | — |
| R-121 | Projekt | Drag `.sid` into project: memory map entry, `!binary/.incbin` without header, init/play raster template | X | `music.add` command (`ide/commands_music.go:8`), `music/include.go` | No drag and drop (manual §24); via menu instead |
| R-122 | Projekt | Relocation with sidreloc on collision | D | `music/reloc.go` | — |
| R-123 | SFX | Waveform, ADSR, pulse modulation, filter, arpeggio, slide over frames; instant audition; export asm/C/BASIC POKE | D | `sfx/model.go` (keys), `sfx/export.go:60-365`, `sfx/audition.go` | — |
| R-124 | Klawiatura | SID keyboard | D | `ui/sid_kbd.go`, `sidplay/keyboard.go` | — |
| R-125 | Trackery | GoatTracker 2, SID-Wizard, CheeseCutter from settings; auto export after save only in trusted folder; detection on focus/exit, no polling | D | `music/tracker.go:45-47`, `ui/music.go:646`, `TestTrackerExportOnlyAutomaticInATrustedFolder` | SID-Wizard has no CLI exporter; editors not run |
| R-126 | Debug muzyki | SID registers in stopped program; player time in raster lines | D | dock tab SID, `profiler.Tune` | — |
| R-127 | Multi-SID | `sid_chips`/headers start VICE with `-sidextra`, address rules, max 3, refusal message | D | `vice/sid.go:10-32`, `ide/sidchips.go` | — |

### 2.10 VICE and debugger

| ID | Sec | Requirement | St | Evidence | Gap |
| --- | --- | --- | --- | --- | --- |
| R-128 | VICE | Binary monitor on 127.0.0.1, free port | D | `vice/config.go:225,266` | Port probe TOCTOU (documented) |
| R-129 | Uruch. | F5 debug, Ctrl+F5 run, Shift+F5 stop | D | `ide/keymap.go`, manual §19 | — |
| R-130 | Uruch. | Autostart by RAM injection or from `.d64`; PAL/NTSC; warp to start | D | `vice/config.go:91,237-257` | — |
| R-131 | Hot reload | Rebuild and upload changed segments into running VICE, optional jump | M | no code | `WriteMemory` exists to build on |
| R-132 | Snapshoty | Save/restore VICE state with one key; snapshot list in project | P | `debugger.Session.SaveSnapshot/LoadSnapshot`, `binmon/commands.go` | No command/key/list in UI |
| R-133 | Sprzęt | Send `.prg` to Ultimate 64/U2+ REST in LAN | D | `internal/ultimate`, Build > Build and Run on Ultimate | Only a fake server tested; password plain text |
| R-134 | Breakpointy | On asm, C, Prog8, BASIC, `.sbas` lines | D | `ide/breakpoints.go`, `debuginfo/basic.go` | — |
| R-135 | Breakpointy | Conditions in VICE grammar (A X Y PC SP RL CY @io:) | D | `vice/binmon/condition.go` | — |
| R-136 | Breakpointy | Ignore count, logpoints | D | `ide/debug.go` SetPointIgnore/SetPointLog | — |
| R-137 | Watchpointy | r/w/x on address, range, label, C global, BASIC variable; show accessing instruction and source line | P | `ide/addr.go:67 ParseWatch` (address, range, label) | BASIC variable watch not supported; C global only through label/symbol |
| R-138 | Stop | Stop on BRK, IRQ/NMI entry, raster line | P | `debugger/basic.go:36 StopOnInterrupts`, `RunToRaster` | Not reachable from UI (no command) |
| R-139 | Stop | Stop on BASIC error, on KIL/JAM | D | `StopOnBasicError` used in `ide/controller.go`; JAM `debugger/stop.go:133` | — |
| R-140 | Krok | Into, over, out, to cursor, BASIC line by line, C/Prog8 line steps | D | `ide/debug.go:289-329` | — |
| R-141 | Krok | Step one frame (to next VBlank) | P | `debugger/run.go StepFrame` | No command in UI |
| R-142 | Widok | Registers and NV-BDIZC flags, changed highlighted, editable | D | `ui/dock_panels.go:180-213`, `SetRegister` | — |
| R-143 | Widok | Call stack from JSR return addresses, mapped to labels/C functions | D | `debugger.CallStack`, dock Stack tab | — |
| R-144 | Widok | Execution history with source | D | `debugger/history.go`, dock History tab | — |
| R-145 | Widok | Disassembler from PC with source lines, labels, data marking | P | `ide/inspect.go:243` | No data marking |
| R-146 | Pamięć | Hex + PETSCII/screen code, byte edit, changes since last stop highlighted | D | `ui/dock_panels.go:422-436` | — |
| R-147 | Pamięć | Write heat map; memory as bitmap/chars/sprites in C64 colours | M | no heat or graphics view in dock | — |
| R-148 | I/O | VIC-II, SID, CIA 1/2, `$01` decoded to bits | D | `internal/c64/io`, dock IO tab | — |
| R-149 | Ekran | Screen from memory at stop (all modes, sprites, border) | D | `internal/c64/screen` (ported renderer) | — |
| R-150 | Zmienne | C globals with types, BASIC variables (float, %, $, arrays), watch expressions | P | `ide/inspect.go:327-456`, `c64/basicvars` | No watch expressions |
| R-151 | Pomiar | Cycle stopwatch; measure function in one click | D | `debugger/stopwatch.go`, `measure.go` | — |
| R-152 | Profiler | VICE `prof` (3.8+), sampling fallback, heat map on source, hottest functions | D | `internal/profiler`, `debugger/profile.go`, `view/heat.go` | — |
| R-153 | Oś rastra | 312/263 line chart for one frame from CPU history, cycle exact; player time in raster lines | D | `profiler/timeline.go`, dock Timeline | Needs VICE 3.10 |

### 2.11 Project, build, media

| ID | Sec | Requirement | St | Evidence | Gap |
| --- | --- | --- | --- | --- | --- |
| R-154 | Projekt | `pagezero.toml`: targets (prg, d64, crt), segments, link order, debug/release profiles; no programs, args or out-of-folder writes | D | `project/project.go:1-297`, `paths.go` (symlink-aware) | No UI to choose profile (Run uses default, Debug uses debug) |
| R-155 | Mapa | Visual 64 KB map with segments, VIC banks, `$01`; collisions red; drag segment rewrites source address | D | `internal/memmap`, `ui/memmap*.go` | Caps 512 files/4 MB (HANDOVER) |
| R-156 | Build | Incremental build with dependency graph; rebuild only changed | M | `build/build.go:234` always removes and rebuilds the output; no dependency graph | — |
| R-157 | Build | Errors of all tools in one Problems panel | D | `internal/problems`, `toolchain.Diagnostics` | — |
| R-158 | Dyski | Built-in `.d64/.d71/.d81`: create, directory edit (PETSCII names, separators, order), import/export, BAM view | P [DI] | `internal/disk/{image,writer,volume}.go`, `build/disk.go`; tests incl. `TestMoveRenameSeparator`, `TestUsageAndBAMView` | Library only: no directory editor/BAM view in the window |
| R-159 | Dyski | `.t64`, `.tap` read only | D [DI] | `disk/t64.go`, `disk/tap.go`, fuzz tests | No UI to browse them |
| R-160 | Cartridge | `.crt` 8K, 16K, Ultimax, Magic Desk, EasyFlash (banks), Ocean; templates | D | `cart/crt.go:8-39`, templates | No EAPI |
| R-161 | Pakery | exomizer (sfx with start address), others from settings; size before/after | M | no exomizer code | — |
| R-162 | Szablony | BASIC game, sbas + asm, asm raster IRQ demo, C (3 compilers), Prog8, intro with music and logo | D | `internal/templates`, `ui/newproject.go` | C/Prog8 templates not built here |
| R-163 | Inspektor | Open any `.prg`: load address, SYS, detokenize or disassemble; `.d64` opens like a folder | M | `.prg` only gets an icon (`ui/explorer.go:577`) | — |
| R-164 | Git | Gutter change markers and side diff; no built-in client | D | `internal/gitdiff`, `git.compare` | No scroll sync |

### 2.12 Help and tools

| ID | Sec | Requirement | St | Evidence | Gap |
| --- | --- | --- | --- | --- | --- |
| R-165 | Help | F1 on any word opens description in side panel with an example to paste | P | `ui/helppanel.go`, `ide.CmdHelpSymbol` | Memory cells rich; keyword/opcode help one-liners, no paste-ready examples |
| R-166 | Help | BASIC V2 and dialect keywords: syntax, abbreviation (`pO`), token, example, common errors | P | `lang/basic/describe.go`, `basic_v2_*`/`basic_kw_*` keys | Abbreviation and common errors absent |
| R-167 | Help | Opcodes incl. illegal: modes, bytes, cycles, flags, pitfalls (`JMP ($xxFF)`) | P | `langedit/asm.go:200-231` | No pitfalls; title English only |
| R-168 | Help | Memory map: each VIC/SID/CIA register with bits, vectors, BASIC/KERNAL zero page | D | `internal/memdoc` | — |
| R-169 | Help | Every memory cell (65536) in every `$01` config, via context menu, F1, hover; all number forms, expressions, code names, symbols incl. cc65/Prog8/assembler; PEEK/POKE/SYS/WAIT; says when unresolvable | D | `internal/memdoc`, `internal/addrref` (tests for prog8, ca65 `.case`, code names), `docs/memdoc.md` | — |
| R-170 | Help / i18n | Help and messages in English with localization | P | locales complete | English-only texts: built-in tool diagnostics, opcode titles, `ParseWatch` errors, gfx constraint text, some `err.Error()` tails |
| R-171 | Help | KERNAL and BASIC ROM routines with register in/out | D | `memdoc/data/c64/kernal.txt`, `basicrom.txt` | — |
| R-172 | Help | Directives of each assembler, cc65/oscar64 libraries, Prog8 | P | `internal/cheaders` (cc65 headers) | No directive help, no oscar64/Prog8 library help |
| R-173 | Help | Own words or licensed, sources named | D | `THIRD_PARTY_NOTICES.md:250` (memdoc) | — |
| R-174 | Narzędzia | Table generator, raster bar designer, scroller/PETSCII converter, calculator, hex editor with gfx view, `.prg` disassembler with code/data marking, 6502 performance lint | M | none present (`rg -i 'calculator|hexedit|sine'` empty in program code) | 7 tools, all missing |

### 2.13 Porting, roadmap, open questions

| ID | Sec | Requirement | St | Evidence | Gap |
| --- | --- | --- | --- | --- | --- |
| R-175 | Port | Plugin rewritten module by module; its tests as conformance corpus | D | `docs/parity.md`: 216 ported, 100 ported now, 47 n/a, 24 differs by design, 0 missing | — |
| R-176 | Lekcje | No quadratic regex (pathological tests), validate external messages, Windows paths/CRLF, no ROM in repo or screenshots, `-sounddev dummy` in tests | D | `internal/noregexp`, section 3 | — |
| R-177 | F0 | Gate: budgets in CI | X | bench exists, CI not running | see R-002 |
| R-178 | F1 | Monitor, breakpoints/watchpoints, memory, I/O, screen, BASIC debug, stack, history | D | rows R-134..R-150 | Gaps listed there |
| R-179 | F2 | Charset/PETSCII, sprites/animations, hires/MC bitmaps, PNG import, live edit | D | rows R-098..R-113 | — |
| R-180 | F3 | zpasm, C (3 compilers), Prog8, 6502 panel, memory map; gate = ported C64 Studio tests pass | D | `docs/parity.md`, all tests pass | — |
| R-181 | F4 | SID, SFX, HVSC, Simons/TSB, profiler, raster timeline, MOSpeed, Ultimate 64, `.crt`; gate = 1.0 | P | all listed items present | Gate "1.0" with Vim, Tools, inlay hints etc. still missing |
| R-182 | Pytania | Live memory/screen preview during run: prototype measurement at F1 start decides scope | M | no measurement in docs | Decision still open |
| R-183 | Pytania | Machine profile holds machine-specific data (map, gfx modes, BASIC tokens, VICE binary) | P | `internal/machine/machine.go` (timing, VICE binary, BASIC start) | `c64/io`, gfx, BASIC tokens, memdoc still C64-wired outside the profile |

(Counts in section 1 are computed over all 183 rows of this table.)

## 3. Cross-cutting rule check (CLAUDE.md)

| Rule | Result | Evidence / violations |
| --- | --- | --- |
| Only `internal/search` imports `regexp` | Pass | `internal/noregexp/noregexp_test.go:25`; only `internal/search/search.go:16` (+ `internal/disk/c1541_test.go:9`, a test, allowed). `tools/` not covered by the test, but has no regexp |
| External process output validated and capped | Pass with 1 minor violation | `toolchain/run.go:103 limitedBuffer`, `lsp/frame.go:17 MaxMessage`, `binmon/protocol.go:159`, `gitdiff/git.go:124`, `ultimate/client.go:223`. **Violation:** `internal/build/prog8.go:40` `cmd.CombinedOutput()` of `java -version` is read unbounded, truncated only afterwards (10 s timeout limits it, but not the memory) |
| Windows paths, CRLF | Pass | `project/paths.go`, `settings/trust.go:64-90` (UNC, drive letters), buffer CRLF round trip, `TestFoldWithCRLF`; uses of `path.*` are on slash-normalised strings |
| Project paths never escape the root | Pass | `project/paths.go:37,79,125-152` (symlink-aware), `ide/files.go:117 JoinInside`, `build/disk.go:104-111`, `hvsc/index.go:141` |
| Project files never name programs | Pass | `project/project.go:1-8` unknown keys are errors; trackers named by ID only (`music/tracker.go:45`) |
| Monitors/sockets on 127.0.0.1 | Pass | `vice/config.go:225-266`; Ultimate dialer LAN-only (`ultimate/client.go:110`). Note: VICE's monitor has no auth; any local process can connect while a session runs (inherent to VICE) |
| VICE in tests with `-sounddev dummy` | Pass (by docs/tests) | `vice/textmon_test.go`, HANDOVER |
| UI strings via i18n EN+PL | Partial | No hard-coded literals in `internal/ui`/`internal/ide` labels (searched). **Leaks:** `internal/ui/shell.go:553` `errors.New("not a folder")`; `internal/ide/addr.go:73,79,94` English errors shown by `internal/ui/dock_panels2.go:390`; `internal/ui/gfxed/editor.go:422,428` English constraint text; `internal/build/builtin/sbasic.go:76-107` and `internal/lang/basic/dialect.go:317-319` English diagnostics into Problems; `internal/langedit/asm.go:208,255` opcode titles; `internal/ui/preview.go:954`, `internal/ui/music_sfx.go:425`, `internal/ui/gfx_import.go:705` show `err.Error()` |
| No ROM data committed | Pass | no 4 KB/8 KB blobs in `git ls-files`; SID engine uses its own KERNAL stub (`internal/sid/c64.go:9`); memdoc ROM texts are own descriptions |
| THIRD_PARTY_NOTICES attribution for ported plugin code | Pass | every package that mentions `c64_asm` in a header is listed in `THIRD_PARTY_NOTICES.md:7-184` |
| License headers | Note | No per-file SPDX headers (0 files); repo `LICENSE` is GPL-3.0. Not required by the spec; consider `SPDX-License-Identifier: GPL-3.0-or-later` |
| No GitHub Actions on every push | Note | `ci.yml` runs on push to `main` and PRs; idle because minutes are used up |

## 4. Quality findings

1. **Bug, low:** `internal/ui/explorer.go:575` maps `.prg8` to the C chip;
   Prog8 files are `.p8` (`internal/lang/lang.go:46`), so they get the
   generic icon.
2. **Gap, high visibility:** C/C++ sources have no highlighting
   (`internal/lang/lang.go:36-50`), although clangd and the 6502 panel work.
3. **Dead/unwired core API:** `StopOnInterrupts`, `RunToRaster`,
   `StepFrame`, `SaveSnapshot`, `LoadSnapshot` (`internal/debugger`),
   `SpriteSet.PointerTable`/`AnimationPointers` (`internal/gfx/sprite.go:320-330`)
   have no non-test callers. Either wire them or mark as internal.
4. **Manual inconsistencies:**
   - `docs/manual.md:1318` (§24) says language choice in settings is not
     implemented; §20 and `internal/ui/language.go` [SF] implement it.
   - §25 "Real keyboard and mouse input in the window was driven by tests,
     not only by hand" reads as if manual testing happened; HANDOVER says
     input was only driven headlessly. Reword.
   - §24 lists the disk image formats as done "(section 16.1)" — true only
     once `f5-disk-images` is merged.
5. **Manual vs. spec:** CHANGELOG 1.0.0 lists features under "F5" (disk
   images, find/replace); the spec has no F5 phase. Harmless, but the
   roadmap in the spec should get an F5 note or the changelog should not
   use the label.
6. **Performance/latency:** double assembly while editing (gutter and preview
   each assemble, HANDOVER "Known problems"). zpasm peaks at 14-40 MB per MB
   of source; live cap 256 KB keeps it inside the RAM budget.
7. **Timing-sensitive tests** listed in HANDOVER (`TestKeyLatency1MB`,
   `TestAssembleSpeed`, `TestManyLinesAreLinear`,
   `TestOscar64DebugPathological`, `TestAsmInfoKeyPath`,
   `TestLSPDiagnosticsSquigglesAndCompletion`): pass with `-p 1`; flaky
   under load. Consider a `PAGEZERO_TIMING=strict` switch or wider margins.
8. **Security notes:** Ultimate password stored in plain text in
   `settings.toml` (HANDOVER); VICE monitor port probe TOCTOU
   (`internal/vice/config.go:262-271`, documented).
9. **Skipped tests:** 222 `t.Skip` calls, all conditional (missing tool,
   ROM, OS, opt-in env). None unconditional. No TODO/FIXME in Go code.
10. **Breakpoints are not persisted** across restarts (HANDOVER, manual §24).
11. **`.spd` reader never checked against a real SpritePad file**
    (`internal/gfx/gfxfile/spd.go:33`).
12. **`-race` failure on `f5-find-replace`:** `internal/search/search_test.go:206-221` `TestLinear` has a fixed 10 s limit; under `-race` it takes 10.6 s. Add the `race_on_test.go`/`race_off_test.go` scale factor used in `internal/editor/view` and `internal/ui`.
13. **Platform claims:** Windows/Linux runtime, installers and audio output
    never run on real desktops; the spec requires all three platforms for
    each feature.

## 5. Proposals

Value: H/M/L. Effort: S (< 1 day), M (days), L (week+). Priority: P1 before
1.0, P2 1.x, P3 later.

| # | Pri | Proposal | Value | Effort | Risk | Builds on |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | P1 | C lexer (keywords, types, preprocessor, strings, comments, numbers incl. `0x`), cc65/oscar64 pragmas | H | S | Low | `internal/lang/prog8/lexer.go` pattern, `syntax` package |
| 2 | P1 | Wire existing debugger API to commands: Stop on BRK/IRQ/NMI toggles, Run to Raster Line..., Step Frame, Save/Load Snapshot (+ quick slot keys) | H | S | Low | `debugger/basic.go:36`, `run.go`, `SaveSnapshot`; `ide/debug.go` pattern |
| 3 | P1 | Fix i18n leaks: message IDs for built-in tool diagnostics (BASIC lint/tokenizer codes already exist), `ParseWatch`, gfx constraints, opcode titles | M | M | Low | `Code` fields in `lang/basic/diag.go`, `toolchain.NewKeyed`, `prjmsg.go` mechanism |
| 4 | P1 | Fix manual §24/§25 contradictions, `.p8` explorer chip | M | S | None | `docs/manual.md`, `ui/explorer.go:575` |
| 5 | P1 | Run the app once on real Windows and Linux desktops (installer, audio, VICE launch, file dialogs) and record it in manual §25 | H | M | Finds real bugs late if skipped | `tools/release` packages |
| 6 | P1 | Go to address / BASIC line and Go to Symbol (Ctrl+T, file + project) | H | M | Low | `debuginfo` address-line map, `langedit` parsers, `ide/quickopen.go` index |
| 7 | P1 | Persist breakpoints (and conditions/logpoints) in the session | H | S | Low | `ide/session.go`, `ide/breakpoints.go` |
| 8 | P1 | Disk UI: open `.d64/.d71/.d81/.t64` as a folder in the explorer, directory editor, BAM view, export file, "run this file" | H | M | Medium (writes images) | `internal/disk` [DI] (API complete and fuzzed) |
| 9 | P1 | `.prg` inspector: load address, SYS line, detokenized BASIC or disassembly, open in hex | H | S | Low | `lang/basic/detokenize.go`, `m6502.Disassemble`, `lang/basic/sys.go` |
| 10 | P1 | Exomizer packer step (settings program, `sfx` start address, size before/after in status) | H | S | Low | `toolchain/run.go`, build target steps |
| 11 | P2 | Hot reload: diff segments of the new build vs. running memory, write them, optional jump | H | M | Medium | `debugger.WriteMemory`, `debuginfo` segments |
| 12 | P2 | Programmer's calculator + table generator (sine/cos, multiply, screen line addresses) with export in the file's syntax | H | M | Low | `gfx/source` writers (number formats), `addrref` evaluator |
| 13 | P2 | Memory view as graphics (charset/sprite/bitmap from RAM, as in Retro Debugger and C64 Studio), and a write heat map | H | M | Low | `c64/screen` renderer, gfx editors, `ReadMemory` |
| 14 | P2 | Inlay hints (label address, data size, `poke 53280,` colour name, BASIC 2-letter name) | M | M | Low (perf) | gutter service results, `memdoc`, `langedit` |
| 15 | P2 | Cross-file navigation and project-wide label completion for assembler (follow `!src`/`.include`) | H | M | Medium (perf caps) | zpasm include resolution, `memmap` source reader |
| 16 | P2 | Incremental build (hash inputs + includes, skip unchanged targets) | M | M | Medium (stale outputs) | `build`, zpasm dependency list, debuginfo |
| 17 | P2 | Assembler column formatter and `.sbas` formatter | M | S | Low | `lang/asm/parse.go`, `lang/sbasic/scan.go` |
| 18 | P2 | Displayer export (Koala/hires/text/sprites + raster code as runnable `.prg`) | H | M | Low | gfx models, zpasm to assemble templates, `music` player templates as a model |
| 19 | P2 | Sprite multiplexer preview and pointer-table export UI | M | S | Low | `gfx/sprite.go:320` |
| 20 | P2 | Watch expressions + BASIC variable watchpoints | M | M | Low | `addrref` evaluator, `c64/basicvars` |
| 21 | P2 | Vim mode (start with normal/insert/visual, motions, operators, counts, `.`, `:w/:q/:s`, then C64 objects) | H for a part of users | L | Medium | editor core (multi-carets, folds), command registry for `:name` |
| 22 | P2 | Settings dialog (at least for tools paths and VICE) with "Detect" buttons | H (first-run) | M | Low | `settings/edit.go`, `settings/extradirs.go` [SF] |
| 23 | P2 | VICE autostart from a built `.d64` with "Run file X from disk" picker | M | S | Low | `vice/config.go:91`, disk targets |
| 24 | P3 | Tiles/maps editor with CharPad `.ctm` | M | L | Medium | charset + screen models |
| 25 | P3 | FLI/AFLI/IFLI/NUFLI | L-M | L | Medium | bitmap model, converter |
| 26 | P3 | Unit-test runner for asm routines on the built-in 6502 core (input to output to cycles) — the spec's "phase 4 idea" | H for asm devs | M | Low | `internal/m6502` core in `internal/sid` |
| 27 | P3 | Assembler-aware rename symbol across files, and "unused label" / page-crossing lint | M | M | Medium | zpasm, gutter cycles (`Plus` flag) |
| 28 | P3 | Live memory/screen view during run: do the spec's measurement (1 KB/64 KB at 10-25 Hz) and decide | M | S (measure) | Low | `binmon` client, `debugger.ReadMemory` |
| 29 | P3 | Notarized dmg / signed Windows builds when the owner gets certificates | M | S | None | `tools/release -mac-identity/-win-cert` |
| 30 | P3 | Accessibility: keyboard-only reachability audit of panels, font-size zoom, high-contrast theme | M | M | Low | Gio shell, `view.DefaultStyle` |

**Top 10 (ordered):** 1 C lexer; 2 wire debugger API (BRK/IRQ/raster/frame/
snapshots); 5 real Windows/Linux run; 3 i18n leaks; 7 persist breakpoints;
6 go to address/symbol; 9 `.prg` inspector; 8 disk UI; 10 exomizer;
11 hot reload.

Comparison notes (what others offer that PageZero lacks): C64 Studio has a
charset/tile/map editor, PETSCII screen editor with glyph font, disk image
browser, and hex/disassembler tools; Relaunch64 and CBM prg Studio have
exomizer/crunching steps and a calculator; VS64 has go-to-symbol across files
and a memory view; Retro Debugger has memory-as-graphics, write heat maps,
snapshots and stepping by frame. Most of these build on modules PageZero
already has.

## 6. Method and limits

- Merged the five branches into a detached HEAD in the audit worktree
  (`git merge --no-ff`, no conflicts); nothing committed to a branch, nothing
  pushed. Read `CLAUDE.md`, `docs/spec-pl.md` (authoritative), HANDOVER,
  manual, CHANGELOG; release/sid docs only skimmed for claims checked here.
- Each requirement was checked by reading code and searching symbols
  (`rg`), not by trusting docs. "Done" means code and tests exist and the
  path from UI to core was traced at least at the call-site level; it does
  not mean the feature was clicked through in a window (no display here).
- Ran: `gofmt -l`, `go vet` (host and `GOOS=windows`), `go test -p 1 ./...`
  (all pass), `go test -race -p 1 ./...` (result below).
- Not run: VICE and real-tool opt-in tests, `tools/bench`, release builds,
  installers, anything on Windows or Linux.
- Limits: requirements with many sub-promises are one row each; a row is
  Partial when any sub-promise is missing. Help-text quality, SID accuracy
  (`f4-sid-vice`) and gfx file format fidelity were not verified beyond the
  existing tests. Some "Done" items rest on tests written by the same agents
  that wrote the code (e.g. `.spd`, Ultimate fake server).

Race run result: `go test -race -p 1 ./...` passes in every package except
`internal/search` [FR]: `TestLinear` fails deterministically under `-race`
(10.6 s against its fixed 10 s limit, `internal/search/search_test.go:218`;
0.7 s without `-race`, reproduced alone with `-count=1`). The code is linear;
the test needs the race scaling that other packages use (`race_on_test.go`).
