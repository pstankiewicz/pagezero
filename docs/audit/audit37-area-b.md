# Audit 37, area B: UI and interaction (f27-int)

Status: partial (see Not checked). Branch f53-audit-b from f27-int (d638e9d0). Read-only audit; probes were temporary tests, deleted by exact name.

Method: contrast numbers of every token on Selection in all 7 themes (temporary test in internal/theme); code reading of all 24 allowlisted functions in onselection_guard_test.go; a 1393-query palette dump (every 3-letter prefix and whole word of every command title, EN and PL, plus the named queries) run on 55916099 and on HEAD and diffed; a Gio shaper probe of the new memory-editor PETSCII pieces at several scales.

## Key findings (read first)

Totals: BUG 1, PROBLEM 1, PROPOSAL 2.

1. B37-B1 BUG: memory editor PETSCII column, the f52 fix for the cursor cell splits the string into three `pp.text` pieces whose widths are exactly `n*d.cw`. d.cw is the rounded advance, so at some scales the piece is wider than its cell and the label truncates to an ellipsis. Probe: at PxPerSp 1.0 (cw 7, true advance 7.21) and 2.0 (cw 14, true 14.4) every piece width 1..15 truncates; at 1.1 to 1.75 and 2.5 none does. The cursor cell then shows an ellipsis and the characters before it lose their last glyph. 1.0 is Windows at 100 percent, 2.0 is a Retina Mac.
2. B37-P1 PROBLEM: palette menu browsing and core lift reorder 108 of 1393 queries at the top row, 58 where the old top row was a title start and the new one is not. palCoreWord (104) is above palTitlePrefix (96), so a word in a File/Edit title beats a title that starts with the pattern. No row is lost (result counts identical in all 1393 queries).
3. B37-R1 PROPOSAL: guard test has holes (a function with any OnSelection call counts as lifted; fills are found by text patterns).
4. B37-R2 PROPOSAL: non-Windows/Mac key label for Super is "Meta+".
5. Audit 36 B re-check: all 6 contrast items and Rewind and Submodules FIXED; palette browsing partly (see P1).

## Audit 36 B re-check

- B36-P1 Preview selected rows: FIXED (dim, plain, numc go through OnSelection when selected; caret row half alpha keeps plain colours).
- B36-P2 Settings value: FIXED (selected row lifts TextSecondary). Extra tools state: FIXED (col lifted when i == x.sel). SID HVSC row: FIXED (OnSelection(Accent)). sid_kbd held key: FIXED (key and label lifted; outline frame is Selection on Chrome, non-text). Memory editor PETSCII cursor cell: colour lifted, but see B37-B1 (new defect in the same code).
- Token contrast on Selection, all 7 themes (raw): Text min 4.98 (solarized-light), so every Text, TextSecondary lifted and Accent lifted pass because OnSelection ensures 4.5 (TestOnSelectionContrast passes). Raw worst: GutterText 1.61, Error 2.77, TextSecondary 3.08 (pagezero-dark).
- B36-R1 Rewind: FIXED. Row is listRow: click selects, double click and Enter restore (test TestRewindRowsSelectOnClickRestoreOnDoubleClickOrEnter).
- B36-R2 Submodules: FIXED. Enter and double click call gitSubmodulesAsk, a question naming N, default Cancel. No-op at N=0.
- B36-R3 palette browsing: PARTLY. ">git" Commit, Fetch, Pull, Push, New Branch; ">file" New File, Open File, Save, Save As, Close Tab; ">edit" Edit Data..., Edit Snippets, Cut, Copy, Paste; PL ">plik" Plik skrótów klawiszowych, Nowy plik, Zapisz, Zakończ, Nowy projekt. ">debug" unchanged (Debug to Cursor, Debug Panel: ...). ">rec" Open Recent first, ">next" Find Next, Add Next Occurrence, then Next Step. But see P1.

## Guard allowlist review (selectionFillAllowed, 24 entries)

Read every function. None draws text under 4.5:1 on a Selection fill in any theme. Notes:
- binview drawHexRow, petscii layoutPetPicker, newproject npExpList, exwin layoutExamples and layoutExamplesDD, encwin layoutEncyclopedia, routineswin layoutRoutines, vars_panel varsBody, tabswitch layoutMRUSwitcher, flow_panel flowLane, music chip (on: Text), menu layoutMenuBar and layoutPopup (enabled rows only, shortcut lifted), sid_panel bar (label Text): all draw tok().Text (min 4.98). OK.
- dock_panels layoutDisasm and dock_rows listRow: set pp.lit, so dockPainter.text lifts every column. OK.
- gitpanel_view gitLayout* (6 listed): text goes through the closure that lifts on gp.selRow, and each sets selRow when it fills. OK.
- dock_groups layoutPanelRow: Selection pill behind the active tab, text Text. OK.
- dock_regs layoutRegsTitle: Selection only on pointer hover behind a TextSecondary chevron icon (3.08 pagezero-dark, icon needs 3.0). Passes narrowly, not text.
- sid_player sidDrawScope: Selection is a 1 px centre line. OK.
All 24 are correctly listed. The comments "reviewed in audit 36" are the only reason text, so the list does not say which colour each uses; B37-R1.

## Palette diff, 55916099 vs HEAD

1393 queries (EN and PL). Counts of results identical in all: no row lost. Top-8 sets changed in 53, order in 159, top row in 108 (many are intended: ">git", ">next", ">rec", ">all" now Select All instead of Allocate Variables).
Worse (a title start replaced by a File/Edit word):
- EN ">select" and ">sel": Find: In Selection first, Select All second (was first). PL ">zaznacz", ">zaz": Szukanie: w zaznaczeniu first, Zaznacz wszystko second.
- EN ">sav": Play Saved Macro first, Save second; ">save": Play Saved Macro third (before Save All).
- EN ">rep" and ">replace": Undo Last Replace or Rename in Files before Replace; ">ren": same before Rename Symbol. PL ">rep" fourth.
- EN ">con": Show Context Menu before Continue (PL ">kon" same); ">o": Add Next Occurrence before Open File; ">word"/">wor": Find: Whole Word before Word Wrap; ">fol": Open Folder before Fold; ">pre": Find Previous before Previous Tab; ">abo": Add Cursor Above before About PageZero; ">dis": New Disk Image before Dismiss Notifications; ">tab": Close Tab before Table Generator; PL ">z", ">zap" Zapisz replaced by search or macro rows.
Named queries: `all`, `copy`, `paste`, `open`, `close`, `run` EN and PL fine, `build` EN second and fourth rows swap (Run Tests above Build and Run on Ultimate), PL same. `select`, `save`, `rep` see above.
Cause: constants palTitlePrefix 96 < palCoreWord 104 (palmodes.go); the comment says "just above a title start" but the code puts it above.

## Items

### B37-B1 BUG (S) Memory editor PETSCII cursor cell truncates at 100 and 200 percent scale
Repro: Memory tab, click a PETSCII character (edit mode on, ascii), Windows 100 percent or a 2x display. Evidence: dock_memedit.go layoutMemRow draws pr[:cur] in width cur*d.cw, the cursor glyph in width d.cw, pr[cur+1:] in (16-cur)*d.cw; dockPainter.text uses Exact constraints, MaxLines 1, Truncator "…". d.cw = (w100+50)/100 (dock.go measure): scale 1.0 w100=721, cw=7, w1=8; scale 2.0 w100=1441, cw=14. Shaper probe with MaxWidth cur*cw: FlagTruncator set for cur 1..15 at scales 1.0 and 2.0, none at 1.1, 1.25, 1.33, 1.5, 1.75, 2.5. Not confirmed by pixels (shaper probe on the same parameters). Fix: draw the pieces with a width that has slack (draw each piece at its start x with width (n+1)*cw, or measure with monoW), or paint the cursor glyph over the full string; add a test that asserts no truncator at scales 1.0 and 2.0. The earlier single string had one cell of slack, which is why it never showed.

### B37-P1 PROBLEM (S) Palette core-word lift outranks a title start
See "Palette diff". Fix: palCoreWord below palTitlePrefix (for example 90) and accept that ">rec" lists Record* first, or lift only when no title starts with the pattern; add the queries `select`, `sav`, `rep`, `con`, `zaznacz` to TestPaletteCategoryBrowsing.

### B37-R1 PROPOSAL (S) Guard test coverage
onselection_guard_test.go counts a function as lifted if "OnSelection" appears anywhere in it, so a function that lifts one text and not another passes (menu layoutPopup, newproject layoutNewProject were checked by reading: fine today). Fills are found by the substrings "ill", "bg =", "c = ", "box(" next to ".Selection"; `c := st.Selection` style or a variable holding the colour is missed (preview.go:821 is one, and listfocus.go listSelection is another path, Editor.Selection, which is excluded on purpose and was not reviewed). Fix: list the colours per entry, or a pixel-level token test.

### B37-R2 PROPOSAL (XS) "Meta+" label
FormatKey (ide/keymap.go) writes "Meta+" for Super on Windows and Linux. No Windows or Linux binding uses it today (probe of both presets: no Ctrl+Alt and no Super/Command binding, so no AltGr clash with Polish letters). Only matters for user keymaps; Windows says "Win", Linux "Super".

## Fresh sweep

- Toasts beside dialogs: every modal dialog registers its box in toasts.dlg (settings, tools, xtools, examples, new project, routines, relative form, modal question); dialogOpen lists the same set. Encyclopedia is a bottom panel, not a dialog (not in the list on purpose). Existing test covers tool dialogs at 480 px. No gap found by reading; settings and xtools at small heights not probed.
- Edit undo state: canStep covers disk, binview, graphics, text and the Effects editor. When the Effects tab of the music panel is up, Edit > Undo and its state follow the Effects editor even if a code tab has the keyboard (documented in the comment, key path covered by TestSFXUndoRedoKeys). Whether Ctrl+Z in a focused code editor then goes to the code or to the effects was not probed.
- Copy Message (Problems row menu): panelCopy copies problemMessage(p) in the window language, without file and line; Copy All uses rowText (location, message, tool). Status says "Message copied". Read only; the clipboard cannot be read headless.
- Windows and Linux key names: FormatKey non-Mac gives Ctrl+Alt+Shift+Meta order; Alt tap is off on darwin only. Bindings: see R2. petscii_keys_on text says "Alt+letter" on every OS (Option on a Mac); not counted.
- Variables grid: not probed.

## Not checked

- Pixel rendering of any row (token numbers and shaper widths only).
- Variables grid by pointer; Raster timeline, Frame X-ray, SID HVSC 500 ms double click.
- Ctrl+Z routing between code editor and open Effects tab.
- Toasts beside Settings and Extra tools at 480 px high.
- The 357-query set of audit 36 was replaced by a larger set of 1393 queries; results of 36 not reproduced line by line.
