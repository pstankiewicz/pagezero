# Audit 4, area A (onboarding, projects, settings, tools, explorer/tabs, editing, find/rename, help, encyclopedia, themes/language, palette, hints)

Worktree: the repository root, HEAD 8d9a26c9. Read-only. Paths are relative to the repo root.
Counts: C clicks, K keys, T typing, D dialogs. Screenshots (own window, synthetic): `.../scratchpad/audit4/shots-a/pagezero-dark-en-*.png` (made with TestUXRestShots, TestUXBarShots, TestUXAudit). Tests run: `go test ./internal/i18n ./internal/ide` (ok), `go test ./internal/ui -run 'Settings|Start|Tutorial|Explorer|Palette|Rename|Replace|Hint|Menu|Tools|Xtool|Find'` (ok, 31 s). A temporary chord-collision test (go test -overlay, nothing written to the repo) over both presets on both OS kinds found 0 collisions.

## Key findings (read first)

- Audit-2 tasks 1-33: Done 27, Partly 6, Not done 0, Regressed 0 (audit 3 said 5 / 11 / 16 / 1). The Regressed item (language, C3) is fixed: Language is back at the top level of View (`internal/ui/menu.go:414`), C2.
- Audit-3 area A: both BUGs fixed. Settings works from the keyboard (Enter/Space act, Left/Right step: `settings_dialog.go:530-556`, tests `settings_keys_test.go`); dead text field and Save button are gone, label column fits the longest label (`:562-568`).
- Track A of waves 4-9: every item checked; all Done except two Partly (click-only-selects in Settings, the "in the settings" texts). None is missing. Folding by structure was taken from the changelog and tests, not read line by line.
- Still partly: tutorials have no "recommended first / duration" cue (task 4), default New Project template is still the BASIC game (task 1), Delete in the explorer still asks a modal (task 15), tabs have no recent-files switcher (16), fold tooltip / "Fold All Comments" missing (24), "open to the side" from Go to File missing (25).
- Remaining "set it in the settings" texts that should point to the Tools window (wave 4 item 5, about 9 strings): `trust_message`, `trust_kick_message`, `trust_trse_message` (en.toml:826, 835, 3771), `port_tool` (2133), `music_tracker_not_set`, `music_exporter_not_set` (1632-1633), `bld_pack_unknown`, `bld_pack_bad_program` (1160-1161), `prj_prog8c` (1098). Also `prog8_bad_java`, `mospeed_bad_*` (602-609) name the config key only.
- BUG (memory/state): the record of the last Replace in Files / Rename (`s.bulk`, up to 16 MB of closed-file text plus pointers to open documents) is only cleared by its own undo (`internal/ui/bulkundo.go:123`; no other `s.bulk = nil`). It survives Close Folder and Open Folder (`shell.go:740-765`), keeps buffers alive, and `Undo Last Replace or Rename in Files` stays enabled for a project that is no longer open.
- English-only error text in the Polish UI: explorer create / rename / duplicate / move show the raw `ide` errors ("the name is empty", "the target is not a folder", "already exists in the target folder", ...) inside `explorer_error` (`explorer_edit.go:124,144,162`, `explorer_move.go:48`, `internal/ide/files.go:104-205`). `TestNoNewRawErrorTextsInTheUI` does not see this because the text goes through a `{{.Err}}` template, not `.Error()`.
- Duplicate menu entry: File menu has both `Open Recent...` (a command, `menu.go:384`) and `Open Recent` (a submenu, `:385`).
- Settings: no key on Windows/Linux (`CmdSettingsOpen` has no binding; Mac Cmd+, only in the native menu, `nativemenu.go:340`); 31 rows with a 12 row window and no scroll cue (shot `1280-settings.png` ends at "C64 pixel font" with a blank band); a click on the already selected row changes the value, which the plan did not want ("a click only selects", `:616-623`) and the first row (Language) starts selected.
- Keys: no collisions in any preset/OS. Design contradiction: in the VS Code preset Ctrl+Shift+O (Open Folder) is VS Code's "Go to Symbol in File", which the keymap header comment (`keymap.go:60-66`) says was moved away for exactly that reason. Mac JetBrains Cmd+Alt+W (Open Folder) is AppKit's "Close All".
- Not remembered between sessions: Tools window filter/selection, encyclopedia open state and entry (kept only while running), Settings scroll. Remembered: find options and history, Examples filters, palette recents, New Project template/folder, F1 panel open.
- i18n is clean: en.toml and pl.toml have 4080 keys each, no key missing, no new Polish value identical to English except format strings; no literal English strings found in the area A UI files.

## BUGs

1. `s.bulk` never cleared on project change or close (see above). Fix: set `s.bulk = nil` and `dropToastKey("bulk")` where the tabs/project are reset (`openFolderThen`, Close Folder, `resetTabs`), and make `bulkUndoAvailable` also require `s.bulk.root == current root`. Effort S.
2. Raw English errors from `ide.Rename/CreateFile/CreateFolder/Duplicate/Move` in the Polish UI (see above). Fix: give the `ide` file errors sentinel values (ErrNameEmpty, ErrNameSlash, ErrNameLong, ErrOutside, ErrNotFolder, ErrIntoItself; ErrExists exists) and map them with `s.tr.T(...)` in one helper used by explorer_edit.go and explorer_move.go; add the strings to both locales. Effort S.
3. Menu: `Open Recent...` and `Open Recent` both in File (`menu.go:384-385`). Fix: drop the command from the menu (keep it in the palette), or turn the submenu's last row into "More..." that runs the command. Effort S.

(Minor, same class as BUG 3 but not confirmed visually: `Open .prg as Project...` and `Import` submenu entries have no keys, expected.)

## Not done or partly done

1. Task 4, tutorials: no "recommended" first item or duration in the list; hint duplication fixed, folder fixed, panel width unchanged. Fix: mark "Your first project" with a "Start here" badge and minutes in `tutorial.go` list rows. S.
2. Task 1, default template is `basic-game` (`internal/templates/templates.go:68`), the manual recommends the asm demo. Fix: keep BASIC but add a "recommended" tag to the first-timer template, or default the start screen's New Project to the asm template. S.
3. Task 15, Delete: still a confirm modal then Trash (`explorer.go:513-531`). Fix: trash at once with an "Undo" toast (needs a restore from trash; fall back to confirm where no trash). M.
4. Task 16, tabs: no recent-file switcher (Ctrl+Tab goes by order), no tab tooltip with the full path verified. Fix: Ctrl+Tab MRU popup, or palette empty query already lists recent files (`recent.go:20`), so document that. S-M.
5. Task 24: no fold tooltip with line count, no "Fold All Comments". S.
6. Task 25: no "open to the side" from Go to File (Mod+Enter), no stronger active-group border. S.
7. Settings: no key on Windows/Linux (suggest Ctrl+, as VS Code), no search box, no scroll cue. Fix: bind `CmdSettingsOpen` (check against both presets with the collision test), draw a thin scroll bar / "n more" line in the dialog. S.
8. Settings click semantics: click on the selected row acts (`settings_dialog.go:616-623`), plan said click only selects. Fix: make a click select and act when the click lands on the value part only, or accept and document. S.
9. Wave 4 item 5 leftovers (list above, about 9 strings). Fix: reword to "Tools window (Tools > Tools and Emulators)" and add the `Open Tools` toast action where a toast is used. S.
10. Rename Symbol works only for asm and C; a BASIC project (the default first template) gets "Use Replace in Files" (`rename_err_lang`). Fix: BASIC variable/line-label rename via the BASIC tokenizer. L; or leave and say so in the manual.
11. Encyclopedia: open state and last entry not in session.json. S.
12. Examples dropdown keys on a Mac are Ctrl+M, Ctrl+L, Ctrl+T (`exwin.go:38-49`), against the Cmd rule; Cmd+M is Minimise so this is a reasoned exception; document it in the window. S.
13. Reference/conflict commands have no keys (Go > Next/Previous Reference, Git conflict commands): by design (F4 and Mac keys taken). Leave.

## New problems

- Open Folder on a recent that no longer exists only prints a status (`shell.go:746-748`); the dead entry stays in the recent list and on the start screen. Fix: remove the entry when the folder is gone. S.
- The start screen swallows typed characters silently (`startscreen.go:96-101`); nothing tells the user to press a button. Fix: a one-line hint "Press Enter to start, or Cmd/Ctrl+N for a new file". S.
- Explorer in-place edit shows its errors only in the status bar; the edit box stays open (fine) but the error is far from the field. S.
- Tutorial "Start over" runs `os.RemoveAll` on `~/PageZero Projects/Tutorials/<id>` (`tutorial.go:122-131`) after a modal; safe by construction (only that path), but the folder can also be a place where the user keeps own edits; the modal text says so (`tut_again`). Acceptable, note only.
- View menu is still 30+ rows and scrolls (arrow at the bottom of `1280-menu.png`); audit 2 raised this. Fix: move Fold/Minimap/Word wrap/Gutter/Inlay toggles into the Appearance or an Editor submenu (Settings has them now). S.
- `openEncyclopedia` comment still says "window" while it is a panel (`encwin.go:116`); Settings row "Tools and emulators" vs window title "Tools and Emulators". Naming only. S.
- New Project dialog in the shot shows an empty "Create in" and "Will be made in: name" (harness has no home folder; in the app the default is `~/PageZero Projects`, `newproject.go:94-102`). Unverified outside the harness.

## Wave 4-9 track A, item by item

Wave 4
- Settings: field and Save removed, Enter/Space/Left/Right, label column: Done (`settings_dialog.go:173-220,530-568`). Click only selects: Partly (see above).
- Start screen: CLI tip gone (no `status_no_file`; shot `noproject.png` shows "No project"): Done. Hint toast hidden while start screen or tutorial: Done (`progress.go:171`). Typing no longer turns it into Untitled: Done. Explorer shows Open Folder + New Project: Done (shot).
- Keys Mod+Shift+N / Mod+Shift+O: Done (`keymap.go:114-115`; JetBrains Alt+Shift, Mac Cmd+Alt, `:293-303,400-401`); start screen shows the keys (shot). Language at top level of View: Done.
- Tutorials in `~/PageZero Projects/Tutorials/<id>` with Start over: Done (`tutorial.go:99-145`).
- "in the settings" messages to the Tools window, VICE status no longer key-first: Partly (`en.toml:33` fixed; ~9 strings left).
Wave 5
- Recents in palette ("Open Recent...") and trust toast on open: Done (`recent.go`, `en.toml:320-322`). Open File on start screen: Done. Close Folder reason: Done (`cmdreason.go`). Tab menu (Close to the Right, Close Saved, Copy Path, Reveal): Done (`tabs.go:991-1034`). Find options and history Up/Down: Done (`find.go:440-470`, `session.go:252-277`). Caret count: Done (`statusbar.go:261`). Close Editor Group key: Done (`keymap.go:138`, Alt+Shift+X / Cmd+Alt+X). Word wrap row: Done. Vim notice: Done (`vim.go:125`). Hint buttons and Next step: Done (`guide.go:245-275`). New Project Tab focus, expansion drop-down, full path, built-in badge: Done (`newproject.go:195-250,601,633`). Palette prefix not hijacking: Done (`palette.go:172`). Palette reasons and sorting: Done (`palmodes.go:140-148`).
Wave 6
- .prg to project in one dialog: Done (`prgproject.go:84-121`). File > Import, suggested destination, report toast: Done (`menu.go:389-392`, `import_foreign.go:20-80`). Examples dropdowns, remembered, temp notice: Done (`exwin.go:143-148,594`). Narrow window: Done (menubar420 shot shows the ... button; explorer collapses under 600 dp, `explorer.go:866-876`).
Wave 7
- Settings categories, editor, emulator rows, Open settings.toml: Done (`settings_dialog.go:88-100`). Tools window filter, required group, path box, resume after any tool install, Install VICE on the bar: Done (`xtools_required.go`, `xtools.go:264-270,921-932`; shot `1280-tools.png`).
Wave 8
- Explorer header icons, in-place create/rename, Duplicate: Done (`explorer_edit.go`, shot). References panel: Done (`refspanel.go`). F1 panel follows caret, toggles, remembered, Cmd+/ on Mac: Done (`keymap.go:87,359`, `session.go:219`). Encyclopedia as a panel: Done (`encwin.go:647`, shot).
Wave 9
- Replace in Files per match, per file, bulk undo: Done (`findfiles.go:396-600`, `bulkundo.go`). Rename Symbol local/scoped labels, undo for closed files, Mac key without Fn: Done (`keymap.go:86,358`). Folding by assembler structure: Done (changelog; not read in detail). Theme preview: Done (View > Appearance only). Explorer drag move, Next/Previous Reference: Done (`explorer_move.go`, `menu.go:423`).

## Full status, audit-2 tasks (count now vs audit 2)

1. First launch to Hello World: Partly. Start screen C1 (or Enter) + T + Enter + Run C1; or K1 (Ctrl+Shift+N) + T + K1 + C1; D1, no native dialog. Was C2+T+K1+C1 and a 5-click hunt. Left: template default (`templates.go:68`).
2. VICE missing: Done. Bar button "Install VICE" C1 + confirm C1, Run resumes itself (`xtools.go:264`, `vicebar.go`): C2 D1. Was C5-6 D2.
3. Examples to Run: Done. Start screen C1 + Run C1-2, filters are dropdowns with keys, temp-copy note (`exwin.go:594`). Was C3.
4. First tutorial: Partly. Start screen C1 + C1, no dialog (was C3 + native dialog). No recommended/duration cue.
5. Non-default template/location: Done. C2 (or K1) + C1 + T + K1, remembered, Tab moves, full path line, D1. Was C8-9 D2.
6. Open existing folder: Done. K1 (Ctrl+Shift+O) + native dialog; recents C1 on start screen or palette "Open Recent..."; trust toast at open. Was C2 + native dialog.
7. Folder without pagezero.toml: Done (`noproject.go`). Run C1 + Enter K1.
8. Single file: Done. Start screen Open File C1 or Ctrl+O K1 + native dialog.
9. .prg as project: Done. C2 + 2 native + 1 options dialog (D4; was D5, ~11 actions).
10. C64 Studio import: Done (File > Import, suggested destination, report toast).
11. Close folder: Done (reason when greyed; start screen recents C1).
12. Simple setting: Done with gaps (Settings C2 via File, Enter/arrows work; no Win/Linux key, no search). Was C3 + Close.
13. VICE path by hand: Done (path box in Tools window, validated).
14. Missing assembler: Done (required group, filter, resume).
15. Explorer ops: Partly. New file C1 (icon) + T + Enter (was C2+T+K1); rename/duplicate in place; delete K1 + confirm K1 (K2 D1, unchanged); drag move.
16. Tabs: Partly (menu complete; no MRU switcher).
17. Find in file: Done (options and history remembered).
18. Find references: Done (stays-open panel, next/previous commands without keys).
19. Go to X: Done (one palette with prefixes).
20. Rename symbol: Done for asm/C: F2 (Cmd+Alt+R on Mac) K1 + T + Enter + confirm = K3+T, D1.
21. Replace in files: Done (per-match, per-file, undo; BUG 1 above on the undo record lifetime).
22. Command palette: Done (category prefix, recents, reasons, disabled sorted last).
23. Multi-caret: Done (status bar count, click to collapse).
24. Folding: Partly (structure folding Done; tooltip, Fold All Comments not).
25. Split view: Partly (Close Editor Group key Done; open-to-side, border not).
26. Word wrap: Done (Settings row, View item).
27. Vim: Done (first-use notice, Settings row).
28. F1 help: Done (panel, follows caret, toggle, remembered).
29. Encyclopedia: Done (panel, editor stays usable, last entry kept while running).
30. Theme: Done (Follow system default, preview in menu). C3.
31. Language: Done (View > Language: English/Polski C2; regression fixed).
32. Hints: Done (action buttons, suppression, Next step command).
33. Narrow window: Done.

## Audit-3 area A: bugs, new problems, proposals

- Bug 1 Settings keyboard: Fixed. Bug 2 dead field/Save/truncated label: Fixed.
- N3 start/status/hint mismatch: Fixed. N4 key hints, Open File: Fixed; silent typing: still silent (new problem above); missing recent folder: not handled (new problem above).
- N5 shortcuts: New Project, Open Folder Done; Close Group Done; Settings key Not done; Tutorials/Examples no key (fine).
- N6 tutorial folders: Fixed (one folder, Start over).
- N7 VICE bar: install button Done, Run resume Done for all tools.
- N8 Rename: Mac key Done, local/scoped Done, closed-file undo Done; BASIC not supported.
- N9 state not remembered: find options, Examples, F1 Done; Tools window selection and encyclopedia still not.
- N10 palette prefix: Fixed. N11 i18n: still clean. N12 menus vs keymap: consistent (menus read the keymap); only the Open Recent duplicate.
- Proposals: status line S Done; Settings cleanup Done, more rows Done; shortcuts Done; language Done; .prg/import dialog Done; explorer header and tab menu Done; Tools window Done; tutorial folders Done; find/Examples memory Done; hint buttons Done; 420 px menu Done (Ellipsis button visible in `menubar420.png`).
