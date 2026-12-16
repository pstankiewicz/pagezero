# Audit 14, area A (re-check of audit 13 area A; settings dialog disk reads, semantic tree, 1.5 editor regression, 1.5 shots)

Tree: f27-int 5bd73127 (branch f30-audit-a), read-only. Paths repo-relative.

## Re-check of audit 13

Tests run, all ok: `go test ./internal/ide`; `go test ./internal/ui -run 'ShowsFocus|ListRows|Dimmed|StarvedPanel|NoCommandUsesTheGenericReason|CommandTitlesAreUnique'`.

- PROBLEM 1 (two rows "Następna zakładka" / "Poprzednia zakładka"): Fixed. The bookmark commands are now "Następna zakładka w kodzie" and "Poprzednia zakładka w kodzie" (`internal/i18n/locales/pl.toml:4448-4449`); the tab commands keep `pl.toml:468-469`. `TestCommandTitlesAreUnique` (`internal/ui/whyall_test.go:46`) checks every command in en and pl.
- PROBLEM 2 (36 commands disabled with the generic text): Fixed. `TestNoCommandUsesTheGenericReason` (`whyall_test.go:12`) walks all commands in en and pl in three states (no project, a project, a debug session) and fails on an empty or generic reason.
- PROBLEM 3 (list focus invisible): Fixed. `internal/ui/listfocus.go` (`listChrome.begin`) reads `gtx.Focused`, paints a focus edge of `theme.FocusRing` along the panel top and dims the selection when unfocused; used by the bookmarks, history and references panels. `TestBookmarkListShowsFocus`, `TestHistoryListShowsFocus`, `TestReferencesListShowsFocus`, `TestDimmedSelectionDiffersFromBackground` pass.
- PROPOSAL 1 (row semantics): Fixed. `listRowSem` (`listfocus.go:54`) gives each visible row a button node with the row text and `selected`, set at `bookmarks.go:663`, `localhist.go:850`, `refspanel.go:318`. `TestListRowsHaveSemantics` passes. Still not read by a real screen reader (Gio desktop backends do not expose the tree).
- Starved panel (audit 13 New items): Fixed. `capPanels` (`shell.go:1029`) draws no panel with less than `minCappedDp` and `settle` closes the oldest drawn one; the status line `status_panel_squeezed` exists in en and pl (`en.toml:4457`, `pl.toml:4457`). `TestStarvedPanelNeverTakesFocusAndOneClosesWithAStatus` passes.
- Default preset keys: Fixed. `TestDefaultPresetHasNoDuplicateKeys` (`internal/ide/shell_test.go:501`).

Totals of the re-check: 6 Fixed, 0 Not fixed, 0 Regressed.
