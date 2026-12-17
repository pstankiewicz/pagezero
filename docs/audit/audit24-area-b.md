# Audit 24, area B: re-check of audit 23 B (question focus, dialog Tab ring), ring failure modes (f27-int)

Status: complete (see Not checked).

Method: branch f40-audit-b from f27-int. Throwaway probes (deleted before the commit) in the test harness with real key events (Tab, Shift+Tab, Return, Space, Escape, typed text, mouse clicks), a temp settings folder, EN and PL, light (pagezero-light) and dark (pagezero-dark), 600x700 and 1280x700. Shots looked at (Examples dark PL, Tools light EN, New Project light PL, Tools no match PL, Examples no match dark, Encyclopedia no match dark, New Project after a click).

## Key findings (read first)

Totals: BUG 0, PROBLEM 3, PROPOSAL 1.

1. Audit 23 B: B23-P1 FIXED for the Find in Files bar, Settings, Tools, Examples and Encyclopedia (Git commit field not driven). B23-P2 FIXED, B23-P3 FIXED, B23-N1 FIXED. Regressed: none.
2. B24-P1 PROBLEM: the find bar cannot be walked by keyboard: Tab does nothing, the replace field, the file filter and the Replace in Files button are mouse only.
3. B24-P2 PROBLEM: Tools with a filter that matches nothing: the empty-list text overlaps the description, and the buttons still act on the hidden selection.
4. B24-P3 PROBLEM: Examples with a search that matches nothing: Show source, Open as Project and Run stay enabled and give no feedback.
5. Ring failure modes: no trap, no leaked letters, no stop on invisible or disabled controls found.

## Re-check of audit 23

- B23-P1 (a question over the Find in Files bar sends keys to the editor): FIXED. Replace in Files with a result list, then the question answered No (Tab, Enter), Escape and Yes (Enter), EN and PL. After each, the bar is open, the find field has the keyboard, and typed "ZZ" went into the find field ("ZZrts"), not the file. After Yes the replacement was applied and the keyboard still stayed in the bar. The replace field case could not be driven: no key reaches it (B24-P1).
- Question over Settings, Tools, Examples (Escape closes the question only): FIXED. Typed text goes nowhere into the file while the dialog is open (Settings and Examples keep it in the dialog's own field state), a second Escape closes the dialog, and then typed text lands in the editor.
- Question over the Encyclopedia: FIXED. Typed "fa", question, Escape: search field keeps the keyboard, "Q" lands in the search field, not the file. The Git commit message field was not driven (see Not checked).
- B23-P2 (Examples buttons have no key): FIXED. Tab order search, Machine, Language, Topic, Show source, Open as Project, Run, Close, then wraps; Enter and Space press each (the generic ring test and a probe walk agree), EN and PL.
- B23-P3 (Tools and Emulators Tab never leaves the filter): FIXED. Order: filter, path box, Use this path, Install with Homebrew, Locate, Open Homepage, Check Again, then wraps. Typing in the path box works. Ring visible on Open Homepage (light shot).
- New Project (Name, Browse, Create, Cancel), Routines (search, zero page field, Syntax, Show code, Add, Insert, Close), REL form (3 fields, Create, Cancel), record editor (field, Previous, Next, Write, Close) and Encyclopedia (search, Tag, Insert at cursor, Open step as project, Run step, Close): FIXED. Tab order equals reading order, EN and PL, 600x700 and 1280x700. Ring seen on Examples "Open as Project" (dark PL), Tools "Open Homepage" (light EN), New Project "Cancel" (light PL).
- B23-N1 (Encyclopedia kept the old entry after "Nothing found."): FIXED. The right pane also says "Nothing found." (dark shot).
- Tool dialogs (Table Generator and the others): covered by the generic ring test (TestEveryToolDialogButtonIsInTheRing) which I ran; not walked by hand.

## New items

### B24-P1 PROBLEM (M) The find bar has no keyboard path to the replace field, the file filter or the Replace in Files button
Open Find in Files with Replace (`openFind(true, true)`) or Replace in a file. Tab and Shift+Tab, 8 presses each way: the keyboard stays in the find field (driven; an editor field keeps Tab). The flag `focusRep` in find.go is only ever read, never set, so no command moves the keyboard to the replace field. The file filter (glob) field, the "Replace in Files" button (its command has no key) and the Replace button are reachable by mouse only. A keyboard-only user cannot type a replacement text. ux-principles 6.1 (everything a mouse can do, the keyboard can do), 6.2. Fix: Tab and Shift+Tab walk find, filter, replace, then the buttons, with the shared dlgRing; or at least Cmd+H focuses the replace field. (The bar is not a window, so the generic ring test does not see it.)

### B24-P2 PROBLEM (S) Tools: a filter with no match overlaps the description and leaves live buttons
Type "zzzzqq" in the Tools filter (EN and PL, 600x700). The list empties and "Żadne narzędzie nie pasuje do filtra" (EN equivalent) is drawn on top of the first line of the old description ("Emulator do uruchamiania…"): two texts overprinted (shot). The details of the hidden selection (VICE x64sc) stay, and Install with Homebrew, Locate and Open Homepage stay enabled and act on it: Open Homepage opened the VICE page for a tool that is not shown. Fix: with no match clear the selection and the details (the Encyclopedia did this in B23-N1), disable the buttons with a reason. ux-principles 3.5, 5.3.

### B24-P3 PROBLEM (S) Examples: with no match the action buttons stay on and do nothing
Search "zzzzqq": the list says "No example matches." but Show source (shot: "Show README"), Open as Project and Run keep their enabled look and are Tab stops. Enter on Open as Project and Run does nothing (no question, no status, no new tab); Show source flips to the source view of nothing. ux-principles 1.5 (a disabled command says why), 3.1. Fix: dim the three buttons while nothing is selected and drop them from the ring.

## Fresh: ring failure modes

- Trap: for Examples, Tools, New Project, Routines, REL form, record editor and Encyclopedia, EN and PL, 14 Tab presses (wrapping), then 2 more, then Escape: every one closes. Escape also closes with the ring on a button.
- Typed letter with the ring on a button: "Q" after 2 Tabs in each of those dialogs did not change the open file, and did not reach the editor behind. Tools and Examples closed by Escape then take typed text in the editor (focus returned).
- Disabled or invisible stops: with no match in Routines the Add, Insert and zero page field stops disappear (right); in Examples and Tools they stay (B24-P2, P3). No stop on an invisible control found elsewhere.
- Mouse after the ring: in New Project, ring on Cancel, click on the Name field and on a list row: the dialog stays open, no text goes to the file, the ring stays on the parked button after a click on a list row (the keyboard is still there, so it is consistent) and moves to the clicked field after a click on a field. No failure.

## Checked, no issue

- Ring visible in light and dark at 600x700 and 1280x700 (shots above); the focused button shows a clear outline, also next to the primary (filled) button.
- Polish labels fit in the button rows at 600x700 (Examples, Tools, Routines, New Project).

## Not checked

- Git commit message field with the "Save N files before commit?" question (needs a git setup; the generic owner restore is the same code as the passing cases, but not driven).
- The table, gradient, text, scroller and calculator dialogs by hand (only the generic ring test, which passes); Find in Files result list by keyboard; Settings Tab walk.
- Windows and Linux key names; screen readers; 200 % scale; 420 px width.
