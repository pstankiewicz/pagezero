# Audit 28, area C (texts and docs: locales, manual, CHANGELOG, README, CLI, release; re-check of audit 27 area C)

Branch f44-audit-c from f27-int (0dee6ee4). Read-only except this file. No GUI run. Method: key and placeholder parity of `en.toml` and `pl.toml` by script (5223 keys each, no key on one side only, placeholders equal except the Polish plural `_one` forms), a diff of both locales and of the manual and CHANGELOG since audit 27 (3ee18fa4), a script check of identical EN and PL values (88, none new since audit 27), README, CHANGELOG, release.md and manual anchors resolved against the manual headings (no broken one), every Unreleased CHANGELOG bullet measured (70 bullets, none over 400 characters), the new manual claims (14.7 Keyboard, the Saving list in 9.6, non-text files, Don't Save, Save All names) read against `internal/ui/gfxed/kbd.go`, `keys.go`, `internal/editor/document/document.go`, `internal/localhist`, `internal/ui/tabs.go` and `shell.go`, and the `pagezero` binary built from this tree and run in `en_US` and `pl_PL` with a temporary `HOME` (`-h`, `help`, `help <cmd>`, bad flags, bad folders, `lsp a b`; standard output and standard error, exit codes). Targeted tests `go test ./internal/i18n/... ./tools/release/... ./internal/cli/...` pass.

## Key findings (read first)

Totals of this audit: BUG 0, PROBLEM 3, PROPOSAL 3.

- "A file with zero bytes" (CHANGELOG and manual 9.6) reads as an empty file; the code means a zero byte (NUL) anywhere in the file, and an empty file stays editable (PROBLEM-1).
- Manual 14.7 says `Shift` with an arrow moves by "one 8x8 cell" in every editor, but in a text screen and the character canvas of a tile project it moves 8 characters, and the status bar shows `Character x,y`, not `Pixel x,y  cell` (PROBLEM-2).
- The last Fixed bullet of the CHANGELOG has two unrelated topics, and both are corrections of features that are new in this release (PROBLEM-3).
- All five audit-27 items are fixed. Locale parity, placeholders, Polish of the new keys, CLI streams and exit codes, README and CHANGELOG anchors and bullet lengths are clean.

## Re-check of audit 27 (area C)

- PROBLEM-1 (Save All lists the names from before the walk): FIXED. `saveAllCmd` now calls `workNames(items)` in the callback after the walk, a new tab shows the name it was given, the ellipsis is `…` in code and manual.
- PROBLEM-2 ("at most 2 MB" in three places): FIXED. Manual lines 4404, 4444 and 4477 say "not too big or binary"; the only remaining "2 MB" mentions of local history are the rule itself in 9.4 (line 4279).
- PROPOSAL-1 (Effects footer without Z undo in a wide window): FIXED. `music_hint_sfx` has `Z undo` and `Z cofnij`.
- PROPOSAL-2 ("Sticky scroll" English in Polish): FIXED. `cmd_view_stickyScroll` and `settings_sticky` are "Przypięte zakresy".
- PROPOSAL-3 (Effects undo under Fixed): FIXED. The bullet is under Added, Other.
- Audit 26 PROPOSAL-1 (HANDOVER is a 1.4 document): NOT FIXED, not counted (release step, see the task note).
- Regressed: nothing. `-h` on standard output with exit 0 in both languages, `help`, `help <command>` and `<command> -h` on standard output with exit 0, `help nosuch`, a bad flag with usage, `lsp a b` and every missing folder on standard error with exit 2, one language per run, an unknown `-lang` falls back to English.

## New items

- PROBLEM-1 "Zero bytes" is ambiguous. CHANGELOG ("A file with zero bytes or a UTF-16 or UTF-32 byte order mark opens read-only ...") and manual 9.6 ("it has zero bytes, or starts with ...") read as "an empty file". `document.NotText` opens a file read-only when it has a zero byte (NUL) anywhere, or starts with a UTF-16 or UTF-32 byte order mark; an empty file is plain text and stays editable. The English message says "(it contains zero bytes)", which has the same double reading, and local history uses a different rule ("a zero byte near the start", `localhist.Skip`, section 9.4), so a file with a NUL late in the text is read-only but its versions are kept. Fix: say "contains a zero byte (NUL)" in the CHANGELOG, the manual and `notext_nul` (PL: "zawiera bajt zerowy"). Size S.
- PROBLEM-2 Manual 14.7 is not true for text screens. In `kbd.go`, `cellSize` returns 8x8 for `KindScreen`, whose canvas is in characters (40x25), so `Shift` with an arrow jumps 8 characters, not one cell; `CursorStatus` shows `Character X,Y` there (`gfx_cursor_char`). The manual gives only `Pixel 12,5  cell 1,0` and "by one 8x8 cell". Fix: add "(a text screen and the character canvas of a tile project count characters: `Shift` moves 8, the status bar says `Character 12,5`)". Size S.
- PROBLEM-3 The last bullet of Fixed ("The Effects hint line in a wide window shows Z undo; the Polish names of Sticky scroll are Polish") has two topics, which breaks "one topic per bullet". Both parts correct things that are new in 1.5 (Effects undo, sticky scroll), so a reader of the release notes sees a fix for a bug they never had. Fix: delete the bullet; Z undo in the footer belongs to the Effects undo bullet in Added, and the Polish name needs no note. Size S.
- PROPOSAL-1 The four Added bullets on graphics editors overlap: `Graphics: Toggle Multicolour` is in the first (palette list) and again in the fourth, and the palette commands, the Tab ring and the steppers are three bullets that all begin "Graphics editors:". Merge into two bullets (keyboard drawing; Tab ring, steppers and palette commands) and fold the sprite remark into the multicolour mention. Size S.
- PROPOSAL-2 README "New in 1.5" has nothing on the editors' keyboard use (pixel drawing from the keyboard, Tab through the buttons) or on safer saving (unsaved question, Save All, read-only non-text files), which are the larger user-visible changes of the last rounds. One bullet with links to manual 14.7 and 9.6 would do. Size S.
- PROPOSAL-3 `docs/release.md` ends its walk-through with "The exact sequence for 0.3.0" (`-version 0.3.0`, "baseVersion is already 0.3.0"); it is an example from three releases ago. Make it `X.Y.Z` so nobody copies a 0.3.0 command. Size S.

Not reported, covered by the release step as written: `baseVersion` 1.4.0, README "Status" 1.4.0, the HANDOVER 1.4 state, and the missing dated `[1.5.0]` CHANGELOG section.

## Checked, no issue

- Locales: 5223 keys in each file; the 17 new keys since audit 27 (`cmd_gfx_*`, `modal_unsaved_*_off`, `why_save_as_asset`, `notext_*`, `gfx_cursor_*`) read correctly in English and Polish ("Otwórz jako hex", "Grafika: przełącz tryb wielokolorowy", "„Nie zapisuj” zachowa tekst w historii lokalnej"); the quoted button names equal `btn_dont_save`. Accepted loanwords are kept; no new identical EN and PL values except formats and names.
- Manual 14.7 against the code: cursor keys (arrows, Shift, Home, End, PageUp, PageDown), Space press and release as one undo step, the pencil toggling a pixel that has the colour, Delete and Backspace clearing (with a selection the old behaviour), the map of a tile project keeping the arrows, the ring and Escape. The contents entry and the order 14.7 before 14b hold; the Vim-option text in 14 ("h and l move instead of flipping") and 14.7 agree.
- Manual 9.6 against the code: Save All names after the walk, Untitled close with Save and `:wq`, `Don't Save` kept in local history only when the history is on and the file has a path (`histKeepsDoc`, `_off` messages), non-text read-only with `Open as hex`, picture, hex and disk saves, Build and Run saving every tab. Not run in a window (see below).
- CHANGELOG: 70 Unreleased bullets, none over 400 characters, Added and Fixed sections match the nature of each change; `go test ./tools/release` passes.
- README: comparison table and "New in 1.5" anchors all resolve; every "New in 1.5" topic has a CHANGELOG counterpart.
- CLI: Polish help and errors are Polish, flag names stay English, `error:` and `pagezero <cmd>:` prefixes are the documented ones.

## Not checked

- The running app: no dialog, toast, status bar or footer was opened, so the 14.7 status line, the `Open as hex` button and the Edit > Undo state (manual 9.6 last bullet) are read from code and tests, not seen.
- `modal_unsaved_many` says "Don't Save keeps the text" for the whole list; I did not check what it says when only some of the listed files will be kept.
- Windows `cmd` and PowerShell runs of the CLI, `tools/verify` result of this audit (see the report), bench and the release build.
