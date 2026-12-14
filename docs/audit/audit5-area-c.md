# Audit 5, area C (graphics, SID/music, disk/tape, Git, tools, Lua, machine selector, palette)

Worktree audit5, detached at main 5e75941a. Read-only. Method: code reading with file:line; tests run:
`go test ./internal/ui/... ./internal/project ./internal/gitrepo ./internal/tools ./internal/ide ./internal/i18n` (all green, ui 68 s);
a keymap duplicate scan through `go test -overlay` (nothing written to the repo, scripts in scratchpad/audit5/ov);
an overlay test that lists commands without a palette category (0 of 301); the real-VICE multiplexer test
(`PAGEZERO_VICE_TESTS=1 go test ./internal/ide -run TestRealMultiplexerRuns`: PASS in 7 s, no process left);
screenshots from existing tests (disk-1, gfx-ifli, git-changes, git-history, music-tunes looked at) in scratchpad/audit5/shots-c/.
Nothing run interactively. "unverified" = reading only.

## Key findings (read first)

- Audit 4 area C totals: 3 BUGs + 1 minor + 8 "not done/partly" + 9 "new problems". Now: BUG-1 Fixed (with a new naming bug, below), BUG-2 Fixed, BUG-3 Fixed. Not-done list: 5 Fixed (items 1, 3, 4, 5, 7), 1 Not fixed (item 2, Import start dir: upstream gioui explorer has no option), 2 left on purpose (6, 8). New problems: 4 of 9 fixed (3, 4, 5, plus the F8 clash), rest unchanged or harmless.
- New BUG-1 (data layout, confirmed by reading): "Use <name>" in the replace question breaks the name for tile/charset exports. `exportTiles` (gfx_tiles_export.go:86-95) and the bins strip (gfx_export.go:156-160) guard `<base>_chars.bin` and, on "Use hero_chars-2.bin", do `TrimSuffix(chosen, "_chars.bin")`, which does nothing because the numbered name ends `_chars-2.bin`. Result for tiles: `out = "build/hero_chars-2.bin"` is saved in `pagezero.toml` and the files are `hero_chars-2.bin_chars.bin`, `..._map.bin`. For bins: `hero_chars-2_chars.bin`. Effort S.
- New BUG-2 (partial guard, confirmed by reading): the tile/bins "set" question checks only `<base>_chars.bin`. If `_map.bin`, `_attribs.bin`, `_tiles.bin` or the `.inc` exist and `_chars.bin` does not, they are replaced silently (WriteFileAtomic in gfxed/tiles.go:358, tilegen.Write). Effort S (check every name of the set, ask once).
- Every writer of a user-visible file is now behind `confirmReplace`/`withOutPath`, exclusive create (`writeExcl`, `writeNew` with " (2)"), or a free numbered name, except the set files above. Open-tab staleness after Replace is still not handled (New problem N1).
- `pagezero.toml` guard is complete for all 7 writers (AddDiskFile, SetTiles, AddMusic, SetMusicFile, SetSIDChips, SetMachine, SetDriveCode); tests exist. But two policies live side by side: machine selector and Drive Code refuse when the tab is open at all ("close the tab first", machine_sel.go:102, drivecode.go:63), the other five refuse only when it is dirty and reload it when clean (tomlguard.go). Pick one (N2, S).
- Disk toolbar wraps (diskview.go:127-148, test TestDiskBarWrapsInsteadOfDropping); no button can be lost. FLI groups framed with headings and a filled state (shot gfx-ifli). Diverged banner shows from "ahead 2, behind 1" (shot git-changes). `.inc` toast per dialect works (DASM, KickAss, Tass, CA65, ACME).
- Keys: no duplicate (key, modifiers) in VS Code or JetBrains, Windows/Linux or Mac (94/111 and 89/109 bindings). Alt+Shift+6..0 (Cmd+Alt on Mac) are Machine menu, Prev/Next conflict, Prev/Next reference; no collision with Alt+Shift+1..5 (debug dock). F8 is scoped to the FLI editor only while it has focus and cells are marked (shell.go withoutGfxKeys, test f8_scope_test); the cost is that JetBrains Step Over is dead there then (fine).
- Show in VICE writes `build/<stem>-view.prg` (gfx_new.go:204). One file per picture, overwritten each time, never deleted, no Clean command exists. Bounded, does not pile up per use. OK.
- Real-VICE multiplexer test passes (ACME only; the other dialects are only assembled in tests). Progress item "never run in a real tool" is closed for ACME.
- i18n: en/pl key sets identical; no raw English labels in area C code. Gaps: 34 `error_save` uses pass the OS error text in English; `errors.New("empty path")`, `"no free file name"` (disktab.go) and `music_add_failed`/`tiles_failed` show Go error text. Mixed ellipsis: 41 command titles use the real "…", 19 use "..." (en.toml). PL "Zastąp" (replace question) vs "Zamień" (Find).
- Keyboard gaps for a C64 dev: disk tab has no key for Run, Run disk, Import, Export, Redo (only Ctrl+Shift+Z); Enter on a PRG does nothing (a disk viewer where Enter runs the file would save the toolbar trip). Git history/branches have panel keys but no global key for Fetch/Pull. Calculator is still a modal.
- Totals this audit: 2 BUGs (both in the new Replace flow), 6 new problems, 1 audit-4 item not fixed (Import start dir), 8 proposals.

## BUGs

- BUG-1 "Use name-2" gives broken base names for tile/charset exports. Where: gfx_tiles_export.go:86-95 (`exportTiles`), gfx_export.go:156-160 (`askExportBins`). `freeName(first)` turns `hero_chars.bin` into `hero_chars-2.bin`; the code then strips `_chars.bin` (no match) and passes `…/hero_chars-2.bin` as the base. `tilegen.Write` appends suffixes to it, giving `hero_chars-2.bin_chars.bin`, and `SetTiles` stores `out = "build/hero_chars-2.bin"` in `pagezero.toml`, so every later rebuild keeps the odd name. `ExportTileBins` strips one extension, so the bins strip gives `hero_chars-2_chars.bin` (works, wrong name). Fix: for a set, compute the free base (`base-2`, `base-3`, ...) such that no file of the whole set exists, instead of `freeName(first)`. Effort S. Add a test next to TestExportsNeverReplaceSilently that takes "Use ..." on the tiles and bins strips.
- BUG-2 The set guard looks at one file. Where: same two places. A project with `build/hero_map.bin` hand-made and no `hero_chars.bin` gets the map replaced with no question. Fix: ask if any of `_chars/_attribs/_tiles/_map` + `.inc` exists; list the first existing one in the message. Effort S.

## Not fixed or partly fixed

- Audit 4 item 2, Disk Import start dir: Not fixed (diskcmd.go:396 and explorer_disk.go:449,471 call `s.dlg.chooseFiles` with no start folder; progress.md says gioui x/explorer has no option). Workaround exists (drag a file onto the explorer image node). Proposal P6 below.
- Audit 4 minor (absolute typed path outside the project): unchanged, `resolveUserPath` gfx.go:248 returns any absolute path. Within the rules (user's own text); the strip prompt still does not say "inside the project". Partly (nothing done).
- Audit 4 new problem 6 (stash Drop reuses `git_btn_delete_branch`): Not fixed, now three buttons (branch gitpanel_view.go:737, tag :917, stash :949) share the key. Cosmetic.
- Audit 4 new problem 7 (`CmdToolMux` enabled in a non-C64 project, refuses with `mux_asm_only`): unchanged (menu.go:222). Low.
- Audit 4 item 5 (mux and animation run in a real tool): Partly. Multiplexer on ACME runs in real VICE (internal/ide/real_mux_test.go); the sprite animation table and the multiplexer in the other four dialects are assembled in tests only.
- Item 6 (`Create from...`) and item 8 (Calculator as panel): left on purpose, unchanged.

## New problems

- N1 Replace over a file that is open in a tab. `confirmReplace` (outfile.go:38) knows nothing about open tabs. Export `.asm`/`.inc` onto an open source, or Save As a gfx asset onto another open asset, writes the file and leaves the tab with the old text; there is no external-change detection, so the next edit and Ctrl+S overwrites the export with the old text (unverified in the UI, confirmed by reading: no mtime check in ui). Fix: in `confirmReplace`, if `docByPath(abs)` is open: refuse with a status when modified, reload it after the write when clean (reuse the `tomlEdited` code, generalised to any doc). Effort M.
- N2 Two policies for `pagezero.toml` open in a tab. Machine selector and Drive Code say "close the tab first" even when it is clean (`tb_machine_open`), the other five reload a clean tab (`tomlEdited`). A user who has pagezero.toml open and clicks a machine gets a refusal while Add to build target just works. Fix: use `tomlEditBlocked()` and `tomlEdited()` in `setMachine` and `toggleDriveCode`, delete `tb_machine_open`. Effort S.
- N3 Unfinished i18n of file errors. 34 `error_save` calls and `music_add_failed`, `gfx_tiles_failed`, `music_chips_write_failed` print the system error ("open /x: permission denied") inside a Polish sentence. Audit 4 translated this for project edits (`fileEditErr`, machine_sel.go:123) but not for exports and saves. Also raw `errors.New("empty path")` (gfx.go:246), `"no free file name"` (disktab.go). Fix: use `fileEditErr` (rename `osErrText`) in these calls. Effort M (mechanical).
- N4 `BinaryLine` has no DASM case (music/include.go:119-133) while `includeLine` (gfx_export.go:318) has; Insert `!binary` for a DASM project says nothing useful. DASM has `incbin "file"`. Fix: add `case DASM: "\tincbin " + quote(rel)`. Effort S. (unverified what the toast says today: the function returns "")
- N5 Naming of generated names differs by feature: Replace flow uses `name-2` (freeName), disk export uses `name (2)` (writeNew disktab.go:541), new graphics numbers its own way (gfx_new.go:73). Fix: one helper and one style (`name-2`). Effort S.
- N6 Ellipsis and wording inconsistent in command titles: 19 titles end in "..." and 41 in "…" (en.toml cmd_*, e.g. `Add Tune to Project...` vs `Import Picture…`); Git menu mixes verbs and nouns (`Branches`, `Tags`, `Stash` (opens the list) next to `Stash Changes...`, and the panel button `Stash` is a one-click stash); PL replace is `Zastąp` in the file-exists question but `Zamień` in Find. Fix: normalise to "…", name list commands `Show Branches` etc. or `Branches Tab`. Effort S.
- N7 Windows: Alt+Shift is the default "switch input language" chord when two keyboard layouts are installed (a PL + EN user). The Git, SID, calculator, conflict, reference, machine and Open Folder keys all use Alt+Shift+letter/digit on Windows/Linux (keymap.go gitMods). Whether the layout switch fires before the key is unverified (not testable here on macOS). If it does, the Windows keys feel broken. Fix if confirmed: Ctrl+Alt is AltGr (forbidden), so offer the keys in `keymap.toml` docs and show a hint in the manual; no code. Effort S.
- N8 Disk Run needs a project: `diskRunnable` (disk_run.go:88) refuses an image opened outside a project ("disk_run_no_project"); a C64 dev who double-clicks a .d64 cannot run it. Fix: allow VICE start without a project when a VICE is installed (same path as Open Graphics File with no project, gfx_new.go gfxRunAction). Effort M. Unverified how `runProgram` copes without a Project (it returns at `p == nil`, gfx_new.go:233), so this is more than a gate change.

## Proposals (ranked, with step savings)

1. Fix BUG-1/2 (set-aware "Replace"): S; saves a repair of `pagezero.toml` and renamed files after every Use name on tiles (about 4 manual steps, and a silent loss today).
2. Generalise `tomlEdited` into `docReloaded(path)` and call it from `confirmReplace` and after every exporter (N1, N2): M; removes the stale-tab trap for all exports and makes machine/drive-code one step (close tab step saved).
3. Disk tab keys: Enter on a PRG runs it (as the Run button does), `R` Run disk, `I` Import, `E` Export, Ctrl+Y redo; show them in the button tooltips. S; saves 1 pointer trip per action, makes the tab usable without a mouse (now Run = Tab-less mouse only).
4. One error translator for file writes (N3): M; PL users stop reading English OS text.
5. Disk toolbar: a disabled button says why in a tooltip ("select a PRG", "image is read-only") instead of just greying (diskview.go:74-100 has no reason text). S.
6. Disk Import: if the chooser cannot take a start dir, put the project's `assets/` files in a pick list first ("From project" / "Browse...") — S/M; saves 3-6 steps vs. navigating from the last OS location.
7. Git panel: Push after Commit is a toast; add a `Commit and Push` button or Mod+Shift+Enter in the message box (gitpanel_view.go:353 has Mod+Enter). S; commit+push 3 steps becomes 2.
8. Menu naming pass (N6): one ellipsis, `Show X` for panel commands, PL Zastąp/Zamień. S.

## Status list (audit 4 area C, re-checked)

### Audit 4 BUGs
- BUG-1 overwrite without asking: Fixed. outfile.go:24-56 (Replace, Use name-2, Cancel default); used by Save As gfx.go:434, PNG gfx.go:458, PRG/C/Asm gfx_export.go:24,53,111, bins :156, tiles gfx_tiles_export.go:86; pointers use a numbered name silently with a status naming it (tool_sprites.go:150-190, insert first, write second); `insertMux` uses `writeExcl` (tool_sprites.go:272). Test TestExportsNeverReplaceSilently, TestSaveAsOwnFileDoesNotAsk, TestPointersToolWritesNothingWhenInsertFails. New BUG-1/BUG-2 above for the set files.
- BUG-2 disk toolbar drops buttons: Fixed. `diskBarPlaces` wraps to rows (diskview.go:127-148), bar height = rows*barH (:222-228); Run group first; test TestDiskBarWrapsInsteadOfDropping. The tall bar still shows at 1280 px with no spare (shot disk-1). The narrow shot was not made (the screenshot test has one width); the unit test covers it.
- BUG-3 pagezero.toml edited while open: Fixed. tomlguard.go; guard before and after: disk_target.go:42,53; gfx_tiles_export.go:72,103,111; music.go:308,332,770,778; music_chips.go:104,112. Machine and Drive Code keep their stricter check (N2). CRLF is kept (the buffer remembers its EOL; reload converts CRLF to LF in the buffer only). Test TestTomlEditWithOpenTab.
- Minor absolute typed path: unchanged.

### Audit 4 "not done or partly done"
1. FLI toggle groups: Fixed (bars.go: framed groups, headings `gfx_fli_grp_preview/show`, filled state; shot gfx-ifli; test fli_group_test). Refusal overlay: not done (not needed).
2. Disk Import start dir: Not fixed (upstream limit).
3. Diverged banner from "ahead and behind": Fixed (gitpanel_view.go:79-86 `showDiverged`; shot git-changes).
4. Keys for conflict, reference, machine: Fixed (keymap.go Alt+Shift+7,8,9,0,6, Cmd+Alt on Mac, both presets; keymap_moved_test). FLI conflict stepping keeps F8. Undo hint: not in scope.
5. Mux/animation in a real tool: Partly (ACME mux passes in real VICE; animation table not run).
6. Create from...: left on purpose.
7. `.inc` Insert include toast: Fixed (gfx_export.go:316-358, test TestAsmExportOffersIncludeLine, TestIncludeLine). Gap: `BinaryLine` has no DASM (N4).
8. Calculator modal: unchanged, optional.

### Audit 4 "new problems"
1. BUG-1..3: see above.
2. Open-document refresh race: Partly (toml only; N1 for the rest).
3. gfxShowActions writes build/<stem>.prg: Fixed (`-view.prg`, gfx_new.go:204; not cleaned but bounded).
4. F8 clash: Fixed for the FLI editor (shell.go withoutGfxKeys, f8_scope_test); unverified by hand in a window.
5. Mux/pointer write-then-fail: Fixed for pointers (insert first, then write).
6. Stash Drop key name: Not fixed (cosmetic).
7. `CmdToolMux` gate: unchanged (low).
8. External output validation: nothing found in audit 4; no new git/tool output readers in the fix round.
9. Project-root escape: unchanged (relative names cannot escape; absolute typed paths allowed). The fix round added no new path writer outside `Project.Resolve` / `resolveOutPath` (the include toast takes `p.Rel`, `SafeRel`).

### Audit 4 fix round, specific checks
- Replace/Use name-2/Cancel: default button is Cancel (test), Escape cancels, Lstat (does not follow a symlink), 99 numbers. Bugs: BUG-1/2.
- Every writer: gfx Save As, PNG, PRG, C, ASM/.inc, bins, tiles, pointers, mux, music add (exclusive create, music.go:365), SFX export (refuses a file that is not its own, music_sfx.go:396-408), disk export (writeNew), new graphics/disk/script (numbered or exclusive), hex-to-source export (OS save dialog, binview.go:254). Vim `:w` needs `!`. None unguarded except the set files and open-tab refresh (N1).
- Wrapping disk toolbar: OK. FLI groups: OK. Diverged banner: OK. `.inc` toast per dialect: OK. Alt+Shift+6..0 and CmdMachineMenu: OK (menu.go:162, 446; palette category "Machine"). F8 scoping: OK. Show in VICE file: no pile-up. Real-VICE multiplexer test: passes; it only checks the counter moves and `$07F8 == 192`; a wrap exactly back to the first value in 2 s would be a false failure (rare).

### Original audit 2 tasks and audit 3 items
Unchanged from audit 4 (all Done except the items listed above); no regression found by the green test run.
