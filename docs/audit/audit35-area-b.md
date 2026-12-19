# Audit 35, area B: UI and interaction (f27-int)

Status: partial (see Not checked). Branch f51-audit-b from f27-int (f9794bd0).

Method: throwaway headless tests (deleted before the commit): pointer-level clicks through the real click paths (clickZone, gitPress, listKey) with injected times, rendered 200 % Polish screenshots (1600x1260 px, Pagezero Light and Solarized Light, Changes and History tabs viewed), token contrast over all 7 themes, palette ranking probes, code reading for Alt tap and modals.

## Key findings (read first)

Totals: BUG 0, PROBLEM 3, PROPOSAL 3.

1. B35-P1 PROBLEM: stash row double click (and Enter) applies the stash at once; on a dirty tree this wrote conflict markers into main.asm (status UU) with no question.
2. B35-P2 PROBLEM: English palette ">build" lists "Run Tests" first, "Build" second (">stop": "SID: Stop" first, ">rebuild": "Export Tracker Song and Rebuild" first; PL ">zbuduj": the Music export first). Enter on the first row runs the wrong command.
3. B35-P3 PROBLEM: the disassembly row of the current PC is filled with Selection but its text is not passed through OnSelection (TextSecondary 3.08 in pagezero-dark, 4.05 gruvbox, 4.10 c64; Changed and Symbol lower).
4. B35-R1 PROPOSAL: Tags rows do nothing on double click or Enter. Not a dead end (New, Delete, Push buttons, N and Delete keys), but the only list where the row has no action.
5. B35-R2 PROPOSAL: dock selection is not reset on a new stop (stack, coverage; profile resets on sort only). Highlight can sit on a different frame; Enter acts on the highlighted visible row, so no wrong data.
6. B35-R3 PROPOSAL: Changes tab section header double click stages all (same as Enter); easy to hit by accident.
7. Audit 34 B re-check: all FIXED except B34-P1/P2 partly (see P3 residual). Nothing regressed.

## Audit 34 B re-check (pointer probes)

- OnSelection contrast: tokens pass in all 7 themes (theme.TestOnSelectionContrast). Call sites found: Problems (panel.go), git list rows (gitpanel_view.go text closure), menu hot row shortcut (menu.go), dock rows via dockPainter.lit. FIXED for those. Residual: B35-P3. Other Selection fills drawn with plain colours (code read, not probed): explorer dim names (TextSecondary on focused Selection, same 3.08/4.05/4.10 numbers), Find in Files file heading (Symbol, pagezero-light 3.99), memory editor cell. Pixel probe of rendered rows was tried and dropped: anti-aliased glyph pixels made it unreliable.
- rowClicks helper, pointer path (click, second click within 400 ms, third click, cross-row, Up/Down, Enter): dock call stack, history, profile, coverage each tab: click selects (sel set, no act), double click acts once, third click does not act, click row 1 then row 0 is not double, Down/Up move, Enter acts. FIXED. Profile re-sort resets selection to 0 (sel after sort 0). Coverage tab had one file row only, so cross-row not run there.
- Problems, References, Variables, Bookmarks, Local history: covered by existing tests (f49b TestPanelClickSelectsDoubleClickJumps, refspanel_test, vars_test; bookmarks and localhist use the same helper by code). Not re-probed by me. Variables grid not probed.
- Git double click per tab (gitPress with times): Changes file row opens diff; header row stages all; Branches row switches branch; History commit row opens commit tab (tabs 1 to 2); History file row (gitZoneFile) opens its diff (tabs 2 to 3); Stash row applies (B35-P1); Tags row nothing (B35-R1); Submodules: no rows in the rig, so not probed (code: row double click runs submodule update, Enter does the same, no question). Third click never acts again. FIXED, with the notes above.
- Palette: ">d64" 2 rows (New Disk Image, Write Disk to 1541) EN and PL; ">crt" EN 5 rows, first "Build and Run on Ultimate", "Send to TeensyROM"; PL 2 rows. FIXED. PL ">build" first row "Zbuduj": FIXED. EN ">tape" and ">sd2iec" give 0 rows (no such commands or keywords; not counted). But see B35-P2.

## Judging the known gaps

- Tags row without action: not a dead end under ux-principles 6 (everything stays reachable by buttons and keys, and Enter does no harm), but principle 6.3 says a row acts on double click or Enter. Tags is the one row without an action. See B35-R1.
- Dock selection index: it is an index, kept across re-sort (profile resets), new stop (stack, coverage keep it; history resets on a new stop). Probe: sel 2 in the stack, new stop, sel still 2. The painted highlight and the row zone come from the same index each frame and Enter looks up the zone of the highlighted visible row, so the action always matches what is highlighted. No wrong data acted on. Edge: selected row scrolled out of view makes Enter do nothing, silently. Rated PROPOSAL.
- Timeline routine rows, debug symbol list, disassembly and memory views: single click acts. ux-principles 6.3 lists only the explorer and Find in Files as exceptions, so as written these are inconsistent. Judgment: disassembly and memory are viewers or editors (click places a cursor or edits), not selectable lists, and the timeline and symbol list act like cards or the explorer. Proposal: add one sentence to 6.3 naming viewers (disassembly, memory), the timeline and symbol lists as exceptions, or move the two lists to rowClicks. Not counted.

## Items

### B35-P1 PROBLEM (S) Stash double click applies without a question
Repro: repo with a stash and a modified main.asm, Stash tab, double click the row (gitPress twice within 80 ms). Evidence: main.asm became `<<<<<<< Updated upstream ... >>>>>>> Stashed changes`, git status `UU main.asm`, status text "Auto-merging main.asm". Enter does the same, and so does the Apply button, but a double click is what a mouse user does to look at a row. Uncommitted work now has markers and no Undo. Fix: double click and Enter on a stash row open the stash patch (like a commit row); Apply stays a button, or ask when the tree is dirty (names the files). Test: dirty tree, double click, file unchanged.

### B35-P2 PROBLEM (S) Palette: category and mid-title words outrank the exact title
Repro: EN palette ">build": rows "Build|Run Tests", "Build", "Build and Run". ">stop": "SID: Stop", then "Build|Stop". ">rebuild": "Music|Export Tracker Song and Rebuild" before "Rebuild Target". ">step": "Help|Next Step" before Debug Step Over. PL ">zbuduj": "Muzyka|Eksportuj utwór trackera i zbuduj" before "Zbuduj". Cause: p.match is "category title"; the category word and a word late in a title get the same WordPrefix band (rankCommands in palmodes.go) and the stable sort keeps registration order. Enter on the top row runs the wrong command. Fix: add a bonus when the title starts with the pattern and a larger one when it equals it (and compare a title start only, not the category). Test: ">build" first row is Build in EN, ">zbuduj" first is Zbuduj in PL, ">stop" first is Stop.

### B35-P3 PROBLEM (S) Disassembly current row text under 4.5
dock_panels.go (layoutDisasm) fills the PC row with tok().Selection and draws with pp.cols without setting pp.lit, so OnSelection is skipped. Raw numbers on Selection: TextSecondary 3.08 pagezero-dark, 4.05 gruvbox-dark, 4.10 c64; Changed (the ">" marker) 3.59, 3.68, 3.83; Symbol (label) 3.99 pagezero-light, 4.30 solarized-dark. Fix: set pp.lit to the row. Same residual by code in explorer dim names and the Find in Files file heading (look at them in the same change).

### B35-R1 PROPOSAL (S) Tags row action
Double click or Enter on a tag does nothing (probed: no job, no status, no tab). Suggest show the tagged commit (as History) or check it out into a new branch after asking.

### B35-R2 PROPOSAL (S) Dock selection reset
Reset d.sel for stack and coverage on a new stop (as history does) and clear it when the row count shrinks; let Enter without a visible selected row scroll it into view.

### B35-R3 PROPOSAL (S) Changes header double click
A double click on a section header stages or unstages everything. Staging is reversible, so only a note: consider expand or collapse on double click, keep stage all on the button and Enter.

## 200 % screenshots (Polish, 800x630 dp)

Viewed: Pagezero Light History tab (commit list, files, diff, buttons) and Solarized Light Changes tab (section headers with Dodaj wszystko buttons, commit box, Zatwierdz i wypchnij, Amend). No clipping, overlap or overflow; long commit refs end in an ellipsis. Rendered but not viewed: Branches, Tags, Stash, Submodules tabs in both themes, Solarized Light History, Pagezero Light Changes. Note: the harness swaps only the translator, the menu bar stayed English in the shots (harness artefact, not judged).

## Alt tap, Windows and Linux (code only)

menu.go altKeys: Alt press sets altDown unless Ctrl or Shift is held (AltGr), Alt release focuses the bar only when no other key came between; any other key clears the flag. Logic is sound. Unverified edges: Alt plus mouse click (no key event, so release may still focus the bar), and Alt+Tab to another window (release goes elsewhere, flag stays until the next key, harmless). Not run on another OS.

## Dialog Tab rings (1.5 dialogs)

All the 1.5 questions found go through showModal (modal.go): Tab and Shift+Tab cycle m.sel over the buttons, Enter confirms the default, Escape cancels, covered by modal_focus_owner_test and modal_refocus_test. Local history Restore binary confirm (localhist.go:662) and Clear (785) use it. History Save As uses the OS save dialog, so no ring in the app. Binary reload questions and the release fallback were not opened individually.

## Not checked

- Submodules row double click (no submodule in the rig).
- Pixel-level contrast of rendered rows (token level and call sites only).
- Menu hot row, Problems and git rows by pixel; Variables grid, Bookmarks and Local history re-probed only through existing tests.
- Timeline and symbol list click behaviour by pointer (code judgement).
- Alt tap on a real Windows or Linux build; binary reload question and release fallback dialogs individually.
- Unviewed screenshots listed above; English at 200 %.
