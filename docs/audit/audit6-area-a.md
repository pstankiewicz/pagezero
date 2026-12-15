# Audit 6, area A (onboarding, start screen, projects, settings, Tools, explorer/tabs, editing, find/rename, help, encyclopedia, themes/language, palette, hints, folding)

Tree: main f4ae10ac, read-only. Paths are relative to the repo root.
Tests run (all ok): `go test ./internal/i18n ./internal/tutorial ./internal/ide`; `go test ./internal/ui -run 'Settings|Start|Trash|Recent|Rename|Palette|Explorer|Fold|Tab|Encyc|Enc'`; `go test ./internal/ui -run 'TestUXRestShots|TestUXBarShots|TestUXAudit'` with PZ_SHOTS (theme pagezero-dark, en and pl, synthetic data). Looked at: Settings pl, View menu pl, Tools window pl, Encyclopedia pl, start screen pl. No VICE started.

## Key findings (read first)

- Audit 5 area A: all 3 BUGs, all 6 partly/not-fixed items and all 9 new problems are now Fixed (evidence below). Regressed: 0. Only residual: item 8 (naming/stale comment) not worth chasing. Calculator left as a separate window, as decided.
- Totals of this audit: BUG 0, PROBLEM 5, PROPOSAL 3.
- PROBLEM 1: refusals of BASIC Rename Symbol (the new V2/X16/BASIC 65 code) are 150-250 character texts that go only to the one-line status bar (`internal/ui/rename.go:141`, strings `rename_err_basic_*` in `internal/i18n/locales/en.toml:4226-4233`). They are clipped on a normal window, and several of them say "Use Replace in Files instead" with no button. Fix: send them through `s.notify` as a toast and add the same "Replace in Files" action as `renameUnsupported` (`rename.go:295-315`). Effort S.
- PROBLEM 2: the OS-text clean-up (`osErrText`, `internal/ui/errtext.go`) is not applied everywhere. Raw English Go/OS errors still show in a Polish UI at: Go to File open (`internal/ui/findfiles.go:236`), file drop (`filedrop.go:118`), `commands.go:202,689,695`, `gfx.go:323,370`, `binview.go:80`, `memmap.go:312-330`, `exwin.go:254,348,382`, `encwin.go:617,656`, and "settings not saved" (`language.go:78,86`, `guide.go:153`, `gitmarks.go:65`, `asminfo.go:99`). Fix: wrap `err` in `s.osErrText(err)` at these sites; add a test that greps `"Err": err}` in `internal/ui/*.go` (non-test) against an allow-list. Effort S.
- PROBLEM 3: Ctrl+Tab recent walk has no visible switcher and uses a 900 ms timer (`internal/ui/tabs.go` `stepMRU`, `mruWalkWindow`): a user who presses slower than 0.9 s only toggles between two tabs, a user who presses faster cannot see where they are going. Fix: draw a small overlay list of the recent tabs while the walk is active. Effort M.
- PROBLEM 4: the Tools window lists "C64 ROMs (from VICE)" in English in the Polish UI (`internal/extools/table.go:182`, `Name` is not routed through i18n; screenshot `pagezero-dark-pl-1280-tools.png`). Fix: key the name by ID in `pl.toml`. Effort S.
- PROBLEM 5: Polish wording drift: the first tutorial and BASIC keyword help say "duszek" (47 strings) while the Encyclopedia and the Settings/menus use "sprite" ("Sprite'y: podstawy" in the Encyclopedia list). The owner decision is to keep accepted loanwords; pick one term for the beginner path (tutorial) and use it everywhere. Effort S (decision) to M (edit).

## Re-check of docs/audit/audit5-area-a.md

BUGs
- BUG 1 Polish first tutorial uses English menu names: Fixed. `internal/tutorial/data/first.pl.toml:103,162,181,200,321,359` now say Budowanie > Zbuduj, Narzedzia > Edytuj dane pod kursorem..., Debugowanie, Plik > Eksportuj paczke...; guard test `internal/tutorial/plmenus_test.go`; tests green.
- BUG 2 Trash "don't ask" one-way switch: Fixed. Settings row "Ask before moving to Trash" (`internal/ui/settings_dialog.go:299,500`), toast with Undo and "Ask again" after an instant trash (`internal/ui/explorer.go:553-570`, restore via `ide.MoveToTrashUndo`, `explorer.go:520`, Windows Recycle Bin in `internal/ide/trash_windows.go`/`recyclebin.go`), manual `docs/manual.md:642,2461`.
- BUG 3 drag-move and Reveal raw errors: Fixed. `explorer_move.go:42` uses `fileErrText`; Reveal goes through `revealPath` (`explorer.go:594`, string `fileerr_reveal`), also from `toast_route.go:85` and the tab menu (`tabs.go:1125`).

Not fixed or partly fixed
- 1 raw file errors: Fixed for the explorer; see PROBLEM 2 for the remaining sites.
- 2 Ctrl+Tab recent switcher: Fixed in behaviour (`internal/ui/shell.go:117`, `tabs.go` `stepMRU`), strip-order keys added (`internal/ide/keymap.go` `tabOrderKeys`, Ctrl+PageDown/Up, Cmd+Alt+]/[ on Mac), manual `docs/manual.md:2476,5481`. No visible switcher: PROBLEM 3.
- 3 Fold tooltip and Fold All Comments: Fixed. Command `CmdViewFoldComments` (`shell.go:85`, key "8" `keymap.go:576`, View > Editor and palette); collapsed header marker shows the hidden line count (`internal/editor/view/fold.go` `FoldMarker`).
- 4 Encyclopedia open state and entry in session: Fixed (`shell.go:617`, `encwin.go:150-155`, `session.go:225`).
- 5 BASIC Rename Symbol: Fixed for V2, X16 and BASIC 65 (`internal/ide/symrename_basic.go`, `internal/lang/basic/vars.go`, refusals with reasons: reserved TI/ST/DS, keyword inside the name, two-letter aliasing, merge with next text). Refusal display: PROBLEM 1.
- 6 Settings search and "what changes a value" cue: Fixed. Search field ("Wpisz tekst, zeby szukac w ustawieniach", `settings_dialog.go:758-765` shows "no match" text) and the permanent hint line (`settings_change_hint`; seen in the pl shot).
- 7 reference/conflict keys: Fixed (unchanged).
- 8 naming "Tools and emulators" and stale `openEncyclopedia` comment: not rechecked beyond the Tools shot (title "Narzedzia i emulatory" consistent with the menu); note only.

New problems of audit 5
- 1 Settings value change undiscoverable: Fixed (hint line, see above).
- 2 Language row pre-selected, stray Enter: Fixed. The dialog is "armed" only after a first key (`settings_dialog.go:77-80,645`).
- 3 Start screen Space runs action while typing: Fixed (`startscreen.go` `typing` flag; Space ignored after typed text; Enter or arrow clears).
- 4 Mod+Enter in Go to File invisible: Fixed (`palette.go:517-519`, `palette_side_hint`, key text from the keymap, Cmd on Mac).
- 5 Recent folder dropped on first failed open: Fixed (`shell.go` `openFailure`: dropped only for a file or a missing path under an existing parent; "unavailable" keeps it; strings `folder_missing`, `folder_unavailable`).
- 6 BASIC Replace shortcut without Whole word: Fixed (`rename.go:303-309` sets Word on, Case off for BASIC).
- 7 Spec drift on tutorial folder: Fixed (`docs/spec-en.md:341` says `Tutorials/<id>` in `PageZero Projects`; trash option in manual).
- 8 Start screen icons: Fixed (`startscreen.go:194-198`: Plus, FolderOpen, File, Layers, BookOpen; shot ok).
- 9 Explorer in-place error far from the field: Fixed (`explorer_edit.go` `drawEditErr`, red outline under the field, clears on edit; test `explorer_edit_test.go:176`).

## New items

PROBLEM 1 (S). BASIC rename refusals only in the status bar. See Key findings. Also the "Replace in Files" advice appears in `rename_err_basic_dialect` and `rename_err_basic_sigchars` without a button. Fix as above; reuse the `rename_open_replace` action (Word on, Case off).

PROBLEM 2 (S). Raw OS errors in Polish UI at the sites listed above. The worst for a user: "settings not saved" (a read-only config folder) and dropping a file that cannot be read. Fix and guard test as above.

PROBLEM 3 (M). Ctrl+Tab walk without visual feedback and with a fixed 900 ms window. Fix: overlay list; on Windows/Linux the Ctrl release cannot be seen by the command layer, so keep the timer but extend it while the overlay is shown, and end on Enter or Esc.

PROBLEM 4 (S). "C64 ROMs (from VICE)" not translated (`internal/extools/table.go:182`).

PROBLEM 5 (S to M). "duszek" vs "sprite" in the Polish texts (counts: 47 vs 25 lines in `internal/i18n/locales/pl.toml`). The first tutorial says "Edytor duszkow"/"duszek"; the Encyclopedia list says "Sprite'y: podstawy". Decide one term per audience; keep the loanword where the owner accepted it.

PROPOSAL 1 (S). Show the key of the new commands in the Fold submenu and tab menu consistently: `Fold All Comments` uses a bare "8" chord; check the menu shows the Mac form (Cmd+Alt+Shift?) and add it to the manual's fold paragraph. Low value, but the chord is hard to guess.

PROPOSAL 2 (S). When a rename refusal is a hard stop (reserved, keyword, merges), keep the New-name dialog open with the reason under the field (same pattern as the explorer's `drawEditErr`) instead of closing it and losing the typed name. Saves retyping, 1-2 steps.

PROPOSAL 3 (M). Tools window shows "checking..." in the title and on every row while the scan runs; show a spinner or keep the last result, so reopening is not a wall of "sprawdzam...". Seen in `pagezero-dark-pl-1280-tools.png`.

## Checked, no issue

- Keys: no collisions in either preset (tests in `internal/ide` pass); new Mac keys avoid Cmd+Alt+W (AppKit Close All), Cmd+J, Cmd+Shift+[ ] (comments in `keymap.go`).
- en.toml and pl.toml in sync (i18n tests). New strings for Fold Comments, Next/Previous (Recent) Tab, trash toast, rename refusals all have Polish text.
- View menu pl (8 rows, submenus, Language rows) and the start screen pl read well; shortcuts on the start screen show Mac glyphs.
- Encyclopedia pl layout, search and tag filter fine.
