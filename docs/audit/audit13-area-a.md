# Audit 13, area A (re-check of audit 12 area A; menu bar and palette, key bindings, Settings, keyboard use and screen-reader semantics of the 1.5 panels, 4K layout)

Tree: f27-int 0ff5a874 (branch f29-audit-a), read-only. Paths repo-relative.

## Key findings (read first)

- Totals of this audit: BUG 0, PROBLEM 3, PROPOSAL 1. The re-check found all 6 audit-12 items Fixed, none Regressed.
- PROBLEM 1 (S): the Polish word "zakładka" names both a tab and a bookmark, so the Go menu and the palette show two rows with the same title each: "Następna zakładka" is `go.nextBookmark` (`cmd_go_nextBookmark`, `pl.toml:4419`) and `tab.orderNext` (`cmd_tab_order_next`, `pl.toml:468`); the same for "Poprzednia zakładka" (`pl.toml:4420`, `469`). A probe over `ide.AllCommands` with `cmdTitle` in both languages found no other duplicate title (English has none). Rules 2.3 and 5.4 (one term per thing). The neighbours say "wg ostatniego użycia" (`pl.toml:465`, `467`), so a user cannot tell the two plain rows apart. Fix: name the tab commands "Następna karta" and "Poprzednia karta" (and "wg ostatniego użycia" stays), or name the bookmark commands "Następny znacznik". The first is the smaller change for these two commands, but the owner decides whether the PL UI calls tabs "karta" (many other strings say "zakładka" for a tab). Add a test that no two commands share a title in a locale.
- PROBLEM 2 (S): 36 commands (32 with a project open) are disabled with the generic "not available now" and no reason, against rule 1.5. A probe over `ide.AllCommands` calling `cmdDisabledReason` (`internal/ui/palmodes.go:271`) on a harness without a project and on one with a project found these commands with the generic text: the 21 `debug.panel.*` commands and the 5 `debug.panelGroup.N` commands (`menu.go:236-243`, disabled whenever there is no debug dock, so the whole `Debug > Panels` submenu is grey with no word why; the reason is "start debugging first" or "this machine has no X panel"), `edit.undoBulk` and `edit.undoDelete` (`menu.go:316-319`; "Nothing to undo", "Nothing was moved to the trash"), `go.refNext` and `go.refPrev` (`menu.go:314`; "No reference list is open"), `debug.livePreview` and `run.applyOnSave` (`menu.go:216`, only without settings), and with no project also `edit.format`, `edit.petsciiKeys`, `edit.petsciiPicker` and `debugToCursor` (no open file; `whyFile` exists and fits). With a project open 32 remain (the panels, the groups, the undo and reference commands). Fix: return `whySession` for the panels and groups when `s.dbg == nil`, a new `whyNothing`-style key (or `specificReason` cases next to the bookmark ones in `cmdreason.go:27-39`) for the others, in en and pl, and extend a test to fail on any disabled command in the main states that gets `palette_why_generic`. The 1.5 commands (snippets, bookmarks, macros, scratchpad, local history, hardware) all have reasons.
- PROBLEM 3 (S): the keyboard focus of the list panels is invisible. Bookmarks (`internal/ui/bookmarks.go:596-653`), Local History (`localhist.go`) and the references and snippets list (`refspanel.go`) take focus (`key.FocusFilter`, also on a click or Tab) but never call `gtx.Focused`, so the selected row looks the same with and without the keyboard. Seen in `p600.png` (600x600, the history panel just opened and focused): the first bookmark row is painted in the bright selection colour although the keys go to the history panel. Rule 6.2 (focus is always visible). Fix: paint the selection in a dimmer colour and draw a 1 dp focus edge on the panel header when the panel is not focused; one shared helper for the three panels. Test: draw with and without focus and compare the row colour.
- PROPOSAL 1 (M): a screen reader gets only a label ("Bookmarks 3, panel") for these panels, not their rows or the state of the selection: every row, the selected row and the buttons inside are drawn by hand under one pointer area (`bookmarks.go:603`, `localhist.go:779`, `refspanel.go:279`; `panelSem` in `semantics.go:141`). The buttons are fine (`s.btn` adds a button node). Rule 6.4. The explorer rows already use `treeRowSem` (`semantics.go:90`), so the same pattern (role button, label from the row text, `selected`) can be applied to the visible rows of the three lists. Gio's desktop backends do not read the tree yet (manual "Accessibility"), so this is groundwork and was not exercised with a screen reader.

## Re-check of audit 12

Tests run, all ok: `go test ./internal/editor/view ./internal/theme ./internal/i18n`; `go test ./internal/ui -run 'EditorFloor|StackedBottom|CappedPanels|ScratchpadInput|BookmarkTitle|EmptySnippet|Bookmark|Snippet|Sticky|Scratch'`.

- BUG 1 (info columns drawn over line numbers when narrow): Fixed. `internal/editor/view/view.go:940` is now `if e.Info != nil && !e.infoOff`. `TestInfoNotDrawnWhenNarrow` (`infonarrow_test.go:38`) counts `Info` calls at 300 px (0) and at 1200 px (more than 0).
- BUG 2 (sticky rows lose their line numbers): Fixed. `internal/editor/view/sticky.go:238` fills the gutter with `Min: image.Pt(0, y)`. `TestStickyKeepsEveryLineNumber` (`sticky_test.go:237`) renders in a headless window and finds ink in the gutter of every pinned row.
- PROBLEM 1 (inline value contrast): Fixed. Theme token `InlineText` (`internal/theme/themes.go:176`, `ensure` with `AABody` against Background, CurrentLine, Exec and ExecDrive), used at `view.go:770`. `internal/theme/theme_test.go:112-115` check the four pairs in every theme.
- PROPOSAL 1 (bottom panels without an editor floor): Fixed with one follow-up problem (New items, PROBLEM 1). `capPanels` (`internal/ui/shell.go:1024`) keeps 150 dp for the editors. `TestStackedBottomPanelsKeepEditorFloor`, `TestCappedPanelsScrollAtSmallSize` and `TestScratchpadInputStaysInShortPanel` (`internal/ui/editorfloor_test.go`) pass. Shot `p600.png` (600x600, scratchpad, 30 bookmarks, local history all open, dark): the editor shows five lines and the tab strip, the scratchpad shows its input and buttons, the bookmark list is cut at row 6 and scrolls with the selection (row 1) in view. The Local History panel is not visible (see New items).
- PROPOSAL 2 (snippet list names the language id): Fixed. `internal/ui/snippets.go:259-267` uses `od.doc.Lang.Name` and falls back to the localised "plain text"; `TestEmptySnippetListNamesTheLanguage` (`snippets_test.go:200`).
- PROPOSAL 3 (Bookmarks title repeats itself): Fixed. `bm_title = "{{.Count}}"` in `en.toml:4426` and `pl.toml:4426`; `TestBookmarkTitleDoesNotRepeat` (`bookmarks_test.go:258`) expects "3 bookmarks" and "3 zakładki". Shot `p600.png` shows "30 bookmarks".

Totals of the re-check: 6 Fixed, 0 Not fixed, 0 Regressed.

## Re-check of the fix follow-ups

- Capped panels scroll and keep the selection visible: yes at 600x600 (`TestCappedPanelsScrollAtSmallSize`; shot `p600.png`).
- Scratchpad input visible with three panels at 600x600: yes (`TestScratchpadInputStaysInShortPanel`; shot `p600.png`).
- Editor floor: held at 150 dp at 1280x800 and 600x600 (`TestStackedBottomPanelsKeepEditorFloor`). The price is in New items, PROBLEM 1.

## New items

PROBLEM 1 to 3 and PROPOSAL 1: see Key findings. Also found at 600x600 with scratchpad, bookmarks and local history open (shot `p600.png`):

- Local History is open (`h.s.lh.p.visible` is true, `TestStackedBottomPanelsKeepEditorFloor`) but has height 0 and is not drawn: `capPanels` (`shell.go:1024-1045`) cuts the strips after the first that no longer fits "to nothing" and the scratchpad and bookmarks take all that is left. The panel took the keyboard (`focusReq`) and keys then go to a panel the user cannot see. This is the price of the floor, a PROBLEM in its own right by rules 3.1 and 6.2 but only when three panels are open on a 600 dp high window, so it is listed here, not in the totals: fix (S): when a capped panel gets no room, close the oldest capped one (or show a status line "Not enough room: close a panel") and never move focus to a panel of height 0.

## Checked, no issue

- Key bindings: `TestPresetsHaveNoDuplicateKeys` (`internal/ide/shell_test.go:87`) covers VS Code and JetBrains on macOS and on Windows/Linux; `keymap_os_test.go` checks the keys macOS and the Linux window managers take. The Default preset has its own duplicate test through the same helper.
- Menus: `TestEveryCommandIsInAMenu` (`internal/ui/shell_test.go:579`) passes for all 353 commands: each is in a menu, has a handler and a title (my probe confirmed there are no raw ids as titles in en or pl). The palette lists commands from the same table.
- Settings dialog: opened at 600x700 and 1280x700 in English and Polish (shots `set-pl-1.png` viewed; `set-en-1.png`, `set-en-2.png`, `set-pl-2.png` rendered): six categories (Appearance, Editor, Emulator, Debugger, Real hardware, More; Polish "Wygląd", "Edytor", "Emulator", "Debugger", "Prawdziwy sprzęt", "Więcej"), the 1.5 rows are in them (sticky scroll, breadcrumbs, inline values, local history, the four hardware rows), search text, hint line and Close button fit at 600 px, rows scroll. Keyboard behaviour is covered by `settings_keys_test.go`.
- Focus and keys of the list panels: arrows, Page Up and Down, Home, End, Enter, Delete, F2 and Escape work (`bookmarks.go:509-560`); Tab moves focus by Gio's own order; every action of a panel's buttons also exists as a command in the menu and the palette (Clear, Compare, Copy, Reset), so the keyboard can do all of it. Scratchpad: Enter runs, Escape closes and returns focus to the editor (`scratchpad_view.go:47-67`).
- 4K: shot `p4k.png` (3840x2160 pixels at scale 1, scratchpad, 30 bookmarks, history): gutter, info columns, fold marker and bookmark icons line up, nothing is clipped, the panels keep their own heights (the bookmark list stays at its row cap with 30 entries). At scale 1 the text is small; a real 4K display runs at 150 to 200 % and was not tried.

## Not checked

- Real screen readers (see PROPOSAL 1), VoiceOver or NVDA on any panel.
- 4K at a real display scale (150 to 200 %), tested only at scale 1.
- The OS or window manager taking Alt+Shift keys (layout switching on Windows and GNOME) was not tried on those systems.
- Snippet, macro and history dialogs at 4K; Vim mode keys against the new bookmark chords.
- Inline-value and sticky-scroll shots were not re-rendered; the re-check uses the tests and code.
