# Audit 57: UX and usability of the editor outside the built-in emulator

Scope: key routing (`handleKeys`), pointer hit areas over scroll areas, side panels and
dialogs, keymaps, EN/PL strings. Branch f100-audit57 from f28-int (4117c23f). Read-only: no
product code changed; the probes (`zz_probe57_*_test.go`, router-level input through the
headless harness) were deleted before the commit. The audit hit its turn budget: areas not
probed are listed at the end.

Probed and fine: the dialogs already covered by `dialogfit_test.go` and `dialogcap_test.go`;
wheel over rows of palette, Examples, Routines, Encyclopedia list, Settings and New Project
(`wheel_rows_test.go`); no hard-coded English in `s.status`/`drawText` calls; EN and PL locales
have the same 5596 keys; the only unmodified keys bound without `Local` are F1 to F12.

## Totals

- BUG: 3
- PROBLEM: 5
- PROPOSAL: 2
- Data loss: none found (U57-B2 lets Cmd+W close a tab behind an overlay, which asks first if unsaved)

## BUGs

### U57-B1 (BUG, high) - F3, Ctrl/Cmd+F and Ctrl+G never reach the hex editor

- Where: `internal/ui/binview.go:465-468` (own filters for F3, F2, shortcut S/Z/Y/G/F);
  `internal/ui/shell.go:432-455` (`handleKeys`: the window's non-local filters read first and win).
- Evidence (probe, real key router, hex tab focused): F3 fires `edit.findNext` and the hex
  cursor stays on the first hit (`cur=10`); Cmd+F fires `edit.find`, Cmd+G fires `edit.findNext`
  (Mac) and no hex "find bytes" or "go to" strip opens (`gfx.ask == nil`, no modal). On
  Windows/Linux Ctrl+G is `go.line` (opens the palette in line mode over a binary). The
  window commands find no editor and return silently: no feedback either. Manual 7.x
  "Hex editor" promises "Ctrl+G goes to an address; Ctrl+F finds bytes; F3 finds the next".
  Same mechanism as the F12 and F1 to F8 emulator bugs, in another widget.
- Rule: 6.1 (everything works by keyboard), 1.2 (the shown key fires its command), 3.1.
- Fix: like `withoutGfxKeys`, drop the window filters whose chord the focused hex tab owns
  (F3, Shift+F3, the shortcut chords F/G), or route `edit.find`, `edit.findNext` and `go.line`
  to the hex tab when it has the focus. Add a router test per key.

### U57-B2 (BUG, high) - global commands run behind the full-window Encyclopedia

- Where: `internal/ui/shell.go:446` and `:756` (the lists of "modal" states omit `s.enc.open`);
  the window is a full-window overlay (`internal/ui/encwin.go:803`, `box := Rectangle{Max: win}`).
- Evidence (probe, Encyclopedia open, keys through the router): F5 fires `debug`, F9
  `breakpoint.toggle`, F3 `edit.findNext`, F1 `help.symbol`, Cmd+W `file.close`, Cmd+N
  `file.new`, Cmd+B `view.explorer`, Cmd+Shift+B `build` - all run on the editor hidden behind
  the overlay, with no visible result for the user. Examples, Routines, Settings, Tools and
  New Project are in the list, so they behave.
- Rule: 6.1 (dialog keys), 4.5 (a tab closes unseen), 3.1.
- Fix: add `s.enc.open` to both lists (keep the palette-style exceptions if Cmd+P/F should
  work), and a test over the same key set for every overlay.

### U57-B3 (BUG, high) - 5 of the 10 tutorials cannot be chosen at 1280x720

- Where: `internal/ui/tutorial.go:551-590` (`tutBody`, the chooser): rows advance `y` with no
  clip, no scroll area and no scroll bar; the side panel is 360 dp wide, rows 120 to 146 px.
- Evidence (probe, `openTutorials`, semantic nodes of the rows): rows below the window bottom
  at 1280x720: 5 (EN) and 6 (PL); 1024x600: 6 and 6; 900x500: 7 and 7. There is no wheel
  handler in the chooser (the only scroll area, `t.scrollAr` at :639, belongs to the step
  text). Tab reaches the rows (`ring.button`) but the focused row is off screen. The footer
  `tut_safe` is painted over the last rows. Tutorials 6 to 10 (memory cells, cycles, screen,
  tests, ship, detective, profiler) are unreachable on a laptop screen.
- Rule: 5.3 (works from 600 dp wide), 6.1, 5.2 (scroll bar on overflowing lists).
- Fix: make the chooser a `listScroll` list with `rowS` rows and `listBar`, or fit the rows
  (title plus cue only, summary on selection). Add a fit test at 900x500 in both languages.

## PROBLEMs

### U57-P1 (PROBLEM, medium) - Encyclopedia links swallow the wheel

- Where: `internal/ui/encwin.go:990` (`areaS` Press on each link, not `rowS`) over the entry's
  scroll area `w.view` (`:913`).
- Evidence by reading plus `TestRowOverListAndTheWheel` ("areaS press" case: the list gets 0
  scroll events). A probe over real entries found no link inside the probed window sizes, so
  the case is not reproduced on a real entry; the code path is the one the owner hit on the
  New Project list. The same pattern sits in `tooldlg.go:792` rows (check) and
  `tutorial.go:555,578` (no scroll area there today; becomes a bug when B3 is fixed).
- Rule: 6.3, 5.1 (shared row kit).
- Fix: use `rowS` for links and rows that sit over a scroll area; add the encyclopedia entry
  to `TestWheelScrollsListsOverTheirRows` with a link under the pointer.

### U57-P2 (PROBLEM, medium) - Cmd+Alt+punctuation shortcuts on macOS share the failure of Cmd+Alt+-

- Where: `internal/ide/keymap.go:131-141` and the Mac blocks: Stop `Cmd+Alt+.`, `tab.orderNext/Prev`
  `Cmd+Alt+]`/`[`, `go.nextBookmark` (`Cmd+Shift+Alt+]`), `git.fetch` `Cmd+Alt+,`, `git.pull`
  `Cmd+Alt+;`, `run.builtin` `Cmd+Alt+-`; also the digits `Cmd+Alt+1..9`.
- Evidence by reading (not reproduced, no real window): the owner reports Cmd+Alt+- dead
  while the menu item works, so Option changes the key name Gio reports for punctuation
  (Option+- types an en dash). The other punctuation and digit chords are produced the same
  way (Option+. gives a different character, Option+1 gives an inverted mark).
- Rule: 1.2 (menus show the key that really fires), 1.3.
- Fix: after the fix for `-`, apply the same name mapping (by key code, or accept the
  Option-shifted character) to every Cmd+Alt chord, and extend `menukeys_test.go` with a table
  of the Option-typed characters for each such binding.

### U57-P3 (PROBLEM, medium) - per-widget key exceptions are three ad hoc copies

- Where: `internal/ui/binview.go:467-468` vs `renameKeyLive` (`shell.go:403`).
- Evidence: F2 works in the hex view only because `filtersNoRename` drops F2; F3 has no such
  mechanism (B1). The per-key exceptions (`withoutGfxKeys`, `withoutEmuLeaveKey`,
  `renameKeyLive`) are three ad hoc copies of one idea; every new widget with an own F-key
  repeats the bug.
- Rule: 6.1, 6.2.
- Fix: one generic rule in `handleKeys`: a focused tag may declare the chords it owns
  (like `view.OwnsKey`), the window drops those filters. Test: every `key.Filter{Focus:...}`
  chord that equals a window chord must be declared owned.

### U57-P4 (PROBLEM, low) - scroll bars are 3 dp indicators with no hit area

- Where: `internal/ui/listscroll.go:55-65` (`listBar`); the tutorial bar (`tutorial.go:645`).
- Evidence by reading: no area is registered over the thumb, so it cannot be dragged or
  clicked; with a mouse without a wheel the only way to scroll a list is the keyboard.
- Rule: 6.1 (everything a mouse can do), 5.1.
- Fix: a shared draggable thumb in `kit` with a wider hover state.

### U57-P5 (PROBLEM, low) - Polish terms: two things share "zakładka", one thing has two names

- Where: `internal/i18n/locales/pl.toml:559` (`cmd_gfx_nextTab` "Następna zakładka"), the tab
  commands, against `cmd_go_nextBookmark` ("Następna zakładka w kodzie"); `:962`
  (`cmd_view_inlayHints` "Podpowiedzi w tekście") against `:2420` (`settings_inlay`
  "Podpowiedzi w linii (inlay hints)").
- Evidence by reading: tab and bookmark are both "zakładka" in menus and the palette; inlay
  hints has two Polish names in the menu and in Settings.
- Rule: 5.4 (one term per thing), 2.3.
- Fix: tabs "karta", bookmarks "zakładka"; use one name for inlay hints in both places.

## PROPOSALs

### U57-R1 (PROPOSAL) - one automated check for "window key versus focused widget"

A test that opens each focusable view (hex, disk, dock tables, SID, flow, memory editor,
Git, Problems), presses every unmodified key the window binds (F1 to F12 with and without
Shift) and every shortcut chord the widget filters on, and asserts the widget got it or
declares it does not want it. Would have caught F12, F1 to F8 (audit 56), B1 and B2.

### U57-R2 (PROPOSAL) - Polish git verbs

`Wypchnij (push)`, `Ściągnij (pull)`, `Pobierz (fetch)`, `Zatwierdź (commit)` mix an invented
Polish verb with the loanword. Rule 2.3 says keep the loanwords developers say; consider
"Push", "Pull", "Fetch", "Commit" with a Polish tooltip. Taste; owner's call.

## Not probed (turn budget)

Find/replace and completion popups at 200 % scale; folding and multi-cursor keys against the
window filters; vim mode against the new Cmd+Alt chords; theme contrast of the Solarized
themes; the Git, Problems, References, Bookmarks and local history panels for hover and
double-click behaviour; right-click menus of Git and Problems (none exist: only the explorer,
tabs, disk view, dock, Problems panel text and the tool dialogs use the secondary button);
SID player HVSC list wheel and keys; splitter drag cancel with Escape; Tab order inside the
Settings dialog; toast stacking.
