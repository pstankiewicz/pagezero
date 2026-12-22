# Audit 58: UX of the editor, areas audit 57 did not probe

Scope: the "Not probed" list of audit 57 (key routing against focused widgets, panels, themes,
splitters, Settings, toasts). Branch f100-audit58 from f28-int (36f520c4). Read-only: no product
code changed; the probes (`zz_probe58_*_test.go`, router-level input through the headless
harness, and a theme-contrast script over `theme.All()`) were deleted before the commit.
The host is macOS, so Windows/Linux-only code (`altKeys`, `vimAlt`) was judged by reading and by
calling the function the key reaches directly. Findings of audits 56 and 57 are not repeated.

Probed and fine:

- No two bindings share a chord in any preset (VS Code, JetBrains) on macOS and Windows/Linux; no
  global binding uses Ctrl+Alt (AltGr on Windows), so Polish AltGr letters do not fire commands.
- The global bindings that a text field could need are only F-keys, Ctrl/Cmd+letter commands with
  no text effect, and Ctrl+Tab. Every modal dialog (Settings, New Project, Examples, Routines,
  Tools, the question box) drops all window commands, so typing in their fields is safe.
- Folding (`Cmd/Ctrl+Shift+[` and `]`) and multi-cursor chords are `Local` bindings; no global
  chord collides with them.
- Vim mode: `vimForward`, `vimShift` and `vimAlt` run after the modal check, so they never act
  behind a dialog; the Cmd chords of macOS are not touched by Vim.
- Git, References, Bookmarks, local history and Problems panels each use one area for the whole
  list (Press, Scroll), not stacked row areas, so the wheel works over every row. Git asks before
  discard, branch delete, tag delete and stash drop.
- Find bar at 640x480 dp: the layout works in dp and `TestFindBarNarrowNoCut` covers 420 to 800 dp
  wide in both languages, so 200 % scale on the minimum window is covered.
- Toast stack: waits, compacts or moves for a dialog (`toast.go:600-640`); no stacking problem found.
- Focus ring (`Focus`) meets 3:1 on every surface in every theme (lowest: solarized-light 3.69 on
  Base).

## Totals

- BUG: 2
- PROBLEM: 6
- PROPOSAL: 3
- Data loss: none found (B2 below can run a menu command behind a dialog; the command asks first
  when it is destructive)

## BUGs

### U58-B1 (BUG, medium) - tapping Alt (Windows, Linux) gives the keyboard to the menu bar behind a dialog

- Where: `internal/ui/shell.go:443` (`s.altKeys(ke) || s.mruKey(ke)` run before the modal check on
  `:446`); `internal/ui/menu.go:899-916` (`altKeys`) and `:682-694` (`focusMenuBar`, no check for an
  open dialog or the palette).
- Evidence (probe: Settings open, search "theme" typed, `focusMenuBar()` called, which is what a
  tap of Alt does): `s.menu.hot == 0`, the menu tag holds the focus while `setd.open` stays true.
  Down then opens the File popup behind the dialog (`s.menu.pop != nil`) and Enter ran the first
  item behind the dialog (`pop` closed, no visible effect in the dialog). The Settings search box
  has lost the keyboard and nothing on screen says so. The tap needs no other key: Alt+Tab to
  another window and back, or Alt used as a modifier in a game controller overlay, is enough.
  Not reproducible on this host (macOS skips `altKeys`); the call is the one the tap reaches.
- Rule: 6.1 (dialogs: Enter confirms, Escape cancels; the keyboard stays in the dialog), 6.2.
- Fix: in `focusMenuBar` (or before `altKeys` in `handleKeys`) return when `s.modal != nil`,
  `s.setd.open`, `s.np.open`, `s.exw.open`, `s.rw.open`, `s.xt.open`, `s.td != nil`, `s.pal.open`
  or `s.enc.open`; reuse one `dialogOpen()` helper for this and the modal check. Add a test that
  taps Alt with each dialog open (set `runtime.GOOS` by a test variable like `optionTypesOS`).

### U58-B2 (BUG, medium) - Left/Right in the Settings search change the selected setting

- Where: `internal/ui/settings_dialog.go:1060-1077` (the `NameLeftArrow/NameRightArrow` case runs
  `settingsStep` even when a search text is typed; only Space is guarded by `st.query != ""`).
- Evidence (probe, `ringHarness`, Settings opened, "theme" typed, rows = Appearance title + Theme):
  Right changed the Theme value from "Follow system" to "PageZero Dark" while the search text was
  still "theme"; the whole window repainted in the new theme. The search is a text field to the
  user (it shows the text and a caret), where Left/Right move the caret. The search has no caret
  movement at all: no Home/End, no Delete, no Cmd/Ctrl+V paste (no filter for them at `:997-1000`),
  no Cmd/Ctrl+Backspace; only Backspace works.
- Rule: 6.1 (arrows move in lists, but a text field keeps its own), 1.2, 4.1 (a stray key changes a
  persistent setting, and for Language or Theme with no Undo).
- Fix: while `st.query != ""`, Left/Right do nothing (or move a real caret); keep Up/Down and
  Enter on the rows. Add Cmd/Ctrl+V and Cmd/Ctrl+Backspace (clear) to the search, or replace the
  hand-made text with the shared field (`kit.LineEditor`) as the HVSC search does.

## PROBLEMs

### U58-P1 (PROBLEM, medium) - four splitters have no keyboard way, only the dock bar has

- Where: `internal/ui/widgets.go:251-290` (`splitter.drag`: an `areaS` with Press/Drag/Release, no
  focus, no key filter); users `shell.go:556` (explorer width), `sid_panel.go:554` (SID panel
  height), `tabsview.go:63` (vertical split of editor groups) and `:76` (horizontal split).
  The dock bar (`dock_split.go:61-80`) does take focus and Up/Down.
- Evidence by reading: the `btnSem` label gives a screen reader a button named "splitter" that no
  key can operate; Tab never reaches it. Also none of the four, nor the dock bar, cancels a drag
  with Escape (the size is applied live and a `Cancel` is treated like a `Release`, `:81`).
- Rule: 6.1 (everything a mouse can do, the keyboard can do), 6.4.
- Fix: give `splitter` a focus tag and Left/Right (Up/Down) with Shift for a bigger step, as the
  dock bar has; commands `view.explorerWider/Narrower` are an alternative. Optional: Escape during
  a drag restores the start size.

### U58-P2 (PROBLEM, medium) - syntax colours on a selection fall below 4.5:1 in the default theme

- Where: `internal/theme/themes.go` (editor `Selection` is opaque); `TestContrast` checks only
  `Plain/Selection` (`internal/theme/theme_test.go:117`), `UsedPairs` the same (`pairs.go:79`).
- Evidence (computed from the theme values, WCAG ratio; text kinds drawn over `Editor.Selection`):
  pagezero-dark (the default): Comment 2.81, LineNumber and Error 2.77, Keyword 3.01, Opcode 3.75; pagezero-light worst 3.75 (Label); c64 worst 3.28; gruvbox-dark worst 3.09;
  nord worst 3.86; solarized-dark worst 4.20; solarized-light worst 4.43. Over the stopped-line
  fill (`Editor.Exec`) the worst are pagezero-dark 3.24, gruvbox-dark 3.29, c64 3.39, nord 3.62,
  solarized-dark 3.85, solarized-light 4.11, pagezero-light 3.93. A selected comment in the
  default theme is hard to read. Kinds checked: all 13 `syntax.Kind`.
- Rule: 5.2 (every used pair in every theme meets contrast).
- Fix: add every `Kinds[k]` over `Selection` and over `Exec` and `ExecDrive` to `TestContrast` and
  `UsedPairs`, and tune the selection fills (or darken/lighten the kinds on them) until AA holds.

### U58-P3 (PROBLEM, low) - disabled text is below 3:1 and unreadable on hover in several themes, and Solarized selections are almost invisible

- Where: `internal/theme/themes.go` (`TextDisabled`, `Selection`, `Border`); `pairs.go:28` leaves
  disabled text out on purpose ("WCAG does not ask contrast of what cannot be used").
- Evidence (computed): `TextDisabled` on Raised/Overlay: nord 2.05, pagezero-light 2.09/2.42,
  solarized-light 2.33/2.48, solarized-dark 2.42, pagezero-dark 2.48/2.55; on Hover (a disabled
  menu row under the pointer is highlighted): nord 1.75, pagezero-light 1.94, solarized-dark 2.01,
  c64 2.03, solarized-light 2.05. Disabled rows carry the reason a command is disabled in a tooltip
  (rule 1.5), and the label itself is what a user reads to know what exists, so 1.75:1 is too
  faint. The editor selection against the editor background: solarized-light 1.11, solarized-dark
  1.24 (the selected text itself is readable, but the selection is hard to see on a bright
  screen). Border on Hover rows: nord, both pagezero themes and both Solarized themes below 1.3 (1.17 to 1.24); border on Chrome in
  solarized-light 1.27. The gutter line number (`GutterText`) on the current line: nord 2.23,
  solarized-dark 2.42, gruvbox 2.70, pagezero-dark 2.68 (the existing test uses 3:1 on the plain
  gutter only).
- Rule: 5.2.
- Fix: raise `TextDisabled` to at least 3:1 on Raised, Overlay and Hover (it still reads as
  inactive next to `TextSecondary` at 5:1), give the Solarized `Selection` a visible step (1.3:1
  at least, as the other themes have), and add the pairs to `TestContrast`.

### U58-P4 (PROBLEM, low) - Problems, Bookmarks and local history rows have no hover feedback

- Where: `internal/ui/panel.go:213-215` (Problems: the pointer filter has Move, but only the
  toggle uses it, `:274-281`), `bookmarks.go:511` and `localhist.go:916` (filters are Press and
  Scroll only: no Move/Enter/Leave).
- Evidence by reading plus the other panels: Git (`gitpanel_view.go:200`) and References
  (`refspanel.go:262`) track the pointer and draw a hover row; these three do not. A row that acts
  on a double click looks the same under the pointer as any other.
- Rule: 3.1 (visible feedback), 5.1 (shared row look), 6.3.
- Fix: track `Move/Enter/Leave` and paint `tok().Hover` on the row, as Git does; one shared
  `listHover` helper would remove the four copies.

### U58-P5 (PROBLEM, low) - the completion popup clips its labels hard when the editor is narrow

- Where: `internal/editor/view/lsp.go:380-404` (`drawCompletion`): `cols` (up to 70) comes from the
  items, while the box is `min(cols*adv+2*pad, textW-gutterW)`; the text is cut at `cols` runes
  by `clipRunes`, not at the box width.
- Evidence by reading: with the explorer and a split open, `textW-gutterW` can be well below
  `70*adv`, so a long label or its detail runs under the box edge and is cut by the clip with no
  ellipsis. Not reproduced in a render.
- Rule: 5.3 ("long monospaced rows end with an ellipsis, never a hard clip").
- Fix: `cols = min(cols, (w-2*pad)/adv)` after `w` is known, then `clipRunes` with that.

### U58-P6 (PROBLEM, low) - Problems and Git have no right-click menu; Bookmarks, References and local history neither

- Where: `internal/ui/panel.go:301-304` (Problems: a secondary press selects the row and sets
  `menuReq`; the menu has what the code gives it), `gitpanel_view.go:204-208` (Git:
  `ev.Buttons != pointer.ButtonPrimary` returns, after taking the focus; the row is not selected
  either), `bookmarks.go:511`, `refspanel.go:271`, `localhist.go:916`.
- Evidence by reading: a right click in Git does nothing, not even selecting the row; Stage,
  Unstage, Discard, Open file, Open diff and the stash/branch/tag operations exist only as
  keys (Space, Delete, O, A, U, N) and as small buttons. A right click on a bookmark or a
  reference has no "Remove", "Copy path" or "Go to".
- Rule: 6.1, 1.1 (discoverable), 6.3.
- Fix: a context menu on the Git rows (by tab), on bookmarks and references, built from the
  commands that already exist; `menuReq`-style code is in Problems already.

## PROPOSALs

### U58-R1 (PROPOSAL) - Tab order in Settings is the row list

Tab and Down are the same key in Settings (`settingsTab`, `settings_dialog.go:1299`): Close is
reached after the last of about 45 rows, or by Shift+Tab from the first. Home/End or PageUp/PageDown
to jump, and Tab to Close after the search (as in Examples), would make the dialog quicker by
keyboard. Taste, not a defect.

### U58-R2 (PROPOSAL) - a test for "every dialog drops every window key and the Alt tap"

One table test over each dialog/overlay (Settings, New Project, Examples, Routines, Tools, tool
dialogs, question box, palette, Encyclopedia from U57-B2, tutorial chooser, import page) that presses
every unmodified window key and taps Alt, and asserts that no command ran and the dialog keeps the
focus. B1 here and U57-B2 are the same class; both would be found.

### U58-R3 (PROPOSAL) - a pointer Cancel should not commit a splitter drag

`widgets.go:280` and `dock_split.go:81` treat `pointer.Cancel` (focus loss, a system gesture) like a
`Release`: the size stays where the cancelled drag left it and the session is written. Restoring the
start size on Cancel (and Escape) is the usual behaviour of a splitter.

## Not probed (turn budget)

- SID player: HVSC search field Tab/Escape out of the field (`sid_hvsc.go:606` filters only Escape,
  Up and Down while the field has the focus; whether Tab leaves the field was not run), and the
  wheel step (a fixed 3 rows per event, `sid_panel.go:768`).
- Dialog text fields on Windows/Linux with real `Ctrl`/`Alt` events (this host is macOS): New
  Project name, rename, commit message and find fields were read, not driven, with the window
  filters; no key found that a modal dialog lets through.
- Completion popup, find bar and hover popups rendered at 200 % scale on screen (no GUI was
  started); only the layout code was read.
- Theme contrast of pairs in panels not listed in `UsedPairs` (the debug dock tables, profile
  heat map, music and graphics editors).
