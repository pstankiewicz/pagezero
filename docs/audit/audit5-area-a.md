# Audit 5, area A (onboarding, start screen, projects, settings, Tools, explorer/tabs, editing, find/rename, help, encyclopedia, themes/language, palette, hints)

Worktree: .claude/worktrees/audit5 (main 5e75941a). Read-only. Paths relative to the repo root.
Tests run (all ok): `go test ./internal/ide ./internal/i18n ./internal/tutorial`, `go test ./internal/ui -run 'Settings|Start|Trash|Recent|Rename|Palette|Explorer'`, `go test ./internal/ide -run 'Key|Keymap|Collis|Folder|Preset'`.
Screenshots (own window, synthetic): scratchpad/audit5/shots-a/pagezero-dark-{en,pl}-*.png (TestUXRestShots, TestUXBarShots, TestUXAudit; theme id is `pagezero-dark`). Looked at: start screen (noproject), Settings pl, View menu pl, palette pl, tutorial pl.

## Key findings (read first)

- Audit 4 area A: 3 BUGs: 2 Fixed, 1 Partly (BUG 2 explorer errors: create/rename/duplicate/delete done, drag-move and Reveal still raw). Partly-done list (13): Fixed 8, Partly 1, Not fixed 4. New problems of audit 4 (7): Fixed 5, Not fixed 1, Note-only 1. Regressed 0.
- Fixed with evidence: `s.bulk` reset (`shell.go:831`), Open Recent duplicate (`menu.go:386`), "in the settings" strings (all now Tools window or `File > Settings > Settings file`), Settings keys (Ctrl+, / Cmd+, `keymap.go:74-79`), Open Folder keys (`keymap.go:336-348`, test `keymap_os_test.go:174`), recommended template (`newproject.go:106,125`), tutorial "Start here"/minutes (`tutorial.go:491`), dropped recent folder (`shell.go:746`), start-screen typing hint (`startscreen.go:111`), View submenus (`menu.go:411-421`, shot shows 8 rows), Examples dropdown keys use Ctrl on Mac (`exwin.go:38-49`), Go to File Mod+Enter (`palette.go:193-215,299`), BASIC rename message + Replace in Files action (`rename.go:265-281`).
- BUG 1 (new, confirmed by reading): the Polish "first project" tutorial (the one marked "Start here") names menus in English: `Build > Build`, `Build > Build and Run`, `Tools > Edit Data at Caret in Graphics Editor`, `Music > Add Tune to Project`, `Music > Insert Player Code at Caret`, `Debug > Start Debugging`, `File > Export Project Package`, `File > Import Project Package` (`internal/tutorial/data/first.pl.toml:103,162,181,200,321,359`). The real menus are Budowanie / Narzedzia / Muzyka / Debugowanie / Plik. All other pl tutorials use Polish names. Shot `pagezero-dark-pl-tutorial.png` shows it on step 1.
- BUG 2 (new, confirmed): "Move to Trash, Don't Ask Again" cannot be undone anywhere. `TrashNoAsk` is set at `explorer.go:537`, read at `:530`, and appears in no Settings row, no menu, no palette command (grep: only `session.go:227`). The only way back is editing `session.json` by hand. After it, Delete trashes at once with only a status line, no Undo toast. The manual does not mention the option either.
- BUG 3 (audit 4 BUG 2, still partly open): drag-move errors go raw: `explorer_move.go:42` passes the `ide` error itself (`"already exists in the target folder"`, `"the target is not a folder"`, `"a folder cannot be moved into itself"`) into `explorer_error`, not `s.fileErrText(err)`. Also `expReveal` (`explorer.go:558`), `notifyWrittenWith` (`toast_route.go:85`) and the tab menu Reveal (`tabs.go:1035`) show the OS text raw.
- Still not done (carried over): Ctrl+Tab recent-files switcher (`shell.go:115` steps by order), fold tooltip and "Fold All Comments" (no command), Encyclopedia open/entry not in the session, BASIC Rename Symbol (L; now only refused with a pointer).
- Settings: a single click now only selects, but nothing tells the user that a double click, Enter or Space changes a value (note line is empty until a change; `settings_dialog.go:86,162`). Booleans that used to flip on click now need two actions. No search, no row for the trash question, Language row starts selected (`:88` sel=1 is the first row after the title).
- BASIC "Rename" action opens Replace in Files with the word only (`rename.go:276-278`), Whole word is not switched on, so renaming `I` or `A` previews matches inside keywords and other names. Per-match preview limits damage, but this is the default beginner path in the first template family.
- Keys: no collisions in either preset on either OS kind (tests above pass; `TestNoFnKeysAndNoCollisions`). Mac Open Folder is Cmd+Shift+Alt+D (clear of Dock-hide Cmd+Alt+D); Windows/Linux Alt+Shift+O is clear of VS Code's own binding. Mod+Enter in Go to File is not shown anywhere (footer `palette_prefix_hint` omits it).
- i18n: en.toml and pl.toml in sync (tests ok); no raw English in the PL View menu, Settings, palette, start screen (shots). Gaps: BUG 1, BUG 3, OS error texts in `error_open`/`examples_error`/`tut_error` (system language, acceptable but English on a Polish Windows only if Go's text is not localised: it is always English).
- Fix round side effect to watch: a recent folder is dropped on the first failed open (`shell.go:746-749`), also when the cause is a temporarily missing drive or network share, and the message says "not a folder" for a missing path (`not_a_folder`).
- Totals: BUG 3, Not fixed / partly 6, New problems 9, Proposals 8.

## BUGs

1. Polish first tutorial uses English menu names (8 places, see above). Fix: write the Polish menu paths as the other pl tutorials do (Budowanie > Zbuduj, Plik > Eksportuj paczke..., check each against `pl.toml` titles), or add a `{menu:cmd.id}` placeholder resolved from the command titles so it can never drift; add a test that no `*.pl.toml` contains ` > ` followed by an English top menu name. Effort S.
2. Trash "Don't ask again" is a one-way switch. Fix: add a Settings row "Ask before moving to Trash" (on/off, reads/writes `s.sess.TrashNoAsk`), and show an Undo toast after an instant delete (restore needs trash support; if not, the row alone). Mention in manual section on the explorer. Effort S (row), M (toast with restore).
3. Drag-move and Reveal errors in English inside the Polish UI. Fix: `explorer_move.go:42` use `s.fileErrText(failed)`; for Reveal map to a new `fileerr_reveal` string (`explorer.go:558`, `toast_route.go:85`, `tabs.go:1035`). Effort S.

## Not fixed or partly fixed

1. Audit 4 BUG 2 (raw errors): Partly (see BUG 3).
2. Ctrl+Tab recent switcher: Not fixed (audit 4 item 4). Palette empty query lists recents (`recent.go`) but Ctrl+Tab still goes by tab order. Effort M.
3. Fold tooltip with line count, Fold All Comments: Not fixed (no command in `ide/commands.go`). Effort S.
4. Encyclopedia open state and last entry in session: Not fixed (`SavedSession` has `HelpOpen` only, `session.go:211`). Effort S.
5. BASIC Rename Symbol: Not fixed, now an explicit refusal with a Replace in Files shortcut (acceptable as a stop-gap). Effort L for a real BASIC rename.
6. Settings: search box and "what changes a value" cue: Partly (scroll bar added `settings_dialog.go:660-668`, click semantics changed to select / double click; no search, no hint). Effort S for the hint, M for search.
7. Reference/conflict commands: now keys exist (Alt+Shift+0/9, 8/7 per changelog); Fixed. Disk Import start dir: known upstream limit.
8. Audit 4 "Settings Tools and emulators vs window title" naming and the stale `openEncyclopedia` comment ("window", `encwin.go:116`): not rechecked, naming only.

## New problems

1. Settings value change is undiscoverable after the fix round: single click selects only; the note line stays empty. Fix: when `st.note == ""` draw a muted hint "Enter, Space or double click changes the value; arrows step" (i18n en/pl). Effort S.
2. Language row (first selectable row) is pre-selected; a stray Enter/Space right after opening Settings switches the UI language. Fix: start with the selection on the first row but require a key press to act, or start on the Theme row. Low risk, effort S. (Not confirmed as a user complaint, noted as a trap.)
3. Start screen: Space is bound to "run selected action" (`startscreen.go:104`) while typing triggers the hint. A user who types "hello world" launches the selected action (New Project dialog) at the space. Fix: Space activates only when the screen was focused by Tab/arrows, or drop Space (Enter stays). Effort S.
4. Go to File Mod+Enter (open to the side) is invisible: not in the footer hint `palette_prefix_hint` (`en.toml:545`), not in the manual. Fix: add "Mod+Enter: to the side" to the footer in file mode, with the real shortcut text from the keymap (Cmd on Mac). Effort S.
5. Recent folder dropped on the first failed open, including unplugged drives and shares (`shell.go:746-749`), with message "not a folder" for a missing path. Fix: drop only on `fs.ErrNotExist` of a path whose parent exists, else keep it and say "folder not available"; use a "does not exist" string. Effort S.
6. BASIC rename shortcut opens Replace in Files without Whole word (`rename.go:276-278`). Fix: set `b.word = true` (and case-insensitive for BASIC) before `SetText`. Effort S.
7. Manual and spec drift: `docs/spec-en.md:341` still says tutorials use a native folder dialog and a `pagezero-tutorial-<id>` subfolder; the code and `docs/manual.md:1098` use `~/PageZero Projects/Tutorials/<id>`. The trash "don't ask" option is not in the manual. Spec-pl must follow. Effort S.
8. Start screen icons: "Open File" and "Tutorial" share one document icon, "Try an Example" a play triangle that looks like Run (shot `pagezero-dark-en-noproject.png`). Fix: Lucide `book-open` for Tutorial, `layout-template`/`folder-tree` for Example. Effort S.
9. Explorer in-place errors still go to the status bar only, far from the field (audit 4, unchanged). Fix: draw the `fileErrText` under the edit box. Effort S.

## Proposals (ranked)

1. Translate first.pl.toml menu paths, with a test (BUG 1): fixes the first thing a Polish beginner reads; 0 steps saved, removes a "where is Build > Build" dead end.
2. Settings row and Undo for Trash no-ask (BUG 2): returns a safety net; saves a hand edit of session.json (about 5 steps) and a data-loss worry.
3. Settings hint line (new 1): saves one wasted click per changed setting for new users (1-2 steps).
4. Ctrl+Tab MRU switcher: with 5+ tabs, going back to the previous file is 1 key instead of 1 key per tab in between (2-4 saved).
5. Palette footer with Mod+Enter, plus remember it in the manual: makes split opening 2 steps (right-click, split) shorter, 1-2 steps.
6. Start screen Space fix and icons (new 3, 8): avoids an accidental dialog (1 close step) and reads faster.
7. Persist Encyclopedia open/entry: saves reopening and searching on each start (3 steps).
8. Fold tooltip and Fold All Comments: small; saves 10+ clicks in a commented asm file.

## Status list: audit 4 area A

Audit 4 BUGs
- 1 s.bulk never cleared: Fixed (`shell.go:828-833` resetTabs clears `s.bulk` and the toast; reached from Open Folder `:786` and Close Folder `:812`). Residual: `bulkUndoAvailable` does not compare root (`bulkundo.go:98`), harmless now.
- 2 raw English file errors: Partly (create/rename/duplicate/delete use `fileErrText`, `explorer_edit.go:272-306`; drag-move and Reveal raw).
- 3 Open Recent twice: Fixed (`menu.go:386` submenu only, command inside the submenu `:528-531`).

Not done or partly done (13)
- 1 tutorial cue: Fixed (`tutorial.go:491-493`).
- 2 default template: Fixed (`newproject.go:106,125,612`; note: only on the first open, later the remembered template wins, by design).
- 3 Delete without modal: Partly (opt-in "Don't ask again", `explorer.go:530-541`; no undo toast, no way back, BUG 2).
- 4 Ctrl+Tab MRU: Not fixed.
- 5 fold tooltip / Fold All Comments: Not fixed.
- 6 open to the side from Go to File: Fixed (`palette.go:193`), undiscoverable (new 4); stronger active-group border not rechecked.
- 7 Settings key, scroll cue: Fixed (key `keymap.go:74`, scroll bar `settings_dialog.go:660`); search box not done.
- 8 Settings click semantics: Fixed (`settings_dialog.go:666-679`), see new 1.
- 9 "in the settings" strings: Fixed (checked all listed IDs in en.toml: 848, 857, 1120, 1182-1183, 1654-1656, 2155, 3804).
- 10 BASIC rename: Not fixed (refusal with action, `rename.go:265`).
- 11 Encyclopedia state: Not fixed.
- 12 Examples dropdown keys on Mac: Fixed (Ctrl, `exwin.go:38-49`, with the changelog line).
- 13 reference/conflict keys: Fixed by new keys.

Audit 4 new problems
- Missing recent folder: Fixed (`shell.go:746`), see new 5.
- Start screen typing: Fixed (`startscreen.go:111`, PL string `start_typed_hint`), see new 3.
- Explorer in-place error far from field: Not fixed.
- Tutorial Start over: note only, unchanged.
- View menu length: Fixed (Panels / Split / Editor submenus; shot shows 8 rows).
- Comment "window" and "Tools and emulators" naming: not rechecked.
- New Project empty "Create in" in harness: not verifiable outside the harness.

Fix-round items reviewed (item 2 of the task)
- Open Folder / Settings keys: OK, no collisions, tests green.
- Settings click / double click / scroll bar: OK, hint missing (new 1); bar is display only (no drag), fine.
- Recommended template, tutorial durations: OK.
- Dropped recent folders: OK with the drive caveat (new 5).
- Start-screen typing hint: OK, Space issue (new 3).
- View submenus: OK; Language rows `Jezyk: English / Jezyk: Polski` stay at top level.
- Trash don't ask: BUG 2.
- Go to File Mod+Enter: OK, undiscoverable.
- BASIC rename refusal: OK, whole-word missing (new 6).
- Translated explorer errors: Partly (BUG 3).
- Bulk undo reset: OK.
