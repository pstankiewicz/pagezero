# Audit 44, area C (texts and docs after the 1.5.0 release)

Branch f62-audit-c from f28-int (4cbd3776, main, 1.5.0). Read-only except this file. No GUI run, no CLI probe.

## Scope

Locales, CHANGELOG `[1.5.0]` and the published release notes, README, manual, spec sync, HANDOVER, `docs/release.md` against `tools/release` and `tools/verify`, `docs/competition.md`, and `third_party/gioui.org`.

## Method

- Locale parity by script (tomllib): keys, placeholders, plural groups, whitespace, "caret".
- CHANGELOG: every bullet of `[1.5.0]` measured in characters (python); a sample of numbers checked against the code; Added versus Fixed checked with `git show v1.4.0:<path>`.
- Release notes: `gh release view v1.5.0 --json body` compared with the CHANGELOG section by `diff`.
- Anchors: every `](file#anchor)` link of README, manual, CHANGELOG and `docs/*.md` resolved with the GitHub slug rule. Every "section N.M" reference resolved against the headings.
- Specs: `spec-en.md` and `spec-pl.md` compared line by line (heading level, bullet, code spans, numbers).
- Gio: pristine `gioui.org@v0.10.3` from the module cache, the eight patches applied in the order of `PAGEZERO.md`, `diff -r` against `third_party/gioui.org`.
- `GOOS=windows go vet ./...` on the host, to test the statement in release.md.

## Key findings

Totals: BUG 0, PROBLEM 4, PROPOSAL 4.

- PROBLEM-1 `docs/competition.md` contradicts 1.5 and README.
- PROBLEM-2 HANDOVER is stale (state, code map, history).
- PROBLEM-3 README promises an AppImage; 1.5.0 has none.
- PROBLEM-4 HANDOVER names three of the eight Gio patches fewer than `PAGEZERO.md`.
- PROPOSALs: duplicated "Language." paragraph in manual 3.4, partial command list in the `keymap.toml` template, stale `go.mod` comment, stale "Last full run" line in release.md.

## Findings

### PROBLEM-1 competition.md is stale and contradicts README and the code

README (line 33 onwards) links `docs/competition.md` as the source of its comparison table. Three statements are false at 1.5.0:

- `docs/competition.md` 112-125, "Where others are ahead": "Retro Debugger's per-cycle VIC X-ray of a frame (reported); PageZero's raster timeline works on routines and raster lines, not on every cycle." PageZero 1.5 has Frame X-ray (CHANGELOG Added, manual 12.3).
- Line 121: "C64 Studio writes tapes (reported); PageZero reads T64 and TAP only." CHANGELOG 1.3 (line 755) says a disk target with output `.t64` or `.tap` builds a tape.
- Line 124: "PageZero runs the C64 and the VIC-20, and understands C128 and Plus/4 syntax only." Since 1.3 Plus/4, C128, X16 and MEGA65 are runnable (README line 8, the table row "VIC-20, Plus/4, C128, Commander X16 and MEGA65").

The file header (line 4) says the PageZero statements are checked against the manual. The last change was 2026-12-16 (README table commit). The "Where PageZero is ahead" list does not mention any 1.5 feature either (CLI, MCP, LSP, DAP, Flow, snippets, local history); not a falsehood. Fix: rewrite the three lines; add 1.5 items to the "ahead" list.

### PROBLEM-2 docs/HANDOVER.md is not current for 1.5.0

- Line 3: "State of PageZero as of 2026-12-19 (branch `f61-release`, from `f27-int`)": main is now 4cbd3776 on f28-int.
- Lines 22-26: "`main` is 1.3.0". Main is 1.5.0 (the release merge is HEAD). Line 28-30 "the owner merges `main`" is done.
- "`release-1.2` is the integration branch of everything after 1.1 (not released ...)" (about line 66) and "measure again on `release-1.2`" (Budgets section): history presented as present.
- Code map (Code map table) names none of the 1.5 packages. Not named anywhere in the file: `animcap`, `assetdiff`, `cli`, `dapserver`, `flow`, `fsutil`, `localhist`, `lspserver`, `macro`, `mcp`, `opencbm`, `packcmp`, `routines`, `scratchpad`, `sdcopy`, `snippet`, `teensyrom`, `varalloc`, `vicii`, `vicline` (plus older `conflict`, `coverage`, `crashlog`, `examples`, `foreignproj`, `gametest`, `guest`, `mega65`, `plural`, `prgimport`, `prgtrace`). Script: for each directory of `internal/`, `grep "internal/<dir>" docs/HANDOVER.md`.
- History table ends at 1.4; there is no 1.5 row (branches f27-*, f28-int).
- Budgets: the binary size and RAM numbers are for `release-1.2`; the release.md note says each universal slice is about 24 MiB, no 1.5 figure in HANDOVER.

Fix: update the header, drop "main is 1.3.0", add a 1.5 row and the new packages to the code map.

### PROBLEM-3 README offers an AppImage that the release does not contain

README Download table (Linux row): "`pagezero_X.Y.Z_<arch>.deb` (Debian, Ubuntu) or an AppImage" and "Install and first run": "`chmod +x` the AppImage and run it". `gh release view v1.5.0` lists 10 assets: linux tar.gz and deb for both architectures, macOS DMG, Windows zip and setup for both, SHA256SUMS. No AppImage. release.md says the AppImage is built "only when an `appimagetool` is supplied". The 1.5.0 release notes ("Installing > Linux") do not mention it, correctly. Fix: say "an AppImage when the release has one" or drop it.

### PROBLEM-4 HANDOVER lists fewer Gio patches than PAGEZERO.md

HANDOVER "Decisions that still matter" lists: macOS scale fix, key repeat, screen change, editor label, Wayland patch. `third_party/gioui.org/PAGEZERO.md` and the directory hold eight patches. Missing from HANDOVER: `pagezero-macos-fullscreen.patch`, `pagezero-router-stale-tags.patch`, `pagezero-router-focus-tag.patch`. The tree itself is right: see "Checked, no issue".

### PROPOSAL-1 Duplicate "Language." paragraph in manual 3.4

`docs/manual.md` 3.4 has two paragraphs that start `**Language.**`: the first ("The command line speaks the language of the app: the `language` key in the `[ui]` table ...") and a second, later one ("`build`, `test` and `run` word their summaries ... in the language of the settings"). They say the same and the second adds the help text. Merge into one. Size XS.

### PROPOSAL-2 The `keymap.toml` template lists a partial set of commands

`internal/ide/keymap.go` 1046-1073, "# Commands: ..." lists command ids. By script (constants `Command = "..."` in `commands.go` against the comment): 255 ids at HEAD, 140 not in the list (109 of 215 at v1.4.0). The 1.5 additions the list lacks include `view.scratchpad`, `file.reload`, `file.localHistory`, `build.comparePackers`, `debug.recordCapture`, `hardware.*`, `help.routines`, `gfx.shiftLeft`, `view.stickyScroll`. The comment is a hand-picked list, not wrong, but a user reads it as the list. The manual (macros paragraph, line 4538) says "There are no default keys for these commands ... Bind the commands in `keymap.toml`" and gives a macro id. Fix: say "for example" in the template or point to the palette.

### PROPOSAL-3 `go.mod` comment names one Gio patch

`go.mod` 26: "Gio with a fix for drag and drop on wlroots compositors, see third_party/gioui.org/PAGEZERO.md." The tree has eight patches (macOS, router, editor label). Fix: "Gio with PageZero's patches". Size XS.

### PROPOSAL-4 release.md "Last full run" is old

`docs/release.md`, "What is verified, per OS": "Last full run: macOS, Windows and Linux (arm64 and amd64) all built from the `f4-sid-core` branch". 1.5.0 was built from f27-int; the Linux row also says the SID hashes were "checked again on `f4-sid-engine2`". Fix: name 1.5.0 or drop the sentence.

## Checked, no issue

- Locales: 5343 keys on both sides, none on one side only. Placeholders equal except six `*_one` keys where Polish keeps `{{.N}}` (English writes the number; by design, as in audit 43). Plural groups have a base key plus `_many` (or `_one` and `_other`) by design of `pluralWith`. No "(s)" in English, no "caret" in en.toml, no "kareta/karetka" in pl.toml. Bookmarks are "zakładka w kodzie" everywhere, so an editor tab ("zakładka") is not confused with a bookmark. Command titles in en.toml match the menu items named in the CHANGELOG (Toggle Amend Last Commit, Compare Packers, Record Animation, Real Hardware, Inline Values at Stop, Reload from Disk, Frame X-ray, Flow, Variables Map, Toggle Scratchpad).
- CHANGELOG `[1.5.0]`: no bullet over 400 characters (longest 396). Numbers checked against the code: sticky scroll 3 (`sticky.go` 30), memory undo 64 steps and 4096 bytes (`dock_memedit.go` 90, `debugread.go` 11), backup scan 4096 (`fsutil/backup.go` 50), Record Animation 30 s (`animcap.go` 50), stash checks 5000 names or 256 KB (`gitrepo/extra.go` 239-242), Abort 500 files (`gitpanel.go` 951), 2 MB (`localhist.go` 63), binary share one fifth (`localhist.go` 76), SYS load wait 10 s (`sysstart.go` 39), exit codes 0/1/2 (`cli.go` 31-33), typo hint text (`cli_test.go` 767, `en.toml` 5443). Features new in 1.5 are not in `v1.4.0` locales (Open as hex, Keep mine, Reload from Disk, Toggle Amend, Inline Values, Copy All, plurals), so Added is right; Changed items name the 1.4 behaviour.
- Release notes: `gh release view v1.5.0` body is the CHANGELOG section plus the fixed "Installing" section, identical text (diff shows only the Installing block). Release is not a draft or pre-release.
- Anchors: every anchor link in README, manual, CHANGELOG and `docs/*.md` resolves; every "section N.M" in the manual exists. Numbering of the manual is continuous (12.0 to 12.3 and 11.1 to 11.3 present).
- Manual: every item 1 to 20 of `docs/roadmap-1-5.md` is documented (CLI 3.4, MCP 3.5, LSP 3.6, DAP 3.7, bookmarks 9.3, local history 9.4, macros 9.5, reload 9.6, scratchpad 10.2, record 11.2, Flow 12.2, X-ray 12.3, allocator 8.13, trackmo 8.14, packers 8.5, routines 7.8c, hardware 17.1). Bookmark keys match `keymap.go` 312-314 (Alt+Shift+H, ], [; Cmd+Alt+Shift on a Mac, comment explains why). Run Tests: manual "Ctrl+Shift+T, Cmd+U on a Mac" matches `testKey` (keymap.go 378-383).
- README: Status 1.5.0 with the date, Requirements has 640x480, comparison table caveat present; "Six assemblers, three C compilers" is true (ACME, 64tass, KickAssembler, ca65, DASM, zpasm; cc65, oscar64, llvm-mos). baseVersion is 1.5.0 (`tools/release/util.go` 21), manual says Version 1.5.0.
- Specs: `spec-en.md` and `spec-pl.md` both 459 lines, 17 headings, same line-by-line structure. Only differences are translated code-span names, decimal commas and the file-name link in line 1.
- `docs/release.md` against `tools/release/main.go`: every flag is documented (`-os`, `-version`, `-mac-identity`, `-win-cert`, `-win-timestamp`, `-mac-bench`, `-linux-tests`, `-changelog`, `-publish`, `-publish-only`, `-update-notes`, `-draft`, `-prerelease`, `-yes`). `PZ_RELEASE_ROSETTA` is read in `macos.go` 250. The Linux container test step (`xvfb-run -a go test ./...` in `linux/build.sh` 30, arm64 only, `-linux-tests=false`) matches. The verify description (gofmt, vet host, windows and linux, test, Gio tests `./app/ ./io/...`, race, bench; flags `-quick`, `-race`, `-race-pkgs`, `-bench`, `-bench-packages`, `-json`, `-log-dir`, `-vice`, `-real`, `-asm`, `-c`, `-all`) matches `tools/verify/main.go` 79-119. `GOOS=windows go vet ./...` on the host finished with no output (2 min), so the release.md sentence "works too" is true.
- `third_party/gioui.org`: pristine v0.10.3 plus the eight patches in the order of `PAGEZERO.md` applies with no reject, and `diff -r` (excluding the patch files and `PAGEZERO.md`) shows no difference. `go.mod` has the `replace` and v0.10.3.

## Not checked

- Polish wording of all 5343 strings: only terms were checked (bookmark, tab, cursor, plural groups), not every sentence. Whether Polish texts fit at 640 px (areas A and B).
- Every shortcut in manual section 19 against the keymap: only the 1.5 bindings, Run Tests and the Alt+F5/F6/F7 lines were compared.
- Each of the roughly 150 CHANGELOG bullets against the code: a sample of numbers and menu placements only. "Debug > Options > Inline Values at Stop" was matched to the title and the `menu_debug_options` key, not to the menu tree.
- The CLI output (`pagezero -h`, stdout versus stderr statements of manual 3.4) was not run, by instruction.
- The running app, `tools/verify` and `go test` were not run (only `GOOS=windows go vet`).
- `docs/spec-*.md` content against the code (only the sync of the two files).
- Whether the worktree of this agent was removed by the harness: the original worktree vanished mid-run, so the report was written in a new worktree on branch f62-audit-c.
