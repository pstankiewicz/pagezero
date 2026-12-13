# Audit 4, area C (graphics, SID/music, disk/tape, Git, tools, Lua, machine selector, palette)

Worktree f15-int, HEAD 8d9a26c9. Read-only. Method: code reading with file:line, `go test ./internal/ui/... ./internal/project ./internal/gitrepo ./internal/tools ./internal/ide ./internal/i18n` (all green), a keymap duplicate scan run through `go test -overlay` (nothing written to the repo), screenshots from the existing tests into audit4/shots-c/ (disk-1, git-changes, git-history, sid-1, sid-3, gfx-import looked at). Nothing run interactively. "unverified" = reading only.

## Key findings (read first)

- Totals, audit-2 items (37 tasks + 17b = 38): Done 33, Partly 5, Not done 0, Regressed 0. (Audit 3 said Done 5, Partly 6, Not done 25.) Partly: 10 (FLI toggle groups and refusal overlay), 23 (Import chooser start dir), 28 (Merge/Rebase banner only after a refused pull), 29 (only the Delete grey-out was in scope), 14/15 (generators exist, multiplexer never run in a real tool).
- Audit-3 area C: B1, B2, B3 all fixed. New problems N1..N12: 9 fixed, 3 partly (N5 machine selector is now in menu and palette, but still no key; N9 Vim keys fixed; N12 key hints in Git panel tooltips unverified). All proposals P1..P13 done.
- All wave 4-9 track C items are in the code and tested. Tests green: ui 72 s, gitrepo, project, tools, ide, i18n.
- BUG-1 (data loss, confirmed by reading): every Save As and export strip is now prefilled with `assets/<stem>.<ext>` or `build/<stem>.<ext>`, and none of them asks before overwriting an existing file (gfx.go:424-447, gfx_export.go:22/53/113/153, gfxed/files.go:392 `WriteFileAtomic`). Import `hero.png` as sprite, press Enter, and a hand-made `assets/hero.spd` is gone.
- BUG-2 (confirmed by reading): the disk toolbar drops buttons that do not fit and shows nothing (diskview.go:185-187, `break`). Groups are now ordered so that `Run` and `Run disk` are last, so they are the first to disappear in a narrow pane or a split editor group.
- BUG-3 (data loss, confirmed by reading): minimal edits of `pagezero.toml` from `Add to build target`, tile export (`project.SetTiles`), `Add to project` / music add (`project.AddMusic`, `SetMusicFile`) do not check whether `pagezero.toml` is open in a tab. Only the machine selector (machine_sel.go:102) and drive code (drivecode.go:63) do. There is no external-change detection for open documents, so a later Ctrl+S in that tab overwrites the added entry (or the user's unsaved edits are mixed with a stale view).
- The three edit paths in BUG-3 are well made otherwise: they parse before and after, cap the size, write through a temp file (project/music.go:226-271, diskedit.go:45-65).
- Keymap: no duplicate (key, modifiers) pair in the VS Code or JetBrains preset, Windows/Linux or Mac (overlay scan). New keys: Git commit/stage all/push Alt+Shift+C/A/P (Cmd+Alt on Mac), SID play/pause M and stop S, calculator Y, same modifiers (keymap.go:158-166, 389-395). Conflict, reference, FLI and machine commands have no key (known).
- Possible clash, unverified: F8 / Shift+F8 are Next/Previous Problem (VS Code preset, keymap.go:107) and Step Over/Out (JetBrains, :371-373) and also the FLI conflict keys (gfxed/layout.go:85,175). Same pattern as F4, scoped by editor focus, but not tested here which handler wins.
- i18n is clean: en/pl key sets identical, no English value left in pl for area C keys except loanwords (`Pop`, `T64`, `WIP`). No raw English labels in area C UI code. Two stale "in the settings" texts remain outside area C scope (`port_tool` en.toml:2133, prj_* messages): they are about settings.toml, acceptable.
- Step counts now: New Graphics 3 (was 6-10); PNG as sprite 4 (Import, Apply, Enter on prefilled Save, toast Insert; was 7-10); PNG as bitmap and look 6 (was 9-11); Add HVSC tune to program 3 (was 9-13); disk Run 2; commit 3, with Commit All and Push toast; diverged pull 2; one-click stash 1 (was 3 prompts); calculator 2.
- Screenshots: disk toolbar grouped with separators, fits at 1280 px with 0 px to spare (shot disk-1); Git History split view works (git-history); SID header has the mini player on every tab and `Add to project`, `Copy path`, and the footer hint (sid-1, sid-3). The Git header "ahead 2, behind 1" still shows no Merge/Rebase banner until a pull is refused.

## BUGs

- BUG-1 Overwrite without asking on every prefilled strip. Where: `askSaveGfxAsWith` gfx.go:424-447; `askExportPNG` gfx.go:451-470; `askExportPRG/C/Asm/Bins` gfx_export.go:22,53,113,153; pointers `insertSpritePointers` tool_sprites.go:160-176. `newGfx` (gfx_new.go:73-90) numbers a taken name; these do not. Only `insertMux` refuses an existing file (tool_sprites.go:254-258, with a stat then write race). Also a gfx tab already open on that path is not refreshed. Fix: in the shared strips, if the target exists and is not the tab's own file, ask `Replace?` (modal, Cancel default) or add `-2`; use `writeExcl` (scripts.go) in `insertMux`. Effort S.
- BUG-2 Disk toolbar silently loses buttons when narrow. diskview.go:185-187 `if x+bw > size.X { break }`. Fix: wrap to a second row, or move the rest into a `More` menu, or drop the padding. Effort S.
- BUG-3 `pagezero.toml` edited on disk while open in a tab. Fix: one helper `s.tomlTabOpen()` (the `tb_machine_open` check from machine_sel.go:102) before `addToDiskTarget` (disk_target.go:29), `exportTiles` (gfx_tiles_export.go:63), `musicAddPath` (music.go:319), `SetMusicFile` callers; or close/reload the tab after the edit when it is clean. Effort S.
- Minor, not marked BUG: `insertMux` (tool_sprites.go:254) and the tile/pointer writers accept absolute paths typed by the user (resolveUserPath gfx.go:248 returns an absolute path unchecked). Relative paths cannot leave the root (`Project.Resolve`). It is the user's own typed text, so within the rules, but the strip prompt could say "inside the project".

## Not done or partly done

1. Task 10, FLI: segmented toggle groups (Frame A/B/Blend/Flicker, Editor view, Bug columns) still look alike on/off, no refusal overlay; wrap and F8 were done. Fix: group border and filled state for the active toggle in gfxed/bars.go. Effort S.
2. Task 23, Disk Import: the OS chooser opens at its last place, not at the project folder (diskcmd.go:396). Fix: pass the project root as start dir to `chooseFiles`. Effort S.
3. Task 28, diverged branches: Merge/Rebase banner only after a refused pull/push (`gp.diverged`, gitpanel.go:469), not when the header already says `ahead 2, behind 1`. Fix: set `showDiverged` from `st.Ahead>0 && st.Behind>0`. Effort S.
4. Conflict, Next/Previous Reference, FLI conflict, machine commands, Undo hint: no default keys (menu/palette only). Fix: pick keys in both presets with the overlay scan above. Effort S.
5. Multiplexer, sprite animation tables: assembled in tests, never run in a real tool (progress.md wave 7/9). Fix: one manual run in VICE per dialect. Effort M.
6. Task 29 beyond the grey-out: no `Create from...`. Left out on purpose in audit 2.
7. Task 9 PETSCII: the `.inc` export gives no Insert `!include` action (gfx_export.go:113-124 uses `notifyWrittenWith(abs,true,nil)`). Fix: toast action that inserts an include line (music.BinaryLine has the dialect logic). Effort S.
8. Calculator is still a modal dialog (task 33 said "panel" as a wish). Effort M. Optional.

## New problems the waves introduced

1. BUG-1, BUG-2, BUG-3 above.
2. The Settings file edit race: no open-document refresh anywhere (internal/ui has no mtime check except tutorial/inlay/trust). Not new, but wave 8 added one more writer (`Add to build target`).
3. `gfxShowActions` writes `build/<stem>.prg` without a check (gfx_new.go:211-218): stem `main` can replace the project's own `build/main.prg`. Low. Fix: `build/<stem>-view.prg`. Effort S.
4. F8 clash risk (see key findings). Verify by hand: focus the FLI editor in the VS Code and JetBrains presets, press F8, see which handler runs.
5. Mux, animation and pointer tools allow the output file to be written and then fail the insert at the caret (`insertSpritePointers` writes the file first, then `insertAtCaret` may refuse). Half-done result with a status line only. Effort S: insert first, write second, or one status for both.
6. Stash drop button reuses the key `git_btn_delete_branch` ("Delete..."), correct text, wrong key name; harmless but the Polish `Pop` is untranslated (loanword, fine).
7. Palette/menu/toolbar consistency checked: all Git, SID, gfx, tool and machine commands have a title (cmdtitles.go), a gate (menu.go:131-340) and a menu entry (menu.go:384-478). `CmdToolMux` is enabled in a non-C64 project (menu.go:215); it refuses only with `mux_asm_only`. Low.
8. Unvalidated external output: checked and fine. `Show` is run read-only, size-capped, printable-filtered (gitrepo/log.go:90-101); detail lines capped at 400 bytes and 'MaxDetailFiles' (detail.go:34-60); `gitOpenText` shows paths only as titles; stash messages validated (extra.go:152-165); refs validated (validate.go:56). Nothing found.
9. Project-root escape in new writes: `resolveOutPath` and `newGfx` use `Project.Resolve` for relative names (cannot escape); `copyTune` and SID add never overwrite (music.go:337-). Only absolute typed paths go outside (minor, above).

## Full status list

Counts per step: "old" is audit 2, "now" the code today.

### A. Graphics (audit 2 tasks 1-16)
1. New blank graphics: Done. Tools > New Graphics gated on a project (menu.go:157, gfx_new.go:43-60 and 66-69); old 6-10, now 3.
2. Draw sprite and see it in VICE: Done. Keys gfxed/keys.go:38-150 (Vim alternatives Y and N, keys.go:34-60, tooltips follow `flipHKey`/`lineKey`); Live remembered for the session (gfx.go:85-87,161,185) and chip `gfx_live_active_at` (gfxed/layout.go:468-478); old ~7, now ~4.
3. PNG as sprite: Done. Settings remembered, sprite sheet targets, Save prefilled, Insert offer (gfx_import.go:560-585); old 7-10, now 4. See BUG-1.
4. PNG as bitmap and show: Done. `Show in VICE` (gfx_new.go:194-214); old 9-11, now 6.
5. Drag PNG: Done (unchanged, was fine).
6. Charset edit and use: Done. Answer remembered per file, `Change type` on the hex tab (binview.go:359, en.toml:3350), `Charset with colours` (en.toml:3572), D018 helper (gfx.go:477).
7. Tile map export: Done. Unsaved `.ctm` asks Save As first (gfx_export.go:148-152), Include follows the project (gfx_tiles_export.go:98), `gfxWritten` after export (:86).
8. Import as tiles: Done (Tiles and Tiles MC targets, gfx_import_tiles.go).
9. PETSCII/text screen: Done except the include toast (item 7 above). Export asm gfx_export.go:100-124.
10. New FLI/NUFLI: Partly (item 1 above).
11. Convert FLI: Done (F8/Shift+F8 plus buttons, gfxed/bars.go:558-559).
12. Export PNG: Done. Prefilled `build/<stem>.png` (gfx.go:456); PNG gets its own toast by design.
13. Sprite pointers: Done (tool_sprites.go:150-176, Insert/Copy).
14. Animation table: Done (CmdToolAnimTable, tool_sprites.go:179-215), not run in a real tool.
15. Multiplexer: Done (tool_sprites.go:217-271, X high bit in the template), not run in a real tool.
16. Open Graphics File: Done. `Browse...` button (gfx.go:262-268).

### B. SID / music (17-21)
17. Listen to .sid: Done. Alt+Shift+M play/pause, Alt+Shift+S stop (Cmd+Alt on Mac), keymap.go:163-164, 393-394; tests keymap_moved_test.go:48.
17b. HVSC browser: Done. Keys A (Add) and C (Copy path) (sid_hvsc.go:304-316), footer hint (shot sid-3), mini player in every tab header (sid_panel.go:647-652).
18. HVSC tune in my program: Done (sid_add.go, 3 steps). Gated on project, not Implicit (menu.go:159).
19. Relocate: Done. `Open Tools` action; message text in en.toml:1622 names the Tools window.
20. SID keyboard to SFX: Done (sid_kbd.go:47-86, 177).
21. Tracker round trip: Done. `Locate tracker...` toast action and panel link (music.go:578-619, en.toml:1591, 4188), focus-triggered reload and export (music.go:681-716).

### C. Disk, tape (22-26)
22. Program and second file on a .d64: Done. New Disk Image with D64/D71/D81/T64 (disk_new.go:17-100), Raster IRQ template with a `disk` target, banner `disk_built_by` (diskview.go:162-168), `Add to build target` (disk_target.go:29-74). Old 6-10, now 5.
23. Add/replace files in an image: Partly (item 2). Toolbar grouped File, Order, Disk, Run, with separators (diskview.go:49-103,176-181). BUG-2.
24. Separator legend: Done (diskview.go:151, en.toml:2005).
25. Tape edit: Done. Buttons that only disks can use are hidden for a tape (diskview.go:60-103).
26. REL file: Done. One form with Tab and Enter, errors in the dialog, record editor opens (disk_rel_form.go:1-110); old 9-11, now 3-4.

### D. Git (27-32)
27. Commit: Done. Save question first, then Commit All (gitpanel.go:657-737), Push toast after commit (gitpanel.go:769-775), keys. Old 5-6, now 3.
28. Push/pull diverged: Partly (item 3).
29. Branch: Done for scope. `Delete...` greyed for current and remote (gitpanel_view.go:733,748; gitpanel.go:933).
30. Stash: Done. One-click `Stash` (WIP) and `Stash...` (gitpanel2.go:97-118, gitpanel_view.go:941-945).
31. History: Done. Split view commits / files / diff, horizontal scroll, `Open file diff` (gitpanel_hist.go, screenshot git-history).
32. Conflicts: Done. Chips on `<<<<<<<`, next/prev/accept commands, status-bar count (conflict.go, menu.go:311-316, 462); CRLF safe (conflict.go:45); no keys.

### E. Tools, scripts (33-37)
33. Calculator: Done. Key Alt+Shift+Y (Cmd+Alt+Y), Insert in the chosen base (CHANGELOG, keymap.go:166).
34. Table generator: Done (`rememberToolFields`, tooldlg.go:258-293).
35. Text to PETSCII: Done (selection prefill, case-based set).
36. Hex editor open: Done (was already).
37. Lua script: Done. `Tools > Scripts > New Script...` (`CmdScriptsNew`, scripts.go:520-560); free name, exclusive create.

### Audit 3 area C
- B1 New Graphics without a project: Fixed (gfx_new.go:43-69, menu.go:157).
- B2 Git save question after "nothing staged": Fixed (gitpanel.go:666-702, `recheck`).
- B3 Delete for current branch: Fixed (gitpanel_view.go:748).
- N1 stale "in the settings" texts: Fixed (en.toml uses "Tools window (Tools > Tools and Emulators)", about 25 messages; trackers name `[trackers.<id>]`).
- N2 gating of new commands: Fixed (menu.go:157-159).
- N3 Insert coverage partial: Fixed (`gfxWritten` in PRG, C, bins, tiles, pointers, Save As; PNG and `.inc` excluded by design).
- N4 Insert target not shown: Fixed (`s.show(s.cur)`, gfx_new.go:240-244).
- N5 machine selector mouse-only: Partly. Menu Build > Machine and palette commands, same decision function (machine_cmds.go:62-200), reason when busy, written with a minimal toml edit (machine_sel.go:93-121). No keys.
- N6 disk toolbar growth: Fixed by grouping; BUG-2 remains.
- N7 palette Settings category: Fixed (cmdcat.go:22).
- N8 rename symbol on closed files: Fixed (one-step undo, CHANGELOG wave 9; area A/B own it).
- N9 Vim keys: Fixed (keys.go:34-60).
- N10 remembered "hex": Fixed (`Change type` button).
- N11 save question computed before the save: Fixed with `recheck` (gitpanel.go:712-735).
- N12 key discoverability: Partly. Menus show keys; HVSC footer shows A and C; Git panel button tooltips not checked.
- Proposals P1-P13: all done (see tasks above).
