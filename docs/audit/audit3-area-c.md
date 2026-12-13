# Area C re-audit (after the audit): graphics, SID/music, disk/tape, Git, tools, Lua, palette, rename, machine selector

Worktree f14-int (HEAD 4ae0c48f). Method: read code + diff cd56a049..HEAD, i18n key diff en/pl, screenshots in audit3/shots-c/ (disk-1, git-changes, sid-3-hvsc looked at). Nothing run interactively. "unverified" = reading only.
Notation: "old N / proposed P / now X" = step count of audit 2 / count audit 2 proposed / count now.

## Key findings (read first)

- Of 38 audit-2 items (37 tasks + 17b): Done 5, Partly 6, Not done 25, Regressed 0, unchanged-and-fine 2 (tasks 5, 8). The three waves went mostly into the top-10 list of audit 2: New Graphics (1), Add tune to project (18), Git Commit All/keys/diverged (27, 28), calculator (33), Disk New/Run (22, 23), graphics keys (2). Everything lower in the list is untouched.
- BUG: Tools > New Graphics with no project open writes into the process working directory (see B1).
- BUG (UX trap): Git Commit with only unsaved editor changes says "Nothing is staged" and never reaches the new "Save and Commit" question (B2).
- NEW inconsistency: Settings lost its program rows ("Settings has no program row left", CHANGELOG), but about 25 messages still say "Set tools.X in the settings" (en.toml:242, 532, 557-564, 1096, 1110, 1572, 2608...). `music_reloc_not_set` (en.toml:1572) is the one in the SID/music flow; the text points to a place that has nothing to set. The Polish side has the same text.
- Graphics: biggest open hole is now the import to project path (task 3/4/7/13): Save As strip is still empty (gfx.go:376), Insert `!binary` toast exists only after a tile-bins export (gfx_export.go:105-110) and after nothing else (PNG, pointers, .koa/.spd Save, tiles-with-.ctm dialog do not call `gfxExported`).
- Disk toolbar now has 13 same-weight buttons in one row (Run, Run disk, Import, New, Export, Rename, Type, Lock, Move up, Move down, Separator, Delete, Disk name, ID, Undo, Redo, Save = 17 with the greyed ones; screenshot disk-1). Grouping was proposed, not done; adding Run made it worse.
- Git: `Delete...` branch button is still enabled for the current branch (gitpanel_view.go:710 only checks Remote). Stash (3 prompts), History split, conflict help: unchanged.
- No default keys for SID play/pause/stop, music, graphics export, calculator (keymap.go has only git commit/stageAll/push new). Nothing added for the SID area.
- Machine selector has no palette/menu command: machine, RAM expansion and PAL/NTSC are reachable only by mouse on the toolbar (machine_sel.go:25-60). Labels `none`, `PAL`, `NTSC` are hard-coded (machine_sel.go:70-74, 88-89) - fine for PAL/NTSC, `none` is English-only in the Polish UI.
- New Graphics, SID "Add to project", Insert !binary have no project gate: `cmdState` (menu.go:131-310) greys them only for non-C64; the palette lists them as runnable and they fail with a status line.
- Task 36 (hex editor typed path) was wrong in audit 2: it already used the OS chooser (binview.go:99-100, unchanged since). Task 16 (Open Graphics File) is the typed one (gfx.go:238).
- i18n of the new work is clean: no key missing in pl.toml, no English copy except loanwords (`Charset`, `Charset MC`).
- F2 for Rename Symbol does not clash: scoped by focus (explorer.go:456, diskview.go:442, binview.go:489 handle F2 only with their own focus); JetBrains preset uses Shift+F6 (keymap.go:366) because F2 is Next Problem there (keymap.go:315).

## Status per old finding / task

### A. Graphics

1. New blank sprite/charset/bitmap/screen: DONE. `Tools > New Graphics...` (menu.go:435, gfx_new.go:43-60). Old 6-10 / proposed 3 / now 3 (menu 2 clicks counted as 1 in old notation: menu or palette, kind button, optionally name). Kinds: Sprites(8), Sprite, Charset, Charset MC, Bitmap, Bitmap MC, Text screen (gfx_new.go:27-35). Missing from the strip: tiles and FLI (still their own commands), ECM screen, "Charset project". Name prefill is the generic `assets/new` (nothing selects the stem), Enter makes the 8-sprite set. Name collision gets `-2` (good).
2. Draw sprite, see it in VICE: PARTLY. Keys done (keys.go:38-135: B L R O F S M, H V X, 1-8 slots, G, + - 0, [ ]; tooltips show them, bars.go:321). Live still off by default and not remembered (editor.go:411-447 only sets on the button). Messages for "no address"/"no session" do exist (en.toml:258-259). No status chip. Old ~7 / proposed 3 / now ~6.
3. Import PNG as sprite: NOT DONE. Old 7-10 / proposed 5 / now 7-10. Settings still start from defaults (gfx_import.go:97, a new importDlg each time), Save As strip empty (gfx.go:376), no sheet cutting, no Insert !binary offer after Save.
4. Import PNG as bitmap and show it: PARTLY. The PRG export toast has `Run in VICE` (gfx_export.go:43-46, gfx_new.go:118-126). The strip is still empty for an unsaved import (gfx_export.go:19-22 baseWith returns ""), so the user types `build/pic.prg`. Old 9-11 / proposed 7 / now ~9. The action is hidden for non-C64 and implicit projects (correct).
5. Drag PNG: unchanged, was fine.
6. Charset edit/use: DONE for the main point. The "What is this data?" answer is remembered per file in the project state (gfx.go:259-285, shell.go:535, commands.go:147; capped at 500). Open question now 1 time. Not done: rename of `Charset project`, `$D018` helper. Old 3+1 / proposed 1 / now 1 after the first answer. Note: a wrong answer sticks; Tools > Open Graphics File asks again (gfx.go:238) but explorer/drop paths never do. Choosing "hex" (gfxHexChoice) remembers hex as well, so a file opens as bytes for ever until re-asked.
7. Tile map export: NOT DONE (gfx_tiles_export.go and the unsaved .ctm branch unchanged). Old ~12 / proposed 8 / now ~12.
8. Import as tiles: NOT DONE (nothing asked; was OK, 4).
9. PETSCII/text screen: NOT DONE (no assembly include export; New Graphics gives a blank screen so the start is better).
10. New FLI/NUFLI: NOT DONE (panel clipping not rechecked; unverified).
11. Convert FLI: NOT DONE (no next-conflict key).
12. Export PNG: NOT DONE. Prefill is the bare file name (gfx_export.go:19-22), no folder. Old 4 / now 4. `gfxExported` is not called, so no Insert action.
13. Sprite pointers: NOT DONE (one free-text field, no insert).
14. Animation table: NOT DONE.
15. Multiplexer: NOT DONE.
16. Open Graphics File by path: NOT DONE. Still a typed strip (gfx.go:238); the hex editor uses the OS chooser (binview.go:99), so the two tools behave differently.

### B. SID / music

17. Listen to .sid: NOT DONE. No default key for sid.playPause/stop (keymap.go has none). 2-3 steps as before.
17b. HVSC browser: NOT DONE for the proposals (no mini player on every tab, no settings path/`Open settings`). The `Add to project` button was added next to `Choose folder` (sid_hvsc.go diff; screenshot sid-3-hvsc.png). The footer hint line (screenshot) does not mention it.
18. Use an HVSC tune in my program: DONE. `Add to project` in the Player card (sid_player.go, rows 6 to 7) and in the HVSC tab, plus palette/menu `SID > Add to Project` (sid_panel.go:142, menu.go:385). One step copies into `music/`, reuses an identical copy (sid_add.go:81-103), lists it, and inserts include plus player at the caret (`musicInsertParts(true,true)`, music.go:422-464). Old 9-13 / proposed 4 / now 3-4 (select, Add to project, Build). Missing: key `A` in the HVSC list, `Copy path`, a toast or visible result (only the Music panel note and status). Needs an open source file with a path; otherwise only a status line (`sid_add_no_doc`). Both inserts go to the same caret in one undo step (fine).
19. Relocate: NOT DONE. No `Open settings`; message now points to a Settings place that no longer exists (see New problems 1).
20. SID keyboard to SFX: NOT DONE.
21. Tracker round trip: NOT DONE (`Locate tracker...` absent; the Tools window row for trackers exists since before).

### C. Disk, tape

22. Program + second file on a .d64: PARTLY. `File > New Disk Image...` (disk_new.go:17-57; gated on a project, menu.go:136) makes empty D64/D71/D81 and opens the Disk tab. Three strips (path with format buttons, name, ID). Old 6-10 / proposed 4 / now 5 (menu 2 clicks, format Enter, name Enter, ID Enter). No T64. Still not done: no disk target in templates, no "built by target X" banner, no `Add to build target`.
23. Add/replace files in an image: PARTLY. `Run` (selected PRG, autostart with that file number) and `Run disk` exist as toolbar buttons and in the context menu (diskview.go diff, diskcmd.go diff, disk_run.go). Not done: Import chooser start dir, grouped toolbar (it grew by two buttons). Old 5-6 / proposed with Run / now Run = 2 (select, Run).
24. Separator legend: NOT DONE.
25. Tape edit: NOT DONE. `disk_ro_tape` banner already existed (diskview.go:96); non-applicable buttons are still shown.
26. REL file: NOT DONE (3 strips + 1 modal, 9-11).

### D. Git

27. Commit: PARTLY. Done: `Commit All` when nothing is staged (gitpanel.go:652-657, gitpanel_view.go:651-653), question + `Save and Commit` default (gitpanel.go:684-696), keys for commit/stage all/push (keymap.go:150-152, gitMods keymap.go:243-250: Alt+Shift+C/A/P, Cmd+Alt+C/A/P on a Mac, same in JetBrains preset keymap.go:318-320). Not done: Push offer after commit, header "ahead 2" stays until refresh. Old 5-6 / proposed 3 / now 3 (Cmd+9, type, Ctrl+Enter) when tracked files changed; untracked-only still needs `Stage all` of the Untracked group. See B2.
28. Push/pull diverged: DONE. Panel banner `Merge | Rebase` (gitpanel_view.go diverged block, `showDiverged`), toast with Merge/Rebase/Open Git panel (gitpanel.go diff), push-behind also offers them (never forced), conflicts stop reported with a pointer to Continue/Abort. Old stuck (6+) / proposed 2 / now 2. No `Sync`. Banner shows only after a refused pull/push, not when the header already says "ahead 2, behind 1" (screenshot git-changes.png).
29. Branch: NOT DONE. `Delete...` active for current branch (gitpanel_view.go:710).
30. Stash: NOT DONE (gitpanel_view.go:845).
31. History: NOT DONE.
32. Conflicts: NOT DONE (only a better message).

### E. Tools and scripts

33. Calculator: PARTLY (mostly done). Prefill from selection or number at the caret (tooldlg.go calcPrefill), Enter copies instead of inserting (toolEnter), buttons Copy hex/dec/bin and `Insert` plain (tooldlg.go diff). Still modal, no key, no hover chip. Old 4-5 / proposed 2 / now 2-3 (menu, read).
34. Table generator: NOT DONE (fields still reset).
35. Text to PETSCII: NOT DONE.
36. Hex editor open: DONE already before (OS chooser, binview.go:99-100); audit 2 was wrong.
37. Lua script: NOT DONE (no New Script command anywhere in internal/; no change in scripts.go).

## New problems (introduced or exposed by the changes)

1. Stale "in the settings" messages (i18n, content): about 25 messages say `Set tools.X in the settings` (en.toml:242 `vice.c64` for the picture import ROM, 532, 557, 559, 560, 562, 564, 1096, 1110, 1388, 1572, 2608, 3580...). Settings now only links to the Tools window. `tools.sidreloc` lives in the Tools window (extools/table.go:289) but the SID message says Settings. Same in Polish. Fix: say "Tools window" and give an action (toast `Open Tools`). Effort S (text) / M (action).
2. Palette/menu gating of new commands is incomplete: `gfx.new`, `gfx.insertBinary`, `sid.addToProject` have no project check (menu.go:131-310, only `c64OnlyCommand`). They are enabled in menus and palette and fail with a status line; `file.newDisk` is gated correctly (menu.go:136). Same for `Insert !binary` when no export happened (shows `gfx_bin_none`).
3. Insert action coverage is partial: `gfxExported` is set only in `askExportBins` (gfx_export.go:105). PNG, C, pointers, PRG, Save As of .spd/.koa and the tiles dialog give no `Insert !binary`. For tile bins only `files[0]` is offered.
4. Insert !binary and Add-to-project act on "the shown file" `s.cur`/`s.ed` (gfx_new.go:169, 195; sid_add.go:43-45) while the user is in a graphics or SID tab. Which code editor gets the text is the last one the user used; the result is only a status line. Unverified whether the text lands in a hidden tab; the user does not see it. Suggest: switch to that file after insert or show a toast `Show`.
5. Machine selector is mouse-only: no command, key, or palette entry for machine, expansion or PAL/NTSC (machine_sel.go). After a switch graphics/SID commands become greyed with reason `tylko projekty C64` but nothing offers going back. `none` expansion label English-only (machine_sel.go:70-74). Machine/expansion changes call `saveAll()` (machine_sel.go:101) without asking; unsaved edits are written silently (arguably fine, but surprising). Disabled while busy without a reason text (disabled: busy).
6. Disk toolbar growth: 17 buttons in one row with `Run` and `Run disk` before `Import` (screenshot disk-1). Narrow windows: wrapping/overflow unverified.
7. Palette: `Settings` commands have no category (`settings` head is missing in cmdcat.go:19-48, 6 commands); `vice`, `tools`, `theme` fine. Typing `$` (address mode) vs a file named with `$`/`@`/`:` as first char cannot be searched (palmodes.go:42-56); minor. Prefix hint line exists (`palette_prefix_hint`, en.toml:503) and is in Polish.
8. Rename Symbol: open buffers are changed unsaved (one undo step each) but files that are closed are rewritten on disk at once (rename.go:206-236, `RewriteFile`), no undo for those and no dirty marker; the status only says counts. Mixed result after Ctrl+Z. Languages other than assembly/C get `rename_err_lang` (BASIC and the other dialects: not supported, no hint which). Requires a finished symbol index ("indexing" status) - on a big project F2 right after start does nothing but a status line.
9. Graphics keys: with the Vim option `H` and `L` are skipped (keys.go:62-64), so Flip H and Line have no key in Vim mode (tooltips presumably still show them: unverified). Tile editor loses `[`/`]` for the plain keys (map keys keep them). Keys work only with editor focus; after clicking a number field the key is typed, correct.
10. Remembered "hex" answer for a raw .bin (gfx.go:257-285): a file once answered "hex" opens as bytes from the explorer for ever; the only way back is Tools > Open Graphics File (typed path). No visible hint (the hex tab does not say "Change in Tools > Open Graphics File").
11. Git save question: `Save and Commit` saves dirty files then commits with the `all` flag computed before the save (gitpanel.go:664-697); a file that was dirty and unstaged is saved but not staged when something else was staged (expected, staged-only) - fine; see B2 for the missing case.
12. Discoverability: the Git keys, Add to project, New Graphics appear in menus (keys shown from keymap) but the HVSC footer hint, the Git panel buttons and tooltips do not mention the keys (unverified for tooltips).

## BUGs

- B1 (confirmed by reading): New Graphics without a project. `askNewGfx` (gfx_new.go:43) only checks `gfxRefused` (machine); `newGfx` resolves `assets/new.spd` through `resolveUserPath` (gfx_new.go:68, gfx.go:211-225) which with no project joins the folder of the open file or `"."` = process cwd, then `MkdirAll` + write (gfx_new.go:84-90). Repro: start the app with no folder (start screen), Tools > New Graphics..., Enter. A file `assets/new.spd` appears in the cwd (the app's launch dir or `/`) and a tab opens. `New Disk Image` has the check (disk_new.go:19-22); New Graphics does not. Fix: gate on a project (like `file.newDisk`), effort S.
- B2 (confirmed by reading, UX): Git commit with only unsaved edits. gitpanel.go:664-682: when nothing is staged and `Unstaged` is empty (the edits are in unsaved buffers, git sees no change) the commit stops at line 675 with "Nothing is staged" before `gitUnsavedDocs` at line 684 is looked at. The new "save first" question never appears in the case it was meant for. Repro: open a tracked file in a clean repo, type a char, open Git panel, type a message, Commit. Fix: run the unsaved-docs check first, then recompute `all`. Effort S.
- B3 (confirmed, small): Git `Delete...` for the current branch is enabled (gitpanel_view.go:710), refusal comes later (was in audit 2, still there).
- Unverified: Insert !binary target editor (New problem 4); Disk toolbar wrapping at narrow widths.

## Still-open long paths: next shortening

1. Import to project (tasks 3, 4): Apply opens the Save strip prefilled `assets/<picture>.spd|.koa|.art`, then the toast offers `Insert !binary at caret` (the action and `gfxExported` exist). 7-10 down to 5. Effort S.
2. Make every export set `lastExport` and offer the toast action (PNG excluded): PRG with Run exists; add pointers, C source, `.ctm` dialog, Save. Effort S.
3. Prefill export/Save strips with `<folder>/<name>.<ext>` (tasks 4, 12, 13): `assets/`, `build/`. Effort S.
4. Disk toolbar grouping (File / Order / Disk / Run) with icons, hide tape-inapplicable buttons (23, 25). Effort S.
5. SID: default keys for play/pause/stop; `A` key in the HVSC list; mini player in the panel header; `Open Tools` action on `music_reloc_not_set` (17, 17b, 19). Effort S.
6. Git: grey out `Delete...` for current/remote, default stash message and one-click `Stash` (29, 30); `Push` toast action after commit when ahead > 0 (27). Effort S.
7. Tools window message action: all "Set tools.X in the settings" texts become `Open Tools` toast actions (New problem 1). Effort S-M.
8. Remember Live editing for the session (auto-on when a session runs and the label is known) plus status chip (2). Effort S.
9. Machine selector commands in the palette (`Machine: C64`, `Expansion: +16k`, `Video: NTSC`), same decision function as the menu (New problem 5). Effort S.
10. Tile export on unsaved `.ctm` asks Save As first; default Include = project dialect (7). Effort S+S.
11. Scripts: `Tools > Scripts > New Script...` with the manual's template (37). Effort S.
12. REL file as one form (26), Git History split (31), conflict lens (32): effort M/M/L.
13. Open Graphics File through the OS chooser with `Browse...` in the strip (16). Effort S.

## Counts summary
Done 5 (1, 6, 18, 28, 36), Partly 6 (2, 4, 22, 23, 27, 33), Not done 25, Regressed 0, unchanged-OK 2 (5, 8). Bugs 3 confirmed (B1, B2, B3) + 2 unverified.
