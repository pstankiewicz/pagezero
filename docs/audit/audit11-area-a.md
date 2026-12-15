# Audit 11, area A (onboarding, projects, settings, Tools, explorer/tabs, editing, find/rename, help, encyclopedia, themes/language, palette, hints, folding)

Tree: main 3ed9a2fb (branch f23-audit-a), read-only. Paths repo-relative.
Tests run: `go test ./internal/i18n ./internal/ide ./internal/tutorial ./internal/editor/...` ok (vim 84 s); `go test ./internal/ui -run 'Settings|Start|Trash|Recent|Rename|Palette|Explorer|Fold|Tab|Enc|MRU|RawErr|Tools|XT|Find|Hint|Delete|Toml|Audit|F22|UXRest|Shots'` ok (99 s, no flake). With PZ_SHOTS (synthetic data, temp dir outside the repo): 551 PNG. Viewed: dark-pl-settings (1280), dark-pl-900-settings, dark-pl-hint-800, dark-pl-menubar600. Limited budget: most shots not viewed. No VICE.

## Key findings (read first)

- Audit 10 area A: all 4 PROPOSALs are Fixed. Regressed: 0. Not fixed: 0. Neighbouring behaviour (info columns hide when narrow, Settings note, manual explorer list, Polish plurals) works and has tests.
- Totals of this audit: BUG 0, PROBLEM 0, PROPOSAL 2.
- PROPOSAL 1 (S): the explorer collapses only below 600 dp (`internal/ui/explorer.go:1318`, `expNarrowDp = 600`), and the sidebar may take up to half the window. In `pagezero-dark-pl-menubar600.png` (600 px, explorer open) the editor is about 330 px wide, roughly 35 characters, so the lines of the sample file are cut at the right edge. Fix: raise `expNarrowDp` to about 720 (the editor then keeps at least 50 characters with the 240 px explorer), and update the manual (`docs/manual.md`, explorer paragraph, "narrower than 600 px") and the test that pins the value.
- PROPOSAL 2 (S): after a multiple selection is deleted for good (the "trash is not available" path), the deleted rows stay in `s.exp.multi`. The trash path removes them (`internal/ui/explorer.go:652-657`), the permanent path does not (`explorer.go:688-700`, no `delete(s.exp.multi, n)`). The tree is reloaded, so the stale nodes are not in `e.rows`; a following Delete on the stale `e.sel` finds `expDragSources` empty (`internal/ui/explorer_disk.go:399-411`), falls back to the stale node (`explorer.go:545-547`) and fails with a "not found" error. Only on drives without a trash, so rare. Fix: after `expReload` in the permanent branch, drop `gone` from `s.exp.multi` and set `s.exp.sel` to the parent folder, as the trash branch's cleanup does.

## Re-check of docs/audit/audit10-area-a.md

- PROPOSAL 1 Polish multi-delete wording: Fixed. `internal/i18n/locales/pl.toml:527-528`: `explorer_items = "{{.Count}} elementy"`, `explorer_items_many = "{{.Count}} elementów"`; `internal/ui/explorer.go:571-595` (`deleteLabel`, `plCount`) picks the form (2-4 "elementy", 5-21 "elementów", 22-24 "elementy", 12-14 "elementów"). Sentences now read "Przenieść 3 elementy do kosza?" and "Usunięto 5 elementów"; the double colon is gone. English keeps "N items" for both keys. `TestPlCount` (`internal/ui/f22c_fix_test.go:130`) covers 1, 2-5, 11-15, 21-25, 102, 112 and the two labels. The context menu also says "Delete N items" (`explorer.go:562-568`, `:1024`). Polish plural neighbours "3 elementy / 5 elementów": correct.
- PROPOSAL 2 info column floor: Fixed. `internal/editor/view/info.go:45` `minCodeCh = 60`; the test pins it (`infonarrow_test.go:30`). Shot `pagezero-dark-pl-hint-800.png` (800 px, explorer open): gutter shows line numbers only, the text area is wider. The Settings row says it: `en.toml:2247` "(hidden when the window is narrow)", `pl.toml:2248` "(ukryte w wąskim oknie)"; the label fits on one line at 900 and 1280 px (shots `dark-pl-900-settings`, `dark-pl-settings`), no clipping. Manual updated (`docs/manual.md:551`, "under 60 characters"). At 1280 px the columns still show.
- PROPOSAL 3 manual explorer paragraph: Fixed. `docs/manual.md:2464-2520`: the run of text is a list (Trash, System warning, Unsaved tabs, No Undo, Several rows, Undo Delete list, Windows, Project load errors); the repeated "Undo Delete does the same" sentence is gone. Cosmetic leftover, not counted: the list item "Undo Delete list" wraps in the middle of a clause ("and undoes the one you pick, so / a second delete ...").
- PROPOSAL 4 Undo Delete label for several folders: Fixed. `internal/ui/explorer_undolist.go:20` skips the folder when `len(e.dirs) > 1`; `TestMenuLabelAndUndoLabel` (`f22c_fix_test.go:110-128`) expects "2 items". Manual says so (`docs/manual.md:2499-2503`).
- Audit 9 leftovers: still fine (Encyclopedia list scroll, "wstrzymaj", ellipsis).

## New items

PROPOSAL 1 and 2: see Key findings.

Also seen in the audit 10 changes, not counted (behaving as intended):
- A selection of two or more rows is always asked about, even with "don't ask again" (`explorer.go:715-718`, `len(nodes) == 1`); the menu label says "Delete N items" so the user sees it is a bulk step. Documented in the manual.
- Partial multi-delete: the toast is a warning with the count, the first failing name and the reason, and `Undo` still brings back the ones that went (`explorer.go:932-970`, `trashNote`); the Windows "N without Undo" count is there too. If every item fails there is only the status-bar error (no toast), same as a single failed delete.
- Ctrl/Cmd click that takes a row out of the selection moves `sel` and the anchor to a row still selected (`explorer_disk.go:340-367`), so Delete never hits a row that looks deselected; tested (`TestSelectToggleOffMovesSelection`).
- Deleted rows leave the multi selection on the trash path (`explorer.go:652-657`), so a following Delete does not retry them.
- Settings row with the new label and the hint line fit at 900 and 1280 px. Menu bar at 600 px keeps the "..." overflow button.

## Checked, no issue

- i18n sync (en/pl), Polish checks (`wypchnij` for the verb buttons, `TestPolishGitTermsAreConsistent`) and tutorial menu-name guard: pass.
- `plCount` is a pure function of the count, no allocation; both forms exist in en and pl.
- Info columns: `infoOff` is reset each layout, so widening the window brings them back; the Settings toggle itself is untouched.
- `tomlFieldLine` and `Open pagezero.toml` jump unchanged from audit 10 (`internal/ui/tomlguard.go`); the audit 10 change keeps it linear, input capped, CRLF trimmed.
- Hint toast (pl 800): readable, buttons clear.
