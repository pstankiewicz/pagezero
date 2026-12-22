# Audit 52, area B (texts and docs after audits 44-51)

Branch f87-audit-b from f28-int (ef101cbf). Read-only except this file. No GUI run. Diff base: `v1.5.0..HEAD`. No probe tests were needed (scripts over the files only).

## Totals

B52-B (bugs in texts): 0. B52-P (problems): 9 (S 4, M 3, L 2). B52-R (proposals): 5.

## Method

- CHANGELOG `[Unreleased]` (lines 11-152, 131 bullets): length per bullet, duplicates by prefix, each bullet with a number or rule matched to a constant in code (undo 64 MiB, graphics 32 MB, 64 filters, 1024 breakpoints, 512 KiB MCP results, MCP blocked extension list).
- Locales: tomllib flatten of en and pl (5537 keys each), placeholder sets (`{{.X}}`, printf), whitespace, key use in Go (static and prefix-built), `go test ./internal/i18n` (passes). The 213 pl lines added since 1.5.0 were read.
- Manual: `git diff v1.5.0 -- docs/manual.md` read; each CHANGELOG behaviour looked up by grep in the manual.
- Specs compared line by line (headings, bullets, code spans, numbers).
- Hard-coded English: diff scan of added `.go` lines for user sentences outside `tr.T`.

## Findings

### B52-P1 CHANGELOG repeats the portability bullets and other topics (S)

`CHANGELOG.md:128-131` and `:136-137` say the same four facts twice: lines 128 and 136 (safe writer, hard link, sync, no odd temp file), lines 130 and 131 against 137 (refuse unsaved tab, keep old text in local history, reload clean tabs, Undo in the toast). Same release notes, two wordings. Other repeats:
- Music panel: `:15` and `:27` (roles and labels for tabs and buttons are in both).
- Tests: `:23`, `:28`, `:58`, `:47`-ish are four separate "Tests:" bullets, two of them about flaky waits.
- Local history index: `:16` (unreadable for a moment, "Recovered") and `:138` (damaged index rebuilt, `index.json.bad`) are one topic over two sections.
- FIFO hangs: `:61`, `:68`, `:72`, `:84` are four bullets for one change (regular-file-only opens); `:72` and `:84` both name the LSP.
- Undo caps: `:60` (graphics, 32 MB) and `:70` (document, 64 MiB) are one topic.
Failure: the GitHub release body (the released section) is longer and repeats itself; a reader cannot tell it is one change. Fix: merge 128-131 into 136-137 (delete the four short ones), merge the two Music bullets, the FIFO bullets (keep one per user-visible surface at most) and the undo caps.

### B52-P2 CHANGELOG mixes internal items and Go identifiers into user notes (S)

User-facing release notes carry: `fsutil.ReadCapped` (`:61`), `fsutil.OpenRegular` (`:68`), `` `Adopt` `` race test (`:23`), "TestContrast" (`:17`), the `PCRow` token (`:96`), goroutine and lock bullets (`:96`, `:106`, `:113`-`:115`, `:118`), 4096-message buffer (`:116`), "each byte once" stopwatch scan, and five "Tests:" bullets. These are not user-visible. Also grouping: "Added" holds corrections ("A settings file that cannot be read now says so", the heat map Reset, "Explorer: a listing asked for while another runs is no longer dropped") and "Fixed" holds new features (Focus Debugger Dock and Focus Editor commands, Snapshots keyboard, Problems T filter, Disassembly M key). 4 bullets exceed 330 characters; none exceeds 400 (checked).
Fix: move internal bullets to one line "Internal: tests, locking and buffers" or drop them; move feature bullets to Added.

### B52-P3 Manual MCP `write_file` rules are out of date (M)

`docs/manual.md:521-527` lists "`.exe`, `.sh`, `.bat`, `.jar`, `.lua` and similar" and `.git`. Code (`internal/mcp/files.go:79-110`) also refuses scripts and shortcuts (`.py`, `.js`, `.lnk`, `.url`, `.hta`, `.desktop`, `.appimage` and 40 more), build files (`Makefile`, `package.json`, `.gitattributes`, `.envrc`), and every file under `.vscode`, `.idea`, `.github`, `.githooks`, `.husky`, `.devcontainer`, `.gitlab`, `.circleci`; `pagezero.toml` in any folder (any case) is checked like the root one. The manual says only the root one. Also absent: results over 512 KiB are cut (`tools.go:100`) and `set_breakpoint` stops at 1024 (`debug.go:316`; the only "1024" in the manual is the history length). An agent author reading the manual will hit refusals it does not explain. Fix: one sentence per rule, pointing to the refusal text ("Write them in PageZero").

### B52-P4 Manual does not say what SD copy and TeensyROM names do now (M)

`docs/manual.md:7402-7403`: "The name is made safe (letters, digits, `-` and `_`, at most 16 characters, no spaces)." CHANGELOG `:51` says Latin letters fold to ASCII (`zolw.prg`) and a cut or lossy name gets a short `~hash` so two programs never share a file; the replace question names the source file (`hw_replace_msg`). None of this is in the manual (the only "hash" hits are SHA-256). A user with two long names that collide sees an unexplained `~xxxx`. Fix: add the two sentences at 7402; check that the 16-character limit still holds with the hash (not probed).

### B52-P5 Manual does not mention the x16emu comma rule (M)

`docs/manual.md:2720-2724` (Run in x16emu) states `x16emu -prg <file>` and nothing about a comma in the path. CHANGELOG `:50` and key `status_x16_comma` describe a refusal or a path made relative to the project. Fix: one sentence in the Run bullet and one in section 8.10 limits.

### B52-P6 Manual lacks undo caps and keymap warnings (S)

- Editor undo is capped at 64 MiB with a one-time status line (`internal/editor/buffer/undo.go:39`, keys `status_undo_trimmed`); only the tile project cap (32 MB, `manual.md:6292`) is documented. Graphics editors of every kind now share the 32 MB cap (`gfx_undo_trimmed`); the manual still says "tile project". Section 9 (undo past a reload, `:4661`) should mention it.
- `keymap.toml`: unknown top-level key or table is a warning and the list stops at 50 entries with "and N more" (CHANGELOG `:66`); manual section 19 and `:4054` say nothing about the list cap. Graphics editors now follow keymap.toml for Undo, Redo, Save, Copy, Paste (CHANGELOG `:70`ish); the graphics sections still name fixed keys at `:6206`-`:6544` (not each re-read).
Fix: one sentence each.

### B52-P7 THIRD_PARTY_NOTICES omits the AppImage runtime (S)

Since this branch every Linux release ships an AppImage built with `appimagetool` and `type2-runtime` (pinned in `tools/release/appimage.go`; the runtime is embedded in each file). `THIRD_PARTY_NOTICES.md` has no entry for it (grep: no "appimage" or "squashfs" hit; sections end at "Go modules and embedded fonts"). Whether the release `licenses` folder covers it was not checked. Fix: add a section with the licence and source of the runtime (and the squashfs and fuse code it links), or say in `docs/release.md` where it is.

### B52-P8 Polish text defects in strings new since 1.5.0 (M)

- `import_n_basic_unknown`: "Nieznane PageZero makra (...)" is not grammatical; should be "Nieznane makra PageZero".
- `toolerr_no_raster`: "nie da się zapisać jej zapisów do VIC-II" repeats the root; en: "its VIC-II writes cannot be recorded" -> "nie da się rejestrować jej zapisów do VIC-II".
- `xt_problem_too_large`: "plik jest za duży, by być właściwym" is stilted; "to zbyt duży plik jak na to narzędzie".
- `import_n_cbm_start` writes `* =`, `import_n_start_addr` writes `*=` (same hint).
- Label: en says "Problem: ..." in all `xt_problem_*`; pl says "Błąd: ..." though the panel is "Problemy". Pick one word (the CHANGELOG says "Problem:").
- Terms: "debugera" 29x against "debuggera" 8x (and "debuggerem"), "punkt przerwania" 1x against "breakpoint" 19x (the latter is an accepted loanword). `guide_next_debug` and `dbgerr_other` use `debugger-`, `cmd_view_focusDock` uses `debuger-`. Mixed spelling in one dialog (`mega65_net_*` uses debugg-, the debug dock uses debug-). The i18n term tests (`polish_test.go`) do not check this.
Fix: edit the strings; add `debug[g]er` to the term test.

### B52-P9 CLI-only and git filter errors are English-only, undocumented as such (L)

`internal/gitenv/filters.go:30-31` ("the repository configures too many filter drivers", "...cannot be switched off") reach the Git panel unchanged; the manual (`:4084-4091`, filters) does not mention the 64 limit or the `=` rule that the CHANGELOG (`:39`) announces, and the message is English in the Polish UI. Same open item as audit 45 PROPOSAL-6 (scripts template: `internal/ui/scripts.go:514` `pz.status("Select some text first")`) and the foreign import warnings; this audit found no new literal in `internal/ui` outside i18n. Fix: key the two errors, or add them to the manual.

### B52-R1 Plural groups: no test for the deliberate differences (S)

Placeholder compare found 8 keys where en and pl differ and all are intentional (`*_one` forms where pl prints `{{.N}}`; `cov_total` and `xt_path_vars` differ only in the printf letter after `%`: `% o` against `% l`, i.e. literal "% of" and "% l"). Same open point as audit 45 PROPOSAL-1: the i18n tests do not list exceptions, so a one-sided plural group would pass. Fix: allow-list in `internal/i18n`.

### B52-R2 README Linux row wording (S)

`README.md:114` now names the two AppImages in full inside a row headed `<arch>` (amd64/arm64) while the AppImage names use x86_64/aarch64; the sentence reads "...or `a.AppImage` or `b.AppImage`" (double "or"). The audit 45 pipe problem is gone. Fix: "or an AppImage (`pagezero-X.Y.Z-linux-x86_64.AppImage`, `...-aarch64.AppImage`)".

### B52-R3 Manual has no word on FIFO and non-regular files (S)

Four CHANGELOG bullets, nothing in the manual (grep "FIFO", "named pipe": 0). A user can hit the refusal ("not a regular file") in the editor or Explorer. Fix: one line in section 9 file handling.

### B52-R4 Settings descriptions: slot length not proven (S)

Longest `settings_desc_*` is 116 characters (pl `warp`; en max 106). `settings_dialog.go:702+` draws it under the rows and as tooltip; whether the line wraps or cuts was not checked (no GUI). If it is one fixed line in a narrow dialog, pl texts above about 100 characters may be cut. Fix: confirm the label wraps, or shorten `warp`, `fast_guest` (113), `reuse`.

### B52-R5 Spec sync clean, one note (S)

`docs/spec-en.md` and `docs/spec-pl.md` (460 lines each, neither changed since 1.5.0) agree in headings, bullets, code spans and numbers; the only differences are the translated split of lines 203-204 (known from audit 45). The Tools window bullet (line 376) still describes the old window; the CHANGELOG adds `.app` bundles, `~` expansion and translated "Problem:" lines that the spec does not say (spec is design, so optional).

## Checked and fine

- en and pl: 5537 keys each, no missing, extra, empty or whitespace-mismatched value; no key used in Go missing from en; the unused-key list is only plural suffix forms and prefix-built keys.
- All numbers in CHANGELOG that were looked up match the code: 64 MiB document undo, 32 MB graphics undo (`gfx/tilemap.go:243`), 64 filters, 1024 breakpoints, 512 KiB results, MCP block lists.
- Manual changes since 1.5.0 agree with the CHANGELOG for: Replace and Rename on read-only files, `index.json.bad`, git Filters (and which commands keep filters), clangd restart, `.app` bundle in Locate, import link/device names/cleanup, Portability Fix refusal and Undo, Settings descriptions, debug dock keys, raw 63-byte sprites, AppImage names and the FUSE hint in README.
- README: version, budgets, AppImage name and FUSE note present; no table break.
- Specs in sync. No new dependency or vendored code since 1.5.0 (go.mod: Go version line only).

## Not checked

- Whether the settings description label wraps (no GUI).
- Whether the 16-character SD name limit holds with `~hash`.
- The full manual against all of the 1.5.0-to-now code; only what changed in CHANGELOG, plus the graphics sections only by grep (keymap at `:6206`-`:6544` not read).
- Polish plural forms of the new groups with real numbers; other new pl strings were read for grammar only.
- English text outside `internal/ui` in the CLI, MCP, LSP and DAP servers, and `internal/foreignproj` (known open item).
- `docs/release.md` licence handling of the AppImage runtime; `docs/HANDOVER.md` and `docs/competition.md` were not part of this scope.
