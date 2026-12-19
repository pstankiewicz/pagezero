# Audit 36, area B: UI and interaction (f27-int)

Status: partial (see Not checked). Branch f52-audit-b from f27-int (0851929e).

Method: throwaway headless tests (deleted before the commit, by exact name): palette ranking dump of 357 queries (every 3-letter word prefix and every whole word of every command title, EN and PL) run on the pre-fix commit 2c7bc55a and on f27-int and diffed; a dock rig probe for Enter-scroll with a 30-row stack; contrast numbers of every theme token on the Selection fill (temporary test in internal/theme); code reading of every `tok().Selection` fill in internal/ui; existing f51 tests re-run (all pass: TestGitPanelStashTagsHeaderRows, TestPaletteTitleRanksFirst, TestDisasmCurrentRowIsLit, TestDockSelectionResetsAndEnterScrolls, TestGitPanelRowDoubleClick).

## Key findings (read first)

Totals: BUG 0, PROBLEM 2, PROPOSAL 3.

1. B36-P1 PROBLEM: the Preview panel (6502 preview) fills the selected rows with Selection and draws address, bytes and notes in GutterText: 1.61 to 3.11 against Selection (pagezero-dark 1.61, gruvbox 1.81, nord 1.91). Almost unreadable.
2. B36-P2 PROBLEM: four more Selection fills still draw plain colours: Settings dialog selected row value (TextSecondary 3.08 pagezero-dark, 4.05 gruvbox, 4.10 c64; the first row is selected on open), memory editor PETSCII and screen-code cursor cell (same numbers), Extra tools list state text (Error 2.77 pagezero-dark, Accent 3.28 to 4.3), SID HVSC browser selected row (Accent 3.28 gruvbox, 3.75 dark).
3. B36-R1 PROPOSAL: Rewind tab rows restore the machine on a single click and are not in ux-principles 6.3.
4. B36-R2 PROPOSAL: Submodules rows: double click does nothing, Enter runs `submodule update --init` for all submodules (network clone) with no question.
5. B36-R3 PROPOSAL: the palette title bonus drops category browsing (">git", ">file", ">edit", ">debug" no longer list the menu's commands first).
6. Audit 35 B re-check: all FIXED, none regressed (details below). Binview hex cell and PETSCII picker cell are fine (Text passes 4.98 or better in all 7 themes); the memory editor PETSCII cursor cell is the one left (P2).

## Audit 35 B re-check

- B35-P1 stash row: FIXED. Double click on a Stash row and Enter open the stash patch tab (gitStashShow), the dirty main.asm stayed "dirty". Apply, Pop on a tree with changes open a question (git_stash_dirty_*: names the stash and the number of entries, default Cancel; answering Cancel leaves the file). Clean tree: no question. Drop still asks. Note (not counted): the English text says "changed file(s)", and counts untracked entries too; ux-principles 2.2 only bans this form in Polish.
- B35-R1 tag row: FIXED. Double click and Enter open the tagged commit (gitTagShow, tabs +1). Neither Stash nor Tags has a button for this action, only the row gesture and Enter; fine under 6.3.
- B35-R3 Changes header double click: FIXED, it stages nothing (Enter and the button still do).
- B35-P2 palette titleBonus: FIXED. EN ">build" first Build (then Build and Run, Build and Run on Ultimate, Run Tests); ">stop" first Stop (SID: Stop no longer first); ">rebuild" first Rebuild Target; ">step" first Step Over (Next Step gone from the top); PL ">zbuduj" first Zbuduj.
- Earlier palette cases against the new ranking, no regression: ">vic" VICE Snapshots, Toggle VICE Sound, Set SID Chips for VICE; ">ram" the RAM Expansion rows (EN and PL); ">rom" TeensyROM rows; PL ">run" and ">uruchom" give Uruchom testy / Uruchom do kursora (no command named just "Run"); ">d64" New Disk Image + Write Disk to 1541 (EN and PL); ">crt" Build and Run on Ultimate, Send to TeensyROM (PL 2 rows); ">quit" Exit, PL ">quit" Zakończ; ">preferences" Settings; PL ">ustawienia"; PL ">wyjdz" Zakończ; PL ">zakoncz" Zakończ; diacritics: PL ">pamiec" and ">pamięć" both give 4 memory rows (EN gives 0 as before); acronyms: ">sid" SID: Keyboard, HVSC Browser, Stop; ">crt", ">d64" above. 3-letter prefixes over all commands: 357 queries diffed, 70 lines changed. Every changed line is a reorder inside the same result set (no query lost a row or gained an empty result), and each reorder puts a title that starts with the pattern before one that only has the word in the middle or in the category. Examples: ">vic" now VICE Snapshots first; ">sto" Stop first; ">nex" Next Step first. See B36-R3 for the side effect.
- B35-P3 disassembly PC row: FIXED (pp.lit set, test passes). B35 residuals: explorer dim names FIXED (OnSelection on fg and chevron, only when focused; unfocused selection uses Hover, which has no contrast issue), Find in Files file heading FIXED (on(Symbol)), binview disassembly row FIXED; binview hex row cell and PETSCII picker cell are drawn in Text (min 4.98 solarized-light), outline Focus on Selection min 3.28 (non-text, 3.0 needed): not a problem. Memory editor hex cell: FIXED. Memory editor PETSCII cell: NOT FIXED, see P2.
- B35-R2 dock selection reset: FIXED. New stop (Seq changed) resets sel and top for stack and coverage; same Seq keeps them. Enter-scroll: probe with a 30-row stack, 5 visible rows, row 25 selected and scrolled out: Enter set top 25 and enterPend; the next layout cleared enterPend and set pendAct (the act), and handle() runs pendAct on the following frame, so the action happens, not only the flag. One edge left: the stack shrinks at the same stop (sel 26, 3 rows): Enter does nothing silently, Down recovers to row 1. Rare (same Seq with fewer rows), not counted.

## Items

### B36-P1 PROBLEM (S) Preview selected rows unreadable
Repro: open the 6502 Preview, drag over several rows (selA to selB). preview.go (layoutPreview, around line 816) fills with st.Selection and draws "$addr" and bytes in `dim` (Editor.GutterText), cycles in Kinds[Number], the note in dim, data rows in dim, with no OnSelection. Raw ratios against Selection: GutterText 1.61 pagezero-dark, 2.44 pagezero-light, 2.25 solarized-dark, 3.11 solarized-light, 1.81 gruvbox, 1.91 nord, 2.25 c64; Number 3.49 to 4.43; Plain 4.51 to 11.77 (solarized-dark 4.54, solarized-light 4.51 only just). Fix: when the row is in the selection (the first case of the switch), pass `dim`, Number and Plain through tok().OnSelection; the half-alpha caret row blends toward the background and keeps the plain colours. Test: render the selected row in each theme and assert the colours used (or add the call sites to a token test).

### B36-P2 PROBLEM (S) Four Selection fills with plain colours
Same class as B34-P1/B35-P3. Evidence by raw ratio (pagezero-dark, gruvbox, c64 are the worst):
- settings_dialog.go (row list, ~1041 and 1066): value text `tok().TextSecondary` on the selected row: 3.08, 4.05, 4.10. The first row is selected when the dialog opens, so it is on screen all the time.
- dock_memedit.go (~315-319): the PETSCII and screen-code strings are drawn in TextSecondary over the cursor cell filled by cell(): 3.08, 4.05, 4.10. The hex cell beside it was fixed.
- xtools.go (~880-890): the state text (TextSecondary, Accent for good, Error for Broken or Old) over the selected row: Error 2.77 pagezero-dark, 3.09 gruvbox, 3.47 c64; Accent 3.28 to 4.36.
- sid_hvsc.go (~530): selected row text set to Accent: 3.28 gruvbox, 3.75 pagezero-dark, 4.30 pagezero-light, 4.25 solarized-dark. Related: sid_kbd.go held key (~151) draws Accent and TextSecondary labels on Selection.
Fix: wrap those colours in tok().OnSelection when the row or cell is selected (memory: draw the PETSCII string in two runs or lift the colour for the cursor cell only). Add a source-level test that every `tok().Selection` fill site is paired with OnSelection, or a list in onselection_test.go.

### B36-R1 PROPOSAL (S) Rewind tab: single click acts, not named in 6.3
dock_rewind.go (~143): a click on a recorded point calls dbg.RewindTo (an exact restore of the whole machine, VICE runs at full speed during the restore). 6.3 says rows act on double click or Enter and names the exceptions; the Rewind tab is not among them (the manual does say "a click goes to one", and the other three Time travel tabs use rowClicks). A stray click costs a restore, though a newer point can be clicked to go forward again. Fix: either add the Rewind tab to 6.3 with a reason, or move it to listRow (click selects, double click or Enter restores).
Also unnamed in 6.3 but by convention: the command palette and quick pickers run a command on a single click, menus, and the Breakpoints tab cells (location jumps to source, condition edits, delete) which act like buttons or fields like the Watch cells. One sentence in 6.3 would cover them.

### B36-R2 PROPOSAL (S) Submodules row
gitpanel_view.go gitLayoutModules uses plain zone() for the row (click selects, no double click), while Enter on the tab runs gitSubmodules(false): `git submodule update --init` for every submodule, which clones from the URLs in .gitmodules (network, up to CloneTimeout), whatever row is selected. ux-principles 4.3 asks for a click that says what and from where; 6.3 says Enter and double click do the same. Fix: make Enter and double click ask ("Update N submodules from their remotes?") or do nothing, and use rowZone so the two gestures match the other tabs.

### B36-R3 PROPOSAL (S) Palette: category browsing weaker
Before B35-P2, typing a menu name listed that menu's commands: ">git" Commit, Fetch, Pull, Push; ">file" New File, Open File, Save, Save As; ">edit" Cut, Copy, Paste; ">debug" Continue, Pause, Step Over; PL ">plik" Nowy plik, Zapisz, Zakończ. Now the title-prefix bonus puts commands whose title starts with the word first (">git" Toggle Git Panel, Refresh Git Status; ">file" New File, Open File, Go to File, Open Graphics File; ">edit" Edit Data at Cursor in Graphics Editor, Edit Snippets; PL ">plik" Plik skrótów klawiszowych first). Also ">rec" no longer lists Open Recent in the first four, ">next" no longer lists Find Next. Nothing disappears, and the main B35-P2 cases are right, so this is a trade-off. Fix if wanted: give a category-only match a small bonus when the pattern is exactly the category word and no title equals it, or leave as is and note it in the manual's palette section.

## Single-click rows against ux-principles 6.3

Named in 6.3 and matching the code: explorer (single click opens), Find in Files hits, Variables symbols around PC (dock_panels2.go gotoDisasm on row click), Disassembly cells (address column asks to mark, source column opens the source), Memory cells (memClick). Not re-checked by pointer: Raster timeline, Frame X-ray table, profiler timeline stages (named, not opened in this audit).
Converted to rowClicks or rowZone (click selects, double click or Enter acts): call stack, history, profile, coverage, Problems, References, Bookmarks, Local history, git list tabs (except Submodules, see R2), the master-detail windows (Examples, Routines, Encyclopedia, New Project, Extra tools: click selects, an Open or detail button acts).
Mismatches found: Rewind tab (R1); unnamed conventions (palette and pickers, Breakpoints tab cells); Submodules (R2).

## Not checked

- Pointer-level probes of the SID HVSC browser (it has its own 500 ms double click) and the music tracker lists.
- Pixel contrast of rendered rows (token ratios and call sites only, as in audit 35); no screenshots in this audit.
- Raster timeline, Frame X-ray and profiler timeline clicks against 6.3 (named there, behaviour not opened).
- Windows and Linux key names, Alt tap, toasts beside dialogs, Edit undo state, Variables grid, clipboard content of Copy Message (carried over from audits 31 to 35).
- Submodule rows by probe (code read: the zone is not a row zone); needs a repo with a submodule and file protocol allowed.
- Stale `enterPend` when the dock tab is switched in the same frame as Enter (code read, not reachable by one input).
