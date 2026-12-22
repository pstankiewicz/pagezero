# Audit 60B: visual UX of editing and help

Scope: code editor (gutter, hover, completion, find bar), Problems, Find in
Files, References, Bookmarks, Local history, Git panel, F1 help panel,
Encyclopedia, Examples, Routines, Tutorials, BASIC assistant output, memory
map. Method: headless screenshots (dark and light, English and Polish, 1280,
900, 600 and 420 wide) read by eye, then the source. Screenshot names are
the files the shot tests write with `PZ_SHOTS` (not committed). Rules cited
are the sections of `docs/ux-principles.md`.

Items marked "verify" are read from a screenshot only and not confirmed in
code.

## Broken or wrong

### V60B-B1 (high) Tutorial chooser: title overlaps the "Choose folder..." link
- Screens: `tutchooser-en`, `tutchooser-pl` (tutorial panel, "Choose a
  tutorial"); same in `pagezero-dark-*-tutorial-*`.
- The row title is drawn at full width and the "Choose folder..." link is
  drawn at the same height on the right. Long titles ("Your first project: a
  sprite, a tune and the Debugger", "Assembler: border flash, raster bar,
  sprite, debugger") run into it, and the link text is cut ("Choose folde...").
  This is the first thing a new user sees in Help > Tutorials.
- Where: `internal/ui/tutorial.go:595-612` (`text(pad, y, in.Title ...)` has no
  width limit, the link rect is `size.X-pad-pw`).
- Rule: 5.3 (long rows end with an ellipsis, never a hard clip or overlap).
- Fix: draw the title with max width `size.X-2*pad-pw-gap` (wrap to two lines
  if needed), or move the link to the cue line under the title.

### V60B-B2 (high) Build errors are not underlined, but the hint says they are
- Screens: `errors-en-1280` (light and dark), `problems`.
- After a failed build the Problems panel lists `main.asm:12:13` and
  `main.asm:20:9`, but the editor shows no underline and no gutter marker on
  those lines. Squiggles come only from LSP, the save check and the BASIC
  assistant (`lspSquiggles`). The guide text promises "problems are
  underlined and listed in the Problems panel".
- Where: `internal/ui/lsp.go:287-294`; text in `en.toml:3572`
  (`guide_next_build`).
- Rule: 3.1 and 5.4 (feedback where the user looks), 2.5.
- Fix: also feed build diagnostics of the open file into `lspSquiggles` (and a
  gutter dot), cleared on the next build; or change the text. Verify with a
  real ACME build, the shot used a fake build result.

### V60B-B3 (medium) Find in Files summary says "1 files"
- Screen: `findresults-en` ("14 matches in 1 files").
- Where: `internal/ui/findfiles.go:186`, `en.toml:2481-2482,2486`
  (`findfiles_summary*`, `findfiles_confirm`).
- Rule: 2.2 (plural forms through the shared helper). Polish text is fine.
- Fix: use the plural helper in English too ("1 file"; also "1 match").

### V60B-B4 (medium) Hover card clips its first line
- Screen: `hovera-en` (hover on `$d020`): "BORDER = $D020 · 53280 ·
  %1101000000010000" is cut at the card edge without an ellipsis, so the
  binary value is lost.
- Where: `internal/editor/view/hover.go:221-249` (box width = rune count x
  regular advance, but line 1 is bold and wider).
- Rule: 5.3.
- Fix: measure each line with its own font weight, or clip with an ellipsis.

### V60B-B5 (medium) Examples preview shows raw README text, English only
- Screens: `pagezero-dark-en-1280-examples`, `...-pl-900-examples`.
- The right pane prints the example's README as plain text: a leading
  `# Raster bar` (the title again), backticks around `$d012`, "What it
  teaches:" and "Things to try:" lists with en dashes. In Polish the title and
  summary are translated, the body stays English.
- Where: `internal/ui/exwin.go:608-710` (`examples_readme`, drawn line by
  line), `internal/examples/data/*.txt`.
- Rule: 2.1 (Polish locale), 5.1 (shared prose/markdown renderer exists:
  `drawProseRow` is used by Encyclopedia and Routines).
- Fix: render the README through the prose renderer (headings, code spans,
  lists), drop the duplicate `# title`, and ship Polish readmes or show the
  "English only" note.

## Confusing or inconsistent

### V60B-P1 (high) Panels have different close controls
- Screens: `problems-en-1280`, `help-en-1280`, `git-*`, `bookmarks-en`,
  `refs-en`, `encyclopedia-en-1280`.
- Git, Bookmarks, References, Local history, Find in Files and the tutorial
  have an X at the top right. Problems and the F1 help panel have none; the
  Encyclopedia has a "Close" text button; the help panel has an
  "Encyclopedia" button where the X would be. The user has to know the
  toggle key or the View menu.
- Where: `internal/ui/panel.go` (header), `internal/ui/helppanel.go`,
  `internal/ui/encwin.go`.
- Rule: 5.1, 5.5, 6.1.
- Fix: one panel header component: title, optional actions, X with tooltip
  "Close (key)". Encyclopedia gets the X too.

### V60B-P2 (high) Problems header: fake checkbox, no severity icons, counts differ
- Screens: `problems-en-1280`, `basic-problems` (dark and light).
- "[ ] Tests only" is plain text with brackets, not a checkbox (the tutorial
  panel has a real one). Rows start with the words "error", "warning",
  "info" in colour only, no icon, while the status bar uses Lucide icons for
  the same severities. The header counts "Errors: 2 Warnings: 1" and leaves
  out Info, so "Problems" lists 4 rows and the header adds up to 3.
- Where: `internal/ui/panel.go:365-380` (`mark := "[ ] "`).
- Rule: 5.1 (shared kit and Lucide), 5.4 (one term/look per thing).
- Fix: use the kit checkbox, put the same severity icons in the row, and add
  the info count (or say "Problems: 4").

### V60B-P3 (medium) Tutorial: "Tutorials" button and "Next" semantics
- Screen: `tutorial-en`.
- The bottom row is "Next | Insert solution | Tutorials". "Tutorials" gives
  no hint that it leaves the current tutorial for the list. "Next" looks
  active while the step check ("A line with PRINT ... Finish the line with
  Enter") is not done, so there is no sign of which is the main action. The
  checklist item and its hint are two grey lines with no icon.
- Rule: 3.5, 5.4.
- Fix: label "All tutorials" (or a back arrow icon with tooltip), disable or
  de-emphasise "Next" until the check passes, show a check icon when done.

### V60B-P4 (medium) Gutter: two unlabelled number columns and a lot of blank space
- Screens: `editor.png`, `main-1280`.
- Cycles and bytes appear as bare numbers ("2 1", "6 3") with no header,
  only on instruction lines; for a data-heavy or comment-heavy file about 130
  dp of the gutter is empty. A new user cannot tell what the numbers mean
  (the tooltip is only on hover).
- Where: gutter drawing in `internal/editor/view` and the "asm info" toggle
  `CmdViewAsmInfo`.
- Rule: 1.1, 8.1, 5.5.
- Fix: collapse the columns when the visible lines have no data, and add a
  small header ("cyc  B") or a one-line explanation in the View menu entry.

### V60B-P5 (medium) Dim `$080D` / `$0801` after code on label lines
- Screens: `git-changes`, `find-en-1280` (`start sei  $080D`).
- A dim address appears right after the instruction of a labelled line. It
  looks like part of the source and has the same grey as the debugger's
  inline values (`A=$FF`), which says something else.
- Where: `internal/ui/inlay.go`, `inlinevals.go`.
- Rule: 8.1, 5.4.
- Fix: give inlay hints a distinct style (italic, smaller, or a `=` prefix)
  and a tooltip, or show the address only in the gutter.

### V60B-P6 (medium) Debug inline values crowd comments
- Screen: `debugger.png`.
- While paused every line shows `A=$FF X=$03 ... nv-BdizC` after the code and
  comments, which pushes a long comment ("border shows the time we use
  BORDER=$03") into the values. No way to tell from the editor how to turn
  it off.
- Rule: 5.3, 1.1.
- Fix: put values right-aligned in a column, or only on the current line and
  hovered lines; add a toggle in View > Inlay hints.

### V60B-P7 (medium) Gutter dots for BASIC findings ignore severity
- Screen: `basic-problems` (dark).
- Line 6 (warning) and line 7 (error + info) both have the same yellow dot;
  line 4 (an error) has none. Colour and presence do not match the Problems
  list.
- Rule: 5.4, 3.1. Verify in `internal/ui/assist.go:185-234`.
- Fix: one dot per line coloured by the worst severity; error lines always
  get a dot.

### V60B-P8 (medium) Several panels open at once squeeze the editor to 3 lines
- Screens: `localhist-en`, `refs-en`, `tutchooser-en` (stacked bookmarks,
  Find in Files, References, Local history).
- Each command opens its own panel and they stack; the editor is left with
  about 100 dp. The app closes one with a status line ("Not enough room for
  Local History: closed References to make space"), which is easy to miss and
  closes work the user just did.
- Rule: 3.3, 3.4, 5.3.
- Fix: put these results panels in one tabbed bottom panel (Problems, Search,
  References, Bookmarks, History), and keep the editor at a minimum height.

### V60B-P9 (low) Tutorial chooser footer is clipped, selection ring around row 1
- Screens: `tutchooser-en/pl`: "A tutorial works in its own new folder; your
  projects are n..." is cut by the panel edge; the first row has a strong
  rounded focus ring on open (focus is on the list, before any key).
- Rule: 5.3, 6.2.
- Fix: wrap the footer; draw the ring only after keyboard use.

### V60B-P10 (low) F1 help panel: duplicated header lines, no close, cut row
- Screen: `help-en-1280`.
- Title "Memory cell: $D020 EXTCOL", then "$D020 · 53280 · EXTCOL · VIC-II",
  then "I/O area · EXTCOL": the name is said three times. The editor above is
  cut mid-line at the panel edge.
- Fix: one header line, then the facts; see also V60B-P1.

### V60B-P11 (low) Completion popup mixes symbols and snippets, English in Polish
- Screens: `complete-en`, `q-pagezero-light-pl-complete`.
- `irq` shows "snippet: Raster interrupt setup sei / lda #<irq / sta ..." in
  both locales (the word "snippet:" is not translated; the snippet title is
  English in Polish). Entries have no kind icon, so label, constant, snippet
  look alike. `$d0` offers nothing ("No completions here" in the status bar)
  although the register names are known.
- Where: `en.toml/pl.toml:4703` (`snip_detail`), `internal/ui/snippets.go`.
- Rule: 2.1, 5.1 (Lucide kind icons), 8.1.
- Fix: kind icon per entry, snippets after symbols, localised titles, and
  complete `$D0xx` with C64 register names.

### V60B-P12 (low) Git panel
- Screens: `git-changes`, `git-branches`, `git-history`.
- Tabs and Fetch/Pull/Push/Refresh are text only, no icons; the disabled
  buttons (Switch, Merge..., Rebase..., Cherry-pick..., "More") give no
  reason in the screenshot (hover reason not verified); an empty 40 dp strip
  sits under every button row; the commit box has no staged count or message
  length hint; the history diff pane draws `--` and `-0,0` with long
  dash-like glyphs (`diff −−git`), unlike the editor's diff tab.
- Rule: 1.5, 5.1, 5.4.
- Fix: Lucide icons on Fetch/Pull/Push, tooltip reasons for disabled buttons,
  remove or label the empty strip, use the editor font in the diff pane.

### V60B-P13 (low) Hyphens look like long dashes in the UI font
- Screens: `encyclopedia-en-1280` ("VIC-II", "built-in"), `examples-*`.
- Sources use ASCII `-`; the proportional font draws it long, so "VIC-II"
  reads as "VIC–II". Verify against the font (check the glyph or add a
  hyphen fallback).
- Rule: 5.1.

## Improvements

### V60B-R1 Find bar toggles lack visible names
`Aa`, `W`, `.*`, "In selection", "Keep case" sit as small buttons with no
on/off state visible in the shot (screen `find-en-1280`). Add tooltips with
the key, a pressed state, and rename "Keep case" to "Preserve case".
Rule 5.5, 1.2.

### V60B-R2 Routines: text wall
Screen `routines-en-1280`: description, "Entry points", In/Out/Changes are
one grey block with no spacing; function names are not set apart. Use the
prose renderer (bold entry name, a code face for names, bullets).
Rule 5.1. The hint line shows Ctrl+F/Ctrl+D/Ctrl+V on macOS (by design, as
Option types characters here); say so in the manual.

### V60B-R3 Empty states with a command
Problems and References empty states should offer the command ("Build ·
F5"). Bookmarks panel rows show `src/main.asm:15` then a far-right preview;
put the preview next to the path and show the name first when given.
Rule 3.5.

### V60B-R4 Hover for mnemonics
Screen `hoverb-en`: hover over `lda` shows nothing, the Encyclopedia and F1
know the opcodes. Show mnemonic, mode, bytes, cycles and flags. Rule 8.1.

### V60B-R5 F1 with nothing at the cursor
Screen `help-narrow`: the only feedback is "No help for what is at the
cursor." in the status bar. Show a short toast or open the help panel with
a search box. Rule 3.1.

### V60B-R6 Git status rows
Staged/untracked rows use bare letters (`M`, `?`) with colour only; add
icons and tooltips ("Modified", "Untracked"). Rule 5.5, 5.2.

### V60B-R7 Hint toasts during work
The "Build it with Cmd+Shift+B" toast shows over the Git panel and the
Routines dialog, where it is irrelevant. Hold hints while a modal dialog or
the Git panel has focus. Rule 3.3.

## Order of fixing
1. B1, B2, P1, P2 (seen in the first 10 minutes).
2. B3, B4, B5, P3, P7.
3. P4 to P6, P8, P11, then the rest.
