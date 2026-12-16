# Audit 13, area A (re-check of audit 12 area A; menu bar and palette, key bindings, Settings, keyboard use and screen-reader semantics of the 1.5 panels, 4K layout)

Tree: f27-int 0ff5a874 (branch f29-audit-a), read-only. Paths repo-relative.

## Key findings (read first)

(Filled in at the end of the audit; see "Re-check of audit 12" below, written first.)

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
